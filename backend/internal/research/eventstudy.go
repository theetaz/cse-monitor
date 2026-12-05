package research

import (
	"math"
	"sort"
)

// Event-study windows in trading sessions.
const (
	EventPre  = 5  // sessions before day 0 shown
	EventPost = 5  // sessions after day 0 shown day by day
	EventLong = 20 // longer post-event horizon
)

// EventStudyBasis explains the reaction numbers.
const EventStudyBasis = "Day 0 is the first CSE session on or after the filing upload date or dividend announcement date " +
	"(CSE does not publish the upload time, so a filing released after the close reacts on day +1). Stock returns are " +
	"total returns from stored daily closes with cash dividends added back on the ex-date; sessions without a trade " +
	"count as unchanged, and one-session moves above 35% are treated as unadjusted corporate actions and excluded. " +
	"Abnormal return = stock return − ASPI return on the same session (market-adjusted model, no estimation window); " +
	"cumulative abnormal return (CAR) is the sum of daily abnormal returns."

// ReactionDay is one session of an event window.
type ReactionDay struct {
	Offset int      `json:"offset"`
	Date   string   `json:"date"`
	Ret    *float64 `json:"ret"`    // stock return, per cent
	Mkt    *float64 `json:"mkt"`    // ASPI return, per cent
	Abn    *float64 `json:"abn"`    // abnormal return, per cent
	CumAbn *float64 `json:"cumAbn"` // CAR from day −5 to this day, per cent
	Traded bool     `json:"traded"` // the stock printed a close that session
}

// Reaction is the price reaction around one event.
type Reaction struct {
	EventDate string        `json:"eventDate"`
	Day0      string        `json:"day0,omitempty"`
	Days      []ReactionDay `json:"days"`
	// Cumulative returns (compounded) and CARs (summed), per cent.
	PreRet *float64    `json:"preRet"` // −5..−1
	PreCAR *float64    `json:"preCar"`
	Ret01  *float64    `json:"ret01"` // 0..+1
	CAR01  *float64    `json:"car01"`
	Ret05  *float64    `json:"ret05"` // 0..+5
	CAR05  *float64    `json:"car05"`
	Ret020 *float64    `json:"ret020"` // 0..+20
	CAR020 *float64    `json:"car020"`
	Path   []PathPoint `json:"path"` // CAR from −5 to +20 for the event-study chart
	// TradedSessions counts sessions in 0..+5 in which the stock traded.
	TradedSessions int    `json:"tradedSessions"`
	Complete       bool   `json:"complete"` // the +20 horizon is fully in the stored history
	Reason         string `json:"reason,omitempty"`
}

// PathPoint is the cumulative abnormal return at an offset.
type PathPoint struct {
	Offset int     `json:"offset"`
	CAR    float64 `json:"car"` // per cent
}

// EventMarket is the session calendar and ASPI closes shared by every event.
type EventMarket struct {
	Dates []string           // ASPI session dates, ascending
	ASPI  map[string]float64 // close by date
}

// NewEventMarket builds the market side from ASPI closes.
func NewEventMarket(aspi []Point) EventMarket {
	m := EventMarket{ASPI: make(map[string]float64, len(aspi))}
	for _, p := range aspi {
		if p.Value > 0 {
			m.Dates = append(m.Dates, p.Date)
			m.ASPI[p.Date] = p.Value
		}
	}
	sort.Strings(m.Dates)
	return m
}

// StockSeries is a stock prepared for event studies: its total-return index
// sampled on the market sessions and the set of sessions it traded.
type StockSeries struct {
	Level  map[string]float64
	Traded map[string]bool
}

// PrepareStock samples a stock's closes (with dividends by ex-date) on the
// market sessions.
func (m EventMarket) PrepareStock(closes []Point, dividends map[string]float64) StockSeries {
	idx := Index(closes, dividends, true)
	s := StockSeries{Level: make(map[string]float64, len(m.Dates)), Traded: make(map[string]bool, len(closes))}
	for _, c := range closes {
		s.Traded[c.Date] = true
	}
	for _, p := range OnCalendar(idx, m.Dates) {
		s.Level[p.Date] = p.Value
	}
	return s
}

// React measures the reaction to an event dated eventDate.
func (m EventMarket) React(s StockSeries, eventDate string) Reaction {
	r := Reaction{EventDate: eventDate, Days: []ReactionDay{}, Path: []PathPoint{}}
	d0 := sort.SearchStrings(m.Dates, eventDate)
	if d0 >= len(m.Dates) {
		r.Reason = "event is after the last stored session"
		return r
	}
	r.Day0 = m.Dates[d0]
	start := d0 - EventPre - 1 // close before day −5 is the base
	if start < 0 {
		r.Reason = "not enough stored history before the event"
		return r
	}
	level := func(i int) (float64, bool) {
		if i < 0 || i >= len(m.Dates) {
			return 0, false
		}
		v, ok := s.Level[m.Dates[i]]
		return v, ok && v > 0
	}
	if _, ok := level(start); !ok {
		r.Reason = "the stock has no close before the event window"
		return r
	}
	ret := func(i int) (stock, mkt float64, ok bool) {
		a, ok1 := level(i - 1)
		b, ok2 := level(i)
		ma, mb := m.ASPI[m.Dates[max(i-1, 0)]], m.ASPI[m.Dates[min(i, len(m.Dates)-1)]]
		if !ok1 || !ok2 || ma <= 0 || mb <= 0 || i <= 0 || i >= len(m.Dates) {
			return 0, 0, false
		}
		return b/a - 1, mb/ma - 1, true
	}
	cum := 0.0
	cumAt := map[int]float64{}
	for off := -EventPre; off <= EventLong; off++ {
		i := d0 + off
		sr, mr, ok := ret(i)
		if !ok {
			break
		}
		cum += sr - mr
		cumAt[off] = cum
		r.Path = append(r.Path, PathPoint{Offset: off, CAR: round(cum*100, 2)})
		if off <= EventPost {
			r.Days = append(r.Days, ReactionDay{Offset: off, Date: m.Dates[i], Ret: pct(sr), Mkt: pct(mr),
				Abn: pct(sr - mr), CumAbn: pct(cum), Traded: s.Traded[m.Dates[i]]})
			if off >= 0 && s.Traded[m.Dates[i]] {
				r.TradedSessions++
			}
		}
	}
	window := func(from, to int) (*float64, *float64) {
		a, ok1 := level(d0 + from - 1)
		b, ok2 := level(d0 + to)
		ce, ok3 := cumAt[to]
		if !ok1 || !ok2 || !ok3 {
			return nil, nil
		}
		cs := 0.0
		if from-1 >= -EventPre {
			v, ok := cumAt[from-1]
			if !ok {
				return nil, nil
			}
			cs = v
		}
		return pct(b/a - 1), pct(ce - cs)
	}
	r.PreRet, r.PreCAR = window(-EventPre, -1)
	r.Ret01, r.CAR01 = window(0, 1)
	r.Ret05, r.CAR05 = window(0, EventPost)
	r.Ret020, r.CAR020 = window(0, EventLong)
	r.Complete = r.CAR020 != nil
	if r.CAR01 == nil {
		r.Reason = "the post-event sessions are not in the stored history yet"
	}
	return r
}

// AveragePath is the mean CAR path across reactions, with the count at each
// offset.
type AveragePath struct {
	Offset int     `json:"offset"`
	CAR    float64 `json:"car"`
	N      int     `json:"n"`
}

// AverageCAR averages the CAR paths of several reactions.
func AverageCAR(rs []Reaction) []AveragePath {
	sum := map[int]float64{}
	n := map[int]int{}
	for _, r := range rs {
		for _, p := range r.Path {
			sum[p.Offset] += p.CAR
			n[p.Offset]++
		}
	}
	out := []AveragePath{}
	for off := -EventPre; off <= EventLong; off++ {
		if n[off] == 0 {
			continue
		}
		out = append(out, AveragePath{Offset: off, CAR: round(sum[off]/float64(n[off]), 2), N: n[off]})
	}
	return out
}

// absOr returns |v| or -1 for nil (sorts missing values last).
func absOr(v *float64) float64 {
	if v == nil {
		return -1
	}
	return math.Abs(*v)
}

// SortByAbs orders reactions by the absolute value picked by key, largest first.
func SortByAbs(rs []Reaction, key func(Reaction) *float64) {
	sort.SliceStable(rs, func(i, j int) bool { return absOr(key(rs[i])) > absOr(key(rs[j])) })
}
