package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// col is a table column; cells are rendered already padded to w.
type col struct {
	title string
	w     int
	right bool
}

// fit pads or truncates a (possibly styled) cell to exactly w cells.
func fit(s string, w int, right bool) string {
	if ansi.StringWidth(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	gap := w - ansi.StringWidth(s)
	if gap <= 0 {
		return s
	}
	if right {
		return strings.Repeat(" ", gap) + s
	}
	return s + strings.Repeat(" ", gap)
}

func tableHeader(cols []col) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = fit(c.title, c.w, c.right)
	}
	return mutedStyle.Render("  " + strings.Join(parts, " "))
}

func tableRow(cols []col, cells []string, selected bool) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		v := ""
		if i < len(cells) {
			v = cells[i]
		}
		parts[i] = fit(v, c.w, c.right)
	}
	line := strings.Join(parts, " ")
	if selected {
		return amberStyle.Render("› ") + selectedRow.Render(line)
	}
	return "  " + line
}

// flexWidth gives the flexible column what is left of the screen width.
func flexWidth(total int, fixed []col, minW, maxW int) int {
	used := 2
	for _, c := range fixed {
		used += c.w + 1
	}
	return clamp(total-used, minW, maxW)
}

func (m model) bodyHeight() int { return max(3, m.height-6) }

func (m model) View() string {
	var b strings.Builder
	b.WriteString(m.headerLine() + "\n")
	b.WriteString(m.tabBar() + "\n")
	var body []string
	switch {
	case m.help:
		body = m.helpView()
	case m.detail != nil:
		body = m.detailView()
	default:
		body = m.tabView()
	}
	h := m.bodyHeight() + 1
	for len(body) < h {
		body = append(body, "")
	}
	if len(body) > h {
		body = body[:h]
	}
	for _, l := range body {
		b.WriteString(fit(l, m.width, false) + "\n")
	}
	b.WriteString(m.footer())
	return b.String()
}

func (m model) headerLine() string {
	ov := m.overview
	fx := naText
	if ov.FXUSD != nil {
		src := "3rd-party"
		if ov.FXUSD.Official {
			src = "CBSL"
		}
		fx = fmt.Sprintf("%.2f (%s)", ov.FXUSD.Rate, src)
	}
	status := ov.MarketStatus
	if status == "" {
		status = naText
	}
	parts := []string{
		amberStyle.Render("CSE MONITOR"),
		indexText("ASPI", ov.ASPI.Value, ov.ASPI.Pct),
		indexText("S&P SL20", ov.SNP.Value, ov.SNP.Pct),
		"T/O LKR " + fmtCompact(ov.Turnover),
		fmt.Sprintf("%s▲ %s▼", greenStyle.Render(fmt.Sprint(ov.Breadth.Advancers)), redStyle.Render(fmt.Sprint(ov.Breadth.Decliners))),
		"USD/LKR " + fx,
		"[" + status + "]",
	}
	if !m.market.loaded {
		msg := "loading market data…"
		if m.market.err != nil {
			msg = "market data n/a (backend unreachable)"
		}
		parts = append(parts[:1], mutedStyle.Render(msg))
	}
	return strings.Join(parts, "  ")
}

func (m model) tabBar() string {
	var b strings.Builder
	for i := tabID(0); i < tabCount; i++ {
		label := fmt.Sprintf("%d:%s", i+1, tabNames[i])
		if i == tabAlerts && m.unread > 0 {
			label += fmt.Sprintf(" (%d)", m.unread)
		}
		if i == m.tab {
			b.WriteString(tabActive.Render(label))
		} else {
			b.WriteString(tabInactive.Render(label))
		}
	}
	if m.detail != nil {
		b.WriteString("  " + amberStyle.Render("▸ "+m.detail.symbol))
	}
	return b.String()
}

func (m model) footer() string {
	if m.input != nil {
		return amberStyle.Render(m.input.label+": ") + m.input.text + amberStyle.Render("▏") + mutedStyle.Render("  Enter apply · Esc cancel")
	}
	left := m.status
	if left == "" {
		left = m.keyHint()
	}
	right := ""
	if m.market.at.IsZero() {
		right = "no data yet"
	} else {
		right = "updated " + m.market.at.Format("15:04:05")
	}
	if m.market.err != nil {
		right = redStyle.Render("market: " + truncate(m.market.err.Error(), 50))
	}
	gap := m.width - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 2 {
		return mutedStyle.Render(truncate(left, max(10, m.width-2)))
	}
	return mutedStyle.Render(left) + strings.Repeat(" ", gap) + mutedStyle.Render(right)
}

func (m model) keyHint() string {
	if m.detail != nil {
		return "j/k scroll · [ ] chart range · + add to watchlist · r reload · Esc back · ? help"
	}
	switch m.tab {
	case tabMarket:
		return "/ filter · s sort · S reverse · [ ] sector · c crossings · Enter detail · + watch · ? help"
	case tabScreener:
		return "[ ] preset · v columns · s sort · S reverse · Enter detail · ? help"
	case tabWatchlists:
		return "[ ] list · a add · d remove · Enter detail · ? help"
	case tabPortfolio:
		return "[ ] portfolio · Enter detail · ? help"
	case tabAlerts:
		return "f switch pane · m mark all read · Enter detail · ? help"
	case tabWire:
		return "[ ] news/announcements/filings · / filter · Enter detail · ? help"
	}
	return "1-7 tabs · j/k move · Enter detail · r refresh · ? help · q quit"
}

// stateLines renders loading, error and empty states consistently.
func stateLines(ls loadState, empty bool, emptyMsg string) []string {
	switch {
	case ls.err != nil && !ls.loaded:
		return []string{redStyle.Render("Error: " + ls.err.Error()), mutedStyle.Render("Press r to retry.")}
	case !ls.loaded:
		return []string{mutedStyle.Render("Loading…")}
	case empty:
		return []string{mutedStyle.Render(emptyMsg)}
	}
	return nil
}

func (m model) tabView() []string {
	switch m.tab {
	case tabMarket:
		return m.marketView()
	case tabSectors:
		return m.sectorsView()
	case tabScreener:
		return m.screenerView()
	case tabWatchlists:
		return m.watchlistsView()
	case tabPortfolio:
		return m.portfolioView()
	case tabAlerts:
		return m.alertsView()
	case tabWire:
		return m.wireView()
	}
	return nil
}

// ---- Market tape -----------------------------------------------------------

func (m model) marketView() []string {
	f := m.tape
	srt := tapeSorts[f.sortIdx]
	dir := "↓"
	if srt.desc == f.reverse {
		dir = "↑"
	}
	sector := "all sectors"
	if f.sector != "" {
		sector = f.sector
		for _, o := range m.sectors {
			if o.name == f.sector && !o.official {
				sector += " (unofficial)"
			}
		}
	}
	info := fmt.Sprintf("Sort: %s %s · Sector: %s", srt.label, dir, sector)
	if f.crossings {
		info += " · crossings only"
	}
	if f.query != "" {
		info += " · filter “" + f.query + "”"
	}
	info += fmt.Sprintf(" · %d of %d", len(m.tapeRows), len(m.stocks))
	lines := []string{cyanStyle.Render(info)}
	emptyMsg := "No stocks match. Press Esc to clear the filter, [ ] for another sector or c to toggle crossings."
	if len(m.stocks) == 0 {
		emptyMsg = "The backend has no quotes yet; it captures them from the CSE during market polls."
	}
	if st := stateLines(m.market, len(m.tapeRows) == 0, emptyMsg); st != nil {
		return append(lines, st...)
	}

	valueTitle, valueW := "TURNOVER", 9
	if f.crossings || srt.key == "crossing" {
		valueTitle = "CROSS VAL"
	}
	fixed := []col{
		{"SYMBOL", 11, false}, {"", 0, false}, {"PRICE", 9, true}, {"CHG %", 8, true},
		{"VOLUME", 8, true}, {valueTitle, valueW, true}, {"MKT CAP", 8, true}, {"P/E", 6, true}, {"DY %", 6, true},
	}
	showSector := m.width >= 150
	if showSector {
		fixed = append(fixed, col{"SECTOR", 26, false})
	}
	fixed[1] = col{"COMPANY", flexWidth(m.width, fixed, 14, 34), false}
	lines = append(lines, tableHeader(fixed))

	start, end := m.tapeList.window(len(m.tapeRows), m.bodyHeight()-2)
	for i := start; i < end; i++ {
		s := m.tapeRows[i]
		var value string
		if f.crossings || srt.key == "crossing" {
			if v, ok := crossingValueOf(s); ok {
				value = fmtCompact(v)
				if s.CrossingValueSource == "lastPriceEstimate" {
					value += "~"
				}
			} else {
				value = mutedStyle.Render(naText)
			}
		} else {
			value = fmtCompact(s.Turnover)
		}
		cells := []string{
			s.Symbol, s.Name, fmt.Sprintf("%.2f", s.Price), fmtPct(s.Pct),
			fmtCompact(float64(s.Volume)), value, fmtCompact(s.MarketCap),
			fmtNum(s.PE, 1, 6), fmtNum(s.DividendYield, 1, 6),
		}
		if showSector {
			sec := s.Sector
			if sec == "" {
				sec = mutedStyle.Render(naText)
			} else if !s.officialSector() {
				sec = mutedStyle.Render(sec + "*")
			}
			cells = append(cells, sec)
		}
		lines = append(lines, tableRow(fixed, cells, i == m.tapeList.cursor))
	}
	if f.crossings || srt.key == "crossing" {
		lines = append(lines, mutedStyle.Render("  Crossing value covers negotiated trades only; ~ marks a last-price estimate from the backend."))
	}
	return lines
}

// ---- Sector indices --------------------------------------------------------

func (m model) sectorsView() []string {
	lines := []string{cyanStyle.Render("CSE sector indices (official S&P/CSE sector classification)")}
	if st := stateLines(m.sectorsLS, len(m.sectorQuotes) == 0, "No sector index data yet; the backend fills it during market polls."); st != nil {
		return append(lines, st...)
	}
	cols := []col{{"INDEX", 10, false}, {"", 0, false}, {"VALUE", 10, true}, {"CHG", 8, true}, {"CHG %", 8, true}, {"TURNOVER", 9, true}, {"VOLUME", 8, true}, {"TRADES", 7, true}}
	cols[1] = col{"SECTOR", flexWidth(m.width, cols, 16, 40), false}
	lines = append(lines, tableHeader(cols))
	start, end := m.sectorList.window(len(m.sectorQuotes), m.bodyHeight()-2)
	for i := start; i < end; i++ {
		s := m.sectorQuotes[i]
		name := s.Name
		if name == "" {
			name = s.IndexName
		}
		lines = append(lines, tableRow(cols, []string{
			s.Symbol, name, fmt.Sprintf("%.2f", s.Value), tone(s.Change, fmt.Sprintf("%+.2f", s.Change)), fmtPct(s.Pct),
			fmtCompact(s.Turnover), fmtCompact(float64(s.Volume)), fmt.Sprint(s.Trades),
		}, i == m.sectorList.cursor))
	}
	return lines
}

// ---- Screener --------------------------------------------------------------

type scrCol struct {
	col
	sortKey string
	desc    bool
	cell    func(r screenerRow) string
}

func verdictTag(v *verdict) string {
	if v == nil {
		return ""
	}
	switch v.Label {
	case "cheap":
		return greenStyle.Render("▼")
	case "high":
		return redStyle.Render("▲")
	}
	return mutedStyle.Render("•")
}

var screenerViews = []struct {
	name string
	cols []scrCol
}{
	{"overview", []scrCol{
		{col{"PRICE", 9, true}, "price", true, func(r screenerRow) string { return fmt.Sprintf("%.2f", r.Price) }},
		{col{"CHG %", 8, true}, "pct", true, func(r screenerRow) string { return fmtPct(r.Pct) }},
		{col{"TURNOVER", 9, true}, "turnover", true, func(r screenerRow) string { return fmtCompact(r.Turnover) }},
		{col{"MKT CAP", 8, true}, "marketCap", true, func(r screenerRow) string { return fmtCompact(r.MarketCap) }},
		{col{"P/E", 7, true}, "pe", false, func(r screenerRow) string { return fmtNum(r.PE, 1, 6) + verdictTag(r.PEVerdict) }},
		{col{"P/B", 7, true}, "pb", false, func(r screenerRow) string { return fmtNum(r.PB, 2, 6) + verdictTag(r.PBVerdict) }},
		{col{"DY %", 7, true}, "dividendYield", true, func(r screenerRow) string { return fmtNum(r.DividendYield, 1, 6) + verdictTag(r.DYVerdict) }},
		{col{"1Y %", 8, true}, "return1Y", true, func(r screenerRow) string { return fmtPctPtr(r.Return1Y, 8) }},
	}},
	{"technical", []scrCol{
		{col{"PRICE", 9, true}, "price", true, func(r screenerRow) string { return fmt.Sprintf("%.2f", r.Price) }},
		{col{"RSI14", 6, true}, "rsi14", true, func(r screenerRow) string { return fmtNum(r.RSI14, 1, 6) }},
		{col{"1W %", 7, true}, "return1W", true, func(r screenerRow) string { return fmtPctPtr(r.Return1W, 7) }},
		{col{"1M %", 7, true}, "return1M", true, func(r screenerRow) string { return fmtPctPtr(r.Return1M, 7) }},
		{col{"3M %", 7, true}, "return3M", true, func(r screenerRow) string { return fmtPctPtr(r.Return3M, 7) }},
		{col{"vs SMA50", 8, true}, "sma50GapPct", true, func(r screenerRow) string { return fmtPctPtr(r.SMA50GapPct, 8) }},
		{col{"vs SMA200", 9, true}, "sma200GapPct", true, func(r screenerRow) string { return fmtPctPtr(r.SMA200GapPct, 9) }},
		{col{"52W POS", 7, true}, "pos52w", true, func(r screenerRow) string { return fmtNum(r.Pos52w, 0, 7) }},
		{col{"CROSS", 11, false}, "", false, func(r screenerRow) string {
			if r.CrossState == "" {
				return mutedStyle.Render(naText)
			}
			return strings.ReplaceAll(r.CrossState, "_", " ")
		}},
	}},
	{"fundamental", []scrCol{
		{col{"PRICE", 9, true}, "price", true, func(r screenerRow) string { return fmt.Sprintf("%.2f", r.Price) }},
		{col{"EPS TTM", 8, true}, "epsTtm", true, func(r screenerRow) string { return fmtNum(r.EPSTTM, 2, 8) }},
		{col{"EPS YoY", 8, true}, "epsYoyPct", true, func(r screenerRow) string { return fmtPctPtr(r.EPSYoYPct, 8) }},
		{col{"NAVPS", 8, true}, "navps", true, func(r screenerRow) string { return fmtNum(r.NAVPS, 2, 8) }},
		{col{"P/E", 7, true}, "pe", false, func(r screenerRow) string { return fmtNum(r.PE, 1, 6) + verdictTag(r.PEVerdict) }},
		{col{"P/B", 7, true}, "pb", false, func(r screenerRow) string { return fmtNum(r.PB, 2, 6) + verdictTag(r.PBVerdict) }},
		{col{"ROE %", 7, true}, "roe", true, func(r screenerRow) string { return fmtNum(r.ROE, 1, 7) }},
		{col{"FOREIGN", 8, true}, "foreignPct", true, func(r screenerRow) string { return fmtNum(r.ForeignPct, 1, 8) }},
	}},
	{"dividend", []scrCol{
		{col{"PRICE", 9, true}, "price", true, func(r screenerRow) string { return fmt.Sprintf("%.2f", r.Price) }},
		{col{"DY %", 7, true}, "dividendYield", true, func(r screenerRow) string { return fmtNum(r.DividendYield, 2, 6) + verdictTag(r.DYVerdict) }},
		{col{"DPS TTM", 8, true}, "dpsTtm", true, func(r screenerRow) string { return fmtNum(r.DPSTTM, 2, 8) }},
		{col{"EPS TTM", 8, true}, "epsTtm", true, func(r screenerRow) string { return fmtNum(r.EPSTTM, 2, 8) }},
		{col{"P/E", 7, true}, "pe", false, func(r screenerRow) string { return fmtNum(r.PE, 1, 6) + verdictTag(r.PEVerdict) }},
		{col{"1Y %", 8, true}, "return1Y", true, func(r screenerRow) string { return fmtPctPtr(r.Return1Y, 8) }},
	}},
	{"liquidity", []scrCol{
		{col{"PRICE", 9, true}, "price", true, func(r screenerRow) string { return fmt.Sprintf("%.2f", r.Price) }},
		{col{"TURNOVER", 9, true}, "turnover", true, func(r screenerRow) string { return fmtCompact(r.Turnover) }},
		{col{"VOLUME", 8, true}, "volume", true, func(r screenerRow) string { return fmtCompact(r.Volume) }},
		{col{"TRADES", 7, true}, "trades", true, func(r screenerRow) string { return fmt.Sprintf("%.0f", r.Trades) }},
		{col{"SURGE x", 8, true}, "turnoverSurge", true, func(r screenerRow) string { return fmtNum(r.TurnoverSurge, 1, 8) }},
		{col{"VOL Z", 6, true}, "volumeZ", true, func(r screenerRow) string { return fmtNum(r.VolumeZ, 1, 6) }},
		{col{"CROSS VAL", 9, true}, "crossingValue", true, func(r screenerRow) string { return fmtCompactPtr(r.CrossingValue, 9) }},
		{col{"FLOAT %", 8, true}, "floatPct", true, func(r screenerRow) string { return fmtNum(r.FloatPct, 1, 8) }},
	}},
}

func (m model) screenerView() []string {
	view := screenerViews[m.scrView]
	presetLabel := naText
	var preset *presetInfo
	if p := m.currentPreset(); p != nil {
		preset = p
		presetLabel = fmt.Sprintf("%s (%d/%d)", p.Label, m.presetIdx+1, len(m.presets))
	}
	sortLabel := "preset default"
	if m.scrSort >= 0 && m.scrSort < len(view.cols) {
		d := "↑"
		if m.scrDesc {
			d = "↓"
		}
		sortLabel = strings.ToLower(view.cols[m.scrSort].title) + " " + d
	}
	lines := []string{cyanStyle.Render(fmt.Sprintf("Preset: %s · Columns: %s · Sort: %s", presetLabel, view.name, sortLabel))}
	if preset != nil {
		desc := preset.Description
		if !preset.Available && preset.Unavailable != "" {
			desc = "Unavailable: " + preset.Unavailable
		}
		lines = append(lines, mutedStyle.Render(truncate(desc, m.width-2)))
	}
	if m.presetsLS.err != nil && !m.presetsLS.loaded {
		lines = append(lines, redStyle.Render("Presets: "+m.presetsLS.err.Error()))
	}
	empty := m.screener == nil || len(m.screener.Rows) == 0
	ls := m.screenerLS
	if m.screener != nil {
		ls.loaded = true
	}
	if st := stateLines(ls, empty, "No stocks match this preset right now."); st != nil {
		return append(lines, st...)
	}
	res := m.screener
	summary := fmt.Sprintf("%d of %d stocks", res.Matched, res.Total)
	if res.Excluded.Total > 0 {
		summary += fmt.Sprintf(" · %d excluded for missing data", res.Excluded.Total)
	}
	if m.screenerLS.loading {
		summary += " · refreshing…"
	}
	lines = append(lines, mutedStyle.Render(summary))

	cols := []col{{"SYMBOL", 11, false}, {"", 0, false}}
	for _, c := range view.cols {
		cols = append(cols, c.col)
	}
	showSector := m.width >= 170
	if showSector {
		cols = append(cols, col{"SECTOR", 24, false})
	}
	cols[1] = col{"COMPANY", flexWidth(m.width, cols, 12, 30), false}
	lines = append(lines, tableHeader(cols))
	start, end := m.scrList.window(len(res.Rows), m.bodyHeight()-len(lines))
	for i := start; i < end; i++ {
		r := res.Rows[i]
		cells := []string{r.Symbol, r.Name}
		for _, c := range view.cols {
			cells = append(cells, c.cell(r))
		}
		if showSector {
			sec := r.SectorLabel
			if sec == "" {
				sec = r.Sector
			}
			if !r.OfficialSector {
				sec = mutedStyle.Render(sec + "*")
			}
			cells = append(cells, sec)
		}
		lines = append(lines, tableRow(cols, cells, i == m.scrList.cursor))
	}
	return lines
}

// ---- Watchlists ------------------------------------------------------------

func (m model) sessionProblem() []string {
	if m.sessLS.err != nil {
		return []string{redStyle.Render("Could not start a session: " + m.sessLS.err.Error()),
			mutedStyle.Render("Per-user data needs the backend with PostgreSQL. Market tabs still work.")}
	}
	if m.sessLS.loaded && !m.session.Active {
		reason := m.session.Reason
		if reason == "" {
			reason = "the backend has no per-user storage"
		}
		return []string{mutedStyle.Render("Per-user data is unavailable: " + reason)}
	}
	if !m.sessLS.loaded {
		return []string{mutedStyle.Render("Starting session…")}
	}
	return nil
}

func (m model) watchlistsView() []string {
	if p := m.sessionProblem(); p != nil {
		return p
	}
	var tabs []string
	for i, wl := range m.watchlists {
		label := fmt.Sprintf("%s (%d)", wl.Name, len(wl.Symbols))
		if i == m.wlIdx {
			tabs = append(tabs, amberStyle.Render("["+label+"]"))
		} else {
			tabs = append(tabs, mutedStyle.Render(label))
		}
	}
	lines := []string{"Lists: " + strings.Join(tabs, "  ")}
	wl := m.currentWatchlist()
	if st := stateLines(m.wlLS, wl == nil, "No watchlists yet."); st != nil {
		return append(lines, st...)
	}
	if len(wl.Symbols) == 0 {
		return append(lines, mutedStyle.Render("This list is empty. Press a to add a symbol, or + on the market tape."))
	}
	cols := []col{{"SYMBOL", 11, false}, {"", 0, false}, {"PRICE", 9, true}, {"CHG %", 8, true}, {"VOLUME", 8, true}, {"TURNOVER", 9, true}, {"P/E", 6, true}, {"DY %", 6, true}, {"90D", 20, false}}
	cols[1] = col{"COMPANY", flexWidth(m.width, cols, 12, 34), false}
	lines = append(lines, tableHeader(cols))
	start, end := m.wlList.window(len(wl.Symbols), m.bodyHeight()-2)
	for i := start; i < end; i++ {
		sym := wl.Symbols[i]
		q, ok := m.bySymbol[strings.ToUpper(sym)]
		var cells []string
		if !ok {
			na := mutedStyle.Render(naText)
			cells = []string{sym, mutedStyle.Render("not in today's quote list"), na, na, na, na, na, na, ""}
		} else {
			cells = []string{sym, q.Name, fmt.Sprintf("%.2f", q.Price), fmtPct(q.Pct), fmtCompact(float64(q.Volume)),
				fmtCompact(q.Turnover), fmtNum(q.PE, 1, 6), fmtNum(q.DividendYield, 1, 6), tone(q.Pct, sparkline(q.Sparkline90D, 20))}
		}
		lines = append(lines, tableRow(cols, cells, i == m.wlList.cursor))
	}
	if !m.wlPersonal {
		lines = append(lines, mutedStyle.Render("  Default list (no personal session)."))
	}
	return lines
}

// ---- Portfolio -------------------------------------------------------------

func (m model) portfolioView() []string {
	if p := m.sessionProblem(); p != nil {
		return p
	}
	if st := stateLines(m.pfLS, len(m.portfolios) == 0, "No portfolios yet. Add trades in the web app (Portfolio desk) and they appear here."); st != nil {
		return st
	}
	var tabs []string
	for i, p := range m.portfolios {
		if i == m.pfIdx {
			tabs = append(tabs, amberStyle.Render("["+p.Name+"]"))
		} else {
			tabs = append(tabs, mutedStyle.Render(p.Name))
		}
	}
	lines := []string{"Portfolios: " + strings.Join(tabs, "  ")}
	s := m.pfSummary
	ls := m.pfSumLS
	if s != nil {
		ls.loaded = true
	}
	if st := stateLines(ls, s == nil, ""); st != nil {
		return append(lines, st...)
	}
	t := s.Totals
	pct := func(p *float64) string {
		if p == nil {
			return mutedStyle.Render(naText)
		}
		return fmtPct(*p)
	}
	lines = append(lines,
		fmt.Sprintf("Market value LKR %s · Cost %s · Unrealised %s (%s) · Day %s",
			fmtLKR(t.MarketValue), fmtLKR(t.Cost), tone(t.Unrealised, fmtLKR(t.Unrealised)), pct(t.UnrealisedPct), tone(t.DayChange, fmtLKR(t.DayChange))),
		fmt.Sprintf("Realised %s · Dividends %s · Total return %s (%s) · %d open positions",
			tone(t.Realised, fmtLKR(t.Realised)), fmtLKR(t.Dividends), tone(t.TotalReturn, fmtLKR(t.TotalReturn)), pct(t.TotalReturnPct), t.OpenPositions),
	)
	if t.MissingPrices > 0 {
		lines = append(lines, redStyle.Render(fmt.Sprintf("%d holding(s) have no price; their value is excluded.", t.MissingPrices)))
	}
	for _, w := range s.Warnings {
		lines = append(lines, mutedStyle.Render("! "+truncate(w, m.width-4)))
	}
	if len(s.Holdings) == 0 {
		return append(lines, mutedStyle.Render("No open holdings in this portfolio."))
	}
	cols := []col{{"SYMBOL", 11, false}, {"", 0, false}, {"SHARES", 10, true}, {"AVG COST", 9, true}, {"PRICE", 9, true}, {"VALUE", 10, true}, {"UNREAL", 10, true}, {"UNREAL %", 8, true}, {"DAY", 9, true}, {"WEIGHT", 7, true}}
	cols[1] = col{"COMPANY", flexWidth(m.width, cols, 10, 30), false}
	lines = append(lines, tableHeader(cols))
	start, end := m.pfList.window(len(s.Holdings), m.bodyHeight()-len(lines))
	for i := start; i < end; i++ {
		h := s.Holdings[i]
		price := fmtNum(h.Price, 2, 9)
		if h.PriceSource != "" && h.Price != nil {
			price = mutedStyle.Render(fmt.Sprintf("%.2f*", *h.Price))
		}
		lines = append(lines, tableRow(cols, []string{
			h.Symbol, h.Name, fmt.Sprintf("%.0f", h.Shares), fmt.Sprintf("%.2f", h.AvgCost), price,
			fmtCompact(h.MarketValue), tone(h.Unrealised, fmtCompact(h.Unrealised)), fmtPctPtr(h.UnrealisedPct, 8),
			tone(h.DayChange, fmtCompact(h.DayChange)), fmtNum(h.Weight, 1, 7),
		}, i == m.pfList.cursor))
	}
	return lines
}

// ---- Alerts ----------------------------------------------------------------

func (m model) alertsView() []string {
	if p := m.sessionProblem(); p != nil {
		return p
	}
	if st := stateLines(m.alertsLS, false, ""); st != nil {
		return st
	}
	h := m.bodyHeight() - 1
	ruleH := clamp(len(m.rules)+2, 3, h/3)
	evH := h - ruleH - 1

	focus := func(i int, title string) string {
		if m.alertFocus == i {
			return amberStyle.Render("▸ " + title)
		}
		return headStyle.Render("  " + title)
	}
	lines := []string{focus(0, fmt.Sprintf("NOTIFICATIONS · %d unread", m.unread))}
	if len(m.events) == 0 {
		lines = append(lines, mutedStyle.Render("  No notifications yet. Fired alerts, keyword monitor matches and topic events appear here."))
	}
	start, end := m.eventList.window(len(m.events), evH-1)
	for i := start; i < end; i++ {
		e := m.events[i]
		mark := " "
		if e.ReadAt == nil {
			mark = amberStyle.Render("●")
		}
		src := strings.ToUpper(e.Kind)
		if e.Source == "monitor" {
			src = violetStyle.Render("KEYWORD")
		}
		deliv := ""
		for _, d := range e.Deliveries {
			st := d.Status
			switch st {
			case "delivered":
				st = greenStyle.Render(d.Channel + " ✓")
			case "failed":
				st = redStyle.Render(d.Channel + " ✗")
			default:
				st = mutedStyle.Render(d.Channel + " " + st)
			}
			deliv += " " + st
		}
		text := e.Title
		if e.Message != "" {
			text += " — " + e.Message
		}
		line := fmt.Sprintf("%s %s %-8s %s", mark, mutedStyle.Render(e.CreatedAt.Local().Format("02 Jan 15:04")), src, text)
		line = fit(line, m.width-4-ansi.StringWidth(deliv), false) + deliv
		if m.alertFocus == 0 && i == m.eventList.cursor {
			line = selectedRow.Render(line)
		}
		lines = append(lines, "  "+line)
	}
	for len(lines) < evH {
		lines = append(lines, "")
	}
	lines = append(lines, focus(1, fmt.Sprintf("ALERT RULES · %d", len(m.rules))))
	if len(m.rules) == 0 {
		msg := "  No alert rules. Create them in the web app (Alerts desk)."
		if !m.alPersonal {
			msg = "  No personal session; alert rules are per user."
		}
		return append(lines, mutedStyle.Render(msg))
	}
	rs, re := m.ruleList.window(len(m.rules), ruleH-1)
	for i := rs; i < re; i++ {
		r := m.rules[i]
		state := greenStyle.Render("active")
		if !r.Active {
			state = mutedStyle.Render("paused")
		}
		if r.Triggered {
			state = amberStyle.Render("fired ")
		}
		ch := ""
		if len(r.Channels) > 0 {
			ch = mutedStyle.Render(" → " + strings.Join(r.Channels, ", "))
		}
		line := fmt.Sprintf("%s  %-11s %s  fired %d×%s", state, r.Symbol, r.Summary, r.FireCount, ch)
		if m.alertFocus == 1 && i == m.ruleList.cursor {
			line = selectedRow.Render(line)
		}
		lines = append(lines, "  "+line)
	}
	return lines
}

// ---- Wire ------------------------------------------------------------------

func (m model) wireView() []string {
	var modes []string
	for i, w := range wireModes {
		if i == m.wireMode {
			modes = append(modes, amberStyle.Render("["+w+"]"))
		} else {
			modes = append(modes, mutedStyle.Render(w))
		}
	}
	head := strings.Join(modes, "  ")
	if m.wireFilter != "" {
		head += cyanStyle.Render("  filter “" + m.wireFilter + "”")
	}
	lines := []string{head}
	n := m.rowCount()
	if st := stateLines(m.wireLS, n == 0, "Nothing on the wire yet."); st != nil {
		if m.wireMode != wireNews && m.annErr != nil {
			return append(lines, redStyle.Render("Announcements: "+m.annErr.Error()))
		}
		return append(lines, st...)
	}
	h := m.bodyHeight() - 3
	start, end := m.wireList.window(n, h)
	switch m.wireMode {
	case wireNews:
		rows := m.filteredNews()
		for i := start; i < end; i++ {
			it := rows[i]
			when := it.Date
			if t, err := time.Parse(time.RFC3339, it.PublishedAt); err == nil {
				when = t.Local().Format("02 Jan 15:04")
			}
			line := fmt.Sprintf("%s  %s  %s", mutedStyle.Render(padRight(when, 12)), cyanStyle.Render(padRight(it.Source, 18)), it.Title)
			lines = append(lines, m.wireRow(line, i))
		}
		if m.wireList.cursor < len(rows) {
			it := rows[m.wireList.cursor]
			lines = append(lines, "", mutedStyle.Render(truncate(firstNonEmpty(it.Summary, it.Link), m.width-2)))
		}
	case wireAnnouncements:
		rows := m.filteredAnns()
		for i := start; i < end; i++ {
			a := rows[i]
			sym := a.Symbol
			if sym == "" {
				sym = mutedStyle.Render(naText)
			}
			line := fmt.Sprintf("%s  %s  %s  %s", mutedStyle.Render(padRight(a.Date, 12)), padRight(sym, 11), cyanStyle.Render(padRight(a.Category, 28)), a.Company)
			lines = append(lines, m.wireRow(line, i))
		}
		if m.wireList.cursor < len(rows) && rows[m.wireList.cursor].Remarks != "" {
			lines = append(lines, "", mutedStyle.Render(truncate(rows[m.wireList.cursor].Remarks, m.width-2)))
		}
	default:
		rows := m.filteredFins()
		for i := start; i < end; i++ {
			f := rows[i]
			sym := f.Symbol
			if sym == "" {
				sym = mutedStyle.Render(naText)
			}
			line := fmt.Sprintf("%s  %s  %s  %s", mutedStyle.Render(padRight(f.UploadedDate, 12)), padRight(sym, 11), cyanStyle.Render(padRight(f.Type, 9)), f.Title)
			lines = append(lines, m.wireRow(line, i))
		}
		if m.wireList.cursor < len(rows) {
			lines = append(lines, "", mutedStyle.Render(truncate(rows[m.wireList.cursor].PDFURL, m.width-2)))
		}
	}
	return lines
}

func (m model) wireRow(line string, i int) string {
	line = fit(line, m.width-2, false)
	if i == m.wireList.cursor {
		return amberStyle.Render("› ") + selectedRow.Render(line)
	}
	return "  " + line
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ---- Help ------------------------------------------------------------------

var helpSections = []struct {
	title string
	keys  [][2]string
}{
	{"Global", [][2]string{
		{"1-7 / Tab / Shift+Tab", "switch tab (also L / H)"},
		{"j k / ↑ ↓", "move"}, {"g G / PgUp PgDn", "top, bottom, page"},
		{"Enter", "open stock detail"}, {"r", "refresh this view"},
		{"?", "toggle this help"}, {"Esc", "close detail, help or filter"}, {"q / Ctrl+C", "quit"},
	}},
	{"Market", [][2]string{
		{"/", "filter by symbol or name"}, {"s / S", "cycle sort column / reverse"},
		{"[ ]", "previous / next official sector"}, {"c", "crossings only (negotiated trades)"},
		{"+", "add to the selected watchlist"},
	}},
	{"Screener", [][2]string{
		{"[ ]", "previous / next preset"}, {"v", "column set: overview, technical, fundamental, dividend, liquidity"},
		{"s / S", "sort by a column / reverse"},
	}},
	{"Watchlists · Portfolio", [][2]string{
		{"[ ]", "previous / next list or portfolio"}, {"a / d", "add / remove symbol"},
	}},
	{"Alerts · Wire", [][2]string{
		{"f", "switch notifications / rules"}, {"m", "mark all notifications read"},
		{"[ ] / t", "news, announcements, filings"}, {"/", "filter the wire"},
	}},
	{"Stock detail", [][2]string{
		{"[ ] / ← →", "chart range 1M 3M 6M 1Y 2Y"}, {"j k", "scroll"}, {"+", "add to watchlist"},
	}},
}

func (m model) helpView() []string {
	var b strings.Builder
	for i, s := range helpSections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(amberStyle.Render(s.title) + "\n")
		for _, k := range s.keys {
			b.WriteString("  " + cyanStyle.Render(padRight(k[0], 24)) + k[1] + "\n")
		}
	}
	b.WriteString("\n" + mutedStyle.Render("Missing values show n/a; * marks a heuristic (unofficial) sector or a non-live price.\nPer-user data uses CSE_SESSION if set, otherwise a guest session stored on this machine."))
	box := boxStyle.Render(strings.TrimRight(b.String(), "\n"))
	return strings.Split(lipgloss.PlaceHorizontal(m.width, lipgloss.Center, box), "\n")
}

// indexText renders an index level; a zero level means the backend has not
// captured the index yet, so it shows n/a instead of 0.00.
func indexText(name string, value, pct float64) string {
	if value <= 0 {
		return name + " " + mutedStyle.Render(naText)
	}
	return fmt.Sprintf("%s %.2f %s", name, value, fmtPct(pct))
}
