package db

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Provenance values for daily_candles.source.
const (
	CandleSourceCSEChart     = "cse_chart"         // companyChartDataByStock (no open)
	CandleSourceTradeSummary = "cse_trade_summary" // live tradeSummary (real open)
	CandleSourceCSVImport    = "csv_import"
)

// UpsertHistoricalCandles stores daily bars from CSE's chart endpoint or a CSV
// import. The open is stored only when the source provides one (pt.Open > 0);
// an open already captured from the live trade summary is kept. Turnover is not
// published by the chart endpoint and is left at 0 for new rows.
func (r *Repo) UpsertHistoricalCandles(ctx context.Context, symbol string, points []cse.ChartPoint, source string) (int, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" || len(points) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, pt := range points {
		if len(pt.Date) < 10 || pt.Price <= 0 {
			continue
		}
		hi, lo := pt.High, pt.Low
		if hi <= 0 {
			hi = pt.Price
		}
		if lo <= 0 {
			lo = pt.Price
		}
		var open *float64
		if pt.Open > 0 {
			o := pt.Open
			open = &o
		}
		batch.Queue(`
			INSERT INTO daily_candles (symbol, trade_date, open, high, low, close, volume, turnover, source, updated_at)
			VALUES ($1, $2::date, $3, $4, $5, $6, $7, 0, $8, NOW())
			ON CONFLICT (symbol, trade_date) DO UPDATE SET
				open = COALESCE(EXCLUDED.open, daily_candles.open),
				high = EXCLUDED.high,
				low = EXCLUDED.low,
				close = EXCLUDED.close,
				volume = EXCLUDED.volume,
				source = CASE WHEN daily_candles.source = 'cse_trade_summary' THEN daily_candles.source ELSE EXCLUDED.source END,
				updated_at = NOW()
		`, symbol, pt.Date[:10], open, hi, lo, pt.Price, pt.Volume, source)
	}
	n := batch.Len()
	if n == 0 {
		return 0, nil
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < n; i++ {
		if _, err := br.Exec(); err != nil {
			return i, err
		}
	}
	return n, nil
}

// UpsertTradedQuotes writes the session candle for every quote that actually
// traded on tradeDate (YYYY-MM-DD, Asia/Colombo), with the real open from the
// trade summary. Quotes of securities that did not trade are skipped so no
// stale-price candle is created.
func (r *Repo) UpsertTradedQuotes(ctx context.Context, tradeDate string, stocks []cse.StockQuote) (int, error) {
	if tradeDate == "" {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, s := range stocks {
		if s.Symbol == "" || s.Price <= 0 || !cse.TradedOn(s, tradeDate) {
			continue
		}
		var open *float64
		if s.Open > 0 {
			o := s.Open
			open = &o
		}
		hi, lo := s.High, s.Low
		if hi <= 0 {
			hi = s.Price
		}
		if lo <= 0 {
			lo = s.Price
		}
		batch.Queue(`
			INSERT INTO daily_candles (symbol, trade_date, open, high, low, close, volume, turnover, source, updated_at)
			VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, 'cse_trade_summary', NOW())
			ON CONFLICT (symbol, trade_date) DO UPDATE SET
				open = COALESCE(EXCLUDED.open, daily_candles.open),
				high = EXCLUDED.high,
				low = EXCLUDED.low,
				close = EXCLUDED.close,
				volume = EXCLUDED.volume,
				turnover = EXCLUDED.turnover,
				source = 'cse_trade_summary',
				updated_at = NOW()
		`, strings.ToUpper(s.Symbol), tradeDate, open, hi, lo, s.Price, s.Volume, s.Turnover)
	}
	n := batch.Len()
	if n == 0 {
		return 0, nil
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < n; i++ {
		if _, err := br.Exec(); err != nil {
			return i, err
		}
	}
	return n, nil
}

// GetCandlesSince returns daily candles on or after from (YYYY-MM-DD), oldest
// first, including the open when it is known.
func (r *Repo) GetCandlesSince(ctx context.Context, symbol, from string) ([]cse.ChartPoint, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT trade_date, open, high, low, close, volume
		FROM daily_candles
		WHERE symbol = $1 AND trade_date >= $2::date
		ORDER BY trade_date ASC
	`, strings.ToUpper(symbol), from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cse.ChartPoint
	for rows.Next() {
		var d time.Time
		var open *float64
		var hi, lo, closeP float64
		var vol int64
		if err := rows.Scan(&d, &open, &hi, &lo, &closeP, &vol); err != nil {
			return nil, err
		}
		pt := cse.ChartPoint{
			Timestamp: d.UnixMilli(),
			Date:      d.Format("2006-01-02"),
			Price:     closeP,
			High:      hi,
			Low:       lo,
			Volume:    vol,
		}
		if open != nil {
			pt.Open = *open
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

// CandleCoverage summarises stored daily candles per symbol.
type CandleCoverage struct {
	Symbol string `json:"symbol"`
	Bars   int    `json:"bars"`
	First  string `json:"first"`
	Last   string `json:"last"`
}

// CandleCoverageFor returns coverage for the given symbols (all when empty).
func (r *Repo) CandleCoverageFor(ctx context.Context, symbols []string) ([]CandleCoverage, error) {
	q := `SELECT symbol, COUNT(*), MIN(trade_date), MAX(trade_date) FROM daily_candles`
	args := []any{}
	if len(symbols) > 0 {
		q += ` WHERE symbol = ANY($1)`
		up := make([]string, len(symbols))
		for i, s := range symbols {
			up[i] = strings.ToUpper(s)
		}
		args = append(args, up)
	}
	q += ` GROUP BY symbol ORDER BY symbol`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandleCoverage
	for rows.Next() {
		var c CandleCoverage
		var first, last time.Time
		if err := rows.Scan(&c.Symbol, &c.Bars, &first, &last); err != nil {
			return nil, err
		}
		c.First, c.Last = first.Format("2006-01-02"), last.Format("2006-01-02")
		out = append(out, c)
	}
	return out, rows.Err()
}

// IndexInfo describes a stored index series.
type IndexInfo struct {
	Code    string `json:"code"`
	ChartID int64  `json:"chartId"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
}

// UpsertMarketIndices records the index catalogue (code, chart id, name, kind).
func (r *Repo) UpsertMarketIndices(ctx context.Context, list []IndexInfo) error {
	batch := &pgx.Batch{}
	for _, ix := range list {
		if ix.Code == "" || ix.ChartID <= 0 {
			continue
		}
		batch.Queue(`
			INSERT INTO market_indices (index_code, chart_id, name, kind, updated_at)
			VALUES ($1, $2, $3, $4, NOW())
			ON CONFLICT (index_code) DO UPDATE SET chart_id = EXCLUDED.chart_id, name = EXCLUDED.name, kind = EXCLUDED.kind, updated_at = NOW()
		`, ix.Code, ix.ChartID, ix.Name, ix.Kind)
	}
	return r.execBatch(ctx, batch)
}

// ListMarketIndices returns the stored index catalogue.
func (r *Repo) ListMarketIndices(ctx context.Context) ([]IndexInfo, error) {
	rows, err := r.pool.Query(ctx, `SELECT index_code, chart_id, name, kind FROM market_indices ORDER BY kind, index_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IndexInfo
	for rows.Next() {
		var ix IndexInfo
		if err := rows.Scan(&ix.Code, &ix.ChartID, &ix.Name, &ix.Kind); err != nil {
			return nil, err
		}
		out = append(out, ix)
	}
	return out, rows.Err()
}

// indexSourceRank orders sources so a less trusted source never overwrites a
// more trusted one: EOD snapshot > chart-derived close > raw chart value.
const indexSourceRank = `(CASE %s WHEN 'cse_eod' THEN 3 WHEN 'cse_chart_derived' THEN 2 ELSE 1 END)`

func rankExpr(col string) string { return strings.Replace(indexSourceRank, "%s", col, 1) }

var upsertIndexSQL = `
	INSERT INTO index_daily (index_code, trade_date, close, prev_close, change, pct, turnover, volume, source, updated_at)
	VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, $9, NOW())
	ON CONFLICT (index_code, trade_date) DO UPDATE SET
		close = EXCLUDED.close,
		prev_close = COALESCE(EXCLUDED.prev_close, index_daily.prev_close),
		change = COALESCE(EXCLUDED.change, index_daily.change),
		pct = COALESCE(EXCLUDED.pct, index_daily.pct),
		turnover = COALESCE(EXCLUDED.turnover, index_daily.turnover),
		volume = COALESCE(EXCLUDED.volume, index_daily.volume),
		source = EXCLUDED.source,
		updated_at = NOW()
	WHERE ` + rankExpr("EXCLUDED.source") + ` >= ` + rankExpr("index_daily.source")

// UpsertIndexCloses stores reconstructed daily closes for one index.
func (r *Repo) UpsertIndexCloses(ctx context.Context, code string, closes []cse.IndexDailyClose) (int, error) {
	batch := &pgx.Batch{}
	for _, c := range closes {
		if c.Close <= 0 || len(c.Date) != 10 {
			continue
		}
		batch.Queue(upsertIndexSQL, code, c.Date, c.Close, nil, nil, nil, nil, nil, c.Source)
	}
	n := batch.Len()
	return n, r.execBatch(ctx, batch)
}

// UpsertIndexEOD stores end-of-day index readings (source cse_eod).
func (r *Repo) UpsertIndexEOD(ctx context.Context, rows []cse.IndexEOD) (int, error) {
	batch := &pgx.Batch{}
	for _, e := range rows {
		if e.Close <= 0 || len(e.Date) != 10 || e.Code == "" {
			continue
		}
		batch.Queue(upsertIndexSQL, e.Code, e.Date, e.Close, nullIfZero(e.PrevClose), e.Change, e.Pct, e.Turnover, e.Volume, cse.IndexSourceEOD)
	}
	n := batch.Len()
	return n, r.execBatch(ctx, batch)
}

// IndexDailyRow is one stored daily index close.
type IndexDailyRow struct {
	Date      string   `json:"date"`
	Close     float64  `json:"close"`
	PrevClose *float64 `json:"prevClose,omitempty"`
	Pct       *float64 `json:"pct,omitempty"`
	Source    string   `json:"source"`
}

// GetIndexHistory returns stored daily closes for an index from a date on.
func (r *Repo) GetIndexHistory(ctx context.Context, code, from string) ([]IndexDailyRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT trade_date, close, prev_close, pct, source
		FROM index_daily
		WHERE index_code = $1 AND trade_date >= $2::date
		ORDER BY trade_date ASC
	`, strings.ToUpper(code), from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IndexDailyRow
	for rows.Next() {
		var d time.Time
		var row IndexDailyRow
		if err := rows.Scan(&d, &row.Close, &row.PrevClose, &row.Pct, &row.Source); err != nil {
			return nil, err
		}
		row.Date = d.Format("2006-01-02")
		out = append(out, row)
	}
	return out, rows.Err()
}

// IndexCoverage summarises stored index history per index.
func (r *Repo) IndexCoverage(ctx context.Context) ([]CandleCoverage, error) {
	rows, err := r.pool.Query(ctx, `SELECT index_code, COUNT(*), MIN(trade_date), MAX(trade_date) FROM index_daily GROUP BY index_code ORDER BY index_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandleCoverage
	for rows.Next() {
		var c CandleCoverage
		var first, last time.Time
		if err := rows.Scan(&c.Symbol, &c.Bars, &first, &last); err != nil {
			return nil, err
		}
		c.First, c.Last = first.Format("2006-01-02"), last.Format("2006-01-02")
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListCandleSymbols returns every symbol with stored candles.
func (r *Repo) ListCandleSymbols(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT symbol FROM daily_candles ORDER BY symbol`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repo) execBatch(ctx context.Context, batch *pgx.Batch) error {
	n := batch.Len()
	if n == 0 {
		return nil
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < n; i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func nullIfZero(v float64) *float64 {
	if v == 0 {
		return nil
	}
	return &v
}
