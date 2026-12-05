package db

import (
	"context"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// IntradayRetention is how long per-minute stock samples are kept.
const IntradayRetention = 14 * 24 * time.Hour

// IntradayMinute is one stored per-minute sample of a traded line.
type IntradayMinute struct {
	Minute                 time.Time
	Open, High, Low, Close float64 // sampled last-traded prices within the minute
	Volume                 int64   // session cumulative volume at the last sample
	Turnover               float64 // session cumulative turnover at the last sample
	Trades                 int64
	SessOpen               float64 // session open/high/low reported at the last sample
	SessHigh               float64
	SessLow                float64
}

var (
	intradayPruneMu sync.Mutex
	intradayPruned  time.Time
)

// RecordStockIntraday stores one sample per line that traded today (Colombo) into the minute
// containing capturedAt. A line is written only when its cumulative volume moved since the
// latest stored sample of the session, so idle lines and post-close polls add no rows. On
// TimescaleDB a retention policy drops days older than IntradayRetention (028_storage.sql);
// on plain PostgreSQL old rows are deleted here at most once an hour.
func (r *Repo) RecordStockIntraday(ctx context.Context, capturedAt time.Time, sessionStart time.Time, stocks []cse.StockQuote) error {
	if len(stocks) == 0 {
		return nil
	}
	n := len(stocks)
	syms := make([]string, 0, n)
	price := make([]float64, 0, n)
	vol := make([]int64, 0, n)
	turn := make([]float64, 0, n)
	trades := make([]int64, 0, n)
	open := make([]float64, 0, n)
	high := make([]float64, 0, n)
	low := make([]float64, 0, n)
	for _, q := range stocks {
		if q.Symbol == "" || q.Price <= 0 || q.Volume <= 0 {
			continue
		}
		syms = append(syms, q.Symbol)
		price = append(price, q.Price)
		vol = append(vol, q.Volume)
		turn = append(turn, q.Turnover)
		trades = append(trades, q.Trades)
		open = append(open, q.Open)
		high = append(high, q.High)
		low = append(low, q.Low)
	}
	if len(syms) == 0 {
		return nil
	}
	minute := capturedAt.Truncate(time.Minute)
	_, err := r.pool.Exec(ctx, `
		INSERT INTO stock_intraday (symbol, minute, open, high, low, close, volume, turnover, trades, sess_open, sess_high, sess_low)
		SELECT s.symbol, $1, s.price, s.price, s.price, s.price, s.volume, s.turnover, s.trades, s.open, s.high, s.low
		FROM unnest($2::text[], $3::float8[], $4::bigint[], $5::float8[], $6::bigint[], $7::float8[], $8::float8[], $9::float8[])
			AS s(symbol, price, volume, turnover, trades, open, high, low)
		WHERE s.volume > COALESCE((
			SELECT i.volume FROM stock_intraday i
			WHERE i.symbol = s.symbol AND i.minute >= $10
			ORDER BY i.minute DESC LIMIT 1), 0)
		ON CONFLICT (symbol, minute) DO UPDATE SET
			high = GREATEST(stock_intraday.high, EXCLUDED.high),
			low = LEAST(stock_intraday.low, EXCLUDED.low),
			close = EXCLUDED.close,
			volume = EXCLUDED.volume,
			turnover = EXCLUDED.turnover,
			trades = EXCLUDED.trades,
			sess_high = EXCLUDED.sess_high,
			sess_low = EXCLUDED.sess_low`,
		minute, syms, price, vol, turn, trades, open, high, low, sessionStart)
	if err != nil || r.intradayDroppedByPolicy {
		return err
	}
	intradayPruneMu.Lock()
	due := time.Since(intradayPruned) > time.Hour
	if due {
		intradayPruned = time.Now()
	}
	intradayPruneMu.Unlock()
	if due {
		_, err = r.pool.Exec(ctx, `DELETE FROM stock_intraday WHERE minute < $1`, time.Now().Add(-IntradayRetention))
	}
	return err
}

// IntradayMinutes returns a line's stored samples from since onwards, oldest first.
func (r *Repo) IntradayMinutes(ctx context.Context, symbol string, since time.Time) ([]IntradayMinute, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT minute, open, high, low, close, volume, turnover, trades, sess_open, sess_high, sess_low
		FROM stock_intraday WHERE symbol = $1 AND minute >= $2 ORDER BY minute`, symbol, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IntradayMinute
	for rows.Next() {
		var m IntradayMinute
		if err := rows.Scan(&m.Minute, &m.Open, &m.High, &m.Low, &m.Close, &m.Volume, &m.Turnover, &m.Trades, &m.SessOpen, &m.SessHigh, &m.SessLow); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
