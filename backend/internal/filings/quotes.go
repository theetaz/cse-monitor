package filings

import (
	"math"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// IssuerPrefix is the company part of a CSE symbol ("COMB" for COMB.N0000 and COMB.X0000).
func IssuerPrefix(sym string) string {
	return strings.SplitN(strings.ToUpper(strings.TrimSpace(sym)), ".", 2)[0]
}

// IssuedShares estimates the shares in issue across every listed class of the issuer from
// market capitalisation / price of each class. It returns 0 when no class has a price.
func IssuedShares(stocks []cse.StockQuote, sym string) float64 {
	p := IssuerPrefix(sym)
	total := 0.0
	for _, st := range stocks {
		if IssuerPrefix(st.Symbol) != p || st.Price <= 0 || st.MarketCap <= 0 {
			continue
		}
		total += st.MarketCap / st.Price
	}
	return math.Round(total)
}

// QuoteRefFrom builds the sanity-check reference for a symbol: this class's price, and the
// whole company's market capitalisation and issued shares (all classes).
func QuoteRefFrom(stocks []cse.StockQuote, sym string) QuoteRef {
	q := QuoteRef{Shares: IssuedShares(stocks, sym)}
	p := IssuerPrefix(sym)
	for _, st := range stocks {
		if IssuerPrefix(st.Symbol) != p {
			continue
		}
		q.MarketCap += st.MarketCap
		if strings.EqualFold(st.Symbol, sym) {
			q.Price = st.Price
		}
	}
	return q
}
