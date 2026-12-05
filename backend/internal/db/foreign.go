package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
)

//go:embed migrations/029_foreign_holdings.sql
var foreignMigrationSQL string

func (r *Repo) migrateForeign(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, foreignMigrationSQL); err != nil {
		return fmt.Errorf("apply 029_foreign_holdings.sql: %w", err)
	}
	return nil
}

// DailyReportRecords returns stored report records, newest report date first.
func (r *Repo) DailyReportRecords(ctx context.Context, limit int) ([]foreign.ReportRecord, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := r.pool.Query(ctx, `
		SELECT source_path, COALESCE(report_id, 0), TO_CHAR(report_date, 'YYYY-MM-DD'), url, file_text, uploaded_at,
			fetched_at, status, bytes, rows_parsed, rows_matched, rows_skipped, unmatched, error, attempts
		FROM cse_daily_reports ORDER BY report_date DESC, fetched_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []foreign.ReportRecord
	for rows.Next() {
		var rec foreign.ReportRecord
		var unmatched []byte
		if err := rows.Scan(&rec.SourcePath, &rec.ReportID, &rec.ReportDate, &rec.URL, &rec.FileText, &rec.UploadedAt,
			&rec.FetchedAt, &rec.Status, &rec.Bytes, &rec.RowsParsed, &rec.RowsMatched, &rec.RowsSkipped, &unmatched,
			&rec.Error, &rec.Attempts); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(unmatched, &rec.Unmatched)
		if rec.Unmatched == nil {
			rec.Unmatched = []string{}
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// SaveDailyReport upserts a report record; attempts counts every save.
func (r *Repo) SaveDailyReport(ctx context.Context, rec foreign.ReportRecord) error {
	if rec.Unmatched == nil {
		rec.Unmatched = []string{}
	}
	unmatched, err := json.Marshal(rec.Unmatched)
	if err != nil {
		return err
	}
	if rec.FetchedAt.IsZero() {
		rec.FetchedAt = time.Now().UTC()
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO cse_daily_reports (source_path, report_id, report_date, url, file_text, uploaded_at, fetched_at,
			status, bytes, rows_parsed, rows_matched, rows_skipped, unmatched, error, attempts)
		VALUES ($1, NULLIF($2, 0), $3::date, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, 1)
		ON CONFLICT (source_path) DO UPDATE SET
			report_id = EXCLUDED.report_id, report_date = EXCLUDED.report_date, url = EXCLUDED.url,
			file_text = EXCLUDED.file_text, uploaded_at = EXCLUDED.uploaded_at, fetched_at = EXCLUDED.fetched_at,
			status = EXCLUDED.status, bytes = EXCLUDED.bytes, rows_parsed = EXCLUDED.rows_parsed,
			rows_matched = EXCLUDED.rows_matched, rows_skipped = EXCLUDED.rows_skipped,
			unmatched = EXCLUDED.unmatched, error = EXCLUDED.error,
			attempts = cse_daily_reports.attempts + 1`,
		rec.SourcePath, rec.ReportID, rec.ReportDate, rec.URL, rec.FileText, rec.UploadedAt, rec.FetchedAt,
		rec.Status, rec.Bytes, rec.RowsParsed, rec.RowsMatched, rec.RowsSkipped, unmatched, rec.Error)
	return err
}

// ReplaceForeignHoldings stores one report's holdings, replacing any rows
// already stored for that date.
func (r *Repo) ReplaceForeignHoldings(ctx context.Context, tradeDate string, rows []foreign.Holding) error {
	if tradeDate == "" {
		return errors.New("foreign holdings: empty trade date")
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM foreign_holdings_daily WHERE trade_date = $1::date`, tradeDate); err != nil {
			return err
		}
		b := &pgx.Batch{}
		for _, h := range rows {
			var ltd any
			if h.LastTradedDate != "" {
				ltd = h.LastTradedDate
			}
			b.Queue(`
				INSERT INTO foreign_holdings_daily (symbol, trade_date, foreign_shares, cds_quantity, listed_shares, close,
					last_traded_date, turnover, quality, report_name, share_type, match_method, report_path)
				VALUES ($1, $2::date, $3, $4, $5, $6, $7::date, $8, $9, $10, $11, $12, $13)
				ON CONFLICT (symbol, trade_date) DO UPDATE SET
					foreign_shares = EXCLUDED.foreign_shares, cds_quantity = EXCLUDED.cds_quantity,
					listed_shares = EXCLUDED.listed_shares, close = EXCLUDED.close,
					last_traded_date = EXCLUDED.last_traded_date, turnover = EXCLUDED.turnover,
					quality = EXCLUDED.quality, report_name = EXCLUDED.report_name, share_type = EXCLUDED.share_type,
					match_method = EXCLUDED.match_method, report_path = EXCLUDED.report_path, created_at = NOW()`,
				strings.ToUpper(h.Symbol), tradeDate, h.ForeignShares, h.CDSQuantity, h.ListedShares, h.Close, ltd,
				h.Turnover, h.Quality, h.ReportName, h.ShareType, h.MatchMethod, h.ReportPath)
		}
		return tx.SendBatch(ctx, b).Close()
	})
}

const foreignCols = `symbol, TO_CHAR(trade_date, 'YYYY-MM-DD'), foreign_shares, cds_quantity, listed_shares, close,
	COALESCE(TO_CHAR(last_traded_date, 'YYYY-MM-DD'), ''), turnover, quality, report_name, share_type, match_method, report_path`

func scanHoldings(rows pgx.Rows) ([]foreign.Holding, error) {
	defer rows.Close()
	var out []foreign.Holding
	for rows.Next() {
		var h foreign.Holding
		if err := rows.Scan(&h.Symbol, &h.TradeDate, &h.ForeignShares, &h.CDSQuantity, &h.ListedShares, &h.Close,
			&h.LastTradedDate, &h.Turnover, &h.Quality, &h.ReportName, &h.ShareType, &h.MatchMethod, &h.ReportPath); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ForeignHoldingSeries returns one symbol's holdings from a date on, oldest first.
func (r *Repo) ForeignHoldingSeries(ctx context.Context, symbol, from string) ([]foreign.Holding, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+foreignCols+` FROM foreign_holdings_daily
		WHERE symbol = $1 AND trade_date >= $2::date ORDER BY trade_date`, strings.ToUpper(symbol), from)
	if err != nil {
		return nil, err
	}
	return scanHoldings(rows)
}

// ForeignHoldingsSince returns every symbol's holdings from a date on,
// ordered by symbol and date.
func (r *Repo) ForeignHoldingsSince(ctx context.Context, from string) ([]foreign.Holding, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+foreignCols+` FROM foreign_holdings_daily
		WHERE trade_date >= $1::date ORDER BY symbol, trade_date`, from)
	if err != nil {
		return nil, err
	}
	return scanHoldings(rows)
}

// ForeignReportDates returns the newest n dates with stored holdings, newest first.
func (r *Repo) ForeignReportDates(ctx context.Context, n int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT TO_CHAR(trade_date, 'YYYY-MM-DD') AS d FROM foreign_holdings_daily
		ORDER BY d DESC LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ForeignPriorMappings returns the latest symbol each report name was mapped
// to by a strong method (override, turnover or name plus listed shares).
func (r *Repo) ForeignPriorMappings(ctx context.Context) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (report_name, share_type) report_name, share_type, symbol
		FROM foreign_holdings_daily
		WHERE match_method IN ('override', 'turnover', 'name_listed') AND report_name <> ''
		ORDER BY report_name, share_type, trade_date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, typ, sym string
		if err := rows.Scan(&name, &typ, &sym); err != nil {
			return nil, err
		}
		out[foreign.RowKey(name, typ)] = sym
	}
	return out, rows.Err()
}

// CandlesOnDates returns stored daily candles for the given dates, by date.
func (r *Repo) CandlesOnDates(ctx context.Context, dates []string) (map[string][]foreign.Candle, error) {
	out := map[string][]foreign.Candle{}
	if len(dates) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT TO_CHAR(trade_date, 'YYYY-MM-DD'), symbol, close, high, low, turnover
		FROM daily_candles WHERE trade_date = ANY($1::date[])`, dates)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		var c foreign.Candle
		if err := rows.Scan(&d, &c.Symbol, &c.Close, &c.High, &c.Low, &c.Turnover); err != nil {
			return nil, err
		}
		out[d] = append(out[d], c)
	}
	return out, rows.Err()
}
