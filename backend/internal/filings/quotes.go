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

// OrdinaryClass reports whether a share class code (security master, else the symbol suffix)
// is an ordinary share line (voting N or non-voting X) whose price can be compared with
// per-share earnings and net assets. Rights (R), warrants (W), preference shares (P), fund
// units (U) and debt (D) lines are not.
func OrdinaryClass(class, sym string) bool {
	if class == "" {
		class = cse.ParseShareClass(sym).Code
		if class == "" && !strings.Contains(sym, ".") {
			return true // bare company code
		}
	}
	return class == "N" || class == "X"
}

// IssuedShares estimates the ordinary shares in issue across the issuer's voting and non-voting
// lines from market capitalisation / price of each line (rights, warrants and preference lines
// are excluded). It returns 0 when no ordinary line has a price.
func IssuedShares(stocks []cse.StockQuote, sym string) float64 {
	p := IssuerPrefix(sym)
	total := 0.0
	for _, st := range stocks {
		if IssuerPrefix(st.Symbol) != p || st.Price <= 0 || st.MarketCap <= 0 || !OrdinaryClass(st.ShareClass, st.Symbol) {
			continue
		}
		total += st.MarketCap / st.Price
	}
	return math.Round(total)
}

// QuoteRefFrom builds the sanity-check reference for a symbol: this class's price (the voting
// line's price when the symbol is a rights, warrant or other non-ordinary line), and the whole
// company's market capitalisation and issued shares over its ordinary classes.
func QuoteRefFrom(stocks []cse.StockQuote, sym string) QuoteRef {
	q := QuoteRef{Shares: IssuedShares(stocks, sym)}
	p := IssuerPrefix(sym)
	ordinary := true
	var ordinaryPrice float64
	for _, st := range stocks {
		if IssuerPrefix(st.Symbol) != p {
			continue
		}
		isOrd := OrdinaryClass(st.ShareClass, st.Symbol)
		if strings.EqualFold(st.Symbol, sym) {
			q.Price, ordinary = st.Price, isOrd
		}
		if !isOrd {
			continue
		}
		if ordinaryPrice == 0 || cse.ParseShareClass(st.Symbol).Code == "N" {
			ordinaryPrice = st.Price
		}
		q.MarketCap += st.MarketCap
	}
	if !ordinary {
		q.Price = ordinaryPrice
	}
	return q
}

// SharesInIssueByIssuer sums the security master's shares in issue over each issuer's active
// voting and non-voting lines, keyed by issuer prefix. Issuers where any such line lacks the
// figure are left out (callers fall back to IssuedShares). The security master also covers lines
// that did not trade today and are therefore missing from the market-cap / price estimate.
func SharesInIssueByIssuer(secs []cse.Security) map[string]float64 {
	out := map[string]float64{}
	incomplete := map[string]bool{}
	for _, s := range secs {
		if !s.IsEquity() || (s.ListingStatus != "" && s.ListingStatus != cse.ListingActive) {
			continue
		}
		p := IssuerPrefix(s.Symbol)
		if s.SharesInIssue == nil || *s.SharesInIssue <= 0 {
			incomplete[p] = true
			continue
		}
		out[p] += float64(*s.SharesInIssue)
	}
	for p := range incomplete {
		delete(out, p)
	}
	return out
}
