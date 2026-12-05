package reports

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// WrapInputs is everything BuildMarketWrap reads.
type WrapInputs struct {
	Now       time.Time
	WeekStart string   // Monday, YYYY-MM-DD
	WeekEnd   string   // Friday
	Sessions  []string // trading days of the week, ascending
	Complete  bool     // every session of the week has closed
	// Indices holds daily closes per index code, ascending, from at least
	// five weeks before WeekStart (and the last session of the previous year
	// for YTD).
	Indices    map[string][]db.IndexDailyRow
	IndexNames map[string]string
	IndexKinds map[string]string // broad | sector
	// Candles are stored daily bars of every stock from at least one session
	// before WeekStart to WeekEnd.
	Candles []db.CandleRow
	Names   map[string]string // symbol -> company name
	// Stats are CSE daily market statistics rows (any dates; filtered here).
	Stats         []db.StoredMarketStats
	Announcements []cse.Announcement
	Dividends     map[string][]cse.DividendEvent // company code -> events
	Holidays      []UpcomingEvent                // market holidays after the week
	UpcomingDays  int                            // look-ahead window for upcoming events
}

// MinMoverTurnover is the weekly turnover a stock needs to be ranked as a
// gainer or loser, so one odd-lot trade cannot top the table.
const MinMoverTurnover = 1_000_000

const moversShown = 8

// BuildMarketWrap assembles the weekly market wrap.
func BuildMarketWrap(in WrapInputs) MarketWrap {
	w := MarketWrap{WeekStart: in.WeekStart, WeekEnd: in.WeekEnd, Sessions: append([]string{}, in.Sessions...),
		Complete: in.Complete, GeneratedAt: in.Now.UTC(), Disclaimer: Disclaimer, Sections: MarketWrapSections,
		Indices: []IndexPerf{}, ASPIChart: []Point{}, Rotation: []SectorMove{}, Announcements: []Announcement{},
		Dividends: []DividendNotice{}, Upcoming: []UpcomingEvent{}, Sources: []Source{}}
	if len(in.Sessions) == 0 {
		w.Notes = append(w.Notes, "no trading sessions in this week")
	}
	w.buildIndices(in)
	w.buildBreadthAndMovers(in)
	w.buildRotation(in)
	w.buildForeign(in)
	w.buildNotable(in)
	w.buildUpcoming(in)
	w.buildWrapSources(in)
	if !in.Complete && len(in.Sessions) > 0 {
		w.Notes = append(w.Notes, "Week in progress: figures cover the sessions closed so far.")
	}
	return w
}

// closeOnOrBefore returns the last close on or before day.
func closeOnOrBefore(rows []db.IndexDailyRow, day string) (float64, string, bool) {
	i := sort.Search(len(rows), func(i int) bool { return rows[i].Date > day })
	for i > 0 {
		r := rows[i-1]
		if r.Close > 0 {
			return r.Close, r.Date, true
		}
		i--
	}
	return 0, "", false
}

// closeBefore returns the last close strictly before day.
func closeBefore(rows []db.IndexDailyRow, day string) (float64, string, bool) {
	i := sort.Search(len(rows), func(i int) bool { return rows[i].Date >= day })
	for i > 0 {
		r := rows[i-1]
		if r.Close > 0 {
			return r.Close, r.Date, true
		}
		i--
	}
	return 0, "", false
}

func pctChange(now, base float64) *float64 {
	if base <= 0 || now <= 0 {
		return nil
	}
	return f64(round((now/base-1)*100, 2))
}

// weekReturn is the index change from the last close before the week to the
// last close in the week.
func weekReturn(rows []db.IndexDailyRow, start, end string) (*float64, float64, bool) {
	last, lastDate, ok := closeOnOrBefore(rows, end)
	if !ok || lastDate < start {
		return nil, 0, false
	}
	base, _, ok := closeBefore(rows, start)
	if !ok {
		return nil, last, true
	}
	return pctChange(last, base), last, true
}

func (w *MarketWrap) buildIndices(in WrapInputs) {
	for _, code := range []string{"ASPI", "SL20"} {
		rows := in.Indices[code]
		p := IndexPerf{Code: code, Name: map[string]string{"ASPI": "ASPI", "SL20": "S&P SL20"}[code]}
		ret, last, ok := weekReturn(rows, in.WeekStart, in.WeekEnd)
		if !ok {
			p.Reason = "no stored closes in this week"
			w.Indices = append(w.Indices, p)
			continue
		}
		p.Close, p.WeekPct = f64(last), ret
		hi, lo := 0.0, math.Inf(1)
		for _, r := range rows {
			if r.Date >= in.WeekStart && r.Date <= in.WeekEnd && r.Close > 0 {
				hi, lo = math.Max(hi, r.Close), math.Min(lo, r.Close)
			}
		}
		if hi > 0 {
			p.High, p.Low = f64(hi), f64(lo)
		}
		if t, err := time.Parse("2006-01-02", in.WeekEnd); err == nil {
			yearEnd := fmt.Sprintf("%d-12-31", t.Year()-1)
			if base, d, ok := closeOnOrBefore(rows, yearEnd); ok && d >= fmt.Sprintf("%d-12-01", t.Year()-1) {
				p.YTDPct = pctChange(last, base)
			}
		}
		w.Indices = append(w.Indices, p)
	}
	// ASPI chart: four weeks before the week to its end.
	if start, err := time.Parse("2006-01-02", in.WeekStart); err == nil {
		from := start.AddDate(0, 0, -28).Format("2006-01-02")
		for _, r := range in.Indices["ASPI"] {
			if r.Date >= from && r.Date <= in.WeekEnd && r.Close > 0 {
				w.ASPIChart = append(w.ASPIChart, Point{Date: r.Date, Value: r.Close})
			}
		}
	}
}

func (w *MarketWrap) buildBreadthAndMovers(in WrapInputs) {
	b := &w.Breadth
	b.Days = []BreadthDay{}
	b.Basis = "Stocks that traded in a session against their previous traded close (stored daily bars); weekly " +
		"counts compare the last close in the week with the last close before it."
	inWeek := map[string]bool{}
	for _, s := range in.Sessions {
		inWeek[s] = true
		b.Days = append(b.Days, BreadthDay{Date: s})
	}
	dayIdx := map[string]int{}
	for i, s := range in.Sessions {
		dayIdx[s] = i
	}
	var movers []Mover
	// Candles are grouped by symbol; sort defensively.
	rows := append([]db.CandleRow(nil), in.Candles...)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Symbol != rows[j].Symbol {
			return rows[i].Symbol < rows[j].Symbol
		}
		return rows[i].Date < rows[j].Date
	})
	for i := 0; i < len(rows); {
		j := i
		for j < len(rows) && rows[j].Symbol == rows[i].Symbol {
			j++
		}
		bars := rows[i:j]
		i = j
		var base, last, turnover float64
		traded := false
		prev := 0.0
		for _, r := range bars {
			if r.Date > in.WeekEnd || r.Close <= 0 {
				continue
			}
			if r.Date < in.WeekStart {
				base, prev = r.Close, r.Close
				continue
			}
			if inWeek[r.Date] {
				traded = true
				last = r.Close
				turnover += r.Turnover
				if prev > 0 {
					d := &b.Days[dayIdx[r.Date]]
					switch {
					case r.Close > prev:
						d.Advancers++
					case r.Close < prev:
						d.Decliners++
					default:
						d.Unchanged++
					}
				}
				prev = r.Close
			}
		}
		if !traded {
			continue
		}
		b.Traded++
		if base <= 0 {
			continue
		}
		ret := round((last/base-1)*100, 2)
		switch {
		case ret > 0:
			b.WeekAdvancers++
		case ret < 0:
			b.WeekDecliners++
		default:
			b.WeekUnchanged++
		}
		sym := bars[0].Symbol
		movers = append(movers, Mover{Symbol: sym, Name: in.Names[sym], Close: last, WeekPct: ret, Turnover: round(turnover, 0)})
	}
	m := &w.Movers
	m.Gainers, m.Losers, m.Active = []Mover{}, []Mover{}, []Mover{}
	m.Basis = fmt.Sprintf("Change from the last close before the week to the last close in it. Gainers and losers need weekly turnover of at least LKR %s.", fmtThousands(MinMoverTurnover))
	var liquid []Mover
	for _, x := range movers {
		if x.Turnover >= MinMoverTurnover {
			liquid = append(liquid, x)
		}
	}
	m.Universe = len(liquid)
	sort.SliceStable(liquid, func(i, j int) bool {
		if liquid[i].WeekPct != liquid[j].WeekPct {
			return liquid[i].WeekPct > liquid[j].WeekPct
		}
		return liquid[i].Symbol < liquid[j].Symbol
	})
	for _, x := range liquid {
		if x.WeekPct > 0 && len(m.Gainers) < moversShown {
			m.Gainers = append(m.Gainers, x)
		}
	}
	for k := len(liquid) - 1; k >= 0; k-- {
		if liquid[k].WeekPct < 0 && len(m.Losers) < moversShown {
			m.Losers = append(m.Losers, liquid[k])
		}
	}
	sort.SliceStable(movers, func(i, j int) bool {
		if movers[i].Turnover != movers[j].Turnover {
			return movers[i].Turnover > movers[j].Turnover
		}
		return movers[i].Symbol < movers[j].Symbol
	})
	for _, x := range movers {
		if len(m.Active) >= moversShown || x.Turnover <= 0 {
			break
		}
		m.Active = append(m.Active, x)
	}
}

func fmtThousands(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func (w *MarketWrap) buildRotation(in WrapInputs) {
	aspiRet, _, _ := weekReturn(in.Indices["ASPI"], in.WeekStart, in.WeekEnd)
	var four time.Time
	if t, err := time.Parse("2006-01-02", in.WeekStart); err == nil {
		four = t.AddDate(0, 0, -21) // four weeks including this one
	}
	for code, kind := range in.IndexKinds {
		if kind != "sector" {
			continue
		}
		rows := in.Indices[code]
		ret, last, ok := weekReturn(rows, in.WeekStart, in.WeekEnd)
		if !ok || ret == nil {
			continue
		}
		mv := SectorMove{Code: code, Name: in.IndexNames[code], WeekPct: ret}
		if aspiRet != nil {
			mv.RelPP = f64(round(*ret-*aspiRet, 2))
		}
		if !four.IsZero() {
			if base, _, ok := closeBefore(rows, four.Format("2006-01-02")); ok {
				mv.FourWk = pctChange(last, base)
			}
		}
		w.Rotation = append(w.Rotation, mv)
	}
	sort.SliceStable(w.Rotation, func(i, j int) bool {
		if *w.Rotation[i].WeekPct != *w.Rotation[j].WeekPct {
			return *w.Rotation[i].WeekPct > *w.Rotation[j].WeekPct
		}
		return w.Rotation[i].Code < w.Rotation[j].Code
	})
}

func (w *MarketWrap) buildForeign(in WrapInputs) {
	f := &w.Foreign
	f.Days = []FlowDay{}
	inWeek := map[string]bool{}
	for _, s := range in.Sessions {
		inWeek[s] = true
	}
	var buy, sell float64
	n := 0
	for _, r := range in.Stats {
		if !inWeek[r.TradeDate] {
			continue
		}
		d := FlowDay{Date: r.TradeDate, Purchases: copyPtr(r.ForeignPurchases), Sales: copyPtr(r.ForeignSales), Net: r.NetForeign()}
		f.Days = append(f.Days, d)
		if d.Purchases != nil && d.Sales != nil {
			buy += *d.Purchases
			sell += *d.Sales
			n++
		}
	}
	sort.Slice(f.Days, func(i, j int) bool { return f.Days[i].Date < f.Days[j].Date })
	f.Sessions = n
	if n == 0 {
		f.Reason = "CSE daily market statistics were not collected for this week"
		return
	}
	f.Purchases, f.Sales, f.Net = f64(buy), f64(sell), f64(buy-sell)
	if n < len(in.Sessions) {
		f.Reason = fmt.Sprintf("totals cover %d of %d sessions; CSE statistics for the others were not collected", n, len(in.Sessions))
	}
}

// notableWeight ranks announcement categories for the wrap.
var notableWeight = []struct {
	key string
	w   int
}{
	{"RIGHTS", 9}, {"SUBDIVISION", 9}, {"TAKEOVER", 9}, {"MANDATORY OFFER", 9}, {"MERGER", 9}, {"AMALGAMATION", 9},
	{"ACQUISITION", 8}, {"DISPOSAL", 8}, {"DELIST", 8}, {"LISTING", 7}, {"DIVIDEND", 7}, {"SCRIP", 7},
	{"FINANCIAL STATEMENT", 6}, {"INTERIM", 6}, {"ANNUAL REPORT", 5}, {"DEALING", 5}, {"DIRECTOR", 4},
	{"CHANGE IN", 3}, {"APPOINTMENT", 3}, {"RESIGNATION", 3},
}

func notableScore(category string) int {
	u := strings.ToUpper(category)
	best := 0
	for _, n := range notableWeight {
		if strings.Contains(u, n.key) && n.w > best {
			best = n.w
		}
	}
	return best
}

func (w *MarketWrap) buildNotable(in WrapInputs) {
	type scored struct {
		a Announcement
		s int
	}
	var list []scored
	earliest := ""
	for _, a := range in.Announcements {
		d := annDate(a)
		if earliest == "" || (d != "" && d < earliest) {
			earliest = d
		}
		if d < in.WeekStart || d > in.WeekEnd {
			continue
		}
		s := notableScore(a.Category)
		if s == 0 {
			continue
		}
		list = append(list, scored{Announcement{Date: d, Symbol: a.Symbol, Company: a.Company, Category: strings.TrimSpace(a.Category),
			Remarks: clip(strings.Join(strings.Fields(a.Remarks), " "), 140)}, s})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].s != list[j].s {
			return list[i].s > list[j].s
		}
		return list[i].a.Date > list[j].a.Date
	})
	for i, x := range list {
		if i >= 15 {
			break
		}
		w.Announcements = append(w.Announcements, x.a)
	}
	switch {
	case len(in.Announcements) == 0:
		w.AnncNote = "the announcement list is not loaded"
	case earliest > in.WeekStart:
		w.AnncNote = fmt.Sprintf("the in-memory announcement list starts on %s, so earlier days of the week may be missing", earliest)
	}

	for code, evs := range in.Dividends {
		for _, e := range evs {
			declared := e.AnnouncedOn >= in.WeekStart && e.AnnouncedOn <= in.WeekEnd
			xd := e.XDDate >= in.WeekStart && e.XDDate <= in.WeekEnd
			if !declared && !xd {
				continue
			}
			w.Dividends = append(w.Dividends, DividendNotice{Symbol: code, Kind: e.Kind, DPS: copyPtr(e.VotingDPS),
				AnnouncedOn: e.AnnouncedOn, XDDate: e.XDDate, PaymentDate: e.PaymentDate})
		}
	}
	sort.SliceStable(w.Dividends, func(i, j int) bool {
		a, b := w.Dividends[i], w.Dividends[j]
		if a.XDDate != b.XDDate {
			return a.XDDate < b.XDDate
		}
		return a.Symbol < b.Symbol
	})
	if len(w.Dividends) > 20 {
		w.Dividends = w.Dividends[:20]
	}
}

func (w *MarketWrap) buildUpcoming(in WrapInputs) {
	w.Upcoming = Upcoming(in.Dividends, in.Holidays, in.WeekEnd, upcomingDays(in), 30)
}

// Upcoming lists dividend dates (ex-dividend, payment, AGM) and market
// holidays in the days after the date after (YYYY-MM-DD, exclusive), up to
// max events, in date order.
func Upcoming(dividends map[string][]cse.DividendEvent, holidays []UpcomingEvent, after string, days, max int) []UpcomingEvent {
	out := []UpcomingEvent{}
	end, err := time.Parse("2006-01-02", after)
	if err != nil {
		return out
	}
	limit := end.AddDate(0, 0, days).Format("2006-01-02")
	in := func(d string) bool { return d > after && d <= limit }
	for code, evs := range dividends {
		for _, e := range evs {
			dps := ""
			if e.VotingDPS != nil {
				dps = fmt.Sprintf(" LKR %.2f", *e.VotingDPS)
			}
			if in(e.XDDate) {
				out = append(out, UpcomingEvent{Date: e.XDDate, Kind: "xd", Symbol: code, Text: "Ex-dividend" + dps + " (" + e.Kind + ")"})
			}
			if in(e.PaymentDate) {
				out = append(out, UpcomingEvent{Date: e.PaymentDate, Kind: "payment", Symbol: code, Text: "Dividend payment" + dps})
			}
			if in(e.AGMDate) {
				out = append(out, UpcomingEvent{Date: e.AGMDate, Kind: "agm", Symbol: code, Text: "Annual general meeting"})
			}
		}
	}
	for _, h := range holidays {
		if in(h.Date) {
			out = append(out, h)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Symbol < b.Symbol
	})
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

func (w *MarketWrap) buildWrapSources(in WrapInputs) {
	add := func(sec, text, asOf, url string) {
		w.Sources = append(w.Sources, Source{Section: sec, Text: text, AsOf: asOf, URL: url})
	}
	if len(w.Indices) > 0 && w.Indices[0].Close != nil {
		add(SecIndices, "Index closes stored from CSE index history (ASPI, S&P SL20 and sector indices)", in.WeekEnd, "https://www.cse.lk")
	}
	add(SecBreadth, "Breadth and movers from stored daily bars of every listed stock", in.WeekEnd, "")
	if w.Foreign.Sessions > 0 {
		add(SecForeign, "CSE daily market statistics (foreign purchases and sales)", w.Foreign.Days[len(w.Foreign.Days)-1].Date, cse.DailyMarketSummaryURL)
	}
	add(SecNotable, "CSE announcements held by the terminal and the dividend history parsed from CSE dividend announcements", "", "")
	add(SecUpcoming, fmt.Sprintf("Dividend dates from CSE announcements; market holidays from the CSE trading calendar; next %d days", upcomingDays(in)), "", "")
}

func upcomingDays(in WrapInputs) int {
	if in.UpcomingDays <= 0 {
		return 14
	}
	return in.UpcomingDays
}
