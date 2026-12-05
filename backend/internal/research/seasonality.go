package research

import (
	"math"
	"sort"
	"time"
)

// Minimum observations before an average is shown. Below these the statistic
// is returned as null with the count, so a one-year sample never presents a
// single month as a "seasonal" average.
const (
	MinMonthOfYearObs = 3  // years with that calendar month
	MinWeekdayObs     = 20 // sessions on that weekday
)

// MonthCell is one month's return in the heatmap.
type MonthCell struct {
	Year   int      `json:"year"`
	Month  int      `json:"month"`  // 1–12
	Return *float64 `json:"return"` // per cent; nil for a partial first month
	// Partial is true when the series starts inside the month, so there is no
	// prior month-end close to measure from.
	Partial bool   `json:"partial,omitempty"`
	From    string `json:"from,omitempty"` // base close date
	To      string `json:"to,omitempty"`   // last close date in the month
}

// BucketStat summarises returns that share a calendar month or a weekday.
type BucketStat struct {
	Key         int      `json:"key"` // month 1–12 or weekday 1 (Mon)–5 (Fri)
	Label       string   `json:"label"`
	N           int      `json:"n"`
	Mean        *float64 `json:"mean"`   // per cent; nil below the minimum count
	Median      *float64 `json:"median"` // per cent; nil below the minimum count
	PositivePct *float64 `json:"positivePct"`
	TStat       *float64 `json:"tStat"` // mean ÷ standard error; nil below the minimum count
	Hidden      bool     `json:"hidden,omitempty"`
}

// Seasonality is the seasonality view of one series.
type Seasonality struct {
	Months        []MonthCell  `json:"months"`
	MonthOfYear   []BucketStat `json:"monthOfYear"`
	Weekday       []BucketStat `json:"weekday"`
	From          string       `json:"from,omitempty"`
	To            string       `json:"to,omitempty"`
	Sessions      int          `json:"sessions"`
	FullMonths    int          `json:"fullMonths"`
	Years         float64      `json:"years"` // sample length in years
	MinMonthObs   int          `json:"minMonthObs"`
	MinWeekdayObs int          `json:"minWeekdayObs"`
}

var monthNames = [...]string{"", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
var weekdayNames = [...]string{"", "Mon", "Tue", "Wed", "Thu", "Fri"}

// ComputeSeasonality builds the monthly-returns heatmap and the month-of-year
// and weekday averages from a return index (see Index) sampled on sessions.
func ComputeSeasonality(series []Point) Seasonality {
	out := Seasonality{MinMonthObs: MinMonthOfYearObs, MinWeekdayObs: MinWeekdayObs, Months: []MonthCell{}}
	if len(series) == 0 {
		out.MonthOfYear = bucketStats(map[int][]float64{}, 12, monthNames[:], MinMonthOfYearObs)
		out.Weekday = bucketStats(map[int][]float64{}, 5, weekdayNames[:], MinWeekdayObs)
		return out
	}
	out.From, out.To, out.Sessions = series[0].Date, series[len(series)-1].Date, len(series)
	if a, err := time.Parse("2006-01-02", out.From); err == nil {
		if b, err := time.Parse("2006-01-02", out.To); err == nil {
			out.Years = round(b.Sub(a).Hours()/24/365.25, 2)
		}
	}

	// Month-end closes in order.
	type monthEnd struct {
		y, m int
		date string
		v    float64
	}
	var ends []monthEnd
	for _, p := range series {
		t, err := time.Parse("2006-01-02", p.Date)
		if err != nil {
			continue
		}
		y, m := t.Year(), int(t.Month())
		if n := len(ends); n > 0 && ends[n-1].y == y && ends[n-1].m == m {
			ends[n-1].date, ends[n-1].v = p.Date, p.Value
			continue
		}
		ends = append(ends, monthEnd{y: y, m: m, date: p.Date, v: p.Value})
	}
	byMonth := map[int][]float64{}
	for i, e := range ends {
		cell := MonthCell{Year: e.y, Month: e.m, To: e.date}
		prev := -1
		if i > 0 {
			p := ends[i-1]
			if (p.y == e.y && p.m == e.m-1) || (p.y == e.y-1 && p.m == 12 && e.m == 1) {
				prev = i - 1
			}
		}
		if prev < 0 || ends[prev].v <= 0 {
			cell.Partial = true
		} else {
			r := e.v/ends[prev].v - 1
			cell.Return, cell.From = pct(r), ends[prev].date
			byMonth[e.m] = append(byMonth[e.m], r)
			out.FullMonths++
		}
		out.Months = append(out.Months, cell)
	}
	out.MonthOfYear = bucketStats(byMonth, 12, monthNames[:], MinMonthOfYearObs)

	byDay := map[int][]float64{}
	for _, r := range Returns(series) {
		t, err := time.Parse("2006-01-02", r.Date)
		if err != nil {
			continue
		}
		wd := int(t.Weekday())
		if wd >= 1 && wd <= 5 {
			byDay[wd] = append(byDay[wd], r.R)
		}
	}
	out.Weekday = bucketStats(byDay, 5, weekdayNames[:], MinWeekdayObs)
	return out
}

func bucketStats(by map[int][]float64, n int, labels []string, min int) []BucketStat {
	out := make([]BucketStat, 0, n)
	for k := 1; k <= n; k++ {
		v := by[k]
		b := BucketStat{Key: k, Label: labels[k], N: len(v)}
		if len(v) < min {
			b.Hidden = true
		} else {
			b.Mean, b.Median = pct(mean(v)), pct(median(v))
			pos := 0
			for _, x := range v {
				if x > 0 {
					pos++
				}
			}
			b.PositivePct = ptr(round(float64(pos)/float64(len(v))*100, 1))
			if sd := stdev(v); sd > 0 {
				b.TStat = ptr(round(mean(v)/(sd/math.Sqrt(float64(len(v)))), 2))
			}
		}
		out = append(out, b)
	}
	return out
}

// SortedDates returns the union of dates across series, ascending.
func SortedDates(series ...[]Point) []string {
	set := map[string]bool{}
	for _, s := range series {
		for _, p := range s {
			set[p.Date] = true
		}
	}
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
