// Package research holds the pure calculations behind the research views
// (roadmap 3.12 and 3.14): seasonality of stored daily closes, price reaction
// around filings and dividend notices, sector fundamental regimes, factor
// sensitivities and the scenario engine, and the registered-office gazetteer.
//
// Nothing here touches the network or the database: internal/store assembles
// the inputs, so the TUI and the MCP server can reuse the same code.
package research

import (
	"math"
	"sort"
	"time"
)

// Point is one dated value (date as YYYY-MM-DD). Series are ascending.
type Point struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// CorporateActionGuard is the largest one-session move kept as a return.
// CSE stocks are limited by circuit breakers, so a larger gap between two
// stored closes is almost always a split, consolidation, rights or bonus
// adjustment that the raw candles do not carry. Such a session counts as 0%.
const CorporateActionGuard = 0.35

// DailyReturn is one session's simple return.
type DailyReturn struct {
	Date string
	R    float64
}

// Index turns closes into a return index starting at 1. Dividends (LKR per
// share, keyed by ex-dividend date) are added back on their ex-date so a
// stock's index is a total-return index. When guard is set, sessions that move
// more than CorporateActionGuard are treated as unchanged. Non-positive closes
// are skipped.
func Index(closes []Point, dividends map[string]float64, guard bool) []Point {
	out := make([]Point, 0, len(closes))
	level, prev := 1.0, 0.0
	for _, c := range closes {
		if c.Value <= 0 || math.IsNaN(c.Value) {
			continue
		}
		if prev > 0 {
			r := (c.Value+dividends[c.Date])/prev - 1
			if guard && math.Abs(r) > CorporateActionGuard {
				r = 0
			}
			level *= 1 + r
		}
		prev = c.Value
		out = append(out, Point{Date: c.Date, Value: level})
	}
	return out
}

// Returns lists consecutive-observation returns of a series.
func Returns(series []Point) []DailyReturn {
	if len(series) < 2 {
		return nil
	}
	out := make([]DailyReturn, 0, len(series)-1)
	for i := 1; i < len(series); i++ {
		if series[i-1].Value <= 0 {
			continue
		}
		out = append(out, DailyReturn{Date: series[i].Date, R: series[i].Value/series[i-1].Value - 1})
	}
	return out
}

// OnCalendar samples a series on the given session dates, carrying the last
// known value forward (a stock that did not trade keeps its last close).
// Dates before the first observation are dropped.
func OnCalendar(series []Point, dates []string) []Point {
	out := make([]Point, 0, len(dates))
	j := -1
	for _, d := range dates {
		for j+1 < len(series) && series[j+1].Date <= d {
			j++
		}
		if j < 0 {
			continue
		}
		out = append(out, Point{Date: d, Value: series[j].Value})
	}
	return out
}

// WeekKey is the ISO year-week of a date ("2026-W05"), or "" when the date
// does not parse.
func WeekKey(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	y, w := t.ISOWeek()
	return isoWeek(y, w)
}

func isoWeek(y, w int) string {
	b := []byte("0000-W00")
	b[0], b[1], b[2], b[3] = byte('0'+y/1000%10), byte('0'+y/100%10), byte('0'+y/10%10), byte('0'+y%10)
	b[6], b[7] = byte('0'+w/10), byte('0'+w%10)
	return string(b)
}

// nextWeek returns the ISO week key that follows key.
func nextWeek(key string) string {
	t, ok := weekMonday(key)
	if !ok {
		return ""
	}
	y, w := t.AddDate(0, 0, 7).ISOWeek()
	return isoWeek(y, w)
}

func weekMonday(key string) (time.Time, bool) {
	if len(key) != 8 {
		return time.Time{}, false
	}
	y := int(key[0]-'0')*1000 + int(key[1]-'0')*100 + int(key[2]-'0')*10 + int(key[3]-'0')
	w := int(key[6]-'0')*10 + int(key[7]-'0')
	// January 4th is always in ISO week 1.
	jan4 := time.Date(y, 1, 4, 0, 0, 0, 0, time.UTC)
	wd := int(jan4.Weekday())
	if wd == 0 {
		wd = 7
	}
	mon := jan4.AddDate(0, 0, 1-wd+(w-1)*7)
	return mon, true
}

// WeeklyReturns compounds a series into ISO-week returns: the last value of a
// week against the last value of the previous week. Weeks whose previous week
// has no observation are skipped, so gaps never produce multi-week returns.
func WeeklyReturns(series []Point) map[string]float64 {
	last := map[string]float64{}
	var keys []string
	for _, p := range series {
		k := WeekKey(p.Date)
		if k == "" || p.Value <= 0 {
			continue
		}
		if _, ok := last[k]; !ok {
			keys = append(keys, k)
		}
		last[k] = p.Value
	}
	sort.Strings(keys)
	out := make(map[string]float64, len(keys))
	for i := 1; i < len(keys); i++ {
		if nextWeek(keys[i-1]) != keys[i] {
			continue
		}
		out[keys[i]] = last[keys[i]]/last[keys[i-1]] - 1
	}
	return out
}

// Align pairs two keyed return sets on their common keys (sorted).
func Align(y, x map[string]float64) (ys, xs []float64, keys []string) {
	for k := range y {
		if _, ok := x[k]; ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	ys = make([]float64, len(keys))
	xs = make([]float64, len(keys))
	for i, k := range keys {
		ys[i], xs[i] = y[k], x[k]
	}
	return ys, xs, keys
}

// Regression is an ordinary least-squares fit y = a + b·x.
type Regression struct {
	Beta  float64
	Alpha float64
	SE    float64 // standard error of Beta
	R2    float64
	N     int
}

// TStat is Beta ÷ SE (0 when SE is 0).
func (r Regression) TStat() float64 {
	if r.SE == 0 {
		return 0
	}
	return r.Beta / r.SE
}

// OLS fits y on x. ok is false with fewer than three pairs or no variance in x.
func OLS(y, x []float64) (Regression, bool) {
	n := len(y)
	if n != len(x) || n < 3 {
		return Regression{N: n}, false
	}
	var mx, my float64
	for i := range x {
		mx += x[i]
		my += y[i]
	}
	mx /= float64(n)
	my /= float64(n)
	var sxx, sxy, syy float64
	for i := range x {
		dx, dy := x[i]-mx, y[i]-my
		sxx += dx * dx
		sxy += dx * dy
		syy += dy * dy
	}
	if sxx == 0 {
		return Regression{N: n}, false
	}
	b := sxy / sxx
	a := my - b*mx
	var sse float64
	for i := range x {
		e := y[i] - a - b*x[i]
		sse += e * e
	}
	reg := Regression{Beta: b, Alpha: a, N: n}
	if n > 2 {
		reg.SE = math.Sqrt(sse / float64(n-2) / sxx)
	}
	if syy > 0 {
		reg.R2 = 1 - sse/syy
	}
	return reg, true
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	m := len(c) / 2
	if len(c)%2 == 1 {
		return c[m]
	}
	return (c[m-1] + c[m]) / 2
}

// stdev is the sample standard deviation.
func stdev(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	m := mean(v)
	s := 0.0
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)-1))
}

func round(v float64, dp int) float64 {
	p := math.Pow(10, float64(dp))
	return math.Round(v*p) / p
}

func ptr(v float64) *float64 { return &v }

// pct converts a fraction to a rounded percentage pointer.
func pct(v float64) *float64 { return ptr(round(v*100, 2)) }
