package db

import (
	"context"

	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// ConcentrationRows returns every stored top-20 holder line (voting shares, status ok) for the
// market concentration history.
func (r *Repo) ConcentrationRows(ctx context.Context) ([]holders.ConcentrationRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, as_of_date, rank, pct_holding FROM shareholder_snapshots
		WHERE status = 'ok' AND share_class = 'voting' AND rank BETWEEN 1 AND 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []holders.ConcentrationRow
	for rows.Next() {
		var c holders.ConcentrationRow
		if err := rows.Scan(&c.Symbol, &c.AsOf, &c.Rank, &c.Pct); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
