package db

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

//go:embed migrations/015_market_internals.sql
var marketInternalsMigrationSQL string

func (r *Repo) migrateMarketInternals(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, marketInternalsMigrationSQL); err != nil {
		return fmt.Errorf("apply 015_market_internals.sql: %w", err)
	}
	return nil
}

// UpsertSecuritySectors writes only the sector columns of existing security
// master rows (used when stored labels are mapped to official groups).
func (r *Repo) UpsertSecuritySectors(ctx context.Context, secs []cse.Security) error {
	batch := &pgx.Batch{}
	for _, s := range secs {
		batch.Queue(`
			UPDATE security_master SET sector = $2, sector_source = $3, sector_label = $4,
				sector_mapping = $5, updated_at = NOW()
			WHERE symbol = $1
		`, s.Symbol, nullStr(s.Sector), nullStr(s.SectorSource), nullStr(s.SectorLabel), nullStr(s.SectorMapping))
	}
	return r.execBatch(ctx, batch)
}

// UpsertDailyMarketStats stores CSE daily market statistics by session date.
func (r *Repo) UpsertDailyMarketStats(ctx context.Context, rows []cse.DailyMarketStats, source, sourceURL string) error {
	batch := &pgx.Batch{}
	for _, d := range rows {
		if d.TradeDate == "" {
			continue
		}
		batch.Queue(`
			INSERT INTO market_daily_stats (
				trade_date, market_turnover, equity_turnover, domestic_purchases, domestic_sales,
				foreign_purchases, foreign_sales, share_volume, share_volume_domestic, share_volume_foreign,
				trades, trades_domestic, trades_foreign, listed_companies, traded_companies,
				market_cap, market_pe, market_pbv, market_dy,
				cds_holdings_total, cds_holdings_domestic, cds_holdings_foreign,
				cds_value_total, cds_value_domestic, cds_value_foreign,
				corporate_debt_value, government_debt_value, aspi, sp_sl20, tri_aspi, tri_sp_sl20,
				source, source_url, fetched_at
			) VALUES ($1::date,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,
				$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,NOW())
			ON CONFLICT (trade_date) DO UPDATE SET
				market_turnover = EXCLUDED.market_turnover, equity_turnover = EXCLUDED.equity_turnover,
				domestic_purchases = EXCLUDED.domestic_purchases, domestic_sales = EXCLUDED.domestic_sales,
				foreign_purchases = EXCLUDED.foreign_purchases, foreign_sales = EXCLUDED.foreign_sales,
				share_volume = EXCLUDED.share_volume, share_volume_domestic = EXCLUDED.share_volume_domestic,
				share_volume_foreign = EXCLUDED.share_volume_foreign, trades = EXCLUDED.trades,
				trades_domestic = EXCLUDED.trades_domestic, trades_foreign = EXCLUDED.trades_foreign,
				listed_companies = EXCLUDED.listed_companies, traded_companies = EXCLUDED.traded_companies,
				market_cap = EXCLUDED.market_cap, market_pe = EXCLUDED.market_pe,
				market_pbv = EXCLUDED.market_pbv, market_dy = EXCLUDED.market_dy,
				cds_holdings_total = EXCLUDED.cds_holdings_total, cds_holdings_domestic = EXCLUDED.cds_holdings_domestic,
				cds_holdings_foreign = EXCLUDED.cds_holdings_foreign, cds_value_total = EXCLUDED.cds_value_total,
				cds_value_domestic = EXCLUDED.cds_value_domestic, cds_value_foreign = EXCLUDED.cds_value_foreign,
				corporate_debt_value = EXCLUDED.corporate_debt_value, government_debt_value = EXCLUDED.government_debt_value,
				aspi = EXCLUDED.aspi, sp_sl20 = EXCLUDED.sp_sl20, tri_aspi = EXCLUDED.tri_aspi,
				tri_sp_sl20 = EXCLUDED.tri_sp_sl20, source = EXCLUDED.source, source_url = EXCLUDED.source_url,
				fetched_at = NOW()
		`, d.TradeDate, d.MarketTurnover, d.EquityTurnover, d.DomesticPurchases, d.DomesticSales,
			d.ForeignPurchases, d.ForeignSales, d.ShareVolume, d.ShareVolumeDomestic, d.ShareVolumeForeign,
			d.Trades, d.TradesDomestic, d.TradesForeign, d.ListedCompanies, d.TradedCompanies,
			d.MarketCap, d.MarketPE, d.MarketPBV, d.MarketDY,
			d.CDSHoldingsTotal, d.CDSHoldingsDomestic, d.CDSHoldingsForeign,
			d.CDSValueTotal, d.CDSValueDomestic, d.CDSValueForeign,
			d.CorporateDebtValue, d.GovernmentDebtValue, d.ASPI, d.SPSL20, d.TRIASPI, d.TRISPSL20,
			source, sourceURL)
	}
	return r.execBatch(ctx, batch)
}

// StoredMarketStats is a persisted daily-statistics row with its provenance.
type StoredMarketStats struct {
	cse.DailyMarketStats
	Source    string    `json:"source"`
	SourceURL string    `json:"sourceUrl"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// DailyMarketStatsSince returns stored statistics from a date (inclusive),
// oldest first.
func (r *Repo) DailyMarketStatsSince(ctx context.Context, from string) ([]StoredMarketStats, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT trade_date::text, market_turnover, equity_turnover, domestic_purchases, domestic_sales,
			foreign_purchases, foreign_sales, share_volume, share_volume_domestic, share_volume_foreign,
			trades, trades_domestic, trades_foreign, listed_companies, traded_companies,
			market_cap, market_pe, market_pbv, market_dy,
			cds_holdings_total, cds_holdings_domestic, cds_holdings_foreign,
			cds_value_total, cds_value_domestic, cds_value_foreign,
			corporate_debt_value, government_debt_value, aspi, sp_sl20, tri_aspi, tri_sp_sl20,
			source, source_url, fetched_at
		FROM market_daily_stats WHERE trade_date >= $1::date ORDER BY trade_date`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredMarketStats
	for rows.Next() {
		var s StoredMarketStats
		d := &s.DailyMarketStats
		var trades, tradesDom, tradesFor, listed, traded *int32
		if err := rows.Scan(&d.TradeDate, &d.MarketTurnover, &d.EquityTurnover, &d.DomesticPurchases, &d.DomesticSales,
			&d.ForeignPurchases, &d.ForeignSales, &d.ShareVolume, &d.ShareVolumeDomestic, &d.ShareVolumeForeign,
			&trades, &tradesDom, &tradesFor, &listed, &traded,
			&d.MarketCap, &d.MarketPE, &d.MarketPBV, &d.MarketDY,
			&d.CDSHoldingsTotal, &d.CDSHoldingsDomestic, &d.CDSHoldingsForeign,
			&d.CDSValueTotal, &d.CDSValueDomestic, &d.CDSValueForeign,
			&d.CorporateDebtValue, &d.GovernmentDebtValue, &d.ASPI, &d.SPSL20, &d.TRIASPI, &d.TRISPSL20,
			&s.Source, &s.SourceURL, &s.FetchedAt); err != nil {
			return nil, err
		}
		d.Trades, d.TradesDomestic, d.TradesForeign = widen(trades), widen(tradesDom), widen(tradesFor)
		d.ListedCompanies, d.TradedCompanies = widen(listed), widen(traded)
		out = append(out, s)
	}
	return out, rows.Err()
}

func widen(v *int32) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v)
	return &n
}

// BreadthRow is one session of stored market breadth.
type BreadthRow struct {
	TradeDate   string `json:"date"`
	Advancers   int    `json:"advancers"`
	Decliners   int    `json:"decliners"`
	Unchanged   int    `json:"unchanged"`
	Traded      int    `json:"traded"`
	AboveSMA20  *int   `json:"aboveSma20"`
	SMA20N      *int   `json:"sma20N"`
	AboveSMA50  *int   `json:"aboveSma50"`
	SMA50N      *int   `json:"sma50N"`
	AboveSMA200 *int   `json:"aboveSma200"`
	SMA200N     *int   `json:"sma200N"`
	NewHighs    *int   `json:"newHighs52w"`
	NewLows     *int   `json:"newLows52w"`
	HighsLowsN  *int   `json:"highsLowsN"`
}

// UpsertBreadth stores breadth rows by session date.
func (r *Repo) UpsertBreadth(ctx context.Context, rows []BreadthRow) error {
	batch := &pgx.Batch{}
	for _, b := range rows {
		batch.Queue(`
			INSERT INTO market_breadth_daily (trade_date, advancers, decliners, unchanged, traded,
				above_sma20, sma20_n, above_sma50, sma50_n, above_sma200, sma200_n,
				new_highs_52w, new_lows_52w, highs_lows_n, computed_at)
			VALUES ($1::date,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NOW())
			ON CONFLICT (trade_date) DO UPDATE SET
				advancers = EXCLUDED.advancers, decliners = EXCLUDED.decliners, unchanged = EXCLUDED.unchanged,
				traded = EXCLUDED.traded, above_sma20 = EXCLUDED.above_sma20, sma20_n = EXCLUDED.sma20_n,
				above_sma50 = EXCLUDED.above_sma50, sma50_n = EXCLUDED.sma50_n,
				above_sma200 = EXCLUDED.above_sma200, sma200_n = EXCLUDED.sma200_n,
				new_highs_52w = EXCLUDED.new_highs_52w, new_lows_52w = EXCLUDED.new_lows_52w,
				highs_lows_n = EXCLUDED.highs_lows_n, computed_at = NOW()
		`, b.TradeDate, b.Advancers, b.Decliners, b.Unchanged, b.Traded, b.AboveSMA20, b.SMA20N,
			b.AboveSMA50, b.SMA50N, b.AboveSMA200, b.SMA200N, b.NewHighs, b.NewLows, b.HighsLowsN)
	}
	return r.execBatch(ctx, batch)
}

// CandleRow is one stored daily bar with its symbol (bulk reads).
type CandleRow struct {
	Symbol   string
	Date     string
	Open     *float64
	High     float64
	Low      float64
	Close    float64
	Volume   int64
	Turnover float64
}

// CandlesSince returns every stored daily bar from a date (inclusive),
// ordered by symbol then date. About 75k rows for a year of the market.
func (r *Repo) CandlesSince(ctx context.Context, from string) ([]CandleRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, trade_date::text, open, high, low, close, volume, turnover
		FROM daily_candles WHERE trade_date >= $1::date AND close > 0
		ORDER BY symbol, trade_date`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CandleRow, 0, 80000)
	for rows.Next() {
		var c CandleRow
		if err := rows.Scan(&c.Symbol, &c.Date, &c.Open, &c.High, &c.Low, &c.Close, &c.Volume, &c.Turnover); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// IndexSnapshotRow is one stored intraday index reading.
type IndexSnapshotRow struct {
	CapturedAt time.Time
	Value      float64
	Turnover   *float64
}

// IndexSnapshotsBetween returns intraday readings of one index in [from, to).
func (r *Repo) IndexSnapshotsBetween(ctx context.Context, code string, from, to time.Time) ([]IndexSnapshotRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT captured_at, value, turnover FROM index_snapshots
		WHERE index_code = $1 AND captured_at >= $2 AND captured_at < $3
		ORDER BY captured_at`, code, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IndexSnapshotRow
	for rows.Next() {
		var s IndexSnapshotRow
		if err := rows.Scan(&s.CapturedAt, &s.Value, &s.Turnover); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// RecentIndexSnapshotDays returns up to limit recent Asia/Colombo dates
// (newest first) that have index snapshots inside session hours. Callers
// must still check the dates against the trading calendar: the poller also
// stores snapshots on weekends and holidays.
func (r *Repo) RecentIndexSnapshotDays(ctx context.Context, code string, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT (captured_at AT TIME ZONE 'Asia/Colombo')::date AS d FROM index_snapshots
		WHERE index_code = $1
		  AND captured_at > now() - interval '60 days'
		  AND (captured_at AT TIME ZONE 'Asia/Colombo')::time BETWEEN '09:30' AND '14:35'
		ORDER BY d DESC LIMIT $2`, code, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d.Format("2006-01-02"))
	}
	return out, rows.Err()
}

// CrossingTotalsSince returns the total crossing value (LKR) per session
// from stored crossings with a known value source.
func (r *Repo) CrossingTotalsSince(ctx context.Context, from string) (map[string]float64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT trade_date::text, SUM(crossing_value) FROM market_crossings
		WHERE trade_date >= $1::date AND value_source IS NOT NULL AND crossing_value > 0
		GROUP BY trade_date`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var d string
		var v float64
		if err := rows.Scan(&d, &v); err != nil {
			return nil, err
		}
		out[d] = v
	}
	return out, rows.Err()
}

// IndexClosesSince returns stored daily closes of several indices from a
// date (inclusive), ascending per index.
func (r *Repo) IndexClosesSince(ctx context.Context, from string) (map[string][]IndexDailyRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT index_code, trade_date::text, close FROM index_daily
		WHERE trade_date >= $1::date AND close > 0 ORDER BY index_code, trade_date`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]IndexDailyRow{}
	for rows.Next() {
		var code string
		var row IndexDailyRow
		if err := rows.Scan(&code, &row.Date, &row.Close); err != nil {
			return nil, err
		}
		out[code] = append(out[code], row)
	}
	return out, rows.Err()
}
