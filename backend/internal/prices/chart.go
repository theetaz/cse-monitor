package prices

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// Bar intervals.
const (
	IntervalDaily   = "D"
	IntervalWeekly  = "W"
	IntervalMonthly = "M"
)

// NormalizeInterval maps user input to D, W or M.
func NormalizeInterval(raw string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "D", "1D", "DAY", "DAILY":
		return IntervalDaily, nil
	case "W", "1W", "WEEK", "WEEKLY":
		return IntervalWeekly, nil
	case "M", "1M", "MONTH", "MONTHLY":
		return IntervalMonthly, nil
	}
	return "", fmt.Errorf("interval must be D, W or M")
}

// Ranges are the selectable chart ranges, shortest first.
var Ranges = []string{"1M", "3M", "6M", "YTD", "1Y", "2Y", "3Y", "5Y", "MAX"}

// NormalizeRange validates a range id (default 1Y).
func NormalizeRange(raw string) (string, error) {
	r := strings.ToUpper(strings.TrimSpace(raw))
	if r == "" {
		return "1Y", nil
	}
	if r == "ALL" {
		return "MAX", nil
	}
	for _, x := range Ranges {
		if x == r {
			return r, nil
		}
	}
	return "", fmt.Errorf("range must be one of %s", strings.Join(Ranges, ", "))
}

// RangeStart returns the first date (inclusive) of a range ending on last, or
// "" for MAX.
func RangeStart(rng string, last time.Time) string {
	var from time.Time
	switch rng {
	case "1M":
		from = last.AddDate(0, -1, 0)
	case "3M":
		from = last.AddDate(0, -3, 0)
	case "6M":
		from = last.AddDate(0, -6, 0)
	case "YTD":
		from = time.Date(last.Year(), 1, 1, 0, 0, 0, 0, last.Location())
	case "1Y":
		from = last.AddDate(-1, 0, 0)
	case "2Y":
		from = last.AddDate(-2, 0, 0)
	case "3Y":
		from = last.AddDate(-3, 0, 0)
	case "5Y":
		from = last.AddDate(-5, 0, 0)
	default:
		return ""
	}
	return from.Format("2006-01-02")
}

// BarsFromPoints converts stored daily points (oldest first) to engine bars.
// A missing or non-positive high/low falls back to the close.
func BarsFromPoints(pts []cse.ChartPoint) []ta.Bar {
	out := make([]ta.Bar, 0, len(pts))
	for _, p := range pts {
		if p.Price <= 0 || len(p.Date) < 10 {
			continue
		}
		b := ta.Bar{Time: p.Date[:10], Close: p.Price, High: p.High, Low: p.Low, Volume: float64(p.Volume)}
		if b.High <= 0 {
			b.High = p.Price
		}
		if b.Low <= 0 {
			b.Low = p.Price
		}
		if p.Open > 0 {
			b.Open, b.HasOpen = p.Open, true
			b.High = math.Max(b.High, p.Open)
			b.Low = math.Min(b.Low, p.Open)
		}
		b.High = math.Max(b.High, b.Close)
		b.Low = math.Min(b.Low, b.Close)
		out = append(out, b)
	}
	return out
}

// periodKey groups a date into its ISO week (Monday start) or month.
func periodKey(date, interval string) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	switch interval {
	case IntervalWeekly:
		y, w := d.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case IntervalMonthly:
		return d.Format("2006-01")
	}
	return date
}

// Aggregate rolls daily bars into weekly (ISO week) or monthly bars. Each bar
// is stamped with the first trading date of its period. The open is the first
// day's open and is kept only when that day has a real open; high and low are
// the extremes, close the last close and volume the sum.
func Aggregate(daily []ta.Bar, interval string) []ta.Bar {
	if interval == IntervalDaily || interval == "" {
		return daily
	}
	var out []ta.Bar
	curKey := ""
	for _, b := range daily {
		k := periodKey(b.Time, interval)
		if k != curKey || len(out) == 0 {
			out = append(out, b)
			curKey = k
			continue
		}
		agg := &out[len(out)-1]
		agg.High = math.Max(agg.High, b.High)
		agg.Low = math.Min(agg.Low, b.Low)
		agg.Close = b.Close
		agg.Volume += b.Volume
	}
	return out
}

// FutureTimes returns n bar times after last for plotting leading lines:
// trading days for D (CSE calendar), the Monday of following weeks for W,
// and the first of following months for M.
func FutureTimes(last, interval string, n int, cal *marketcal.Calendar) []string {
	d, err := time.ParseInLocation("2006-01-02", last, marketcal.Colombo)
	if err != nil || n <= 0 {
		return nil
	}
	out := make([]string, 0, n)
	switch interval {
	case IntervalWeekly:
		// Monday of the week after last.
		wd := int(d.Weekday()+6) % 7
		d = d.AddDate(0, 0, -wd)
		for i := 0; i < n; i++ {
			d = d.AddDate(0, 0, 7)
			out = append(out, d.Format("2006-01-02"))
		}
	case IntervalMonthly:
		d = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, d.Location())
		for i := 0; i < n; i++ {
			d = d.AddDate(0, 1, 0)
			out = append(out, d.Format("2006-01-02"))
		}
	default:
		for len(out) < n {
			d = d.AddDate(0, 0, 1)
			if cal == nil || cal.IsTradingDay(d) {
				out = append(out, d.Format("2006-01-02"))
			}
		}
	}
	return out
}

// ChartBar is one bar in the chart response. O is null when no real open is
// known (CSE's historical endpoint publishes none).
type ChartBar struct {
	T           string   `json:"t"`
	O           *float64 `json:"o"`
	H           float64  `json:"h"`
	L           float64  `json:"l"`
	C           float64  `json:"c"`
	V           float64  `json:"v"`
	Provisional bool     `json:"provisional,omitempty"`
}

// RangeInfo tells the UI which ranges stored history covers.
type RangeInfo struct {
	ID      string `json:"id"`
	Covered bool   `json:"covered"` // stored history reaches back to the range start
}

// ChartMeta describes provenance and completeness of a chart response.
type ChartMeta struct {
	Source       string      `json:"source"`
	HistoryFrom  string      `json:"historyFrom,omitempty"` // first stored daily bar
	HistoryTo    string      `json:"historyTo,omitempty"`
	DailyBars    int         `json:"dailyBars"`
	BarsWithOpen int         `json:"barsWithOpen"` // bars in the response with a real open
	OpenCoverage string      `json:"openCoverage"` // all | partial | none
	Ranges       []RangeInfo `json:"ranges"`
	Notes        []string    `json:"notes,omitempty"`
}

// ChartResponse is the payload of GET /api/v1/charts/{symbol}.
type ChartResponse struct {
	Symbol     string            `json:"symbol"`
	Interval   string            `json:"interval"`
	Range      string            `json:"range"`
	From       string            `json:"from,omitempty"`
	To         string            `json:"to,omitempty"`
	Bars       []ChartBar        `json:"bars"`
	Indicators []IndicatorResult `json:"indicators"`
	Meta       ChartMeta         `json:"meta"`
}

// ChartOptions configures BuildChart.
type ChartOptions struct {
	Symbol     string
	Range      string
	Interval   string
	Indicators []IndicatorSpec
	Source     string
	Notes      []string
	Calendar   *marketcal.Calendar
}

// BuildChart aggregates daily bars, computes every indicator on the full
// history (so warm-up periods are honest) and returns bars and indicator
// lines for the requested range. Nothing is thinned: the client draws every
// bar it receives.
func BuildChart(daily []ta.Bar, provisional string, opts ChartOptions) ChartResponse {
	res := ChartResponse{
		Symbol: opts.Symbol, Interval: opts.Interval, Range: opts.Range,
		Bars: []ChartBar{}, Indicators: []IndicatorResult{},
		Meta: ChartMeta{Source: opts.Source, DailyBars: len(daily), Notes: opts.Notes},
	}
	if len(daily) == 0 {
		res.Meta.OpenCoverage = "none"
		for _, r := range Ranges {
			res.Meta.Ranges = append(res.Meta.Ranges, RangeInfo{ID: r})
		}
		return res
	}
	res.Meta.HistoryFrom, res.Meta.HistoryTo = daily[0].Time, daily[len(daily)-1].Time
	last, _ := time.Parse("2006-01-02", res.Meta.HistoryTo)
	for _, r := range Ranges {
		start := RangeStart(r, last)
		// Allow a week of slack: ranges start on non-trading days.
		covered := start == "" || daily[0].Time <= addDays(start, 7)
		res.Meta.Ranges = append(res.Meta.Ranges, RangeInfo{ID: r, Covered: covered})
	}

	bars := Aggregate(daily, opts.Interval)
	start := RangeStart(opts.Range, last)
	fromIdx := 0
	if start != "" {
		// Keep the bar whose period contains the range start (W/M); for D the
		// key is the date itself. Keys sort lexicographically.
		sk := periodKey(start, opts.Interval)
		for fromIdx < len(bars) && periodKey(bars[fromIdx].Time, opts.Interval) < sk {
			fromIdx++
		}
	}
	withOpen := 0
	for i := fromIdx; i < len(bars); i++ {
		b := bars[i]
		cb := ChartBar{T: b.Time, H: b.High, L: b.Low, C: b.Close, V: b.Volume}
		if b.HasOpen {
			o := b.Open
			cb.O = &o
			withOpen++
		}
		if provisional != "" && periodKey(provisional, opts.Interval) == periodKey(b.Time, opts.Interval) {
			cb.Provisional = true
		}
		res.Bars = append(res.Bars, cb)
	}
	res.Meta.BarsWithOpen = withOpen
	switch {
	case len(res.Bars) > 0 && withOpen == len(res.Bars):
		res.Meta.OpenCoverage = "all"
	case withOpen > 0:
		res.Meta.OpenCoverage = "partial"
	default:
		res.Meta.OpenCoverage = "none"
	}
	if len(res.Bars) > 0 {
		res.From, res.To = res.Bars[0].T, res.Bars[len(res.Bars)-1].T
	}

	maxShift := 0
	for _, s := range opts.Indicators {
		if s.ID == "ichimoku" && len(s.Params) == 4 {
			maxShift = max(maxShift, int(s.Params[3]))
		}
	}
	future := FutureTimes(bars[len(bars)-1].Time, opts.Interval, maxShift, opts.Calendar)
	for _, s := range opts.Indicators {
		res.Indicators = append(res.Indicators, ComputeIndicator(s, bars, fromIdx, future))
	}
	return res
}

func addDays(date string, n int) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return d.AddDate(0, 0, n).Format("2006-01-02")
}

// ProvisionalBar returns today's session bar from a live quote when the quote
// traded on today's date and stored history does not have it yet. The live
// trade summary carries a real open.
func ProvisionalBar(q cse.StockQuote, today, lastStored string) (cse.ChartPoint, bool) {
	if q.Price <= 0 || today == "" || today <= lastStored || !cse.TradedOn(q, today) {
		return cse.ChartPoint{}, false
	}
	return cse.ChartPoint{
		Date:   today,
		Price:  q.Price,
		Open:   q.Open,
		High:   q.High,
		Low:    q.Low,
		Volume: q.Volume,
	}, true
}
