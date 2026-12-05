package reports

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Rendered is a finished PDF with the sections it contains, in order.
type Rendered struct {
	PDF      []byte
	Sections []string
	Pages    int
}

func toneOf(v *float64) int {
	switch {
	case v == nil:
		return 0
	case *v > 0:
		return 1
	case *v < 0:
		return -1
	}
	return 0
}

func tableRows(t Table) ([]col, [][]string) {
	cols := []col{{title: t.Title, w: 2.2, align: alignLeft}}
	for _, c := range t.Columns {
		cols = append(cols, col{title: c, w: 1, align: alignRight})
	}
	rows := make([][]string, 0, len(t.Rows))
	for _, r := range t.Rows {
		row := []string{r.Label}
		for _, c := range r.Cells {
			row = append(row, FormatValue(c, r.Unit))
		}
		rows = append(rows, row)
	}
	return cols, rows
}

// RenderTearSheet draws a tear-sheet as PDF.
func RenderTearSheet(ts TearSheet) (Rendered, error) {
	d, err := newDoc("Company tear-sheet", ts.Symbol+" · "+ts.Name, ts.GeneratedAt)
	if err != nil {
		return Rendered{}, err
	}
	// Title block
	d.font(true, 18)
	d.ink(cInk)
	d.textAt(marginX, d.y, d.fit(ts.Name, contentW-170))
	d.font(true, 18)
	price := FormatValue(ts.Price.Value, "lkr")
	d.textRight(pageW-marginX, d.y, "LKR "+price)
	d.y += 22
	d.font(false, 8.5)
	d.ink(cMuted)
	meta := ts.Symbol
	if ts.Sector != "" {
		meta += " · " + ts.Sector
	}
	d.textAt(marginX, d.y, meta)
	chg := FormatValue(ts.Change.Value, "spct")
	switch toneOf(ts.Change.Value) {
	case 1:
		d.ink(cUp)
	case -1:
		d.ink(cDown)
	}
	asOf := ts.Price.AsOf
	if asOf != "" {
		asOf = "  ·  " + asOf
	}
	d.textRight(pageW-marginX, d.y, chg+asOf)
	d.ink(cInk)
	d.y += 14

	d.section(SecPriceChart)
	if len(ts.Chart) > 0 {
		d.lineChart(ts.Chart, 170, [2]string{})
	}
	d.para(ts.ChartNote, 7, cMuted)

	d.section(SecKeyMetrics)
	d.kvGrid(ts.KeyMetrics, 4)

	d.section(SecValuation)
	v := ts.Valuation
	if !v.Available {
		d.para(strings.Join(v.Reasons, "; "), 8, cMuted)
	} else {
		d.font(true, 8.5)
		d.textAt(marginX, d.y, "Graham")
		d.y += 12
		d.kvGrid(v.Graham, 5)
		d.font(true, 8.5)
		d.ink(cInk)
		d.textAt(marginX, d.y+2, "Discounted cash flow, base case")
		d.y += 14
		d.kvGrid(v.DCF, 5)
		d.para(v.DCFBasis, 6.5, cMuted)
		if len(v.SectorRows) > 0 {
			d.gap(4)
			d.font(true, 8.5)
			d.ink(cInk)
			d.need(30)
			d.textAt(marginX, d.y, fmt.Sprintf("Against the %s sector median (%d share lines)", v.Sector, v.SectorPeers))
			d.y += 13
			cols := []col{{"Multiple", 2, alignLeft}, {"This stock", 1, alignRight}, {"Sector median", 1, alignRight},
				{"Percentile", 1, alignRight}, {"Position", 1, alignRight}, {"Peers", 0.7, alignRight}}
			rows := [][]string{}
			for _, m := range v.SectorRows {
				pos := m.Position
				if pos == "" {
					pos = "n/a"
				}
				rows = append(rows, []string{m.Label, FormatValue(m.Value, m.Unit), FormatValue(m.Median, m.Unit),
					FormatValue(m.Percentile, "int"), pos, fmt.Sprint(m.Peers)})
			}
			d.table(cols, rows, nil)
		}
		d.gap(3)
		d.para(v.Disclaimer, 6.5, cMuted)
	}

	d.section(SecFinancials)
	if len(ts.Financials) > 0 && len(ts.Financials[0].Rows) > 0 {
		// Revenue and profit bars from the annual table.
		t := ts.Financials[0]
		var groups [][]*float64
		var names []string
		for _, r := range t.Rows {
			if len(groups) < 2 && r.Unit == "lkrBig" && (strings.Contains(r.Label, "evenue") || strings.Contains(r.Label, "ncome") || strings.Contains(r.Label, "remium") || strings.Contains(r.Label, "Profit")) {
				groups = append(groups, r.Cells)
				names = append(names, r.Label)
			}
		}
		if len(groups) > 0 {
			d.vBars(t.Columns, groups, names, []rgb{cSeries2, cAccent}, 120)
		}
	}
	for _, t := range ts.Financials {
		cols, rows := tableRows(t)
		d.table(cols, rows, nil)
		d.gap(6)
	}
	d.para(ts.FinancialNote, 7, cMuted)

	d.section(SecDividends)
	dv := ts.Dividends
	if dv.Years != nil {
		cols, rows := tableRows(*dv.Years)
		d.table(cols, rows, nil)
		d.para(dv.Years.Note, 6.5, cMuted)
		d.gap(4)
	}
	if len(dv.Events) > 0 {
		cols := []col{{"Financial year", 1.3, alignLeft}, {"Kind", 0.8, alignLeft}, {"DPS (LKR)", 1, alignRight},
			{"Ex-dividend", 1.2, alignRight}, {"Payment", 1.2, alignRight}, {"Yield", 0.9, alignRight}}
		rows := [][]string{}
		for _, e := range dv.Events {
			rows = append(rows, []string{e.FiscalYear, e.Kind, FormatValue(e.DPS, "lkr"), FormatDate(e.XDDate),
				FormatDate(e.PaymentDate), FormatValue(e.YieldPct, "pct")})
		}
		d.table(cols, rows, nil)
	}
	if dv.Reason != "" {
		d.para(dv.Reason, 8, cMuted)
	}
	d.para(dv.Basis, 6.5, cMuted)

	d.section(SecOwnership)
	o := ts.Ownership
	if len(o.Summary) > 0 {
		d.kvGrid(o.Summary, 3)
	}
	if o.Label != "" {
		d.para("Concentration (heuristic): "+o.Label+". "+o.Rule, 7, cMuted)
	}
	if len(o.Top) > 0 {
		d.gap(3)
		cols := []col{{"#", 0.4, alignRight}, {"Shareholder (top-20 table, " + FormatDate(o.AsOf) + ")", 4, alignLeft},
			{"Shares", 1.3, alignRight}, {"Holding", 0.9, alignRight}, {"Foreign", 0.8, alignRight}}
		rows := [][]string{}
		for _, h := range o.Top {
			f := ""
			if h.Foreign {
				f = "yes"
			}
			rank := ""
			if h.Rank > 0 {
				rank = fmt.Sprint(h.Rank)
			}
			rows = append(rows, []string{rank, h.Name, fmtGroup(float64(h.Shares), 0), FormatValue(h.Pct, "pct"), f})
		}
		d.table(cols, rows, nil)
	}
	if o.Reason != "" {
		d.para(o.Reason, 8, cMuted)
	}

	d.section(SecAnnouncements)
	if len(ts.Announcements) > 0 {
		cols := []col{{"Date", 1, alignLeft}, {"Category", 2.2, alignLeft}, {"Remarks", 4, alignLeft}}
		rows := [][]string{}
		for _, a := range ts.Announcements {
			rows = append(rows, []string{FormatDate(a.Date), a.Category, a.Remarks})
		}
		d.table(cols, rows, nil)
	} else {
		d.para(ts.AnncReason, 8, cMuted)
	}

	d.section(SecSources)
	for _, s := range ts.Sources {
		line := s.Section + ": " + s.Text
		if s.AsOf != "" {
			line += " (as of " + s.AsOf + ")"
		}
		d.para(line, 7.5, cInk)
	}
	for _, n := range ts.Notes {
		d.para("Note: "+n, 7, cMuted)
	}
	d.gap(4)
	d.para(ts.Disclaimer, 7, cMuted)

	b, err := d.bytes()
	return Rendered{PDF: b, Sections: d.sections, Pages: d.page}, err
}

// RenderMarketWrap draws a weekly market wrap as PDF.
func RenderMarketWrap(w MarketWrap) (Rendered, error) {
	period := FormatDate(w.WeekStart) + " to " + FormatDate(w.WeekEnd)
	d, err := newDoc("Weekly market wrap", period, w.GeneratedAt)
	if err != nil {
		return Rendered{}, err
	}
	d.font(true, 18)
	d.ink(cInk)
	d.textAt(marginX, d.y, "Colombo Stock Exchange: week of "+FormatDate(w.WeekStart))
	d.y += 22
	d.font(false, 8.5)
	d.ink(cMuted)
	status := fmt.Sprintf("%d trading sessions", len(w.Sessions))
	if !w.Complete {
		status += " so far (week in progress)"
	}
	d.textAt(marginX, d.y, status)
	d.y += 14
	d.ink(cInk)

	d.section(SecIndices)
	items := []Value{}
	for _, ix := range w.Indices {
		items = append(items,
			Value{Label: ix.Name + " close", Value: ix.Close, Unit: "int", AsOf: w.WeekEnd, Reason: ix.Reason},
			Value{Label: ix.Name + " week", Value: ix.WeekPct, Unit: "spct", Reason: ix.Reason},
			Value{Label: ix.Name + " week range", Value: ix.Low, Unit: "text", Text: rangeText(ix), Reason: ix.Reason},
			Value{Label: ix.Name + " year to date", Value: ix.YTDPct, Unit: "spct", Reason: "no close at the end of last year"},
		)
	}
	d.kvGrid(items, 4)
	if len(w.ASPIChart) > 1 {
		d.lineChart([]Series{{Name: "ASPI daily close (shaded: this week)", Points: w.ASPIChart}}, 150, [2]string{w.WeekStart, w.WeekEnd})
	}

	d.section(SecBreadth)
	b := w.Breadth
	d.kvGrid([]Value{
		{Label: "Stocks up over the week", Value: f64(float64(b.WeekAdvancers)), Unit: "int"},
		{Label: "Stocks down over the week", Value: f64(float64(b.WeekDecliners)), Unit: "int"},
		{Label: "Unchanged", Value: f64(float64(b.WeekUnchanged)), Unit: "int"},
		{Label: "Stocks that traded", Value: f64(float64(b.Traded)), Unit: "int"},
	}, 4)
	if len(b.Days) > 0 {
		labels := []string{}
		adv, dec := []*float64{}, []*float64{}
		for _, day := range b.Days {
			labels = append(labels, shortDate(day.Date))
			adv = append(adv, f64(float64(day.Advancers)))
			dec = append(dec, f64(-float64(day.Decliners)))
		}
		d.vBars(labels, [][]*float64{adv, dec}, []string{"Advancers", "Decliners"}, []rgb{cUp, cDown}, 110)
	}
	d.para(b.Basis, 6.5, cMuted)

	d.section(SecRotation)
	if len(w.Rotation) > 0 {
		labels, values := []string{}, []float64{}
		for _, r := range w.Rotation {
			labels = append(labels, r.Name)
			values = append(values, *r.WeekPct)
		}
		d.hBars(labels, values, "spct")
		d.para("Sector index change over the week. Relative strength against the ASPI (percentage points) and the four-week change:", 7, cMuted)
		cols := []col{{"Sector", 3, alignLeft}, {"Week", 1, alignRight}, {"vs ASPI", 1, alignRight}, {"Four weeks", 1, alignRight}}
		rows := [][]string{}
		for _, r := range w.Rotation {
			rows = append(rows, []string{r.Name, FormatValue(r.WeekPct, "spct"), FormatValue(r.RelPP, "pp"), FormatValue(r.FourWk, "spct")})
		}
		d.table(cols, rows, func(ri, ci int) int {
			r := w.Rotation[ri]
			switch ci {
			case 1:
				return toneOf(r.WeekPct)
			case 2:
				return toneOf(r.RelPP)
			case 3:
				return toneOf(r.FourWk)
			}
			return 0
		})
	} else {
		d.para("No sector index closes stored for this week.", 8, cMuted)
	}

	d.section(SecMovers)
	mv := w.Movers
	moverTable := func(title string, list []Mover) {
		if len(list) == 0 {
			d.para(title+": none.", 8, cMuted)
			return
		}
		cols := []col{{title, 1.3, alignLeft}, {"Company", 3, alignLeft}, {"Close", 1, alignRight}, {"Week", 1, alignRight}, {"Turnover (LKR)", 1.3, alignRight}}
		rows := [][]string{}
		for _, m := range list {
			pct, close := m.WeekPct, m.Close
			rows = append(rows, []string{m.Symbol, m.Name, FormatValue(&close, "lkr"), FormatValue(&pct, "spct"), fmtBig(m.Turnover)})
		}
		d.table(cols, rows, func(ri, ci int) int {
			if ci == 3 {
				p := list[ri].WeekPct
				return toneOf(&p)
			}
			return 0
		})
		d.gap(6)
	}
	moverTable("Top gainers", mv.Gainers)
	moverTable("Top losers", mv.Losers)
	moverTable("Most traded", mv.Active)
	d.para(mv.Basis, 6.5, cMuted)

	d.section(SecForeign)
	f := w.Foreign
	if f.Sessions > 0 {
		d.kvGrid([]Value{
			{Label: "Foreign purchases", Value: f.Purchases, Unit: "lkrBig"},
			{Label: "Foreign sales", Value: f.Sales, Unit: "lkrBig"},
			{Label: "Net foreign flow", Value: f.Net, Unit: "lkrBig"},
			{Label: "Sessions with figures", Value: f64(float64(f.Sessions)), Unit: "int"},
		}, 4)
		// One slot per session; sessions without published figures stay empty.
		byDate := map[string]*float64{}
		for _, day := range f.Days {
			byDate[day.Date] = day.Net
		}
		labels, net := []string{}, []*float64{}
		for _, s := range w.Sessions {
			labels = append(labels, shortDate(s))
			net = append(net, byDate[s])
		}
		d.vBars(labels, [][]*float64{net}, nil, nil, 100)
	}
	if f.Reason != "" {
		d.para(f.Reason, 8, cMuted)
	}

	d.section(SecNotable)
	if len(w.Announcements) > 0 {
		cols := []col{{"Date", 1, alignLeft}, {"Company", 2.2, alignLeft}, {"Category", 2.2, alignLeft}, {"Remarks", 3, alignLeft}}
		rows := [][]string{}
		for _, a := range w.Announcements {
			who := a.Symbol
			if who == "" {
				who = a.Company
			}
			rows = append(rows, []string{FormatDate(a.Date), who, a.Category, a.Remarks})
		}
		d.table(cols, rows, nil)
	} else {
		d.para("No notable announcements found for this week.", 8, cMuted)
	}
	d.para(w.AnncNote, 6.5, cMuted)
	d.gap(6)
	if len(w.Dividends) > 0 {
		cols := []col{{"Dividends declared or ex this week", 2.4, alignLeft}, {"Kind", 0.8, alignLeft}, {"DPS (LKR)", 1, alignRight},
			{"Announced", 1.1, alignRight}, {"Ex-dividend", 1.1, alignRight}, {"Payment", 1.1, alignRight}}
		rows := [][]string{}
		for _, dn := range w.Dividends {
			rows = append(rows, []string{dn.Symbol, dn.Kind, FormatValue(dn.DPS, "lkr"), FormatDate(dn.AnnouncedOn), FormatDate(dn.XDDate), FormatDate(dn.PaymentDate)})
		}
		d.table(cols, rows, nil)
	} else {
		d.para("No dividends declared or going ex-dividend this week in the stored dividend history.", 8, cMuted)
	}

	d.section(SecUpcoming)
	if len(w.Upcoming) > 0 {
		cols := []col{{"Date", 1, alignLeft}, {"Symbol", 1, alignLeft}, {"Event", 4, alignLeft}}
		rows := [][]string{}
		for _, u := range w.Upcoming {
			rows = append(rows, []string{FormatDate(u.Date), u.Symbol, u.Text})
		}
		d.table(cols, rows, nil)
	} else {
		d.para("No dividend dates or market holidays in the next two weeks.", 8, cMuted)
	}

	d.section(SecSources)
	for _, s := range w.Sources {
		line := s.Section + ": " + s.Text
		if s.AsOf != "" {
			line += " (as of " + s.AsOf + ")"
		}
		d.para(line, 7.5, cInk)
	}
	for _, n := range w.Notes {
		d.para("Note: "+n, 7, cMuted)
	}
	d.gap(4)
	d.para(w.Disclaimer, 7, cMuted)

	out, err := d.bytes()
	return Rendered{PDF: out, Sections: d.sections, Pages: d.page}, err
}

func shortDate(d string) string {
	f := FormatDate(d)
	if len(f) >= 6 && f != d {
		return f[:6]
	}
	return d
}

func rangeText(ix IndexPerf) string {
	if ix.Low == nil || ix.High == nil {
		return "n/a"
	}
	return FormatValue(ix.Low, "int") + " to " + FormatValue(ix.High, "int")
}

// TearSheetPDF gathers, assembles and renders a company tear-sheet. It is
// the entry point for other packages (for example to email the report).
func TearSheetPDF(ctx context.Context, st *store.MarketStore, symbol string, now time.Time) ([]byte, *TearSheet, error) {
	in, err := GatherTearSheet(ctx, st, symbol, now)
	if err != nil {
		return nil, nil, err
	}
	ts := BuildTearSheet(in)
	r, err := RenderTearSheet(ts)
	if err != nil {
		return nil, nil, err
	}
	return r.PDF, &ts, nil
}

// MarketWrapPDF gathers, assembles and renders the weekly market wrap for the
// week containing ref (use DefaultWeekRef for the latest week).
func MarketWrapPDF(ctx context.Context, st *store.MarketStore, ref, now time.Time) ([]byte, *MarketWrap, error) {
	in, err := GatherMarketWrap(ctx, st, ref, now)
	if err != nil {
		return nil, nil, err
	}
	w := BuildMarketWrap(in)
	r, err := RenderMarketWrap(w)
	if err != nil {
		return nil, nil, err
	}
	return r.PDF, &w, nil
}

// LatestWeekRef is DefaultWeekRef on the default CSE calendar.
func LatestWeekRef(now time.Time) time.Time {
	return DefaultWeekRef(marketcal.Default(), now)
}
