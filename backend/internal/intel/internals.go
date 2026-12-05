package intel

import (
	"math"
	"sort"
	"time"
)

// SeriesPoint is one dated close of an index or a derived series.
type SeriesPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// RealisedVolPct is the annualised standard deviation of daily log returns
// over the last `window` returns, in percent (×√252). Nil when there are
// fewer than window+1 closes.
func RealisedVolPct(closes []float64, window int) *float64 {
	if window < 2 || len(closes) < window+1 {
		return nil
	}
	tail := closes[len(closes)-window-1:]
	rets := make([]float64, 0, window)
	for i := 1; i < len(tail); i++ {
		if tail[i-1] <= 0 || tail[i] <= 0 {
			return nil
		}
		rets = append(rets, math.Log(tail[i]/tail[i-1]))
	}
	mean := 0.0
	for _, r := range rets {
		mean += r
	}
	mean /= float64(len(rets))
	ss := 0.0
	for _, r := range rets {
		ss += (r - mean) * (r - mean)
	}
	sd := math.Sqrt(ss / float64(len(rets)-1))
	v := round2(sd * math.Sqrt(252) * 100)
	return &v
}

// ReturnPct is the percentage change from `back` points before the last
// point to the last point, or nil.
func ReturnPct(closes []float64, back int) *float64 {
	if back <= 0 || len(closes) <= back {
		return nil
	}
	a, b := closes[len(closes)-1-back], closes[len(closes)-1]
	if a <= 0 {
		return nil
	}
	v := round2((b/a - 1) * 100)
	return &v
}

// ReturnSincePct is the percentage change from the close one calendar period
// (years, months, days) before the last point to the last point. The base is
// the last close on or before that date; when the series starts up to
// graceDays after it, the first close is used. It returns the change and the
// base date, or nil.
func ReturnSincePct(pts []SeriesPoint, years, months, days, graceDays int) (*float64, string) {
	if len(pts) < 2 {
		return nil, ""
	}
	last, err := time.Parse("2006-01-02", pts[len(pts)-1].Date)
	if err != nil {
		return nil, ""
	}
	target := last.AddDate(-years, -months, -days).Format("2006-01-02")
	grace := last.AddDate(-years, -months, -days+graceDays).Format("2006-01-02")
	k := sort.Search(len(pts), func(i int) bool { return pts[i].Date > target }) - 1
	if k < 0 {
		if pts[0].Date > grace {
			return nil, ""
		}
		k = 0
	}
	a, b := pts[k].Value, pts[len(pts)-1].Value
	if a <= 0 || k == len(pts)-1 {
		return nil, ""
	}
	v := round2((b/a - 1) * 100)
	return &v, pts[k].Date
}

// Values returns the values of a series.
func Values(pts []SeriesPoint) []float64 {
	out := make([]float64, len(pts))
	for i, p := range pts {
		out[i] = p.Value
	}
	return out
}

// Rotation quadrants (a simplified relative-rotation reading).
const (
	QuadLeading   = "leading"   // outperforming ASPI over 3 months and gaining
	QuadWeakening = "weakening" // outperforming but losing relative momentum
	QuadLagging   = "lagging"   // underperforming and still losing
	QuadImproving = "improving" // underperforming but gaining
)

// SectorRotation is one sector index measured against ASPI.
type SectorRotation struct {
	Code       string   `json:"code"`
	Sector     string   `json:"sector"`
	AsOf       string   `json:"asOf"`
	Return1W   *float64 `json:"return1W"`
	Return1M   *float64 `json:"return1M"`
	Return3M   *float64 `json:"return3M"`
	RS1M       *float64 `json:"rs1M"`       // sector 1M return minus ASPI 1M return (pp)
	RS3M       *float64 `json:"rs3M"`       // sector 3M return minus ASPI 3M return (pp)
	RSMomentum *float64 `json:"rsMomentum"` // change in RS1M over the last 5 sessions (pp)
	Quadrant   string   `json:"quadrant,omitempty"`
	Vol20D     *float64 `json:"vol20d"` // annualised realised volatility, %
	Vol60D     *float64 `json:"vol60d"`
}

// Sessions per period used for index returns.
const (
	Sessions1W = 5
	Sessions1M = 21
	Sessions3M = 63
	Sessions1Y = 240 // CSE trades about 240 sessions a year
)

// ComputeRotation measures a sector index against ASPI. Both series must be
// ascending daily closes; they are aligned on dates.
func ComputeRotation(code, name string, sector, aspi []SeriesPoint) SectorRotation {
	r := SectorRotation{Code: code, Sector: name}
	if len(sector) == 0 {
		return r
	}
	sc, ac := alignCloses(sector, aspi)
	r.AsOf = sector[len(sector)-1].Date
	r.Return1W = ReturnPct(sc, Sessions1W)
	r.Return1M = ReturnPct(sc, Sessions1M)
	r.Return3M = ReturnPct(sc, Sessions3M)
	r.Vol20D = RealisedVolPct(sc, 20)
	r.Vol60D = RealisedVolPct(sc, 60)
	rel := func(s, a []float64, back int) *float64 {
		x, y := ReturnPct(s, back), ReturnPct(a, back)
		if x == nil || y == nil {
			return nil
		}
		v := round2(*x - *y)
		return &v
	}
	r.RS1M = rel(sc, ac, Sessions1M)
	r.RS3M = rel(sc, ac, Sessions3M)
	if len(sc) > Sessions1W {
		prev := rel(sc[:len(sc)-Sessions1W], ac[:len(ac)-Sessions1W], Sessions1M)
		if prev != nil && r.RS1M != nil {
			v := round2(*r.RS1M - *prev)
			r.RSMomentum = &v
		}
	}
	if r.RS3M != nil && r.RSMomentum != nil {
		switch {
		case *r.RS3M >= 0 && *r.RSMomentum >= 0:
			r.Quadrant = QuadLeading
		case *r.RS3M >= 0:
			r.Quadrant = QuadWeakening
		case *r.RSMomentum <= 0:
			r.Quadrant = QuadLagging
		default:
			r.Quadrant = QuadImproving
		}
	}
	return r
}

// alignCloses keeps the dates both series share.
func alignCloses(a, b []SeriesPoint) ([]float64, []float64) {
	bm := make(map[string]float64, len(b))
	for _, p := range b {
		bm[p.Date] = p.Value
	}
	var x, y []float64
	for _, p := range a {
		if v, ok := bm[p.Date]; ok {
			x = append(x, p.Value)
			y = append(y, v)
		}
	}
	return x, y
}

// Concentration describes how turnover is spread across stocks.
type Concentration struct {
	Date       string   `json:"date"`
	Total      float64  `json:"total"`
	Traded     int      `json:"traded"`
	Top5Pct    *float64 `json:"top5Pct"`
	Top10Pct   *float64 `json:"top10Pct"`
	HHI        *float64 `json:"hhi"` // Herfindahl-Hirschman index of turnover shares (0-10,000)
	TopSymbols []string `json:"topSymbols,omitempty"`
}

// TurnoverConcentration computes top-N shares and the HHI of per-stock
// turnover for one session.
func TurnoverConcentration(date string, bySymbol map[string]float64) Concentration {
	c := Concentration{Date: date}
	type kv struct {
		s string
		v float64
	}
	var list []kv
	for s, v := range bySymbol {
		if v > 0 {
			list = append(list, kv{s, v})
			c.Total += v
		}
	}
	c.Traded = len(list)
	if c.Total <= 0 {
		return c
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].s < list[j].s
	})
	sum := func(n int) *float64 {
		t := 0.0
		for i := 0; i < n && i < len(list); i++ {
			t += list[i].v
		}
		v := round1(100 * t / c.Total)
		return &v
	}
	c.Top5Pct, c.Top10Pct = sum(5), sum(10)
	h := 0.0
	for _, it := range list {
		sh := 100 * it.v / c.Total
		h += sh * sh
	}
	hv := math.Round(h)
	c.HHI = &hv
	for i := 0; i < 5 && i < len(list); i++ {
		c.TopSymbols = append(c.TopSymbols, list[i].s)
	}
	return c
}

// PriceImpactPerMn is a stock's median absolute daily price move per
// LKR 1 million traded (an Amihud-style illiquidity measure, in percent),
// over its last `window` traded sessions. Nil without enough bars.
func PriceImpactPerMn(bars []Bar, window int) *float64 {
	if len(bars) < 3 {
		return nil
	}
	var vals []float64
	for i := len(bars) - 1; i >= 1 && len(vals) < window; i-- {
		b, p := bars[i], bars[i-1]
		if b.Turnover <= 0 || p.Close <= 0 {
			continue
		}
		vals = append(vals, math.Abs(b.Close/p.Close-1)*100/(b.Turnover/1e6))
	}
	if len(vals) < 5 {
		return nil
	}
	m := median(vals)
	v := math.Round(m*10000) / 10000
	return &v
}

func median(vals []float64) float64 {
	c := append([]float64(nil), vals...)
	sort.Float64s(c)
	n := len(c)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

// MedianOf returns the median of vals rounded to 4 decimals, or nil.
func MedianOf(vals []float64) *float64 {
	if len(vals) == 0 {
		return nil
	}
	v := math.Round(median(vals)*10000) / 10000
	return &v
}

// PercentileRank is the share (0-100) of history values at or below v.
func PercentileRank(history []float64, v float64) *float64 {
	if len(history) < 20 {
		return nil
	}
	n := 0
	for _, h := range history {
		if h <= v {
			n++
		}
	}
	r := round1(100 * float64(n) / float64(len(history)))
	return &r
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
