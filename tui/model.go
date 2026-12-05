package main

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type tabID int

const (
	tabMarket tabID = iota
	tabSectors
	tabScreener
	tabWatchlists
	tabPortfolio
	tabAlerts
	tabWire
	tabCount
)

var tabNames = [tabCount]string{"MARKET", "SECTORS", "SCREENER", "WATCHLISTS", "PORTFOLIO", "ALERTS", "WIRE"}

// loadState tracks one data source: whether a request is in flight, the
// last error and when data last arrived.
type loadState struct {
	loading bool
	loaded  bool
	err     error
	at      time.Time
}

func (l *loadState) start() { l.loading = true }
func (l *loadState) done(err error) {
	l.loading = false
	l.err = err
	if err == nil {
		l.loaded = true
		l.at = time.Now()
	}
}

// prompt is a one-line text input (search filter, add symbol).
type prompt struct {
	kind  string // search | add
	label string
	text  string
}

// list is a cursor over n rows with a scroll offset.
type list struct{ cursor int }

func (l *list) move(d, n int) {
	if n == 0 {
		l.cursor = 0
		return
	}
	l.cursor = clamp(l.cursor+d, 0, n-1)
}

func (l *list) fix(n int) {
	if l.cursor >= n {
		l.cursor = max(0, n-1)
	}
}

// window returns the [start,end) rows to show for height h.
func (l list) window(n, h int) (int, int) {
	if h <= 0 {
		return 0, 0
	}
	start := 0
	if l.cursor >= h {
		start = l.cursor - h + 1
	}
	return start, min(n, start+h)
}

const wireNews, wireAnnouncements, wireFilings = 0, 1, 2

var wireModes = []string{"News", "CSE announcements", "Financial filings"}

type model struct {
	c       *client
	width   int
	height  int
	tab     tabID
	help    bool
	input   *prompt
	status  string
	session sessionInfo
	sessLS  loadState
	refresh time.Duration

	// Market tape.
	overview overviewResp
	stocks   []stockRow
	bySymbol map[string]stockRow
	market   loadState
	tape     tapeFilter
	tapeRows []stockRow
	sectors  []sectorOption
	tapeList list

	// Sector indices.
	sectorQuotes []sectorQuote
	sectorsLS    loadState
	sectorList   list

	// Screener.
	presets    []presetInfo
	presetsLS  loadState
	presetIdx  int
	scrView    int
	scrSort    int // index into the view's columns; -1 = preset default
	scrDesc    bool
	scrKey     string
	screener   *screenerResult
	screenerLS loadState
	scrList    list

	// Watchlists.
	watchlists []watchlist
	wlPersonal bool
	wlIdx      int
	wlLS       loadState
	wlList     list

	// Portfolios.
	portfolios []portfolio
	pfPersonal bool
	pfIdx      int
	pfLS       loadState
	pfSummary  *portfolioSummary
	pfSumLS    loadState
	pfList     list

	// Alerts and notifications.
	rules      []alertRule
	alPersonal bool
	events     []alertEvent
	unread     int
	alertsLS   loadState
	alertFocus int // 0 notifications, 1 rules
	eventList  list
	ruleList   list

	// Wire.
	news       []newsItem
	anns       []announcement
	fins       []financialReport
	wireLS     loadState
	annErr     error
	wireMode   int
	wireFilter string
	wireList   list

	// Stock detail overlay.
	detail *detailState
}

type detailState struct {
	symbol     string
	candles    []candle
	candlesErr error
	fin        *financialsView
	finErr     error
	val        *valuationView
	valErr     error
	own        *ownershipView
	ownErr     error
	pending    map[string]bool
	rangeIdx   int
	scroll     int
}

func newModel(c *client) model {
	return model{
		c:        c,
		refresh:  30 * time.Second,
		bySymbol: map[string]stockRow{},
		scrSort:  -1,
		width:    120,
		height:   40,
	}
}

func (m model) Init() tea.Cmd {
	m.market.start()
	return tea.Batch(fetchMarket(m.c), fetchSession(m.c), tickEvery(m.refresh))
}

// ensureTab starts the first load for a tab's data.
func (m *model) ensureTab() tea.Cmd {
	switch m.tab {
	case tabSectors:
		if !m.sectorsLS.loaded && !m.sectorsLS.loading {
			m.sectorsLS.start()
			return fetchSectors(m.c)
		}
	case tabScreener:
		var cmds []tea.Cmd
		if !m.presetsLS.loaded && !m.presetsLS.loading {
			m.presetsLS.start()
			cmds = append(cmds, fetchPresets(m.c))
		}
		if m.screener == nil && !m.screenerLS.loading {
			cmds = append(cmds, m.runScreener())
		}
		return tea.Batch(cmds...)
	case tabWatchlists:
		if !m.wlLS.loaded && !m.wlLS.loading && m.sessLS.loaded {
			m.wlLS.start()
			return fetchWatchlists(m.c)
		}
	case tabPortfolio:
		if !m.pfLS.loaded && !m.pfLS.loading && m.sessLS.loaded {
			m.pfLS.start()
			return fetchPortfolios(m.c)
		}
	case tabAlerts:
		if !m.alertsLS.loaded && !m.alertsLS.loading && m.sessLS.loaded {
			m.alertsLS.start()
			return fetchAlerts(m.c)
		}
	case tabWire:
		if !m.wireLS.loaded && !m.wireLS.loading {
			m.wireLS.start()
			return fetchWire(m.c)
		}
	}
	return nil
}

// reloadTab refreshes the current tab (r).
func (m *model) reloadTab() tea.Cmd {
	if m.detail != nil {
		sym := m.detail.symbol
		return m.openDetail(sym)
	}
	switch m.tab {
	case tabMarket:
		m.market.start()
		return fetchMarket(m.c)
	case tabSectors:
		m.sectorsLS.start()
		return fetchSectors(m.c)
	case tabScreener:
		m.presetsLS.start()
		return tea.Batch(fetchPresets(m.c), m.runScreener())
	case tabWatchlists:
		m.wlLS.start()
		return tea.Batch(fetchWatchlists(m.c), fetchMarket(m.c))
	case tabPortfolio:
		m.pfLS.start()
		return fetchPortfolios(m.c)
	case tabAlerts:
		m.alertsLS.start()
		return fetchAlerts(m.c)
	case tabWire:
		m.wireLS.start()
		return fetchWire(m.c)
	}
	return nil
}

func (m *model) runScreener() tea.Cmd {
	spec := screenerSpec{Limit: 300}
	if p := m.currentPreset(); p != nil {
		spec.Preset = p.ID
	}
	if m.scrSort >= 0 {
		cols := screenerViews[m.scrView].cols
		if m.scrSort < len(cols) && cols[m.scrSort].sortKey != "" {
			spec.Sort = cols[m.scrSort].sortKey
			spec.Dir = "asc"
			if m.scrDesc {
				spec.Dir = "desc"
			}
		}
	}
	m.scrKey = spec.key()
	m.screenerLS.start()
	return fetchScreener(m.c, spec)
}

func (m *model) currentPreset() *presetInfo {
	if m.presetIdx < 0 || m.presetIdx >= len(m.presets) {
		return nil
	}
	return &m.presets[m.presetIdx]
}

func (m *model) currentWatchlist() *watchlist {
	if m.wlIdx < 0 || m.wlIdx >= len(m.watchlists) {
		return nil
	}
	return &m.watchlists[m.wlIdx]
}

func (m *model) currentPortfolio() *portfolio {
	if m.pfIdx < 0 || m.pfIdx >= len(m.portfolios) {
		return nil
	}
	return &m.portfolios[m.pfIdx]
}

func (m *model) recomputeTape() {
	m.tapeRows = applyTape(m.stocks, m.tape)
	m.tapeList.fix(len(m.tapeRows))
}

func (m *model) openDetail(symbol string) tea.Cmd {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return nil
	}
	rangeIdx := 3 // 1Y
	if m.detail != nil && m.detail.symbol == symbol {
		rangeIdx = m.detail.rangeIdx
	}
	m.detail = &detailState{
		symbol:   symbol,
		rangeIdx: rangeIdx,
		pending:  map[string]bool{"candles": true, "financials": true, "valuation": true, "ownership": true},
	}
	return fetchDetail(m.c, symbol)
}

// selectedSymbol is the stock under the cursor on the current tab, if any.
func (m *model) selectedSymbol() string {
	switch m.tab {
	case tabMarket:
		if m.tapeList.cursor < len(m.tapeRows) {
			return m.tapeRows[m.tapeList.cursor].Symbol
		}
	case tabScreener:
		if m.screener != nil && m.scrList.cursor < len(m.screener.Rows) {
			return m.screener.Rows[m.scrList.cursor].Symbol
		}
	case tabWatchlists:
		if wl := m.currentWatchlist(); wl != nil && m.wlList.cursor < len(wl.Symbols) {
			return wl.Symbols[m.wlList.cursor]
		}
	case tabPortfolio:
		if m.pfSummary != nil && m.pfList.cursor < len(m.pfSummary.Holdings) {
			return m.pfSummary.Holdings[m.pfList.cursor].Symbol
		}
	case tabAlerts:
		if m.alertFocus == 0 && m.eventList.cursor < len(m.events) {
			return m.events[m.eventList.cursor].Symbol
		}
		if m.alertFocus == 1 && m.ruleList.cursor < len(m.rules) {
			return m.rules[m.ruleList.cursor].Symbol
		}
	case tabWire:
		switch m.wireMode {
		case wireAnnouncements:
			rows := m.filteredAnns()
			if m.wireList.cursor < len(rows) {
				return rows[m.wireList.cursor].Symbol
			}
		case wireFilings:
			rows := m.filteredFins()
			if m.wireList.cursor < len(rows) {
				return rows[m.wireList.cursor].Symbol
			}
		}
	}
	return ""
}

// rowCount is the number of rows in the current tab's list.
func (m *model) rowCount() int {
	switch m.tab {
	case tabMarket:
		return len(m.tapeRows)
	case tabSectors:
		return len(m.sectorQuotes)
	case tabScreener:
		if m.screener != nil {
			return len(m.screener.Rows)
		}
	case tabWatchlists:
		if wl := m.currentWatchlist(); wl != nil {
			return len(wl.Symbols)
		}
	case tabPortfolio:
		if m.pfSummary != nil {
			return len(m.pfSummary.Holdings)
		}
	case tabAlerts:
		if m.alertFocus == 0 {
			return len(m.events)
		}
		return len(m.rules)
	case tabWire:
		switch m.wireMode {
		case wireNews:
			return len(m.filteredNews())
		case wireAnnouncements:
			return len(m.filteredAnns())
		default:
			return len(m.filteredFins())
		}
	}
	return 0
}

func (m *model) currentList() *list {
	switch m.tab {
	case tabMarket:
		return &m.tapeList
	case tabSectors:
		return &m.sectorList
	case tabScreener:
		return &m.scrList
	case tabWatchlists:
		return &m.wlList
	case tabPortfolio:
		return &m.pfList
	case tabAlerts:
		if m.alertFocus == 0 {
			return &m.eventList
		}
		return &m.ruleList
	default:
		return &m.wireList
	}
}

func (m *model) wireQuery() string {
	return strings.ToLower(strings.TrimSpace(m.wireFilter))
}

func (m *model) filteredNews() []newsItem {
	q := m.wireQuery()
	if q == "" {
		return m.news
	}
	var out []newsItem
	for _, n := range m.news {
		if strings.Contains(strings.ToLower(n.Title+" "+n.Source+" "+n.Summary), q) {
			out = append(out, n)
		}
	}
	return out
}

func (m *model) filteredAnns() []announcement {
	q := m.wireQuery()
	if q == "" {
		return m.anns
	}
	var out []announcement
	for _, a := range m.anns {
		if strings.Contains(strings.ToLower(a.Company+" "+a.Symbol+" "+a.Category+" "+a.Remarks), q) {
			out = append(out, a)
		}
	}
	return out
}

func (m *model) filteredFins() []financialReport {
	q := m.wireQuery()
	if q == "" {
		return m.fins
	}
	var out []financialReport
	for _, f := range m.fins {
		if strings.Contains(strings.ToLower(f.Company+" "+f.Symbol+" "+f.Title), q) {
			out = append(out, f)
		}
	}
	return out
}
