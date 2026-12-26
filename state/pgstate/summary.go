package pgstate

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// Summary is what one user moved since their last daily mail.
type Summary struct {
	Email, Lang string
	Before      *time.Time        // when the one before was sent
	Transfers   []json.RawMessage // their statuses, newest first
}

// DueSummaries returns, for every user who asked for a daily mail and has not
// had one for a day, what they moved since, and counts it as sent. A mail that
// cannot be sent is given back with UndoSummary.
func (db *DB) DueSummaries(ctx context.Context) ([]Summary, error) {
	rows, err := db.pool.Query(ctx, `
		WITH due AS (
			SELECT id, summary_at FROM users WHERE mail_tell = 'daily' AND NOT disabled AND NOT blocked
			  AND (summary_at IS NULL OR summary_at <= now() - interval '1 day') FOR UPDATE SKIP LOCKED)
		UPDATE users u SET summary_at = now() FROM due WHERE u.id = due.id
		RETURNING u.email, u.org_id, u.mail_lang, due.summary_at`)
	if err != nil {
		return nil, err
	}
	type due struct {
		Email  string
		Org    int64
		Lang   string
		Before *time.Time
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for _, u := range list {
		rows, err := db.pool.Query(ctx, `SELECT status FROM transfers WHERE org_id = $1 AND by_email = $2
			AND finished_at > COALESCE($3, now() - interval '1 day') ORDER BY finished_at DESC`, u.Org, u.Email, u.Before)
		if err != nil {
			return nil, err
		}
		st, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
		if err != nil {
			return nil, err
		}
		if len(st) > 0 {
			out = append(out, Summary{u.Email, u.Lang, u.Before, st})
		}
	}
	return out, nil
}

// UndoSummary takes back that a summary was sent.
func (db *DB) UndoSummary(ctx context.Context, email string, before *time.Time) error {
	_, err := db.pool.Exec(ctx, "UPDATE users SET summary_at = $2 WHERE email = $1", email, before)
	return err
}

// DueSummaries returns, for every user who asked for a daily mail and has not
// had one for a day, what they moved in it, and counts it as sent.
func (db *DB) DueSummaries(ctx context.Context) ([]Summary, error) {
	rows, err := db.pool.Query(ctx, `
		UPDATE users SET summary_at = now()
		WHERE mail_tell = 'daily' AND NOT disabled AND NOT blocked
		  AND (summary_at IS NULL OR summary_at <= now() - interval '1 day')
		RETURNING email, org_id`)
	if err != nil {
		return nil, err
	}
	type due struct {
		Email string
		Org   int64
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[due])
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for _, u := range list {
		rows, err := db.pool.Query(ctx, `SELECT status FROM transfers WHERE org_id = $1 AND status->>'by' = $2
			AND finished_at > now() - interval '1 day' ORDER BY finished_at DESC`, u.Org, u.Email)
		if err != nil {
			return nil, err
		}
		st, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
		if err != nil {
			return nil, err
		}
		if len(st) > 0 {
			out = append(out, Summary{u.Email, st})
		}
	}
	return out, nil
}
