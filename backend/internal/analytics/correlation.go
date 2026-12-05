package analytics

import (
	"math"
	"sort"
)

// CorrelationMatrix holds pairwise correlations of daily returns.
type CorrelationMatrix struct {
	Symbols []string     `json:"symbols"`
	Values  [][]*float64 `json:"values"`  // nil where the overlap is too short
	Overlap [][]int      `json:"overlap"` // shared return days per pair
	// Returns is the number of usable one-session returns per symbol.
	Returns    []int  `json:"returns"`
	MinOverlap int    `json:"minOverlap"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
}

// sessionReturns returns one-session close-to-close returns by date. A return
// is kept only when the stock also traded in the previous market session, so a
// return never silently spans days the stock did not trade.
func sessionReturns(closes map[string]float64, prevSession map[string]string) map[string]float64 {
	out := map[string]float64{}
	for d, c := range closes {
		p, ok := prevSession[d]
		if !ok {
			continue
		}
		pc, ok := closes[p]
		if !ok || pc <= 0 || c <= 0 {
			continue
		}
		out[d] = c/pc - 1
	}
	return out
}

// Correlations computes the Pearson correlation of one-session returns for
// every pair of symbols. sessions is the market's trading calendar in
// ascending order (for example every date with an ASPI close); when empty the
// union of the stocks' dates is used. Pairs with fewer than minOverlap shared
// returns get nil.
func Correlations(symbols []string, closes map[string]map[string]float64, sessions []string, minOverlap int) CorrelationMatrix {
	if minOverlap < 2 {
		minOverlap = 20
	}
	if len(sessions) == 0 {
		set := map[string]bool{}
		for _, m := range closes {
			for d := range m {
				set[d] = true
			}
		}
		for d := range set {
			sessions = append(sessions, d)
		}
		sort.Strings(sessions)
	}
	prev := make(map[string]string, len(sessions))
	for i := 1; i < len(sessions); i++ {
		prev[sessions[i]] = sessions[i-1]
	}
	n := len(symbols)
	res := CorrelationMatrix{Symbols: symbols, Values: make([][]*float64, n), Overlap: make([][]int, n), Returns: make([]int, n), MinOverlap: minOverlap}
	rets := make([]map[string]float64, n)
	for i, s := range symbols {
		rets[i] = sessionReturns(closes[s], prev)
		res.Returns[i] = len(rets[i])
		res.Values[i] = make([]*float64, n)
		res.Overlap[i] = make([]int, n)
	}
	if len(sessions) > 0 {
		res.From, res.To = sessions[0], sessions[len(sessions)-1]
	}
	for i := 0; i < n; i++ {
		for j := i; j < n; j++ {
			var a, b []float64
			for d, ra := range rets[i] {
				if rb, ok := rets[j][d]; ok {
					a = append(a, ra)
					b = append(b, rb)
				}
			}
			res.Overlap[i][j], res.Overlap[j][i] = len(a), len(a)
			if len(a) < minOverlap {
				continue
			}
			if v, ok := pearson(a, b); ok {
				v = math.Round(v*1000) / 1000
				res.Values[i][j], res.Values[j][i] = &v, &v
			}
		}
	}
	return res
}

func pearson(a, b []float64) (float64, bool) {
	if len(a) != len(b) || len(a) < 2 {
		return 0, false
	}
	ma, mb := 0.0, 0.0
	for i := range a {
		ma += a[i]
		mb += b[i]
	}
	ma /= float64(len(a))
	mb /= float64(len(b))
	var c, va, vb float64
	for i := range a {
		c += (a[i] - ma) * (b[i] - mb)
		va += (a[i] - ma) * (a[i] - ma)
		vb += (b[i] - mb) * (b[i] - mb)
	}
	if va <= 0 || vb <= 0 {
		return 0, false
	}
	return c / math.Sqrt(va*vb), true
}
