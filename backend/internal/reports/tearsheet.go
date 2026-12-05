package reports

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// TearSheetInputs is everything BuildTearSheet reads. A nil block with an
// error string is reported as unavailable with that reason.
type TearSheetInputs struct {
	Symbol    string
	Now       time.Time
	Quote     *cse.StockQuote
	QuoteAsOf time.Time // capture time of the live quote list

	Candles   []cse.ChartPoint   // daily closes, oldest first
	Benchmark []db.IndexDailyRow // ASPI closes, oldest first

	Financials    *store.FinancialsView
	FinancialsErr string
	Valuation     *store.ValuationView
	ValuationErr  string
	Ownership     *store.StockOwnershipPayload
	OwnershipErr  string

	Announcements    []cse.Announcement
	AnnouncementsErr string
}

func f64(v float64) *float64 { return &v }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func round(v float64, dec int) float64 {
	p := math.Pow(10, float64(dec))
	return math.Round(v*p) / p
}

func ptr(v float64, ok bool) *float64 {
	if !ok || !finite(v) {
		return nil
	}
	return f64(v)
}

func copyPtr(p *float64) *float64 {
	if p == nil || !finite(*p) {
		return nil
	}
	v := *p
	return &v
}

func val(label string, v *float64, unit, basis, asOf, reason string) Value {
	x := Value{Label: label, Value: v, Unit: unit, Basis: basis, AsOf: asOf}
	if v == nil {
		x.Reason = reason
	}
	return x
}

// dateOnly trims an ISO timestamp to its date.
func dateOnly(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

// BuildTearSheet assembles the company tear-sheet.
func BuildTearSheet(in TearSheetInputs) TearSheet {
	sym := strings.ToUpper(strings.TrimSpace(in.Symbol))
	ts := TearSheet{Symbol: sym, GeneratedAt: in.Now.UTC(), Disclaimer: Disclaimer, Sections: TearSheetSections,
		Chart: []Series{}, KeyMetrics: []Value{}, Financials: []Table{}, Announcements: []Announcement{}, Sources: []Source{}}
	ts.Valuation.Graham, ts.Valuation.DCF, ts.Valuation.SectorRows = []Value{}, []Value{}, []SectorMetric{}
	ts.Dividends.Events = []DividendRow{}
	ts.Ownership.Summary, ts.Ownership.Top = []Value{}, []Holder{}

	q := in.Quote
	if q != nil {
		ts.Name, ts.Sector = q.Name, q.Sector
	}
	if fv := in.Financials; fv != nil {
		if ts.Name == "" {
			ts.Name = fv.CompanyName
		}
		if fv.Sector != "" {
			ts.Sector = fv.Sector
		}
	}
	if ts.Name == "" {
		ts.Name = sym
	}

	lastBar := cse.ChartPoint{}
	if n := len(in.Candles); n > 0 {
		lastBar = in.Candles[n-1]
	}
	// Price: the live quote when it traded, else the last stored close.
	switch {
	case q != nil && q.Price > 0:
		asOf := ""
		if !in.QuoteAsOf.IsZero() {
			asOf = in.QuoteAsOf.In(colombo).Format("2006-01-02 15:04")
		}
		ts.Price = val("Last price", f64(q.Price), "lkr", "CSE trade summary", asOf, "")
		ts.Change = val("Change", f64(round(q.Pct, 2)), "pct", "against the previous close", asOf, "")
	case lastBar.Price > 0:
		ts.Price = val("Last close", f64(lastBar.Price), "lkr", "stored daily close", lastBar.Date, "")
		ts.Change = val("Change", nil, "pct", "", "", "no live quote")
	default:
		ts.Price = val("Last price", nil, "lkr", "", "", "no quote or stored close for this symbol")
		ts.Change = val("Change", nil, "pct", "", "", "no quote")
	}

	ts.buildChart(in)
	ts.buildKeyMetrics(in, lastBar)
	ts.buildValuation(in)
	ts.buildFinancials(in)
	ts.buildDividends(in)
	ts.buildOwnership(in)
	ts.buildAnnouncements(in)
	ts.buildSources(in)
	return ts
}

var colombo = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return l
	}
	return time.FixedZone("+0530", 5*3600+1800)
}()

// chartWindow is the price chart span.
const chartWindowDays = 365

func (ts *TearSheet) buildChart(in TearSheetInputs) {
	if len(in.Candles) == 0 {
		ts.ChartNote = "no stored daily closes for this symbol"
		return
	}
	last, err := time.Parse("2006-01-02", in.Candles[len(in.Candles)-1].Date)
	if err != nil {
		ts.ChartNote = "stored closes have no dates"
		return
	}
	cut := last.AddDate(0, 0, -chartWindowDays).Format("2006-01-02")
	stock := Series{Name: ts.Symbol, Points: []Point{}}
	for _, c := range in.Candles {
		if c.Date >= cut && c.Price > 0 {
			stock.Points = append(stock.Points, Point{Date: c.Date, Value: c.Price})
		}
	}
	if len(stock.Points) < 2 {
		ts.ChartNote = "fewer than two closes in the last year"
		ts.Chart = append(ts.Chart, stock)
		return
	}
	ts.Chart = append(ts.Chart, stock)
	// ASPI rebased to the stock's first close on the first common date.
	first := stock.Points[0]
	var base float64
	for _, b := range in.Benchmark {
		if b.Date >= first.Date && b.Close > 0 {
			base = b.Close
			break
		}
	}
	if base > 0 {
		bench := Series{Name: "ASPI (rebased)", Points: []Point{}}
		for _, b := range in.Benchmark {
			if b.Date >= first.Date && b.Date <= stock.Points[len(stock.Points)-1].Date && b.Close > 0 {
				bench.Points = append(bench.Points, Point{Date: b.Date, Value: round(b.Close/base*first.Value, 4)})
			}
		}
		if len(bench.Points) >= 2 {
			ts.Chart = append(ts.Chart, bench)
		}
	}
	ts.ChartNote = fmt.Sprintf("Daily closes %s to %s (%d sessions); ASPI rebased to the first close.",
		first.Date, stock.Points[len(stock.Points)-1].Date, len(stock.Points))
}

// rangeStats returns the 52-week high and low and the one-year return from
// daily bars (oldest first).
func rangeStats(bars []cse.ChartPoint) (hi, lo, ret *float64) {
	if len(bars) == 0 {
		return nil, nil, nil
	}
	last := bars[len(bars)-1]
	lt, err := time.Parse("2006-01-02", last.Date)
	if err != nil {
		return nil, nil, nil
	}
	cut := lt.AddDate(-1, 0, 0).Format("2006-01-02")
	h, l := 0.0, math.Inf(1)
	var base float64
	for _, b := range bars {
		if b.Price <= 0 {
			continue
		}
		if b.Date <= cut {
			base = b.Price // last close on or before the cut
			continue
		}
		h = math.Max(h, math.Max(b.High, b.Price))
		if b.Low > 0 {
			l = math.Min(l, b.Low)
		}
		l = math.Min(l, b.Price)
	}
	if h > 0 {
		hi = f64(h)
	}
	if !math.IsInf(l, 1) {
		lo = f64(l)
	}
	if base > 0 && last.Price > 0 {
		ret = f64(round((last.Price/base-1)*100, 2))
	}
	return hi, lo, ret
}

func (ts *TearSheet) buildKeyMetrics(in TearSheetInputs, lastBar cse.ChartPoint) {
	q := in.Quote
	hi, lo, ret := rangeStats(in.Candles)
	barsAsOf := lastBar.Date
	ts.KeyMetrics = append(ts.KeyMetrics, ts.Price)
	var mcap *float64
	if q != nil && q.MarketCap > 0 {
		mcap = f64(q.MarketCap)
	}
	ts.KeyMetrics = append(ts.KeyMetrics,
		val("Market capitalisation", mcap, "lkrBig", "CSE trade summary", ts.Price.AsOf, "not published for this line"),
		val("52-week high", hi, "lkr", "stored daily bars", barsAsOf, "no stored closes in the last year"),
		val("52-week low", lo, "lkr", "stored daily bars", barsAsOf, "no stored closes in the last year"),
		val("1-year price return", ret, "pct", "close to close", barsAsOf, "history does not reach back a year"),
	)
	var pe, pb, dy *float64
	peBasis, pbBasis, dyBasis, dyAsOf := "", "", "", ""
	if q != nil {
		pe, pb, dy = copyPtr(q.PE), copyPtr(q.PB), copyPtr(q.DividendYield)
		peBasis, pbBasis, dyBasis, dyAsOf = q.PEBasis, q.PBBasis, q.DividendYieldBasis, q.DividendYieldAsOf
	}
	ts.KeyMetrics = append(ts.KeyMetrics,
		val("P/E", pe, "x", peBasis, "", "needs positive TTM EPS from parsed filings"),
		val("P/B", pb, "x", pbBasis, "", "needs NAV per share from parsed filings"),
		val("Dividend yield", dy, "pct", dyBasis, dyAsOf, "no dividends in the last twelve months or no price"),
	)
	var eps, navps, roe *float64
	epsBasis, asOf := "", ""
	if fv := in.Financials; fv != nil && fv.Statements != nil && fv.Statements.TTM != nil {
		t := fv.Statements.TTM
		if v, ok := t.Values[filings.MEPS]; ok {
			eps = f64(v)
		}
		if v, ok := t.Values[filings.MNAVPS]; ok {
			navps = f64(v)
		}
		if v, ok := t.Values[filings.MROE]; ok {
			roe = f64(round(v, 2))
		}
		epsBasis, asOf = "trailing twelve months, parsed filings", t.PeriodEnd
	}
	reason := "no parsed filings"
	if in.FinancialsErr != "" {
		reason = in.FinancialsErr
	}
	ts.KeyMetrics = append(ts.KeyMetrics,
		val("EPS (TTM)", eps, "lkr", epsBasis, asOf, reason),
		val("NAV per share", navps, "lkr", "latest balance sheet", asOf, reason),
		val("Return on equity (TTM)", roe, "pct", "TTM profit to owners / average equity", asOf, reason),
	)
	var turn *float64
	if q != nil && q.Turnover > 0 {
		turn = f64(q.Turnover)
	}
	ts.KeyMetrics = append(ts.KeyMetrics, val("Turnover today", turn, "lkrBig", "CSE trade summary", ts.Price.AsOf, "did not trade today"))
}

func (ts *TearSheet) buildValuation(in TearSheetInputs) {
	v := &ts.Valuation
	v.Disclaimer = store.ValuationDisclaimer
	vv := in.Valuation
	if vv == nil {
		reason := in.ValuationErr
		if reason == "" {
			reason = "valuation models need parsed filings"
		}
		v.Reasons = append(v.Reasons, reason)
		return
	}
	v.Available = true
	g := vv.Graham
	reason := strings.Join(g.Reasons, "; ")
	v.Graham = append(v.Graham,
		val("Graham number", copyPtr(g.GrahamNumber), "lkr", g.GrahamNumberFormula, "", reason),
		val("Margin of safety (Graham number)", copyPtr(g.GrahamNumberMOS), "pct", "(value - price) / value", "", reason),
		val("Graham intrinsic value", copyPtr(g.IntrinsicValue), "lkr", g.IntrinsicFormula, "", reason),
		val("Margin of safety (intrinsic)", copyPtr(g.IntrinsicMOS), "pct", "(value - price) / value", "", reason),
		val("Growth input", f64(g.Growth.Pct), "pct", g.Growth.Basis, "", ""),
	)
	d := vv.DCF
	v.DCFBasis = d.Formula
	var base *filings.DCFScenario
	for i := range d.Scenarios {
		if d.Scenarios[i].Name == "base" {
			base = &d.Scenarios[i]
		}
	}
	dreason := strings.Join(d.Reasons, "; ")
	if base != nil {
		if base.Reason != "" {
			dreason = base.Reason
		}
		v.DCF = append(v.DCF,
			val("DCF value per share (base case)", copyPtr(base.ValuePerShare), "lkr", d.BaseLabel, "", dreason),
			val("Upside to price", copyPtr(base.UpsidePct), "pct", "(value - price) / price", "", dreason),
			val("Growth, years 1 to "+fmt.Sprint(base.Years), f64(base.GrowthPct), "pct", d.Growth.Basis, "", ""),
			val("Terminal growth", f64(base.TerminalGrowthPct), "pct", "model assumption", "", ""),
			val("Discount rate", f64(base.DiscountPct), "pct", d.ERPBasis, vv.RiskFree.AsOf, ""),
		)
	} else {
		if dreason == "" {
			dreason = "no base scenario"
		}
		v.DCF = append(v.DCF, val("DCF value per share (base case)", nil, "lkr", "", "", dreason))
	}
	if s := vv.Snapshot; s != nil {
		v.Sector, v.SectorPeers = s.Sector, s.Members
		for _, m := range s.Metrics {
			unit := "x"
			if m.Unit == "%" || m.Unit == "pct" {
				unit = "pct"
			}
			v.SectorRows = append(v.SectorRows, SectorMetric{Label: m.Label, Unit: unit, Value: copyPtr(m.Value),
				Median: copyPtr(m.Median), Percentile: copyPtr(m.Percentile), Position: m.Position, Peers: m.Peers, Reason: m.Reason})
		}
	} else {
		v.Reasons = append(v.Reasons, "sector comparison unavailable")
	}
	v.Reasons = append(v.Reasons, vv.Notes...)
}

// metric row specs for the financial trend tables.
type rowSpec struct {
	key, label, unit string
}

func (ts *TearSheet) buildFinancials(in TearSheetInputs) {
	fv := in.Financials
	if fv == nil || fv.Statements == nil {
		ts.FinancialNote = "no parsed filings"
		if in.FinancialsErr != "" {
			ts.FinancialNote = in.FinancialsErr
		}
		return
	}
	f := fv.Statements
	revLabel := f.RevenueLabel
	if revLabel == "" {
		revLabel = "Revenue"
	}
	annual := []rowSpec{
		{filings.MRevenue, revLabel, "lkrBig"},
		{filings.MOperatingProfit, "Operating profit", "lkrBig"},
		{filings.MPATOwners, "Profit to owners", "lkrBig"},
		{filings.MEPS, "EPS", "lkr"},
		{filings.MNAVPS, "NAV per share", "lkr"},
		{filings.MROE, "ROE", "pct"},
		{filings.MNetMargin, "Net margin", "pct"},
		{filings.MCFO, "Operating cash flow", "lkrBig"},
	}
	if t := periodTable("Annual ("+f.Entity+")", f.Annual, 5, annual, func(p filings.PeriodRow) string {
		if p.FiscalYear != "" {
			return p.FiscalYear
		}
		return p.PeriodEnd
	}); t != nil {
		ts.Financials = append(ts.Financials, *t)
	}
	quarterly := []rowSpec{
		{filings.MRevenue, revLabel, "lkrBig"},
		{filings.MPATOwners, "Profit to owners", "lkrBig"},
		{filings.MEPS, "EPS", "lkr"},
		{"yoy:" + filings.MRevenue, revLabel + " YoY", "pct"},
		{"yoy:" + filings.MPATOwners, "Profit YoY", "pct"},
	}
	if t := periodTable("Quarterly", f.Quarters, 6, quarterly, func(p filings.PeriodRow) string {
		if p.Label != "" {
			return p.Label
		}
		return p.PeriodEnd
	}); t != nil {
		ts.Financials = append(ts.Financials, *t)
	}
	if len(ts.Financials) == 0 {
		ts.FinancialNote = "no annual or quarterly periods parsed yet"
	} else {
		ts.FinancialNote = fmt.Sprintf("From %d parsed filings, %s to %s. Values are as printed; n/a means not parsed.",
			f.Coverage.Documents, f.Coverage.FirstPeriod, f.Coverage.LastPeriod)
	}
}

// periodTable builds a table from newest-first period rows, printed oldest
// first (left to right). Rows with no value in any column are dropped.
func periodTable(title string, periods []filings.PeriodRow, max int, specs []rowSpec, label func(filings.PeriodRow) string) *Table {
	if len(periods) == 0 {
		return nil
	}
	if len(periods) > max {
		periods = periods[:max]
	}
	cols := make([]filings.PeriodRow, len(periods))
	for i := range periods {
		cols[len(periods)-1-i] = periods[i]
	}
	t := &Table{Title: title, Columns: []string{}, Rows: []TableRow{}}
	for _, p := range cols {
		t.Columns = append(t.Columns, label(p))
	}
	for _, s := range specs {
		row := TableRow{Label: s.label, Unit: s.unit, Cells: make([]*float64, len(cols))}
		has := false
		for i, p := range cols {
			m := p.Values
			key := s.key
			if strings.HasPrefix(key, "yoy:") {
				m, key = p.YoY, strings.TrimPrefix(key, "yoy:")
			}
			if v, ok := m[key]; ok && finite(v) {
				row.Cells[i] = f64(v)
				has = true
			}
		}
		if has {
			t.Rows = append(t.Rows, row)
		}
	}
	if len(t.Rows) == 0 {
		return nil
	}
	return t
}

func (ts *TearSheet) buildDividends(in TearSheetInputs) {
	d := &ts.Dividends
	fv := in.Financials
	if fv == nil {
		d.Reason = "dividend history needs the database"
		return
	}
	dv := fv.Dividends
	d.Basis = dv.Basis
	years := dv.Years
	if len(years) > 5 {
		years = years[:5]
	}
	if len(years) > 0 {
		t := &Table{Title: "By financial year", Columns: []string{}, Rows: []TableRow{
			{Label: "Dividend per share", Unit: "lkr"}, {Label: "Payout ratio", Unit: "pct"}, {Label: "Yield", Unit: "pct"}}}
		for i := len(years) - 1; i >= 0; i-- {
			y := years[i]
			col := y.FiscalYear
			if y.Partial {
				col += "*"
			}
			t.Columns = append(t.Columns, col)
			t.Rows[0].Cells = append(t.Rows[0].Cells, f64(y.DPS))
			t.Rows[1].Cells = append(t.Rows[1].Cells, copyPtr(y.PayoutPct))
			t.Rows[2].Cells = append(t.Rows[2].Cells, copyPtr(y.YieldPct))
		}
		for _, y := range years {
			if y.Partial {
				t.Note = "* financial year not complete yet"
			}
		}
		d.Years = t
	}
	for i, e := range dv.Events {
		if i >= 6 {
			break
		}
		d.Events = append(d.Events, DividendRow{FiscalYear: e.FiscalYear, Kind: e.Kind, DPS: copyPtr(e.DPS),
			XDDate: e.XDDate, PaymentDate: e.PaymentDate, YieldPct: copyPtr(e.YieldPct)})
	}
	if d.Years == nil && len(d.Events) == 0 {
		d.Reason = "no dividends found in CSE announcements"
	}
}

func (ts *TearSheet) buildOwnership(in TearSheetInputs) {
	o := &ts.Ownership
	op := in.Ownership
	if op == nil {
		o.Reason = in.OwnershipErr
		if o.Reason == "" {
			o.Reason = "no shareholder tables stored"
		}
		return
	}
	m := op.Matrix
	if len(m.Periods) == 0 {
		o.Reason = "no top-20 shareholder table parsed for this company yet"
	} else {
		latest := len(m.Periods) - 1
		o.AsOf = m.Periods[latest]
		var holders []Holder
		for _, h := range m.Holders {
			if !h.InLatest || latest >= len(h.Cells) || h.Cells[latest] == nil {
				continue
			}
			c := h.Cells[latest]
			holders = append(holders, Holder{Rank: c.Rank, Name: h.Name, Pct: ptr(c.Pct, c.Pct > 0), Shares: c.Shares, Foreign: h.Foreign})
		}
		sort.SliceStable(holders, func(i, j int) bool {
			ri, rj := holders[i].Rank, holders[j].Rank
			if ri == 0 {
				ri = 1 << 20
			}
			if rj == 0 {
				rj = 1 << 20
			}
			if ri != rj {
				return ri < rj
			}
			return holders[i].Shares > holders[j].Shares
		})
		if len(holders) > 10 {
			holders = holders[:10]
		}
		o.Top = append(o.Top, holders...)
		if op.Latest != nil {
			c := op.Latest
			o.Summary = append(o.Summary,
				val("Top 5 holders", f64(round(c.Top5Pct, 2)), "pct", "share of issued shares", c.AsOf, ""),
				val("Top 10 holders", f64(round(c.Top10Pct, 2)), "pct", "share of issued shares", c.AsOf, ""),
				val("Top 20 holders", f64(round(c.Top20Pct, 2)), "pct", "share of issued shares", c.AsOf, ""),
				val("Foreign in top 20", f64(round(c.ForeignPct, 2)), "pct", "foreign-classified rows (lower bound)", c.AsOf, ""),
			)
			o.Label, o.Rule = c.Label, c.LabelRule
		}
	}
	cl := op.Capital
	reason := cl.Reason
	if reason == "" {
		reason = "not disclosed"
	}
	basis := "public holding printed in the filing"
	if cl.FloatSource == "top20_estimate" {
		basis = "estimate from the top-20 table"
	}
	o.Summary = append(o.Summary, val("Public float", copyPtr(cl.FloatPct), "pct", basis, cl.FloatAsOf, reason))
	if cl.PublicHolders != nil {
		o.Summary = append(o.Summary, val("Public shareholders", f64(float64(*cl.PublicHolders)), "int", "filing", cl.FloatAsOf, ""))
	}
}

func (ts *TearSheet) buildAnnouncements(in TearSheetInputs) {
	if in.AnnouncementsErr != "" && len(in.Announcements) == 0 {
		ts.AnncReason = in.AnnouncementsErr
		return
	}
	list := append([]cse.Announcement(nil), in.Announcements...)
	sort.SliceStable(list, func(i, j int) bool { return annDate(list[i]) > annDate(list[j]) })
	for _, a := range list {
		if len(ts.Announcements) >= 8 {
			break
		}
		ts.Announcements = append(ts.Announcements, Announcement{Date: annDate(a), Category: strings.TrimSpace(a.Category),
			Remarks: clip(strings.Join(strings.Fields(a.Remarks), " "), 160)})
	}
	if len(ts.Announcements) == 0 {
		ts.AnncReason = "no announcements listed by CSE for this company"
	}
}

func annDate(a cse.Announcement) string {
	if a.DateISO != "" {
		return dateOnly(a.DateISO)
	}
	if a.Timestamp > 0 {
		return time.UnixMilli(a.Timestamp).In(colombo).Format("2006-01-02")
	}
	return a.Date
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func (ts *TearSheet) buildSources(in TearSheetInputs) {
	add := func(sec, text, asOf, url string) {
		ts.Sources = append(ts.Sources, Source{Section: sec, Text: text, AsOf: asOf, URL: url})
	}
	if ts.Price.Value != nil {
		add(SecKeyMetrics, "Price, change, market capitalisation and turnover: "+ts.Price.Basis, ts.Price.AsOf, "https://www.cse.lk")
	}
	if len(ts.Chart) > 0 && len(ts.Chart[0].Points) > 0 {
		p := ts.Chart[0].Points
		add(SecPriceChart, "Daily closes stored from CSE chart data; ASPI closes from CSE index history", p[len(p)-1].Date, "")
	}
	if fv := in.Financials; fv != nil && fv.Statements != nil {
		c := fv.Statements.Coverage
		add(SecFinancials, fmt.Sprintf("Financial statements parsed from %d CSE filings (%s figures)", c.Documents, fv.Statements.Entity), c.LastPeriod, "")
		if fv.Dividends.Basis != "" {
			add(SecDividends, fv.Dividends.Basis, "", "")
		}
	}
	if vv := in.Valuation; vv != nil {
		rf := "no risk-free rate available"
		if vv.RiskFree.Pct != nil {
			rf = fmt.Sprintf("risk-free rate %.2f%% (%s)", *vv.RiskFree.Pct, vv.RiskFree.Label)
		}
		add(SecValuation, "Graham and DCF computed from parsed filings; "+rf+"; sector medians over official-sector peers", vv.RiskFree.AsOf, "")
	}
	if ts.Ownership.AsOf != "" {
		add(SecOwnership, "Top-20 shareholder table printed in the company's filing", ts.Ownership.AsOf, "")
	}
	if len(ts.Announcements) > 0 {
		add(SecAnnouncements, "CSE company announcements", ts.Announcements[0].Date, "https://www.cse.lk")
	}
	if fv := in.Financials; fv != nil {
		ts.Notes = append(ts.Notes, fv.Notes...)
	}
	if ts.Valuation.Available && len(ts.Valuation.Reasons) > 0 {
		ts.Notes = append(ts.Notes, ts.Valuation.Reasons...)
	}
}
