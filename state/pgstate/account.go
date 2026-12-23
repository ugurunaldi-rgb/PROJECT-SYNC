package pgstate

import (
	"context"
	"errors"
)

// ErrLastAdmin refuses to delete the only admin of a company that still has
// other users.
var ErrLastAdmin = errors.New("you are the only admin of this account; make another user an admin first")

// DeleteAccount deletes a user at their own request (app stores require
// in-app account deletion). The last user of an account takes the whole
// account with them: syncs, connections (sealed credentials), usage and
// audit records. It reports whether the account was deleted too. The
// default account (org 1, the operator's own) is never deleted.
func (db *DB) DeleteAccount(ctx context.Context, userID int64) (orgDeleted bool, err error) {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var org int64
	var role string
	if err := tx.QueryRow(ctx, "SELECT org_id, role FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&org, &role); err != nil {
		return false, ErrUserNotFound
	}
	var others, otherAdmins int
	if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE role = 'admin' AND NOT disabled AND NOT blocked)
		FROM users WHERE org_id = $1 AND id <> $2`, org, userID).Scan(&others, &otherAdmins); err != nil {
		return false, err
	}
	switch {
	case others == 0 && org != DefaultOrg:
		// Pairs first: they RESTRICT the deletion of their connections.
		for _, q := range []string{"DELETE FROM sync_pairs WHERE org_id = $1", "DELETE FROM connections WHERE org_id = $1", "DELETE FROM orgs WHERE id = $1"} {
			if _, err := tx.Exec(ctx, q, org); err != nil {
				return false, err
			}
		}
		orgDeleted = true
	case role == "admin" && otherAdmins == 0 && others > 0:
		return false, ErrLastAdmin
	default:
		if _, err := tx.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
			return false, err
		}
	}
	return orgDeleted, tx.Commit(ctx)
}

// LastUser reports whether deleting userID's account deletes its tenant too.
func (db *DB) LastUser(ctx context.Context, userID int64) (last bool, err error) {
	err = db.pool.QueryRow(ctx, `SELECT u.org_id <> $2 AND NOT EXISTS (SELECT 1 FROM users o WHERE o.org_id = u.org_id AND o.id <> u.id)
		FROM users u WHERE u.id = $1`, userID, DefaultOrg).Scan(&last)
	return last, err
}
