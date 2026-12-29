package pgstate

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// The site's own team (users.staff) looks across all accounts. Everything
// here ignores the tenant of ctx.

// Ranks in the team.
const (
	StaffOperator = "operator"
	StaffAdmin    = "admin"
	StaffOwner    = "owner"
)

// SiteUser is a user as the team sees them.
type SiteUser struct {
	ID          int64      `json:"id"`
	Email       string     `json:"email"`
	Role        string     `json:"role"` // inside their account
	Staff       string     `json:"staff"`
	Disabled    bool       `json:"disabled"` // by an admin of their account
	Blocked     bool       `json:"blocked"`  // by the team
	MFAEnrolled bool       `json:"mfa_enrolled"`
	CreatedAt   time.Time  `json:"created_at"`
	Account     string     `json:"account"`
	Kind        string     `json:"kind"`
	LastSeen    *time.Time `json:"last_seen,omitempty"`
	Transfers   int64      `json:"transfers"` // of the last 30 days
	Bytes       int64      `json:"bytes"`
}

// SiteUsers lists users of all accounts, newest first. q is part of an email
// address or account name in lower case; before is the last id of the page
// before (0 = first page). With team only its members are listed.
func (db *DB) SiteUsers(ctx context.Context, q string, team bool, before int64, limit int) ([]SiteUser, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT u.id, u.email, u.role, u.staff, u.disabled, u.blocked, u.totp_sealed <> '', u.created_at, o.name, o.kind,
			(SELECT a.at FROM audit_log a WHERE a.org_id = u.org_id AND a.actor = u.email
				AND (a.action = 'signup' OR a.action LIKE 'login.%' AND a.action NOT LIKE '%fail') ORDER BY a.id DESC LIMIT 1),
			m.n, m.bytes
		FROM users u JOIN orgs o ON o.id = u.org_id
		CROSS JOIN LATERAL (SELECT count(*) AS n, COALESCE(sum(t.copied), 0)::bigint AS bytes FROM transfers t
			WHERE t.by_email = u.email AND t.org_id = u.org_id AND t.started_at > now() - interval '30 days') m
		WHERE ($1 = 0 OR u.id < $1) AND ($2 = '' OR strpos(u.email, $2) > 0 OR strpos(lower(o.name), $2) > 0)
			AND (NOT $4 OR u.staff <> '')
		ORDER BY u.id DESC LIMIT $3`, before, q, limit, team)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SiteUser])
}

// CountUsers counts the users of all accounts.
func (db *DB) CountUsers(ctx context.Context) (n int64, err error) {
	err = db.pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n)
	return n, err
}

// SetStaff gives a user a rank in the team ("" = none).
func (db *DB) SetStaff(ctx context.Context, id int64, rank string) error {
	return db.exec1(ctx, "UPDATE users SET staff = $2 WHERE id = $1", id, rank)
}

// SetBlocked keeps a user out and ends their sessions, or lets them in again.
// It is separate from disabled, which the admins of the account control.
func (db *DB) SetBlocked(ctx context.Context, id int64, blocked bool) error {
	if err := db.exec1(ctx, "UPDATE users SET blocked = $2 WHERE id = $1", id, blocked); err != nil || !blocked {
		return err
	}
	return db.DeleteSessions(ctx, id)
}

// SiteLog returns what the team did last, newest first. Its entries are the
// "site." ones of the server's own account.
func (db *DB) SiteLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, at, actor, action, target, ip FROM audit_log
		WHERE org_id = $1 AND action LIKE 'site.%' ORDER BY id DESC LIMIT $2`, DefaultOrg, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}

// ChangeEmail moves a user to a new address, with what is filed under the old
// one (transfers, syncs, connections, shared links), and signs them out. The
// audit log stays as it was written. A taken address fails with ErrEmailTaken.
func (db *DB) ChangeEmail(ctx context.Context, u User, email string) error {
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE users SET email = $2 WHERE id = $1", u.ID, email); err != nil {
			return err
		}
		for _, q := range []string{
			"UPDATE transfers SET by_email = $3 WHERE org_id = $1 AND by_email = $2",
			"UPDATE sync_pairs SET created_by = $3 WHERE org_id = $1 AND created_by = $2",
			"UPDATE connections SET created_by = $3 WHERE org_id = $1 AND created_by = $2",
			"UPDATE share_links SET created_by = $3 WHERE org_id = $1 AND created_by = $2",
		} {
			if _, err := tx.Exec(ctx, q, u.OrgID, u.Email, email); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM password_resets WHERE user_id = $1", u.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id = $1", u.ID)
		return err
	})
	if pgCode(err) == "23505" {
		return ErrEmailTaken
	}
	return err
}

// SignIns returns the last sign-ins and failed tries of one user.
func (db *DB) SignIns(ctx context.Context, org int64, email string, limit int) ([]AuditEntry, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, at, actor, action, target, ip FROM audit_log
		WHERE org_id = $1 AND actor = $2 AND action LIKE 'login.%' ORDER BY id DESC LIMIT $3`, org, email, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}
