package pgstate

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrUserNotFound = errors.New("user not found")

type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	TOTPSealed   string `json:"-"`
	TOTPPending  string `json:"-"`
	TOTPLastStep int64  `json:"-"`
	Disabled     bool   `json:"disabled"`          // blocked users count as disabled
	Blocked      bool   `json:"blocked,omitempty"` // by the site's own team, see SetBlocked
	Staff        string `json:"-"`                 // rank in that team, "" = none
	MailTell     string
	TermsDue     bool      `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	MFAEnrolled  bool      `json:"mfa_enrolled"`
	OrgID        int64     `json:"-"`
}

const userCols = "id, email, password_hash, role, totp_sealed, totp_pending, totp_last_step, disabled, created_at, org_id, blocked, staff, mail_tell, terms_due"

// scanUser reads userCols, and into extra the columns in front of them.
func scanUser(row pgx.Row, extra ...any) (User, error) {
	var u User
	err := row.Scan(append(extra, &u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.TOTPSealed, &u.TOTPPending, &u.TOTPLastStep,
		&u.Disabled, &u.CreatedAt, &u.OrgID, &u.Blocked, &u.Staff, &u.MailTell, &u.TermsDue)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}
	u.Disabled = u.Disabled || u.Blocked
	u.MFAEnrolled = u.TOTPSealed != ""
	return u, err
}

func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func (db *DB) CreateUser(ctx context.Context, email, passwordHash, role string) (User, error) {
	return scanUser(db.pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, role, org_id) VALUES ($1, $2, $3, $4) RETURNING `+userCols,
		NormalizeEmail(email), passwordHash, role, OrgOf(ctx)))
}

func (db *DB) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(db.pool.QueryRow(ctx, "SELECT "+userCols+" FROM users WHERE email = $1", NormalizeEmail(email)))
}

func (db *DB) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(db.pool.QueryRow(ctx, "SELECT "+userCols+" FROM users WHERE id = $1", id))
}

func (db *DB) Users(ctx context.Context) ([]User, error) {
	rows, err := db.pool.Query(ctx, "SELECT "+userCols+" FROM users WHERE org_id = $1 ORDER BY email", OrgOf(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (db *DB) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := db.pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE role = 'admin' AND NOT disabled AND NOT blocked AND org_id = $1", OrgOf(ctx)).Scan(&n)
	return n, err
}

func (db *DB) exec1(ctx context.Context, q string, args ...any) error {
	tag, err := db.pool.Exec(ctx, q, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return err
}

// UpdateUser sets role and disabled; disabling also ends the user's sessions.
func (db *DB) UpdateUser(ctx context.Context, id int64, role string, disabled bool) error {
	if err := db.exec1(ctx, "UPDATE users SET role = $2, disabled = $3 WHERE id = $1", id, role, disabled); err != nil {
		return err
	}
	if disabled {
		return db.DeleteSessions(ctx, id)
	}
	return nil
}

func (db *DB) SetPassword(ctx context.Context, id int64, hash string) error {
	return db.exec1(ctx, "UPDATE users SET password_hash = $2 WHERE id = $1", id, hash)
}

func (db *DB) SetTOTPPending(ctx context.Context, id int64, sealed string) error {
	return db.exec1(ctx, "UPDATE users SET totp_pending = $2 WHERE id = $1", id, sealed)
}

// EnrollTOTP stores sealed as the user's secret after a valid first code. It
// fails if pending, the setup the code was checked against, was replaced.
func (db *DB) EnrollTOTP(ctx context.Context, id, step int64, pending, sealed string) error {
	return db.exec1(ctx, "UPDATE users SET totp_sealed = $4, totp_pending = '', totp_last_step = $2 WHERE id = $1 AND totp_sealed = '' AND totp_pending = $3 AND totp_pending <> ''", id, step, pending, sealed)
}

// UseTOTPStep records a used step; false if it was already used (replay race).
func (db *DB) UseTOTPStep(ctx context.Context, id, step int64) (bool, error) {
	tag, err := db.pool.Exec(ctx, "UPDATE users SET totp_last_step = $2 WHERE id = $1 AND totp_last_step < $2", id, step)
	return err == nil && tag.RowsAffected() == 1, err
}

// ResetTOTP forces re-enrollment and ends the user's sessions.
func (db *DB) ResetTOTP(ctx context.Context, id int64) error {
	if err := db.exec1(ctx, "UPDATE users SET totp_sealed = '', totp_pending = '', totp_last_step = 0 WHERE id = $1", id); err != nil {
		return err
	}
	return db.DeleteSessions(ctx, id)
}

// DisableTOTP is the user's own "off": unlike a reset it keeps the sessions.
func (db *DB) DisableTOTP(ctx context.Context, id int64) error {
	return db.exec1(ctx, "UPDATE users SET totp_sealed = '', totp_pending = '', totp_last_step = 0 WHERE id = $1", id)
}

// Consent is one acceptance of the terms, for the account or for one cloud.
type Consent struct {
	Cloud, Version string
	At             time.Time
}

// Accept records it; the account's own acceptance ends the asking.
func (db *DB) Accept(ctx context.Context, userID int64, cloud, version string) error {
	_, err := db.pool.Exec(ctx, `WITH done AS (UPDATE users SET terms_due = false WHERE id = $1 AND $2 = '')
		INSERT INTO consents (user_id, cloud, version) VALUES ($1, $2, $3)`, userID, cloud, version)
	return err
}

// Consents lists what the person with email accepted, oldest first.
func (db *DB) Consents(ctx context.Context, email string) ([]Consent, error) {
	rows, err := db.pool.Query(ctx, `SELECT c.cloud, c.version, c.at FROM consents c JOIN users u ON u.id = c.user_id
		WHERE u.email = $1 ORDER BY c.at`, NormalizeEmail(email))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Consent])
}

func (db *DB) DeleteUser(ctx context.Context, id int64) error {
	return db.exec1(ctx, "DELETE FROM users WHERE id = $1", id)
}

// ---- sessions ----

type Session struct {
	UserID int64
	MFAOK  bool
}

func (db *DB) CreateSession(ctx context.Context, tokenHash string, userID int64, ttl time.Duration) error {
	_, err := db.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))`,
		tokenHash, userID, ttl.Seconds())
	if err == nil {
		_, err = db.pool.Exec(ctx, "DELETE FROM sessions WHERE expires_at < now()")
	}
	if err == nil { // the privacy policy names this year
		_, err = db.pool.Exec(ctx, "DELETE FROM audit_log WHERE at < now() - interval '1 year'")
	}
	return err
}

// Session returns a live session joined with an enabled user.
func (db *DB) Session(ctx context.Context, tokenHash string) (Session, User, error) {
	var s Session
	row := db.pool.QueryRow(ctx, `SELECT s.mfa_ok, `+prefixed("u", userCols)+`
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND NOT u.disabled AND NOT u.blocked`, tokenHash)
	u, err := scanUser(row, &s.MFAOK)
	s.UserID = u.ID
	return s, u, err
}

func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ", ")
	for i, p := range parts {
		parts[i] = alias + "." + p
	}
	return strings.Join(parts, ", ")
}

func (db *DB) MarkSessionMFA(ctx context.Context, tokenHash string) error {
	_, err := db.pool.Exec(ctx, "UPDATE sessions SET mfa_ok = true WHERE token_hash = $1", tokenHash)
	return err
}

func (db *DB) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := db.pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash = $1", tokenHash)
	return err
}

func (db *DB) DeleteSessions(ctx context.Context, userID int64) error {
	_, err := db.pool.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1", userID)
	return err
}

// ---- audit ----

type AuditEntry struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	IP     string    `json:"ip"`
}

func (db *DB) Audit(ctx context.Context, actor, action, target, ip string) error {
	_, err := db.pool.Exec(ctx, "INSERT INTO audit_log (actor, action, target, ip, org_id) VALUES ($1, $2, $3, $4, $5)", actor, action, target, ip, OrgOf(ctx))
	return err
}

func (db *DB) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := db.pool.Query(ctx, "SELECT id, at, actor, action, target, ip FROM audit_log WHERE org_id = $2 ORDER BY id DESC LIMIT $1", limit, OrgOf(ctx))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}

// NewReset keeps a password reset token for a user, replacing an older one.
// It reports false when one was made only moments ago.
func (db *DB) NewReset(ctx context.Context, userID int64, hash string) (bool, error) {
	tag, err := db.pool.Exec(ctx, `INSERT INTO password_resets AS r (user_id, token_hash, expires_at)
		VALUES ($1, $2, now() + interval '1 hour')
		ON CONFLICT (user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, created_at = now(), expires_at = EXCLUDED.expires_at
		WHERE r.created_at < now() - interval '2 minutes'`, userID, hash)
	return tag.RowsAffected() > 0, err
}

// TakeReset uses a reset token up and returns whose it was.
func (db *DB) TakeReset(ctx context.Context, hash string) (int64, error) {
	var id int64
	err := db.pool.QueryRow(ctx, "DELETE FROM password_resets WHERE token_hash = $1 AND expires_at > now() RETURNING user_id", hash).Scan(&id)
	return id, err
}

// SetMailTell keeps which endings of a transfer the user wants mailed.
func (db *DB) SetSpaces(ctx context.Context, id int64, spaces string) error {
	return db.exec1(ctx, "UPDATE users SET spaces = $2 WHERE id = $1", id, spaces)
}

func (db *DB) Spaces(ctx context.Context, id int64) (spaces string, err error) {
	err = db.pool.QueryRow(ctx, "SELECT spaces FROM users WHERE id = $1", id).Scan(&spaces)
	return spaces, err
}

func (db *DB) SetMailTell(ctx context.Context, id int64, tell, lang string) error {
	return db.exec1(ctx, "UPDATE users SET mail_tell = $2, mail_lang = $3 WHERE id = $1", id, tell, lang)
}
