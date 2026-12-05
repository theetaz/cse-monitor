package store

import (
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// ReplaceQuotesForTest installs quotes as if they had just been polled. It is
// meant for tests in other packages that need live quotes without CSE.
func (s *MarketStore) ReplaceQuotesForTest(quotes []cse.StockQuote) {
	idx := make(map[string]cse.StockQuote, 2*len(quotes))
	for _, q := range quotes {
		idx[strings.ToUpper(q.Symbol)] = q
		if q.ShortSymbol != "" {
			idx[strings.ToUpper(q.ShortSymbol)] = q
		}
	}
	s.mu.Lock()
	s.stocks = append([]cse.StockQuote(nil), quotes...)
	s.stockBySymbol = idx
	s.mu.Unlock()
}
