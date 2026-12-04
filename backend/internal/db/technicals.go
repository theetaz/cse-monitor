package db

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// StoredTechnicals pairs a symbol with its persisted indicator snapshot.
type StoredTechnicals struct {
	Symbol     string
	Summary    *cse.TechnicalSummary
	ComputedAt time.Time
}

// UpsertTechnicals stores the latest indicators per symbol. Fields listed in
// Summary.Unavailable are stored as NULL.
func (r *Repo) UpsertTechnicals(ctx context.Context, items []StoredTechnicals) error {
	batch := &pgx.Batch{}
	for _, it := range items {
		t := it.Summary
		if t == nil || it.Symbol == "" || t.AsOfDate == "" {
			continue
		}
		na := map[string]bool{}
		for _, f := range t.Unavailable {
			na[f] = true
		}
		val := func(field string, v float64) *float64 {
			if na[field] {
				return nil
			}
			return &v
		}
		txt := func(field, v string) *string {
			if na[field] {
				return nil
			}
			return &v
		}
		batch.Queue(`
			INSERT INTO stock_technicals (
				symbol, as_of_date, bars, rsi14, rsi_label, sma20, sma50, sma50_diff_pct,
				macd, macd_signal, macd_hist, macd_bias, atr14_pct,
				return_1w, return_1m, return_3m, return_1y, turnover_median, sparkline_90d, computed_at
			) VALUES ($1,$2::date,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,NOW())
			ON CONFLICT (symbol) DO UPDATE SET
				as_of_date = EXCLUDED.as_of_date, bars = EXCLUDED.bars,
				rsi14 = EXCLUDED.rsi14, rsi_label = EXCLUDED.rsi_label,
				sma20 = EXCLUDED.sma20, sma50 = EXCLUDED.sma50, sma50_diff_pct = EXCLUDED.sma50_diff_pct,
				macd = EXCLUDED.macd, macd_signal = EXCLUDED.macd_signal, macd_hist = EXCLUDED.macd_hist, macd_bias = EXCLUDED.macd_bias,
				atr14_pct = EXCLUDED.atr14_pct,
				return_1w = EXCLUDED.return_1w, return_1m = EXCLUDED.return_1m, return_3m = EXCLUDED.return_3m, return_1y = EXCLUDED.return_1y,
				turnover_median = EXCLUDED.turnover_median, sparkline_90d = EXCLUDED.sparkline_90d,
				computed_at = NOW()
		`,
			strings.ToUpper(it.Symbol), t.AsOfDate, t.Bars,
			val("rsi14", t.RSI14), txt("rsi14", t.RSILabel),
			val("sma20", t.SMA20), val("sma50", t.SMA50), val("sma50DiffPct", t.SMA50DiffPct),
			val("macd", t.MACD), val("macd", t.MACDSignal), val("macd", t.MACDHist), txt("macd", t.MACDBias),
			val("atr14Pct", t.ATR14Pct),
			val("return1W", t.Return1W), val("return1M", t.Return1M), val("return3M", t.Return3M), val("return1Y", t.Return1Y),
			t.TurnoverMedian, t.Sparkline90D,
		)
	}
	return r.execBatch(ctx, batch)
}

// LoadTechnicals returns every persisted indicator snapshot keyed by symbol.
func (r *Repo) LoadTechnicals(ctx context.Context) (map[string]StoredTechnicals, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, as_of_date, bars, rsi14, rsi_label, sma20, sma50, sma50_diff_pct,
			macd, macd_signal, macd_hist, macd_bias, atr14_pct,
			return_1w, return_1m, return_3m, return_1y, turnover_median, sparkline_90d, computed_at
		FROM stock_technicals
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]StoredTechnicals{}
	for rows.Next() {
		var (
			sym                          string
			asOf, computed               time.Time
			bars                         int
			rsi, sma20, sma50, smaDiff   *float64
			macd, macdSig, macdHist, atr *float64
			r1w, r1m, r3m, r1y, turnMed  *float64
			rsiLabel, macdBias           *string
			spark                        []float64
		)
		if err := rows.Scan(&sym, &asOf, &bars, &rsi, &rsiLabel, &sma20, &sma50, &smaDiff,
			&macd, &macdSig, &macdHist, &macdBias, &atr, &r1w, &r1m, &r3m, &r1y, &turnMed, &spark, &computed); err != nil {
			return nil, err
		}
		t := &cse.TechnicalSummary{AsOfDate: asOf.Format("2006-01-02"), Bars: bars, Sparkline90D: spark}
		take := func(field string, p *float64, dst *float64) {
			if p == nil {
				t.Unavailable = appendOnce(t.Unavailable, field)
				return
			}
			*dst = *p
		}
		take("rsi14", rsi, &t.RSI14)
		take("sma20", sma20, &t.SMA20)
		take("sma50", sma50, &t.SMA50)
		take("sma50DiffPct", smaDiff, &t.SMA50DiffPct)
		take("macd", macd, &t.MACD)
		take("macd", macdSig, &t.MACDSignal)
		take("macd", macdHist, &t.MACDHist)
		take("atr14Pct", atr, &t.ATR14Pct)
		take("return1W", r1w, &t.Return1W)
		take("return1M", r1m, &t.Return1M)
		take("return3M", r3m, &t.Return3M)
		take("return1Y", r1y, &t.Return1Y)
		if turnMed != nil {
			t.TurnoverMedian = *turnMed
		}
		t.RSILabel, t.MACDBias = "n/a", "n/a"
		if rsiLabel != nil {
			t.RSILabel = *rsiLabel
		}
		if macdBias != nil {
			t.MACDBias = *macdBias
		}
		out[sym] = StoredTechnicals{Symbol: sym, Summary: t, ComputedAt: computed}
	}
	return out, rows.Err()
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}
