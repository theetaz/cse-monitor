package store

import (
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// FieldCoverage reports how many listed stocks have a value for one column.
type FieldCoverage struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Total int    `json:"total"`
	// OldestAsOf/NewestAsOf bound the source dates of the values, when known.
	OldestAsOf string `json:"oldestAsOf,omitempty"`
	NewestAsOf string `json:"newestAsOf,omitempty"`
	Note       string `json:"note,omitempty"`
}

// CoverageView is the /market/coverage payload.
type CoverageView struct {
	Total       int             `json:"total"`
	PricesAsOf  time.Time       `json:"pricesAsOf"`
	TradeDateMs int64           `json:"tradeDateMs"`
	Fields      []FieldCoverage `json:"fields"`
}

// Coverage counts populated values per screener column across all stocks.
func (s *MarketStore) Coverage() CoverageView {
	stocks := s.Stocks()
	ov := s.Overview()

	s.fundMu.RLock()
	var fundOld, fundNew time.Time
	for _, st := range stocks {
		f, ok := s.fundBySymbol[strings.ToUpper(st.Symbol)]
		if !ok || f.UpdatedAt.IsZero() {
			continue
		}
		if fundOld.IsZero() || f.UpdatedAt.Before(fundOld) {
			fundOld = f.UpdatedAt
		}
		if f.UpdatedAt.After(fundNew) {
			fundNew = f.UpdatedAt
		}
	}
	s.fundMu.RUnlock()

	return BuildCoverage(stocks, ov, fundOld, fundNew)
}

// BuildCoverage is the pure part of Coverage (exposed for tests).
func BuildCoverage(stocks []cse.StockQuote, ov cse.MarketOverview, fundOld, fundNew time.Time) CoverageView {
	v := CoverageView{Total: len(stocks), PricesAsOf: ov.CapturedAt, TradeDateMs: ov.TradeDateMs}
	type spec struct {
		field, label, note string
		has                func(cse.StockQuote) bool
		fundamental        bool
	}
	specs := []spec{
		{"pe", "P/E", "Price over trailing-twelve-month EPS derived from parsed filings (see peBasis)", func(q cse.StockQuote) bool { return q.PE != nil }, true},
		{"pb", "P/B", "Price over the latest reported NAV per share from parsed filings (see pbBasis)", func(q cse.StockQuote) bool { return q.PB != nil }, true},
		{"dividendYield", "DY", "Dividend yield from CSE dividend announcements; needs the dividends backfill", func(q cse.StockQuote) bool { return q.DividendYield != nil }, true},
		{"rsi14", "RSI-14", "Computed from stored daily candles", func(q cse.StockQuote) bool { return q.RSI14 != nil }, false},
		{"return1M", "1M %", "Computed from stored daily candles", func(q cse.StockQuote) bool { return q.Return1M != nil }, false},
		{"return1Y", "1Y %", "Computed from stored daily candles", func(q cse.StockQuote) bool { return q.Return1Y != nil }, false},
		{"sparkline90d", "90D trend", "Computed from stored daily candles", func(q cse.StockQuote) bool { return len(q.Sparkline90D) >= 3 }, false},
		{"crossingVolume", "Crossings today", "Stocks with at least one negotiated crossing this session", func(q cse.StockQuote) bool { return q.CrossingVolume > 0 }, false},
	}
	for _, sp := range specs {
		fc := FieldCoverage{Field: sp.field, Label: sp.label, Total: len(stocks), Note: sp.note}
		for _, q := range stocks {
			if sp.has(q) {
				fc.Count++
			}
		}
		if sp.fundamental && fc.Count > 0 {
			if !fundOld.IsZero() {
				fc.OldestAsOf = fundOld.UTC().Format("2006-01-02")
			}
			if !fundNew.IsZero() {
				fc.NewestAsOf = fundNew.UTC().Format("2006-01-02")
			}
		}
		v.Fields = append(v.Fields, fc)
	}
	return v
}
