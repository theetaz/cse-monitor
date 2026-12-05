package screener

import (
	"math"
	"sort"
	"strings"
)

// MinSectorSample is the fewest issuers with a value before a sector median is
// reported (and verdicts are given against it).
const MinSectorSample = 3

// Verdict thresholds: a multiple at or below CheapRatio × the sector median is
// "cheap", at or above HighRatio × the median is "high", otherwise "fair".
const (
	CheapRatio = 0.8
	HighRatio  = 1.25
)

// VerdictNote is shown wherever verdict chips appear.
const VerdictNote = "Relative valuation only: the stock's multiple against the median of its official CSE sector " +
	"(cheap ≤ 0.8× median, high ≥ 1.25× median). Not a recommendation or a fair-value estimate."

// Stat is a sector median with the number of issuers it was computed from.
type Stat struct {
	Median float64 `json:"median"`
	N      int     `json:"n"`
}

// SectorStats are medians over the issuers of one official CSE sector. Each issuer
// counts once (its voting ordinary line, else its largest ordinary line), so dual
// share classes do not double-weight a company. Nil means fewer than
// MinSectorSample issuers have the value.
type SectorStats struct {
	Sector     string `json:"sector"`
	Issuers    int    `json:"issuers"`
	PE         *Stat  `json:"pe,omitempty"`
	PB         *Stat  `json:"pb,omitempty"`
	DY         *Stat  `json:"dividendYield,omitempty"`
	ROE        *Stat  `json:"roe,omitempty"`
	Return1Y   *Stat  `json:"return1Y,omitempty"`
	EPSYoY     *Stat  `json:"epsYoyPct,omitempty"`
	PEPositive int    `json:"pePositive"` // issuers with a positive P/E (loss-makers have none)
}

// Verdict compares a stock's multiple with its sector median.
type Verdict struct {
	Label  string  `json:"label"` // cheap | fair | high
	Value  float64 `json:"value"`
	Median float64 `json:"median"`
	RelPct float64 `json:"relPct"` // (value / median − 1) × 100
	Peers  int     `json:"peers"`
	Sector string  `json:"sector"`
}

// MedianOf returns the median of vals (nil when fewer than min values).
func MedianOf(vals []float64, min int) *Stat {
	if len(vals) < min || len(vals) == 0 {
		return nil
	}
	c := append([]float64(nil), vals...)
	sort.Float64s(c)
	mid := len(c) / 2
	m := c[mid]
	if len(c)%2 == 0 {
		m = (c[mid-1] + c[mid]) / 2
	}
	return &Stat{Median: math.Round(m*100) / 100, N: len(c)}
}

// issuerLines picks one ordinary line per issuer among rows with an official sector.
func issuerLines(rows []Row) map[string]*Row {
	best := map[string]*Row{}
	for i := range rows {
		r := &rows[i]
		if !r.OfficialSector || r.Sector == "" || !ordinaryLine(r.Symbol) {
			continue
		}
		k := r.Issuer()
		cur, ok := best[k]
		if !ok || classRank(r.Symbol) < classRank(cur.Symbol) ||
			(classRank(r.Symbol) == classRank(cur.Symbol) && r.MarketCap > cur.MarketCap) {
			best[k] = r
		}
	}
	return best
}

// SectorMedians computes medians per official sector. Rows whose sector comes from
// the heuristic fallback are ignored.
func SectorMedians(rows []Row) map[string]SectorStats {
	type acc struct {
		issuers                     int
		pe, pb, dy, roe, r1y, epsYo []float64
	}
	by := map[string]*acc{}
	for _, r := range issuerLines(rows) {
		a := by[r.Sector]
		if a == nil {
			a = &acc{}
			by[r.Sector] = a
		}
		a.issuers++
		if r.PE != nil && *r.PE > 0 {
			a.pe = append(a.pe, *r.PE)
		}
		if r.PB != nil && *r.PB > 0 {
			a.pb = append(a.pb, *r.PB)
		}
		if r.DividendYield != nil {
			a.dy = append(a.dy, *r.DividendYield)
		}
		if r.ROE != nil {
			a.roe = append(a.roe, *r.ROE)
		}
		if r.Return1Y != nil {
			a.r1y = append(a.r1y, *r.Return1Y)
		}
		if r.EPSYoY != nil {
			a.epsYo = append(a.epsYo, *r.EPSYoY)
		}
	}
	out := make(map[string]SectorStats, len(by))
	for sec, a := range by {
		out[sec] = SectorStats{
			Sector: sec, Issuers: a.issuers, PEPositive: len(a.pe),
			PE: MedianOf(a.pe, MinSectorSample), PB: MedianOf(a.pb, MinSectorSample),
			DY: MedianOf(a.dy, MinSectorSample), ROE: MedianOf(a.roe, MinSectorSample),
			Return1Y: MedianOf(a.r1y, MinSectorSample), EPSYoY: MedianOf(a.epsYo, MinSectorSample),
		}
	}
	return out
}

// MultipleVerdict labels a valuation multiple (P/E, P/B) against its sector median:
// lower than the median is cheaper. It returns nil when either value is missing or
// not positive.
func MultipleVerdict(value *float64, st *Stat, sector string) *Verdict {
	if value == nil || st == nil || *value <= 0 || st.Median <= 0 {
		return nil
	}
	ratio := *value / st.Median
	v := &Verdict{Value: *value, Median: st.Median, Peers: st.N, Sector: sector,
		RelPct: math.Round((ratio-1)*1000) / 10}
	switch {
	case ratio <= CheapRatio:
		v.Label = "cheap"
	case ratio >= HighRatio:
		v.Label = "high"
	default:
		v.Label = "fair"
	}
	return v
}

// YieldVerdict labels a dividend yield against the sector median: a higher yield
// is the "cheap" side. Labels are "cheap" (≥ 1.25× median), "fair", "high"
// (≤ 0.8× median, i.e. richly priced relative to dividends).
func YieldVerdict(value *float64, st *Stat, sector string) *Verdict {
	if value == nil || st == nil || *value <= 0 || st.Median <= 0 {
		return nil
	}
	ratio := *value / st.Median
	v := &Verdict{Value: *value, Median: st.Median, Peers: st.N, Sector: sector,
		RelPct: math.Round((ratio-1)*1000) / 10}
	switch {
	case ratio >= HighRatio:
		v.Label = "cheap"
	case ratio <= CheapRatio:
		v.Label = "high"
	default:
		v.Label = "fair"
	}
	return v
}

// ApplyVerdicts sets P/E, P/B and DY verdicts on rows with an official sector.
func ApplyVerdicts(rows []Row, medians map[string]SectorStats) {
	for i := range rows {
		r := &rows[i]
		r.PEVerdict, r.PBVerdict, r.DYVerdict = nil, nil, nil
		if !r.OfficialSector || r.Sector == "" {
			continue
		}
		st, ok := medians[r.Sector]
		if !ok {
			continue
		}
		r.PEVerdict = MultipleVerdict(r.PE, st.PE, r.Sector)
		r.PBVerdict = MultipleVerdict(r.PB, st.PB, r.Sector)
		r.DYVerdict = YieldVerdict(r.DividendYield, st.DY, r.Sector)
	}
}

// SectorKey normalises a sector name for lookups.
func SectorKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
