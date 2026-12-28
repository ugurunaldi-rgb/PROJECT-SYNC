package pgstate

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// DefaultOrg holds everything created before tenancy and by the CLI.
const DefaultOrg int64 = 1

type orgKey struct{}

// WithOrg scopes ctx to a tenant: every name lookup, list and insert in this
// package then uses org id. The API sets it from the signed-in user.
func WithOrg(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, orgKey{}, id)
}

// OrgOf returns ctx's tenant (DefaultOrg when unset: CLI and workers).
func OrgOf(ctx context.Context) int64 {
	if id, ok := ctx.Value(orgKey{}).(int64); ok && id > 0 {
		return id
	}
	return DefaultOrg
}

// Org kinds.
const (
	OrgCompany  = "company"
	OrgPersonal = "personal"
)

type Org struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	RequireMFA bool      `json:"require_mfa"`
	CreatedAt  time.Time `json:"created_at"`
}

var ErrOrgNotFound = errors.New("account not found")

func (db *DB) Org(ctx context.Context, id int64) (Org, error) {
	var o Org
	err := db.pool.QueryRow(ctx, "SELECT id, name, kind, require_mfa, created_at FROM orgs WHERE id = $1", id).
		Scan(&o.ID, &o.Name, &o.Kind, &o.RequireMFA, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrOrgNotFound
	}
	return o, err
}

// SetOrg updates an org's name and MFA policy.
func (db *DB) SetOrg(ctx context.Context, id int64, name string, requireMFA bool) error {
	return db.exec1(ctx, "UPDATE orgs SET name = $2, require_mfa = $3 WHERE id = $1", id, name, requireMFA)
}

// SignUp creates an org and its first user (admin) in one transaction.
// A taken email fails with ErrEmailTaken and creates nothing.
func (db *DB) SignUp(ctx context.Context, orgName, kind, email, passwordHash string) (Org, User, error) {
	return db.signUp(ctx, orgName, kind, email, passwordHash, "", "")
}

// SignUpWith is SignUp for a user who signs in with provider (their permanent
// id there is subject) and has no password.
func (db *DB) SignUpWith(ctx context.Context, orgName, kind, email, provider, subject string) (Org, User, error) {
	return db.signUp(ctx, orgName, kind, email, "", provider, subject)
}

// UserByIdentity returns the user who signs in with provider as subject.
func (db *DB) UserByIdentity(ctx context.Context, provider, subject string) (User, error) {
	return scanUser(db.pool.QueryRow(ctx, "SELECT "+prefixed("u", userCols)+` FROM users u
		JOIN user_identities i ON i.user_id = u.id WHERE i.provider = $1 AND i.subject = $2`, provider, subject))
}

// IdentityProviders lists the providers a user signs in with.
func (db *DB) IdentityProviders(ctx context.Context, userID int64) ([]string, error) {
	rows, err := db.pool.Query(ctx, "SELECT provider FROM user_identities WHERE user_id = $1", userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// LinkIdentity lets an existing user sign in with provider as subject. An
// identity that already belongs to a user stays with them.
func (db *DB) LinkIdentity(ctx context.Context, userID int64, provider, subject string) error {
	_, err := db.pool.Exec(ctx, `INSERT INTO user_identities (provider, subject, user_id) VALUES ($1, $2, $3)
		ON CONFLICT (provider, subject) DO NOTHING`, provider, subject, userID)
	return err
}

func (db *DB) signUp(ctx context.Context, orgName, kind, email, passwordHash, provider, subject string) (Org, User, error) {
	var o Org
	var u User
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO orgs (name, kind) VALUES ($1, $2) RETURNING id, name, kind, require_mfa, created_at`,
			orgName, kind).Scan(&o.ID, &o.Name, &o.Kind, &o.RequireMFA, &o.CreatedAt); err != nil {
			return err
		}
		var err error
		u, err = scanUser(tx.QueryRow(ctx, `INSERT INTO users (email, password_hash, role, org_id, terms_due) VALUES ($1, $2, 'admin', $3, true) RETURNING `+userCols,
			NormalizeEmail(email), passwordHash, o.ID))
		if err == nil && provider != "" {
			_, err = tx.Exec(ctx, "INSERT INTO user_identities (provider, subject, user_id) VALUES ($1, $2, $3)", provider, subject, u.ID)
		}
		return err
	})
	if pgCode(err) == "23505" {
		return o, u, ErrEmailTaken
	}
	return o, u, err
}

var ErrEmailTaken = errors.New("an account with this email exists")
