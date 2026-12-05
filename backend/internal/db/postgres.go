package db

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

//go:embed migrations/001_init.sql
var initMigrationSQL string

//go:embed migrations/002_sectors.sql
var sectorsMigrationSQL string

//go:embed migrations/003_deep_equity_and_users.sql
var deepEquityMigrationSQL string

//go:embed migrations/004_filings.sql
var filingsMigrationSQL string

//go:embed migrations/007_user_ownership.sql
var userOwnershipMigrationSQL string

//go:embed migrations/005_prices_jobs.sql
var pricesJobsMigrationSQL string

//go:embed migrations/006_macro_news_crossings.sql
var macroNewsMigrationSQL string

// Holding represents a persisted portfolio / paper-trading row.
type Holding struct {
	ID        int64     `json:"id"`
	Symbol    string    `json:"symbol"`
	Shares    float64   `json:"shares"`
	AvgCost   float64   `json:"avgCost"`
	Note      string    `json:"note,omitempty"`
	Source    string    `json:"source,omitempty"` // "manual" | "atrad"
	CreatedAt time.Time `json:"createdAt"`
}

// PriceAlert represents a persisted CSE price alert rule.
type PriceAlert struct {
	ID          int64   `json:"id"`
	Symbol      string  `json:"symbol"`
	Condition   string  `json:"condition"` // "above" | "below"
	TargetPrice float64 `json:"targetPrice"`
	Note        string  `json:"note,omitempty"`
	Keyword     string  `json:"keyword,omitempty"`
	WebhookURL  string  `json:"webhookUrl,omitempty"`
	// WebhookStatus is the outcome of the last delivery attempt ("" when none).
	WebhookStatus string     `json:"webhookStatus,omitempty"`
	UserID        string     `json:"-"`
	TriggerMsg    string     `json:"triggerMsg,omitempty"`
	Triggered     bool       `json:"triggered"`
	TriggeredAt   *time.Time `json:"triggeredAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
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
	// intradayDroppedByPolicy is true when a TimescaleDB retention policy drops
	// old stock_intraday chunks (set by migrateStorage); otherwise the recorder
	// deletes old rows itself.
	intradayDroppedByPolicy bool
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
	// Migrations report storage steps they had to skip as WARNINGs (see
	// 028_storage.sql); routine NOTICEs ("already exists, skipping") are dropped.
	cfg.ConnConfig.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		if n.SeverityUnlocalized == "WARNING" || n.Severity == "WARNING" {
			log.Printf("postgres: %s", n.Message)
		}
	}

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

// migrationLockKey serialises schema migrations across processes (the server and
// backfill commands may start at the same time against one database).
const migrationLockKey = 0x43534531 // "CSE1"

func (r *Repo) migrate(ctx context.Context) error {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrations: acquire connection: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockKey); err != nil {
		return fmt.Errorf("migrations: lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockKey)
	}()
	return r.migrateAll(ctx)
}

func (r *Repo) migrateAll(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, initMigrationSQL); err != nil {
		return fmt.Errorf("apply 001_init.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, sectorsMigrationSQL); err != nil {
		return fmt.Errorf("apply 002_sectors.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, deepEquityMigrationSQL); err != nil {
		return fmt.Errorf("apply 003_deep_equity_and_users.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, filingsMigrationSQL); err != nil {
		return fmt.Errorf("apply 004_filings.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, pricesJobsMigrationSQL); err != nil {
		return fmt.Errorf("apply 005_prices_jobs.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, macroNewsMigrationSQL); err != nil {
		return fmt.Errorf("apply 006_macro_news_crossings.sql: %w", err)
	}
	if _, err := r.pool.Exec(ctx, userOwnershipMigrationSQL); err != nil {
		return fmt.Errorf("apply 007_user_ownership.sql: %w", err)
	}
	if err := r.migrateRefData(ctx); err != nil {
		return err
	}
	if err := r.migrateScreener(ctx); err != nil {
		return err
	}
	if err := r.migrateOwnership(ctx); err != nil {
		return err
	}
	if err := r.migrateCharts(ctx); err != nil {
		return err
	}
	if err := r.migratePortfolios(ctx); err != nil {
		return err
	}
	if err := r.migrateAlerts(ctx); err != nil {
		return err
	}
	if err := r.migrateMarketInternals(ctx); err != nil {
		return err
	}
	if err := r.migrateAnalytics(ctx); err != nil {
		return err
	}
	if err := r.migrateEventsAI(ctx); err != nil {
		return err
	}
	if err := r.migrateQuality(ctx); err != nil {
		return err
	}
	if err := r.migrateChannels(ctx); err != nil {
		return err
	}
	if err := r.migrateWorkspace(ctx); err != nil {
		return err
	}
	if err := r.migrateResearch(ctx); err != nil {
		return err
	}
	if err := r.migrateAIAgents(ctx); err != nil {
		return err
	}
	if err := r.migrateNews(ctx); err != nil {
		return err
	}
	if err := r.migrateAIPersonas(ctx); err != nil {
		return err
	}
	if err := r.migrateExtras(ctx); err != nil {
		return err
	}
	if err := r.migrateQuant(ctx); err != nil {
		return err
	}
	if err := r.migratePreferences(ctx); err != nil {
		return err
	}
	if err := r.migrateStorage(ctx); err != nil {
		return err
	}
	if err := r.migrateForeign(ctx); err != nil {
		return err
	}
	// The default blue-chip watchlist is seeded per user when a user is
	// created (see SeedDefaultWatchlist), not globally.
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

// UpsertDailyQuotes records the session candle for every stock that traded on
// tradeDate. Untraded stocks (stale last price) are skipped; see UpsertTradedQuotes.
func (r *Repo) UpsertDailyQuotes(ctx context.Context, tradeDate string, stocks []cse.StockQuote) error {
	_, err := r.UpsertTradedQuotes(ctx, tradeDate, stocks)
	return err
}

// UpsertChartCandles persists historical daily bars fetched from CSE into
// daily_candles without inventing an open (see UpsertHistoricalCandles).
func (r *Repo) UpsertChartCandles(ctx context.Context, symbol string, points []cse.ChartPoint) error {
	_, err := r.UpsertHistoricalCandles(ctx, symbol, points, CandleSourceCSEChart)
	return err
}

// GetCandles returns chronologically ordered daily candles from PostgreSQL.
func (r *Repo) GetCandles(ctx context.Context, symbol string, limit int) ([]cse.ChartPoint, error) {
	if limit <= 0 || limit > 2500 {
		limit = 500
	}
	rows, err := r.pool.Query(ctx, `
		SELECT trade_date, close, high, low, volume, COALESCE(open, 0)
		FROM (
			SELECT trade_date, close, high, low, volume, open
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
		var closeP, hi, lo, open float64
		var vol int64
		if err := rows.Scan(&d, &closeP, &hi, &lo, &vol, &open); err != nil {
			return nil, err
		}
		out = append(out, cse.ChartPoint{
			Timestamp: d.UnixMilli(),
			Date:      d.Format("2006-01-02"),
			Price:     closeP,
			High:      hi,
			Low:       lo,
			Volume:    vol,
			Open:      open,
		})
	}
	return out, rows.Err()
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
