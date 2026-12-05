package main

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tickMsg:
		cmds := []tea.Cmd{tickEvery(m.refresh)}
		if !m.market.loading {
			m.market.start()
			cmds = append(cmds, fetchMarket(m.c))
		}
		if m.tab == tabAlerts && m.sessLS.loaded && !m.alertsLS.loading {
			m.alertsLS.start()
			cmds = append(cmds, fetchAlerts(m.c))
		}
		return m, tea.Batch(cmds...)

	case marketMsg:
		m.market.done(msg.err)
		if msg.err == nil {
			m.overview = msg.overview
			m.stocks = msg.stocks
			m.bySymbol = make(map[string]stockRow, len(msg.stocks))
			for _, s := range msg.stocks {
				m.bySymbol[strings.ToUpper(s.Symbol)] = s
			}
			m.sectors = sectorList(msg.stocks)
			m.recomputeTape()
		}
		return m, nil

	case sessionMsg:
		m.sessLS.done(msg.err)
		m.session = msg.info
		if msg.err != nil {
			// Per-user tabs show the error; market data still works.
			m.sessLS.loaded = true
		}
		cmds := []tea.Cmd{m.ensureTab()}
		if !m.wlLS.loading && !m.wlLS.loaded {
			m.wlLS.start()
			cmds = append(cmds, fetchWatchlists(m.c))
		}
		return m, tea.Batch(cmds...)

	case sectorsMsg:
		m.sectorsLS.done(msg.err)
		if msg.err == nil {
			m.sectorQuotes = msg.quotes
			m.sectorList.fix(len(m.sectorQuotes))
		}
		return m, nil

	case presetsMsg:
		m.presetsLS.done(msg.err)
		if msg.err == nil {
			first := m.presets == nil
			m.presets = msg.presets
			m.presetIdx = clamp(m.presetIdx, 0, max(0, len(m.presets)-1))
			if first && len(m.presets) > 0 {
				return m, m.runScreener()
			}
		}
		return m, nil

	case screenerMsg:
		if msg.key != m.scrKey {
			return m, nil // a newer query superseded this one
		}
		m.screenerLS.done(msg.err)
		if msg.err == nil {
			m.screener = msg.result
			m.scrList.fix(len(m.screener.Rows))
		}
		return m, nil

	case watchlistsMsg:
		m.wlLS.done(msg.err)
		if msg.err == nil {
			m.watchlists = msg.lists
			m.wlPersonal = msg.personal
			m.wlIdx = clamp(m.wlIdx, 0, max(0, len(m.watchlists)-1))
			if wl := m.currentWatchlist(); wl != nil {
				m.wlList.fix(len(wl.Symbols))
			}
		}
		return m, nil

	case portfoliosMsg:
		m.pfLS.done(msg.err)
		if msg.err != nil {
			return m, nil
		}
		m.portfolios = msg.list
		m.pfPersonal = msg.personal
		m.pfIdx = clamp(m.pfIdx, 0, max(0, len(m.portfolios)-1))
		if p := m.currentPortfolio(); p != nil {
			m.pfSumLS.start()
			return m, fetchPortfolioSummary(m.c, p.ID)
		}
		m.pfSummary = nil
		return m, nil

	case pfSummaryMsg:
		if p := m.currentPortfolio(); p == nil || p.ID != msg.id {
			return m, nil
		}
		m.pfSumLS.done(msg.err)
		if msg.err == nil {
			m.pfSummary = msg.summary
			m.pfList.fix(len(m.pfSummary.Holdings))
		}
		return m, nil

	case alertsMsg:
		m.alertsLS.done(msg.err)
		if msg.err == nil {
			m.rules, m.events, m.unread, m.alPersonal = msg.rules, msg.events, msg.unread, msg.personal
			m.eventList.fix(len(m.events))
			m.ruleList.fix(len(m.rules))
		}
		return m, nil

	case wireMsg:
		err := msg.err
		if err != nil && msg.annErr != nil {
			m.wireLS.done(err)
			return m, nil
		}
		m.wireLS.done(nil)
		m.news, m.anns, m.fins, m.annErr = msg.news, msg.anns, msg.fins, msg.annErr
		if msg.err != nil {
			m.status = "News: " + msg.err.Error()
		}
		m.wireList.fix(m.rowCount())
		return m, nil

	case detailMsg:
		d := m.detail
		if d == nil || d.symbol != msg.symbol {
			return m, nil
		}
		delete(d.pending, msg.part)
		switch msg.part {
		case "candles":
			d.candlesErr = msg.err
			if v, ok := msg.data.(*struct {
				Candles []candle `json:"candles"`
			}); ok {
				d.candles = v.Candles
			}
		case "financials":
			d.finErr = msg.err
			if v, ok := msg.data.(*financialsView); ok {
				d.fin = v
			}
		case "valuation":
			d.valErr = msg.err
			if v, ok := msg.data.(*valuationView); ok {
				d.val = v
			}
		case "ownership":
			d.ownErr = msg.err
			if v, ok := msg.data.(*ownershipView); ok {
				d.own = v
			}
		}
		return m, nil

	case actionMsg:
		if msg.err != nil {
			m.status = "Error: " + msg.err.Error()
			return m, nil
		}
		m.status = msg.status
		if msg.reload != nil {
			return m, msg.reload(&m)
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.input != nil {
		return m.handlePrompt(msg)
	}
	if m.help {
		switch key {
		case "?", "esc", "q", "enter":
			m.help = false
		}
		return m, nil
	}
	switch key {
	case "q":
		if m.detail != nil {
			m.detail = nil
			return m, nil
		}
		return m, tea.Quit
	case "?":
		m.help = true
		return m, nil
	case "r":
		return m, m.reloadTab()
	}
	if m.detail != nil {
		return m.handleDetailKey(key)
	}
	if n := tabFromKey(key); n >= 0 {
		m.tab = tabID(n)
		m.status = ""
		return m, m.ensureTab()
	}
	switch key {
	case "tab", "L":
		m.tab = (m.tab + 1) % tabCount
		m.status = ""
		return m, m.ensureTab()
	case "shift+tab", "H":
		m.tab = (m.tab + tabCount - 1) % tabCount
		m.status = ""
		return m, m.ensureTab()
	case "up", "k":
		m.currentList().move(-1, m.rowCount())
		return m, nil
	case "down", "j":
		m.currentList().move(1, m.rowCount())
		return m, nil
	case "pgup", "ctrl+u":
		m.currentList().move(-m.bodyHeight()/2, m.rowCount())
		return m, nil
	case "pgdown", "ctrl+d":
		m.currentList().move(m.bodyHeight()/2, m.rowCount())
		return m, nil
	case "home", "g":
		m.currentList().cursor = 0
		return m, nil
	case "end", "G":
		m.currentList().move(m.rowCount(), m.rowCount())
		return m, nil
	case "enter":
		return m, m.openDetail(m.selectedSymbol())
	case "esc":
		m.status = ""
		if m.tab == tabMarket && m.tape.query != "" {
			m.tape.query = ""
			m.recomputeTape()
		}
		if m.tab == tabWire && m.wireFilter != "" {
			m.wireFilter = ""
			m.wireList.fix(m.rowCount())
		}
		return m, nil
	}

	switch m.tab {
	case tabMarket:
		return m.marketKey(key)
	case tabScreener:
		return m.screenerKey(key)
	case tabWatchlists:
		return m.watchlistKey(key)
	case tabPortfolio:
		return m.portfolioKey(key)
	case tabAlerts:
		return m.alertsKey(key)
	case tabWire:
		return m.wireKey(key)
	}
	return m, nil
}

func tabFromKey(k string) int {
	if len(k) == 1 && k[0] >= '1' && k[0] < '1'+byte(tabCount) {
		return int(k[0] - '1')
	}
	return -1
}

func (m model) handlePrompt(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.input
	apply := func() {
		if p.kind != "search" {
			return
		}
		if m.tab == tabWire {
			m.wireFilter = p.text
			m.wireList.cursor = 0
			m.wireList.fix(m.rowCount())
			return
		}
		m.tape.query = p.text
		m.tapeList.cursor = 0
		m.recomputeTape()
	}
	switch msg.Type {
	case tea.KeyEsc:
		if p.kind == "search" {
			p.text = ""
			apply()
		}
		m.input = nil
		return m, nil
	case tea.KeyEnter:
		m.input = nil
		if p.kind == "add" {
			sym := strings.ToUpper(strings.TrimSpace(p.text))
			if wl := m.currentWatchlist(); wl != nil && sym != "" {
				return m, addToWatchlist(m.c, wl.ID, sym)
			}
		}
		return m, nil
	case tea.KeyBackspace:
		if r := []rune(p.text); len(r) > 0 {
			p.text = string(r[:len(r)-1])
			apply()
		}
		return m, nil
	case tea.KeySpace:
		p.text += " "
		apply()
		return m, nil
	case tea.KeyRunes:
		p.text += string(msg.Runes)
		apply()
		return m, nil
	}
	return m, nil
}

func (m model) handleDetailKey(key string) (tea.Model, tea.Cmd) {
	d := m.detail
	switch key {
	case "esc", "backspace":
		m.detail = nil
	case "up", "k":
		d.scroll = max(0, d.scroll-1)
	case "down", "j":
		d.scroll++
	case "pgup", "ctrl+u":
		d.scroll = max(0, d.scroll-m.bodyHeight()/2)
	case "pgdown", "ctrl+d":
		d.scroll += m.bodyHeight() / 2
	case "home", "g":
		d.scroll = 0
	case "[", "left", "h":
		d.rangeIdx = max(0, d.rangeIdx-1)
	case "]", "right", "l":
		d.rangeIdx = min(len(chartRanges)-1, d.rangeIdx+1)
	case "+", "a":
		if wl := m.currentWatchlist(); wl != nil {
			return m, addToWatchlist(m.c, wl.ID, d.symbol)
		}
		m.status = "Open the watchlists tab (4) once to load your lists."
	}
	return m, nil
}

func (m model) marketKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "/":
		m.input = &prompt{kind: "search", label: "filter", text: m.tape.query}
	case "s":
		m.tape.sortIdx = (m.tape.sortIdx + 1) % len(tapeSorts)
		m.tape.reverse = false
		m.recomputeTape()
	case "S":
		m.tape.reverse = !m.tape.reverse
		m.recomputeTape()
	case "]", "[":
		m.tape.sector = cycleSector(m.sectors, m.tape.sector, key == "]")
		m.tapeList.cursor = 0
		m.recomputeTape()
	case "c":
		m.tape.crossings = !m.tape.crossings
		if m.tape.crossings {
			m.tape.sortIdx = sortIndex("crossing")
			m.tape.reverse = false
		}
		m.tapeList.cursor = 0
		m.recomputeTape()
	case "+", "a":
		sym := m.selectedSymbol()
		if wl := m.currentWatchlist(); wl != nil && sym != "" {
			return m, addToWatchlist(m.c, wl.ID, sym)
		}
		m.status = "Open the watchlists tab (4) once to load your lists."
	}
	return m, nil
}

func sortIndex(key string) int {
	for i, s := range tapeSorts {
		if s.key == key {
			return i
		}
	}
	return 0
}

// cycleSector moves to the next (or previous) sector; "" is "all sectors".
func cycleSector(opts []sectorOption, cur string, next bool) string {
	names := []string{""}
	for _, o := range opts {
		names = append(names, o.name)
	}
	idx := 0
	for i, n := range names {
		if strings.EqualFold(n, cur) {
			idx = i
		}
	}
	if next {
		idx = (idx + 1) % len(names)
	} else {
		idx = (idx + len(names) - 1) % len(names)
	}
	return names[idx]
}

func (m model) screenerKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "]", "[":
		if len(m.presets) == 0 {
			return m, nil
		}
		d := 1
		if key == "[" {
			d = len(m.presets) - 1
		}
		m.presetIdx = (m.presetIdx + d) % len(m.presets)
		m.scrSort = -1
		m.scrList.cursor = 0
		return m, m.runScreener()
	case "v":
		m.scrView = (m.scrView + 1) % len(screenerViews)
		m.scrSort = -1
		return m, m.runScreener()
	case "s":
		cols := screenerViews[m.scrView].cols
		for i := 1; i <= len(cols); i++ {
			next := (m.scrSort + i) % len(cols)
			if cols[next].sortKey != "" {
				m.scrSort = next
				m.scrDesc = cols[next].desc
				break
			}
		}
		m.scrList.cursor = 0
		return m, m.runScreener()
	case "S":
		if m.scrSort >= 0 {
			m.scrDesc = !m.scrDesc
			return m, m.runScreener()
		}
	}
	return m, nil
}

func (m model) watchlistKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "]", "[":
		if len(m.watchlists) == 0 {
			return m, nil
		}
		d := 1
		if key == "[" {
			d = len(m.watchlists) - 1
		}
		m.wlIdx = (m.wlIdx + d) % len(m.watchlists)
		m.wlList.cursor = 0
	case "a", "+":
		if m.currentWatchlist() != nil {
			m.input = &prompt{kind: "add", label: "add symbol"}
		}
	case "d", "x", "delete":
		if wl := m.currentWatchlist(); wl != nil {
			if sym := m.selectedSymbol(); sym != "" {
				return m, removeFromWatchlist(m.c, wl.ID, sym)
			}
		}
	}
	return m, nil
}

func (m model) portfolioKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "]", "[":
		if len(m.portfolios) == 0 {
			return m, nil
		}
		d := 1
		if key == "[" {
			d = len(m.portfolios) - 1
		}
		m.pfIdx = (m.pfIdx + d) % len(m.portfolios)
		m.pfSummary = nil
		m.pfList.cursor = 0
		m.pfSumLS.start()
		return m, fetchPortfolioSummary(m.c, m.portfolios[m.pfIdx].ID)
	}
	return m, nil
}

func (m model) alertsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "f", "left", "right", "h", "l":
		m.alertFocus = 1 - m.alertFocus
	case "m":
		if m.unread > 0 {
			return m, markAllRead(m.c)
		}
	}
	return m, nil
}

func (m model) wireKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "]", "[", "t":
		d := 1
		if key == "[" {
			d = len(wireModes) - 1
		}
		m.wireMode = (m.wireMode + d) % len(wireModes)
		m.wireList.cursor = 0
	case "/":
		m.input = &prompt{kind: "search", label: "filter", text: m.wireFilter}
	}
	return m, nil
}
