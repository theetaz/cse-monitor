package db

import (
	"context"
	"encoding/json"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// ListShareSplits returns the share sub-division notices stored in the dividend announcement
// fetch log (records of kind "split"), keyed by company code.
func (r *Repo) ListShareSplits(ctx context.Context) (map[string][]cse.ShareSplit, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT company_code, record FROM dividend_announcements
		WHERE parsed AND record IS NOT NULL AND record->>'kind' = 'split'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]cse.ShareSplit)
	for rows.Next() {
		var code string
		var raw []byte
		if err := rows.Scan(&code, &raw); err != nil {
			return nil, err
		}
		var rec cse.DividendRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		if rec.Split != nil {
			out[code] = append(out[code], *rec.Split)
		}
	}
	return out, rows.Err()
}
