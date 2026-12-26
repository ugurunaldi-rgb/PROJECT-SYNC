package pgstate

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// Summary is what one user moved since their last daily mail.
type Summary struct {
	Email     string
	Transfers []json.RawMessage // their statuses, newest first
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
