package db

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

//go:embed migrations/001_init.sql
var initMigrationSQL string

//go:embed migrations/002_sectors.sql
var sectorsMigrationSQL string

//go:embed migrations/003_deep_equity_and_users.sql
var deepEquityMigrationSQL string

//go:embed migrations/006_macro_news_crossings.sql
var macroNewsMigrationSQL string

// Holding represents a persisted portfolio / paper-trading row.
type Holding struct {
	ID        int64     `json:"id"`
	Symbol    string    `json:"symbol"`
	Shares    float64   `json:"shares"`
	AvgCost   float64   `json:"avgCost"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// PriceAlert represents a persisted CSE price alert rule.
type PriceAlert struct {
	ID          int64      `json:"id"`
	Symbol      string     `json:"symbol"`
	Condition   string     `json:"condition"` // "above" | "below"
	TargetPrice float64    `json:"targetPrice"`
	Note        string     `json:"note,omitempty"`
	Keyword     string     `json:"keyword,omitempty"`
	WebhookURL  string     `json:"webhookUrl,omitempty"`
	TriggerMsg  string     `json:"triggerMsg,omitempty"`
	Triggered   bool       `json:"triggered"`
	TriggeredAt *time.Time `json:"triggeredAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// FundamentalRecord stores extracted quarterly/annual report metrics.
type FundamentalRecord struct {
	Symbol           string    `json:"symbol"`
	PeriodLabel      string    `json:"periodLabel"`
	RevenueLKR       *float64  `json:"revenueLkr,omitempty"`
	NetProfitLKR     *float64  `json:"netProfitLkr,omitempty"`
	EPSTTM           *float64  `json:"epsTtm,omitempty"`
	NAVPerShare      *float64  `json:"navPerShare,omitempty"`
	ROEPct           *float64  `json:"roePct,omitempty"`
	DividendPerShare *float64  `json:"dividendPerShare,omitempty"`
	Summary          string    `json:"summary"`
	SourcePDFURL     string    `json:"sourcePdfUrl"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// Repo manages PostgreSQL / TimescaleDB persistence via pgxpool.
type Repo struct {
	pool *pgxpool.Pool
}

// Connect opens a PostgreSQL connection pool and runs idempotent schema migrations.
func Connect(ctx context.Context, databaseURL string) (*Repo, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 12
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	r := &Repo{pool: pool}
	if err := r.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return r, nil
}

// Close closes the underlying connection pool.
func (r *Repo) Close() {
	if r != nil && r.pool != nil {
		r.pool.Close()
	}
}

func (r *Repo) migrate(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, initMigrationSQL); err != nil {
		return fmt.Errorf("apply 001_init.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, sectorsMigrationSQL); err != nil {
		return fmt.Errorf("apply 002_sectors.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, deepEquityMigrationSQL); err != nil {
		return fmt.Errorf("apply 003_deep_equity_and_users.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, macroNewsMigrationSQL); err != nil {
		return fmt.Errorf("apply 006_macro_news_crossings.sql: %w", err)
	}
	// Seed default blue-chip watchlist only when table is completely empty.
	var count int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM watchlist_items`).Scan(&count); err == nil && count == 0 {
		defaults := []string{"JKH.N0000", "COMB.N0000", "HNB.N0000", "SAMP.N0000", "LOLC.N0000", "AEL.N0000"}
		for _, sym := range defaults {
			_, _ = r.pool.Exec(ctx, `INSERT INTO watchlist_items (symbol) VALUES ($1) ON CONFLICT DO NOTHING`, sym)
		}
	}
	return nil
}

// Stats returns row counts for health diagnostics.
func (r *Repo) Stats(ctx context.Context) (candles int64, snapshots int64, alerts int64, err error) {
	err = r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM daily_candles),
			(SELECT COUNT(*) FROM index_snapshots),
			(SELECT COUNT(*) FROM price_alerts)
	`).Scan(&candles, &snapshots, &alerts)
	return
}

// RecordIndexSnapshots inserts ASPI and S&P SL20 snapshot rows.
func (r *Repo) RecordIndexSnapshots(ctx context.Context, ov cse.MarketOverview) error {
	now := ov.CapturedAt.Truncate(time.Minute)
	if ov.ASPI.Value > 0 {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO index_snapshots (index_code, captured_at, value, change, pct, turnover)
			VALUES ('ASPI', $1, $2, $3, $4, $5)
			ON CONFLICT (index_code, captured_at) DO UPDATE SET
				value = EXCLUDED.value, change = EXCLUDED.change, pct = EXCLUDED.pct, turnover = EXCLUDED.turnover
		`, now, ov.ASPI.Value, ov.ASPI.Change, ov.ASPI.Pct, ov.Turnover)
		if err != nil {
			return err
		}
	}
	if ov.SNP.Value > 0 {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO index_snapshots (index_code, captured_at, value, change, pct, turnover)
			VALUES ('SL20', $1, $2, $3, $4, $5)
			ON CONFLICT (index_code, captured_at) DO UPDATE SET
				value = EXCLUDED.value, change = EXCLUDED.change, pct = EXCLUDED.pct, turnover = EXCLUDED.turnover
		`, now, ov.SNP.Value, ov.SNP.Change, ov.SNP.Pct, ov.Turnover)
		if err != nil {
			return err
		}
	}
	return nil
}

// UpsertDailyQuotes records today's OHLCV candle for every traded CSE stock in a single batch.
func (r *Repo) UpsertDailyQuotes(ctx context.Context, tradeDate string, stocks []cse.StockQuote) error {
	if tradeDate == "" || len(stocks) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, s := range stocks {
		if s.Symbol == "" || s.Price <= 0 {
			continue
		}
		batch.Queue(`
			INSERT INTO daily_candles (symbol, trade_date, open, high, low, close, volume, turnover, updated_at)
			VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, NOW())
			ON CONFLICT (symbol, trade_date) DO UPDATE SET
				open = EXCLUDED.open,
				high = EXCLUDED.high,
				low = EXCLUDED.low,
				close = EXCLUDED.close,
				volume = EXCLUDED.volume,
				turnover = EXCLUDED.turnover,
				updated_at = NOW()
		`, s.Symbol, tradeDate, s.Open, s.High, s.Low, s.Price, s.Volume, s.Turnover)
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// UpsertChartCandles persists historical daily bars fetched from CSE into daily_candles.
func (r *Repo) UpsertChartCandles(ctx context.Context, symbol string, points []cse.ChartPoint) error {
	if symbol == "" || len(points) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, pt := range points {
		if pt.Date == "" || pt.Price <= 0 {
			continue
		}
		hi := pt.High
		if hi <= 0 {
			hi = pt.Price
		}
		lo := pt.Low
		if lo <= 0 {
			lo = pt.Price
		}
		batch.Queue(`
			INSERT INTO daily_candles (symbol, trade_date, open, high, low, close, volume, turnover, updated_at)
			VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, NOW())
			ON CONFLICT (symbol, trade_date) DO UPDATE SET
				high = GREATEST(daily_candles.high, EXCLUDED.high),
				low = CASE WHEN daily_candles.low = 0 THEN EXCLUDED.low ELSE LEAST(daily_candles.low, EXCLUDED.low) END,
				close = EXCLUDED.close,
				volume = GREATEST(daily_candles.volume, EXCLUDED.volume),
				updated_at = NOW()
		`, symbol, pt.Date, pt.Price, hi, lo, pt.Price, pt.Volume, float64(pt.Volume)*pt.Price)
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// GetCandles returns chronologically ordered daily candles from PostgreSQL.
func (r *Repo) GetCandles(ctx context.Context, symbol string, limit int) ([]cse.ChartPoint, error) {
	if limit <= 0 || limit > 2500 {
		limit = 500
	}
	rows, err := r.pool.Query(ctx, `
		SELECT trade_date, close, high, low, volume
		FROM (
			SELECT trade_date, close, high, low, volume
			FROM daily_candles
			WHERE symbol = $1
			ORDER BY trade_date DESC
			LIMIT $2
		) sub
		ORDER BY trade_date ASC
	`, symbol, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []cse.ChartPoint
	for rows.Next() {
		var d time.Time
		var closeP, hi, lo float64
		var vol int64
		if err := rows.Scan(&d, &closeP, &hi, &lo, &vol); err != nil {
			return nil, err
		}
		out = append(out, cse.ChartPoint{
			Timestamp: d.UnixMilli(),
			Date:      d.Format("2006-01-02"),
			Price:     closeP,
			High:      hi,
			Low:       lo,
			Volume:    vol,
		})
	}
	return out, rows.Err()
}

// Watchlist CRUD
func (r *Repo) ListWatchlist(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT symbol FROM watchlist_items ORDER BY added_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

func (r *Repo) AddWatchlist(ctx context.Context, symbol string) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO watchlist_items (symbol) VALUES ($1) ON CONFLICT DO NOTHING`, strings.ToUpper(strings.TrimSpace(symbol)))
	return err
}

func (r *Repo) RemoveWatchlist(ctx context.Context, symbol string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM watchlist_items WHERE symbol = $1`, strings.ToUpper(strings.TrimSpace(symbol)))
	return err
}

// Portfolio Holdings CRUD
func (r *Repo) ListHoldings(ctx context.Context) ([]Holding, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, symbol, shares, avg_cost, note, created_at FROM portfolio_holdings ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Holding, 0)
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.ID, &h.Symbol, &h.Shares, &h.AvgCost, &h.Note, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *Repo) AddHolding(ctx context.Context, h Holding) (Holding, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO portfolio_holdings (symbol, shares, avg_cost, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, symbol, shares, avg_cost, note, created_at
	`, strings.ToUpper(strings.TrimSpace(h.Symbol)), h.Shares, h.AvgCost, strings.TrimSpace(h.Note)).
		Scan(&h.ID, &h.Symbol, &h.Shares, &h.AvgCost, &h.Note, &h.CreatedAt)
	return h, err
}

func (r *Repo) DeleteHolding(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM portfolio_holdings WHERE id = $1`, id)
	return err
}

// Price Alerts CRUD + Live Evaluation
func (r *Repo) ListAlerts(ctx context.Context) ([]PriceAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, symbol, condition, target_price, note, triggered, triggered_at, created_at
		FROM price_alerts
		ORDER BY triggered ASC, created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PriceAlert, 0)
	for rows.Next() {
		var a PriceAlert
		if err := rows.Scan(&a.ID, &a.Symbol, &a.Condition, &a.TargetPrice, &a.Note, &a.Triggered, &a.TriggeredAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repo) AddAlert(ctx context.Context, a PriceAlert) (PriceAlert, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO price_alerts (symbol, condition, target_price, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, symbol, condition, target_price, note, triggered, triggered_at, created_at
	`, strings.ToUpper(strings.TrimSpace(a.Symbol)), a.Condition, a.TargetPrice, strings.TrimSpace(a.Note)).
		Scan(&a.ID, &a.Symbol, &a.Condition, &a.TargetPrice, &a.Note, &a.Triggered, &a.TriggeredAt, &a.CreatedAt)
	return a, err
}

func (r *Repo) DeleteAlert(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM price_alerts WHERE id = $1`, id)
	return err
}

// EvaluateAlerts checks active alerts against live quotes and marks newly triggered rules.
func (r *Repo) EvaluateAlerts(ctx context.Context, stockMap map[string]cse.StockQuote) ([]PriceAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, symbol, condition, target_price, note, triggered, triggered_at, created_at
		FROM price_alerts WHERE triggered = FALSE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var newlyTriggered []PriceAlert
	for rows.Next() {
		var a PriceAlert
		if err := rows.Scan(&a.ID, &a.Symbol, &a.Condition, &a.TargetPrice, &a.Note, &a.Triggered, &a.TriggeredAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		q, ok := stockMap[strings.ToUpper(a.Symbol)]
		if !ok || q.Price <= 0 {
			continue
		}
		hit := (a.Condition == "above" && q.Price >= a.TargetPrice) ||
			(a.Condition == "below" && q.Price <= a.TargetPrice)
		if hit {
			now := time.Now().UTC()
			if _, err := r.pool.Exec(ctx, `UPDATE price_alerts SET triggered = TRUE, triggered_at = $2 WHERE id = $1`, a.ID, now); err == nil {
				a.Triggered = true
				a.TriggeredAt = &now
				newlyTriggered = append(newlyTriggered, a)
			}
		}
	}
	return newlyTriggered, rows.Err()
}

// UpsertFundamental saves extracted quarterly/annual PDF metrics for a company.
func (r *Repo) UpsertFundamental(ctx context.Context, rec FundamentalRecord) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO company_fundamentals (
			symbol, period_label, revenue_lkr, net_profit_lkr, eps_ttm, nav_per_share, roe_pct, dividend_per_share, summary, source_pdf_url, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NOW())
		ON CONFLICT (symbol, period_label) DO UPDATE SET
			revenue_lkr = EXCLUDED.revenue_lkr,
			net_profit_lkr = EXCLUDED.net_profit_lkr,
			eps_ttm = EXCLUDED.eps_ttm,
			nav_per_share = EXCLUDED.nav_per_share,
			roe_pct = EXCLUDED.roe_pct,
			dividend_per_share = EXCLUDED.dividend_per_share,
			summary = EXCLUDED.summary,
			source_pdf_url = EXCLUDED.source_pdf_url,
			updated_at = NOW()
	`, strings.ToUpper(rec.Symbol), rec.PeriodLabel, rec.RevenueLKR, rec.NetProfitLKR, rec.EPSTTM, rec.NAVPerShare, rec.ROEPct, rec.DividendPerShare, rec.Summary, rec.SourcePDFURL)
	return err
}

// ListFundamentals fetches stored fundamental records for a symbol.
func (r *Repo) ListFundamentals(ctx context.Context, symbol string) ([]FundamentalRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, period_label, revenue_lkr, net_profit_lkr, eps_ttm, nav_per_share, roe_pct, dividend_per_share, summary, source_pdf_url, updated_at
		FROM company_fundamentals
		WHERE symbol = $1
		ORDER BY updated_at DESC
	`, strings.ToUpper(symbol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FundamentalRecord, 0)
	for rows.Next() {
		var rec FundamentalRecord
		if err := rows.Scan(&rec.Symbol, &rec.PeriodLabel, &rec.RevenueLKR, &rec.NetProfitLKR, &rec.EPSTTM, &rec.NAVPerShare, &rec.ROEPct, &rec.DividendPerShare, &rec.Summary, &rec.SourcePDFURL, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// UpsertStockSectors persists symbol-to-GICS sector mappings in a batch.
func (r *Repo) UpsertStockSectors(ctx context.Context, stocks []cse.StockQuote) error {
	if len(stocks) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, s := range stocks {
		if s.Symbol == "" || s.Sector == "" {
			continue
		}
		batch.Queue(`
			INSERT INTO stock_sectors (symbol, sector_name, updated_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (symbol) DO UPDATE SET sector_name = EXCLUDED.sector_name, updated_at = NOW()
		`, strings.ToUpper(s.Symbol), s.Sector)
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// ListLatestFundamentals returns the most recent fundamental row per symbol across all CSE stocks.
func (r *Repo) ListLatestFundamentals(ctx context.Context) (map[string]FundamentalRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (symbol)
			symbol, period_label, revenue_lkr, net_profit_lkr, eps_ttm, nav_per_share, roe_pct, dividend_per_share, summary, source_pdf_url, updated_at
		FROM company_fundamentals
		ORDER BY symbol, updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]FundamentalRecord)
	for rows.Next() {
		var rec FundamentalRecord
		if err := rows.Scan(&rec.Symbol, &rec.PeriodLabel, &rec.RevenueLKR, &rec.NetProfitLKR, &rec.EPSTTM, &rec.NAVPerShare, &rec.ROEPct, &rec.DividendPerShare, &rec.Summary, &rec.SourcePDFURL, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		out[strings.ToUpper(rec.Symbol)] = rec
	}
	return out, rows.Err()
}
