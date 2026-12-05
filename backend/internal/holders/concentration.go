package holders

import (
	"math"
	"sort"
	"time"
)

// Market-level shareholder concentration history (O6): for each quarter, the share of each
// company's voting shares held by its top 5, 10 and 20 shareholders (from the parsed top-20
// tables), summarised across the market.

// ConcentrationRow is one holder line of a stored top-20 table.
type ConcentrationRow struct {
	Symbol string
	AsOf   time.Time
	Rank   int
	Pct    float64
}

// CompanyConcentration is one company's top-N totals at one snapshot.
type CompanyConcentration struct {
	Symbol string   `json:"symbol"`
	AsOf   string   `json:"asOf"`
	Top5   *float64 `json:"top5"`
	Top10  *float64 `json:"top10"`
	Top20  *float64 `json:"top20"`
	Ranks  int      `json:"ranks"`
	at     time.Time
}

// Dist summarises one statistic across companies.
type Dist struct {
	N      int      `json:"n"`
	Median *float64 `json:"median"`
	Mean   *float64 `json:"mean"`
	P25    *float64 `json:"p25"`
	P75    *float64 `json:"p75"`
	// CapWeighted weights companies by market capitalisation (today's caps; nil when none known).
	CapWeighted *float64 `json:"capWeighted"`
}

// QuarterConcentration is the market summary for one quarter.
type QuarterConcentration struct {
	Quarter    string `json:"quarter"` // 2026-Q3
	QuarterEnd string `json:"quarterEnd"`
	Companies  int    `json:"companies"`
	Top5       Dist   `json:"top5"`
	Top10      Dist   `json:"top10"`
	Top20      Dist   `json:"top20"`
	// HighlyConcentrated counts companies whose top 20 hold 90% or more (a low free float).
	HighlyConcentrated int  `json:"highlyConcentrated"`
	Thin               bool `json:"thin"` // fewer than ThinQuarter companies
}

// ConcentrationHistory is the payload of the market concentration history.
type ConcentrationHistory struct {
	Quarters []QuarterConcentration `json:"quarters"`
	Excluded int                    `json:"excluded"` // snapshots dropped because the top 20 sum above 100.5%
	Method   string                 `json:"method"`
}

// ThinQuarter is the company count below which a quarter is flagged as thin.
const ThinQuarter = 50

// ConcentrationMethod explains the history.
const ConcentrationMethod = "From the top-20 shareholder tables parsed out of interim filings (voting shares, rows " +
	"marked ok). Each company's latest table in a calendar quarter counts once. Top 5, 10 and 20 are the sums of " +
	"the holdings of ranks 1-5, 1-10 and 1-20; a total needs that many ranks in the table. Tables whose top 20 sum " +
	"above 100.5% are parse errors and are left out. Cap-weighted means use today's market capitalisation for " +
	"every quarter. Quarters with fewer than 50 companies are marked thin."

// BuildConcentrationHistory summarises rows by quarter. caps maps symbol to market cap.
func BuildConcentrationHistory(rows []ConcentrationRow, caps map[string]float64) ConcentrationHistory {
	type snapKey struct {
		sym string
		at  time.Time
	}
	snaps := map[snapKey][]ConcentrationRow{}
	for _, r := range rows {
		k := snapKey{r.Symbol, r.AsOf}
		snaps[k] = append(snaps[k], r)
	}
	// latest snapshot per symbol per quarter
	type qk struct{ sym, q string }
	latest := map[qk]CompanyConcentration{}
	out := ConcentrationHistory{Quarters: []QuarterConcentration{}, Method: ConcentrationMethod}
	for k, list := range snaps {
		c, ok := companyTotals(k.sym, k.at, list)
		if !ok {
			out.Excluded++
			continue
		}
		key := qk{k.sym, quarterLabel(k.at)}
		if prev, ok := latest[key]; !ok || c.at.After(prev.at) {
			latest[key] = c
		}
	}
	byQ := map[string][]CompanyConcentration{}
	for k, c := range latest {
		byQ[k.q] = append(byQ[k.q], c)
	}
	var qs []string
	for q := range byQ {
		qs = append(qs, q)
	}
	sort.Strings(qs)
	for _, q := range qs {
		list := byQ[q]
		qc := QuarterConcentration{Quarter: q, QuarterEnd: quarterEnd(q), Companies: len(list), Thin: len(list) < ThinQuarter}
		pick := func(f func(CompanyConcentration) *float64) Dist {
			var vals, ws, wv []float64
			for _, c := range list {
				if v := f(c); v != nil {
					vals = append(vals, *v)
					if cp := caps[c.Symbol]; cp > 0 {
						ws = append(ws, cp)
						wv = append(wv, *v)
					}
				}
			}
			return dist(vals, ws, wv)
		}
		qc.Top5 = pick(func(c CompanyConcentration) *float64 { return c.Top5 })
		qc.Top10 = pick(func(c CompanyConcentration) *float64 { return c.Top10 })
		qc.Top20 = pick(func(c CompanyConcentration) *float64 { return c.Top20 })
		for _, c := range list {
			if c.Top20 != nil && *c.Top20 >= 90 {
				qc.HighlyConcentrated++
			}
		}
		out.Quarters = append(out.Quarters, qc)
	}
	return out
}

func companyTotals(sym string, at time.Time, list []ConcentrationRow) (CompanyConcentration, bool) {
	byRank := map[int]float64{}
	for _, r := range list {
		if r.Rank >= 1 && r.Rank <= 20 {
			byRank[r.Rank] += r.Pct
		}
	}
	c := CompanyConcentration{Symbol: sym, AsOf: at.Format("2006-01-02"), at: at, Ranks: len(byRank)}
	sum := func(n int) *float64 {
		total := 0.0
		for i := 1; i <= n; i++ {
			v, ok := byRank[i]
			if !ok {
				return nil
			}
			total += v
		}
		r := math.Round(total*100) / 100
		return &r
	}
	c.Top5, c.Top10, c.Top20 = sum(5), sum(10), sum(20)
	all := 0.0
	for _, v := range byRank {
		all += v
	}
	if all > 100.5 {
		return c, false
	}
	return c, true
}

func dist(vals, weights, wvals []float64) Dist {
	d := Dist{N: len(vals)}
	if len(vals) == 0 {
		return d
	}
	sort.Float64s(vals)
	r := func(v float64) *float64 { x := math.Round(v*100) / 100; return &x }
	d.Median = r(quantile(vals, 0.5))
	d.P25 = r(quantile(vals, 0.25))
	d.P75 = r(quantile(vals, 0.75))
	var s float64
	for _, v := range vals {
		s += v
	}
	d.Mean = r(s / float64(len(vals)))
	var ws, wv float64
	for i, w := range weights {
		ws += w
		wv += w * wvals[i]
	}
	if ws > 0 {
		d.CapWeighted = r(wv / ws)
	}
	return d
}

// quantile interpolates linearly between closest ranks of sorted values.
func quantile(sorted []float64, p float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	frac := pos - float64(lo)
	return sorted[lo] + (sorted[hi]-sorted[lo])*frac
}

func quarterLabel(t time.Time) string {
	q := (int(t.Month())-1)/3 + 1
	return t.Format("2006") + "-Q" + string(rune('0'+q))
}

func quarterEnd(label string) string {
	if len(label) != 7 {
		return ""
	}
	ends := map[byte]string{'1': "03-31", '2': "06-30", '3': "09-30", '4': "12-31"}
	return label[:4] + "-" + ends[label[6]]
}
