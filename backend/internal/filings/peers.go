package filings

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// Valuation snapshot against the official-sector median (work item F4).

// PeerPoint is one stock's multiples for the sector medians.
type PeerPoint struct {
	Symbol string   `json:"symbol"`
	PE     *float64 `json:"pe,omitempty"`
	PB     *float64 `json:"pb,omitempty"`
	DY     *float64 `json:"dy,omitempty"`  // dividend yield %
	ROE    *float64 `json:"roe,omitempty"` // %
	EVEBIT *float64 `json:"evEbit,omitempty"`
}

// SnapshotMetric compares one multiple with the sector median.
type SnapshotMetric struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Unit       string   `json:"unit"`
	Value      *float64 `json:"value"`
	Median     *float64 `json:"median"`
	Peers      int      `json:"peers"`      // sector members with a value (including this stock)
	Percentile *float64 `json:"percentile"` // share of peers with a lower value, %
	VsMedian   *float64 `json:"vsMedianPct"`
	Position   string   `json:"position,omitempty"` // "below" | "near" | "above" the median
	Formula    string   `json:"formula"`
	Reason     string   `json:"reason,omitempty"`
}

// ValuationSnapshot is the F4 payload.
type ValuationSnapshot struct {
	Sector    string           `json:"sector"`
	SectorKey string           `json:"sectorKey"`
	Members   int              `json:"members"` // ordinary share lines in the sector
	Metrics   []SnapshotMetric `json:"metrics"`
	Basis     string           `json:"basis"`
}

var (
	sectorCodeRe  = regexp.MustCompile(`\(\s*\d+\s*\)|^\s*\d+\s*-\s*`)
	sectorPunctRe = regexp.MustCompile(`[^a-z ]+`)
	sectorSpaceRe = regexp.MustCompile(`\s+`)
)

var sectorAliases = map[string]string{
	"diversified financial":             "diversified financials",
	"diversified financial services":    "diversified financials",
	"healthcare equipment and services": "health care equipment and services",
	"multi line insurance":              "insurance",
	"property and casualty insurance":   "insurance",
}

// SectorKey normalises an official sector name so spelling variants group together
// ("FOOD BEVERAGE & TOBACCO", "Food, Beverage & Tobacco" → "food beverage and tobacco").
func SectorKey(sector string) string {
	s := strings.ToLower(sector)
	s = sectorCodeRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ReplaceAll(s, "-", " ")
	s = sectorPunctRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(sectorSpaceRe.ReplaceAllString(s, " "))
	if a, ok := sectorAliases[s]; ok {
		s = a
	}
	return s
}

// Median of a non-empty slice.
func Median(xs []float64) float64 {
	return median(xs)
}

// BuildSnapshot compares self with the medians of peers (which may include self).
func BuildSnapshot(self PeerPoint, peers []PeerPoint, sector string, members int) ValuationSnapshot {
	snap := ValuationSnapshot{Sector: sector, SectorKey: SectorKey(sector), Members: members,
		Basis: "medians over ordinary share lines in the same official CSE sector with a value; P/E and EV/EBIT over positive values only. " +
			"Each stock uses TTM EPS, NAV per share and ROE from its parsed filings and the dividend yield from CSE announcements"}
	type def struct {
		key, label, unit, formula string
		get                       func(PeerPoint) *float64
		positiveOnly              bool
	}
	defs := []def{
		{"pe", "P/E", "x", "price ÷ TTM EPS", func(p PeerPoint) *float64 { return p.PE }, true},
		{"pb", "P/B", "x", "price ÷ NAV per share", func(p PeerPoint) *float64 { return p.PB }, true},
		{"dy", "Dividend yield", "%", "TTM DPS ÷ price", func(p PeerPoint) *float64 { return p.DY }, false},
		{"roe", "ROE", "%", "TTM profit to owners ÷ average equity", func(p PeerPoint) *float64 { return p.ROE }, false},
		{"evEbit", "EV proxy / EBIT", "x", EVProxyFormula + " ÷ TTM operating profit", func(p PeerPoint) *float64 { return p.EVEBIT }, true},
	}
	for _, d := range defs {
		m := SnapshotMetric{Key: d.key, Label: d.label, Unit: d.unit, Formula: d.formula}
		var xs []float64
		for _, p := range peers {
			if v := d.get(p); v != nil && !math.IsNaN(*v) && (!d.positiveOnly || *v > 0) {
				xs = append(xs, *v)
			}
		}
		m.Peers = len(xs)
		if v := d.get(self); v != nil && (!d.positiveOnly || *v > 0) {
			x := *v
			m.Value = &x
		}
		if len(xs) >= 3 {
			md := round(median(xs), 2)
			m.Median = &md
		} else {
			m.Reason = "fewer than 3 sector peers with a value"
		}
		if m.Value != nil && len(xs) > 0 {
			sort.Float64s(xs)
			below := sort.SearchFloat64s(xs, *m.Value)
			pc := round(float64(below)/float64(len(xs))*100, 1)
			m.Percentile = &pc
		}
		if m.Value != nil && m.Median != nil && *m.Median != 0 {
			vs := round((*m.Value-*m.Median)/math.Abs(*m.Median)*100, 1)
			m.VsMedian = &vs
			switch {
			case vs < -10:
				m.Position = "below"
			case vs > 10:
				m.Position = "above"
			default:
				m.Position = "near"
			}
		}
		if m.Value == nil && m.Reason == "" {
			m.Reason = "not available for this stock"
		}
		snap.Metrics = append(snap.Metrics, m)
	}
	return snap
}
