package pgstate

import (
	"context"
	"crypto/rand"
	"strings"
)

// An invited account that confirmed its address and moved InviteNeeds gives
// both sides InviteBonus more per month, up to InviteMost in one account.
const (
	InviteBonus = 5e9
	InviteMost  = 25e9 // five friends
	InviteNeeds = 1e8
)

// Invites is what an account got out of its invitations.
type Invites struct {
	Code    string `json:"code"`
	Joined  int    `json:"joined"`
	Counted int    `json:"counted"`
	Bonus   int64  `json:"bonus_bytes"`
	Max     int64  `json:"max_bytes"`
}

// qualifies is true for the account o that may earn a bonus.
const qualifies = `EXISTS (SELECT 1 FROM users WHERE org_id = o.id AND email_ok_at IS NOT NULL)
	AND (SELECT coalesce(sum(bytes_copied), 0) FROM usage WHERE org_id = o.id) >= $2`

func (db *DB) invites(ctx context.Context, org int64) (Invites, error) {
	v := Invites{Max: InviteMost}
	var mine int
	err := db.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE `+qualifies+`),
		(SELECT count(*) FROM orgs o WHERE o.id = $1 AND o.invited_by IS NOT NULL AND `+qualifies+`)
		FROM orgs o WHERE o.invited_by = $1`, org, int64(InviteNeeds)).Scan(&v.Joined, &v.Counted, &mine)
	v.Bonus = min(int64(v.Counted+mine)*int64(InviteBonus), int64(InviteMost))
	return v, err
}

// Invites returns ctx's account's invitation code, making it the first time.
func (db *DB) Invites(ctx context.Context) (Invites, error) {
	v, err := db.invites(ctx, OrgOf(ctx))
	if err != nil {
		return v, err
	}
	err = db.pool.QueryRow(ctx, `UPDATE orgs SET invite_code = coalesce(invite_code, $2) WHERE id = $1 RETURNING invite_code`,
		OrgOf(ctx), strings.ToLower(rand.Text()[:10])).Scan(&v.Code)
	return v, err
}

// SetInviter notes who invited the new account org; an unknown code is ignored.
func (db *DB) SetInviter(ctx context.Context, org int64, code string) error {
	_, err := db.pool.Exec(ctx, `UPDATE orgs SET invited_by = (SELECT id FROM orgs WHERE invite_code = $2 AND id <> $1)
		WHERE id = $1 AND invited_by IS NULL`, org, strings.ToLower(strings.TrimSpace(code)))
	return err
}

// NewConfirm keeps the hash of the token mailed to confirm userID's address.
func (db *DB) NewConfirm(ctx context.Context, userID int64, hash string) error {
	_, err := db.pool.Exec(ctx, "UPDATE users SET confirm_hash = $2 WHERE id = $1", userID, hash)
	return err
}

// ConfirmEmail marks the address of the token's user as theirs.
func (db *DB) ConfirmEmail(ctx context.Context, hash string) (bool, error) {
	t, err := db.pool.Exec(ctx, "UPDATE users SET email_ok_at = now(), confirm_hash = NULL WHERE confirm_hash = $1", hash)
	return t.RowsAffected() == 1, err
}

// MarkEmailOK records that userID's address is known to be theirs.
func (db *DB) MarkEmailOK(ctx context.Context, userID int64) error {
	_, err := db.pool.Exec(ctx, "UPDATE users SET email_ok_at = coalesce(email_ok_at, now()) WHERE id = $1", userID)
	return err
}
