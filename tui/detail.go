package main

import (
	"fmt"
	"strings"
)

// detailView is the full-screen stock detail: quote, price chart from stored
// daily candles, key financials, valuation and an ownership summary. It is
// one scrollable column of lines.
func (m model) detailView() []string {
	d := m.detail
	all := m.detailLines()
	h := m.bodyHeight() + 1
	maxScroll := max(0, len(all)-h)
	if d.scroll > maxScroll {
		d.scroll = maxScroll
	}
	return all[d.scroll:]
}

func (m model) detailLines() []string {
	d := m.detail
	w := max(40, m.width-2)
	var out []string
	add := func(lines ...string) { out = append(out, lines...) }
	section := func(title string) { add("", amberStyle.Render(title)) }

	// Quote.
	q, ok := m.bySymbol[d.symbol]
	if ok {
		sector := q.Sector
		if sector == "" {
			sector = naText
		} else if !q.officialSector() {
			sector += " (unofficial)"
		}
		add(fmt.Sprintf("%s  %s  ·  %s", amberStyle.Render(d.symbol), headStyle.Render(q.Name), mutedStyle.Render(sector)))
		add(fmt.Sprintf("LKR %.2f %s (%s)  ·  Day %.2f – %.2f  ·  Vol %s  ·  T/O %s  ·  Mkt cap %s  ·  RSI-14 %s",
			q.Price, fmtPct(q.Pct), tone(q.Change, fmt.Sprintf("%+.2f", q.Change)), q.Low, q.High,
			fmtCompact(float64(q.Volume)), fmtCompact(q.Turnover), fmtCompact(q.MarketCap), strings.TrimSpace(fmtNum(q.RSI14, 1, 0))))
	} else {
		name := ""
		if d.fin != nil {
			name = d.fin.CompanyName
		}
		add(amberStyle.Render(d.symbol)+"  "+headStyle.Render(name), mutedStyle.Render("Not in today's quote list; live price n/a."))
	}

	// Price chart.
	rng := chartRanges[d.rangeIdx]
	var ranges []string
	for i, r := range chartRanges {
		if i == d.rangeIdx {
			ranges = append(ranges, amberStyle.Render("["+r.label+"]"))
		} else {
			ranges = append(ranges, mutedStyle.Render(r.label))
		}
	}
	section("PRICE · daily close from stored candles  " + strings.Join(ranges, " "))
	switch {
	case d.pending["candles"]:
		add(mutedStyle.Render("Loading history…"))
	case d.candlesErr != nil:
		add(redStyle.Render("History: " + d.candlesErr.Error()))
	default:
		pts := lastN(d.candles, rng.days)
		chartH := clamp(m.bodyHeight()/3, 6, 14)
		add(priceChart(pts, w, chartH)...)
		if len(pts) >= 2 {
			lo, hi := pts[0].P, pts[0].P
			for _, p := range pts {
				lo, hi = min(lo, p.P), max(hi, p.P)
			}
			note := fmt.Sprintf("%d sessions · range %.2f – %.2f · change %s", len(pts), lo, hi, strings.TrimSpace(fmtPctPtr(periodReturn(pts), 0)))
			if len(d.candles)*10 < rng.days*9 {
				note += mutedStyle.Render(fmt.Sprintf(" · only %d stored sessions", len(d.candles)))
			}
			add(mutedStyle.Render(note))
		}
	}

	// Key financials.
	section("KEY FINANCIALS")
	switch {
	case d.pending["financials"]:
		add(mutedStyle.Render("Loading…"))
	case d.finErr != nil:
		add(redStyle.Render("Financials: " + d.finErr.Error()))
	case d.fin != nil:
		add(m.financialLines(d.fin, w)...)
	}

	// Valuation.
	section("VALUATION")
	switch {
	case d.pending["valuation"]:
		add(mutedStyle.Render("Loading…"))
	case d.valErr != nil:
		add(redStyle.Render("Valuation: " + d.valErr.Error()))
	case d.val != nil:
		add(valuationLines(d.val, w)...)
	}

	// Ownership.
	section("OWNERSHIP")
	switch {
	case d.pending["ownership"]:
		add(mutedStyle.Render("Loading…"))
	case d.ownErr != nil:
		add(redStyle.Render("Ownership: " + d.ownErr.Error()))
	case d.own != nil:
		add(ownershipLines(d.own, w)...)
	}
	add("", mutedStyle.Render("Figures come from parsed CSE filings and stored prices; n/a means the input was not available. Not investment advice."))
	return out
}

// statementFields are the TTM lines shown in key financials, in order.
var statementFields = []struct{ key, label string }{
	{"revenue", ""}, {"operatingProfit", "Operating profit"}, {"patOwners", "Profit to owners"},
	{"eps", "EPS"}, {"cfo", "Operating cash flow"}, {"fcf", "Free cash flow"},
}

func (m model) financialLines(f *financialsView, w int) []string {
	var out []string
	st := f.Statements
	cov := st.Coverage
	if cov.Quarters == 0 && st.TTM == nil && len(st.Annual) == 0 {
		msg := "No parsed filings for this stock yet."
		if len(st.Notes) > 0 {
			msg += " " + strings.Join(st.Notes, "; ")
		}
		return append(out, mutedStyle.Render(msg))
	}
	out = append(out, mutedStyle.Render(fmt.Sprintf("%d quarters parsed · latest period %s · %d documents", cov.Quarters, firstNonEmpty(cov.LastPeriod, naText), cov.Documents)))
	if st.TTM != nil {
		var cells []string
		for _, fld := range statementFields {
			label := fld.label
			if fld.key == "revenue" {
				label = firstNonEmpty(st.RevenueLabel, "Revenue")
			}
			v, ok := st.TTM.Values[fld.key]
			if !ok {
				v, ok = st.TTM.TTM[fld.key]
			}
			val := mutedStyle.Render(naText)
			if ok {
				if fld.key == "eps" {
					val = fmt.Sprintf("%.2f", v)
				} else {
					val = fmtCompact(v)
				}
				if y, ok := st.TTM.YoY[fld.key]; ok {
					val += " " + tone(y, fmt.Sprintf("(%+.0f%% YoY)", y))
				}
			}
			cells = append(cells, mutedStyle.Render(label+": ")+val)
		}
		label := firstNonEmpty(st.TTM.Label, st.TTM.PeriodEnd)
		if !strings.Contains(label, "TTM") {
			label = "TTM " + label
		}
		out = append(out, headStyle.Render(label))
		out = append(out, wrapCells(cells, w)...)
	}
	for _, g := range f.Ratios {
		var cells []string
		for _, r := range g.Ratios {
			cells = append(cells, mutedStyle.Render(r.Label+" ")+ratioValue(r))
		}
		if len(cells) == 0 {
			continue
		}
		prefix := padRight(g.Label, 16)
		for i, l := range wrapCells(cells, w-17) {
			if i == 0 {
				out = append(out, headStyle.Render(prefix)+" "+l)
			} else {
				out = append(out, strings.Repeat(" ", 17)+l)
			}
		}
	}
	return out
}

func ratioValue(r ratio) string {
	if r.Value == nil {
		return mutedStyle.Render(naText)
	}
	v := *r.Value
	s := ""
	switch r.Unit {
	case "%", "pct", "percent":
		s = fmt.Sprintf("%.1f%%", v)
	case "x", "times":
		s = fmt.Sprintf("%.2fx", v)
	case "LKR", "lkr":
		if v > -1e4 && v < 1e4 {
			s = fmt.Sprintf("%.2f", v)
		} else {
			s = fmtCompact(v)
		}
	default:
		s = fmt.Sprintf("%.2f", v)
	}
	if r.Flagged {
		s += redStyle.Render("!")
	}
	return s
}

// wrapCells joins styled cells with separators, wrapping at width w.
func wrapCells(cells []string, w int) []string {
	var lines []string
	cur := ""
	for _, c := range cells {
		switch {
		case cur == "":
			cur = c
		case visibleWidth(cur)+3+visibleWidth(c) <= w:
			cur += "  ·  " + c
		default:
			lines = append(lines, cur)
			cur = c
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func valuationLines(v *valuationView, w int) []string {
	var out []string
	if s := v.Snapshot; s != nil && len(s.Metrics) > 0 {
		out = append(out, mutedStyle.Render(fmt.Sprintf("Versus %s (%d members), sector median in brackets:", firstNonEmpty(s.Sector, "sector"), s.Members)))
		var cells []string
		for _, mt := range s.Metrics {
			val := mutedStyle.Render(naText)
			if mt.Value != nil {
				val = fmt.Sprintf("%.2f", *mt.Value)
			}
			med := naText
			if mt.Median != nil {
				med = fmt.Sprintf("%.2f", *mt.Median)
			}
			cells = append(cells, mutedStyle.Render(mt.Label+" ")+val+mutedStyle.Render(" ("+med+")"))
		}
		out = append(out, wrapCells(cells, w)...)
	} else {
		out = append(out, mutedStyle.Render("No sector comparison available."))
	}
	g := v.Graham
	gn := mutedStyle.Render(naText)
	if g.GrahamNumber != nil {
		gn = fmt.Sprintf("%.2f", *g.GrahamNumber)
		if g.GrahamNumberMOS != nil {
			gn += " " + tone(*g.GrahamNumberMOS, fmt.Sprintf("(margin %+.0f%%)", *g.GrahamNumberMOS))
		}
	}
	iv := mutedStyle.Render(naText)
	if g.IntrinsicValue != nil {
		iv = fmt.Sprintf("%.2f", *g.IntrinsicValue)
		if g.IntrinsicMarginOfSafety != nil {
			iv += " " + tone(*g.IntrinsicMarginOfSafety, fmt.Sprintf("(margin %+.0f%%)", *g.IntrinsicMarginOfSafety))
		}
	}
	out = append(out, mutedStyle.Render("Graham number ")+gn+mutedStyle.Render("  ·  Graham intrinsic value ")+iv)
	if g.GrahamNumber == nil && len(g.Reasons) > 0 {
		out = append(out, mutedStyle.Render("  "+truncate(strings.Join(g.Reasons, "; "), w-2)))
	}
	var dcf []string
	for _, s := range v.DCF.Scenarios {
		val := mutedStyle.Render(naText)
		if s.ValuePerShare != nil {
			val = fmt.Sprintf("%.2f", *s.ValuePerShare)
			if s.UpsidePct != nil {
				val += " " + tone(*s.UpsidePct, fmt.Sprintf("(%+.0f%%)", *s.UpsidePct))
			}
		}
		dcf = append(dcf, mutedStyle.Render(s.Name+" ")+val)
	}
	if len(dcf) > 0 {
		label := "DCF"
		if v.DCF.BaseLabel != "" {
			label += " on " + v.DCF.BaseLabel
		}
		out = append(out, mutedStyle.Render(label+": ")+strings.Join(dcf, "  ·  "))
	}
	if len(v.DCF.Reasons) > 0 && len(dcf) == 0 {
		out = append(out, mutedStyle.Render("DCF n/a: "+truncate(strings.Join(v.DCF.Reasons, "; "), w-10)))
	}
	return out
}

func ownershipLines(o *ownershipView, w int) []string {
	var out []string
	c := o.Capital
	pct := func(p *float64) string {
		if p == nil {
			return mutedStyle.Render(naText)
		}
		return fmt.Sprintf("%.1f%%", *p)
	}
	line := mutedStyle.Render("Public float ") + pct(c.FloatPct)
	if c.FloatSource == "top20_estimate" {
		line += mutedStyle.Render(" (est. from top 20)")
	}
	if c.PublicHolders != nil {
		line += mutedStyle.Render(fmt.Sprintf(" · %.0f public holders", *c.PublicHolders))
	}
	line += mutedStyle.Render("  ·  Foreign ") + pct(c.ForeignPct)
	if c.ForeignAsOf != "" {
		line += mutedStyle.Render(" as of " + c.ForeignAsOf)
	}
	out = append(out, line)
	if l := o.Latest; l != nil {
		out = append(out, fmt.Sprintf("%s %.1f%%  ·  %s %.1f%%  ·  %s %.1f%%  ·  %s",
			mutedStyle.Render("Top 5"), l.Top5Pct, mutedStyle.Render("Top 10"), l.Top10Pct, mutedStyle.Render("Top 20"), l.Top20Pct,
			mutedStyle.Render(fmt.Sprintf("%s, as of %s", firstNonEmpty(l.Label, "concentration"), l.AsOf))))
		shown := 0
		for _, h := range o.Matrix.Holders {
			if !h.InLatest || shown >= 5 {
				continue
			}
			shown++
			tag := ""
			if h.Foreign {
				tag = cyanStyle.Render(" foreign")
			}
			out = append(out, fmt.Sprintf("  %2d. %s %s%s", h.LatestRank, padRight(h.Name, min(48, w-20)), padLeft(fmt.Sprintf("%.2f%%", h.LatestPct), 7), tag))
		}
	} else {
		msg := "No top-20 shareholder table parsed yet."
		if c.Reason != "" {
			msg += " " + c.Reason
		}
		out = append(out, mutedStyle.Render(msg))
	}
	if n := len(o.Dealings); n > 0 {
		dd := o.Dealings[0]
		out = append(out, mutedStyle.Render(fmt.Sprintf("Director dealings: %d on record; latest %s %s %.0f @ %.2f (%s)", n, dd.Director, dd.Side, dd.Quantity, dd.Price, firstNonEmpty(dd.TradeDate, naText))))
	}
	return out
}
