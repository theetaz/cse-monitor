package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type overviewResp struct {
	MarketStatus string  `json:"marketStatus"`
	Turnover     float64 `json:"turnover"`
	Trades       int64   `json:"trades"`
	ASPI         struct {
		Value float64 `json:"value"`
		Pct   float64 `json:"pct"`
	} `json:"aspi"`
	SNP struct {
		Value float64 `json:"value"`
		Pct   float64 `json:"pct"`
	} `json:"snp"`
	Breadth struct {
		Advancers int `json:"advancers"`
		Decliners int `json:"decliners"`
		Total     int `json:"total"`
	} `json:"breadth"`
	FXUSD *struct {
		Rate     float64 `json:"rate"`
		Official bool    `json:"official"`
	} `json:"fxUsd"`
}

type stockRow struct {
	Symbol         string    `json:"symbol"`
	ShortSymbol    string    `json:"shortSymbol"`
	Name           string    `json:"name"`
	Sector         string    `json:"sector"`
	Price          float64   `json:"price"`
	Pct            float64   `json:"pct"`
	Open           float64   `json:"open"`
	High           float64   `json:"high"`
	Low            float64   `json:"low"`
	Volume         int64     `json:"volume"`
	Turnover       float64   `json:"turnover"`
	MarketCap      float64   `json:"marketCap"`
	CrossingVolume int64     `json:"crossingVolume"`
	CrossingValue  float64   `json:"crossingValue"`
	RSI14          *float64  `json:"rsi14"`
	PE             *float64  `json:"pe"`
	PB             *float64  `json:"pb"`
	DividendYield  *float64  `json:"dividendYield"`
	Sparkline90D   []float64 `json:"sparkline90d"`
}

type dataMsg struct {
	overview  overviewResp
	stocks    []stockRow
	watchlist []string
	err       error
}

type tickMsg time.Time

type model struct {
	apiBase    string
	overview   overviewResp
	stocks     []stockRow
	watchlist  map[string]bool
	filtered   []stockRow
	mode       string // "active" | "gainers" | "losers" | "crossings" | "watchlist"
	searching  bool
	searchText string
	inspecting bool
	cursor     int
	width      int
	height     int
	loading    bool
	err        error
	updatedAt  time.Time
}

var (
	amberStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	tabActive    = lipgloss.NewStyle().Background(lipgloss.Color("208")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
	tabInactive  = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Padding(0, 1)
	greenStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	redStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	selectedRow  = lipgloss.NewStyle().Background(lipgloss.Color("237")).Bold(true)
	boxStyle     = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("238")).Padding(0, 1)
)

func fetchSnapshot(apiBase string) tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Timeout: 8 * time.Second}
		var ov overviewResp
		r1, err := client.Get(apiBase + "/api/v1/market/overview")
		if err != nil {
			return dataMsg{err: err}
		}
		defer r1.Body.Close()
		if err := json.NewDecoder(r1.Body).Decode(&ov); err != nil {
			return dataMsg{err: err}
		}

		r2, err := client.Get(apiBase + "/api/v1/market/stocks")
		if err != nil {
			return dataMsg{err: err}
		}
		defer r2.Body.Close()
		var sr struct {
			Stocks []stockRow `json:"stocks"`
		}
		if err := json.NewDecoder(r2.Body).Decode(&sr); err != nil {
			return dataMsg{err: err}
		}

		var wl struct {
			Symbols []string `json:"symbols"`
		}
		if r3, err := client.Get(apiBase + "/api/v1/watchlist"); err == nil {
			_ = json.NewDecoder(r3.Body).Decode(&wl)
			_ = r3.Body.Close()
		}

		return dataMsg{overview: ov, stocks: sr.Stocks, watchlist: wl.Symbols}
	}
}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) recomputeFilter() {
	q := strings.ToLower(strings.TrimSpace(m.searchText))
	list := make([]stockRow, 0, len(m.stocks))
	for _, s := range m.stocks {
		if q != "" && !strings.Contains(strings.ToLower(s.Symbol), q) && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		switch m.mode {
		case "crossings":
			if s.CrossingVolume <= 0 {
				continue
			}
		case "watchlist":
			if !m.watchlist[strings.ToUpper(s.Symbol)] {
				continue
			}
		}
		list = append(list, s)
	}
	switch m.mode {
	case "gainers":
		sort.Slice(list, func(i, j int) bool { return list[i].Pct > list[j].Pct })
	case "losers":
		sort.Slice(list, func(i, j int) bool { return list[i].Pct < list[j].Pct })
	case "crossings":
		sort.Slice(list, func(i, j int) bool { return crossingValue(list[i]) > crossingValue(list[j]) })
	default:
		sort.Slice(list, func(i, j int) bool { return list[i].Turnover > list[j].Turnover })
	}
	m.filtered = list
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(fetchSnapshot(m.apiBase), tickEvery(30*time.Second))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case dataMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.overview = msg.overview
			m.stocks = msg.stocks
			m.watchlist = make(map[string]bool, len(msg.watchlist))
			for _, sym := range msg.watchlist {
				m.watchlist[strings.ToUpper(sym)] = true
			}
			m.updatedAt = time.Now()
			m.recomputeFilter()
		}
	case tickMsg:
		return m, tea.Batch(fetchSnapshot(m.apiBase), tickEvery(30*time.Second))
	case tea.KeyMsg:
		if m.searching {
			switch msg.String() {
			case "esc", "enter":
				m.searching = false
			case "backspace":
				if len(m.searchText) > 0 {
					m.searchText = m.searchText[:len(m.searchText)-1]
					m.recomputeFilter()
				}
			default:
				if len(msg.String()) == 1 {
					m.searchText += msg.String()
					m.recomputeFilter()
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "r":
			m.loading = true
			return m, fetchSnapshot(m.apiBase)
		case "/":
			m.searching = true
			return m, nil
		case "esc":
			m.inspecting = false
			m.searchText = ""
			m.recomputeFilter()
		case "enter":
			if len(m.filtered) > 0 {
				m.inspecting = !m.inspecting
			}
		case "1":
			m.mode = "active"
			m.cursor = 0
			m.recomputeFilter()
		case "2":
			m.mode = "gainers"
			m.cursor = 0
			m.recomputeFilter()
		case "3":
			m.mode = "losers"
			m.cursor = 0
			m.recomputeFilter()
		case "4":
			m.mode = "crossings"
			m.cursor = 0
			m.recomputeFilter()
		case "5":
			m.mode = "watchlist"
			m.cursor = 0
			m.recomputeFilter()
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}
		}
	}
	return m, nil
}

func asciiSparkline(vals []float64) string {
	if len(vals) == 0 {
		return "no 90D trend"
	}
	bars := []rune("▁▂▃▄▅▆▇█")
	lo, hi := vals[0], vals[0]
	for _, v := range vals {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	span := hi - lo
	if span < 1e-6 {
		span = 1
	}
	step := max(1, len(vals)/28)
	var b strings.Builder
	for i := 0; i < len(vals); i += step {
		idx := int(((vals[i] - lo) / span) * float64(len(bars)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(bars) {
			idx = len(bars) - 1
		}
		b.WriteRune(bars[idx])
	}
	return b.String()
}

func fmtPct(p float64) string {
	txt := fmt.Sprintf("%+6.2f%%", p)
	if p > 0 {
		return greenStyle.Render(txt)
	}
	if p < 0 {
		return redStyle.Render(txt)
	}
	return mutedStyle.Render(txt)
}

func fmtCompact(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%6.2fB", v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("%6.2fM", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%6.1fK", v/1e3)
	default:
		return fmt.Sprintf("%7.0f", v)
	}
}

// crossingValue is the LKR value of today's negotiated crossings, falling
// back to crossing volume times last price when the backend has no value.
func crossingValue(s stockRow) float64 {
	if s.CrossingValue > 0 {
		return s.CrossingValue
	}
	return float64(s.CrossingVolume) * s.Price
}

// naText marks a missing value.
const naText = "n/a"

func (m model) View() string {
	var b strings.Builder
	fx := naText
	if m.overview.FXUSD != nil {
		src := "3rd-party"
		if m.overview.FXUSD.Official {
			src = "CBSL"
		}
		fx = fmt.Sprintf("%.2f (%s)", m.overview.FXUSD.Rate, src)
	}
	hdr := fmt.Sprintf(
		"%s  ASPI %.2f (%s)  SL20 %.2f (%s)  T/O LKR %s  USD/LKR %s  [%s]",
		amberStyle.Render("CSE MONITOR TUI"),
		m.overview.ASPI.Value, fmtPct(m.overview.ASPI.Pct),
		m.overview.SNP.Value, fmtPct(m.overview.SNP.Pct),
		strings.TrimSpace(fmtCompact(m.overview.Turnover)),
		fx,
		m.overview.MarketStatus,
	)
	b.WriteString(hdr + "\n")

	// Desk tabs
	tabs := []struct{ key, id, label string }{
		{"1", "active", "1:ACTIVE"},
		{"2", "gainers", "2:GAINERS"},
		{"3", "losers", "3:LOSERS"},
		{"4", "crossings", "4:CROSSINGS"},
		{"5", "watchlist", "5:WATCHLIST"},
	}
	for _, t := range tabs {
		if m.mode == t.id {
			b.WriteString(tabActive.Render(t.label) + " ")
		} else {
			b.WriteString(tabInactive.Render(t.label) + " ")
		}
	}
	if m.searching || m.searchText != "" {
		b.WriteString(amberStyle.Render("  / " + m.searchText + "_"))
	}
	b.WriteString("\n\n")

	if m.err != nil {
		b.WriteString(redStyle.Render("API Error: "+m.err.Error()) + "\n")
		b.WriteString(mutedStyle.Render("Ensure Go backend is running at "+m.apiBase) + "\n")
		return b.String()
	}

	valueHeader := "TURNOVER"
	if m.mode == "crossings" {
		// Negotiated trades only; on-board volume is excluded.
		valueHeader = "CROSS VAL"
	}
	b.WriteString(mutedStyle.Render(fmt.Sprintf("%-11s %-26s %9s %8s %7s %7s %9s %9s",
		"SYMBOL", "COMPANY", "PRICE", "CHG %", "P/E", "DY %", valueHeader, "MKT CAP")) + "\n")

	maxRows := 18
	if m.height > 14 {
		maxRows = m.height - 12
		if m.inspecting {
			maxRows -= 6
		}
		if maxRows < 5 {
			maxRows = 5
		}
	}
	start := 0
	if m.cursor >= maxRows {
		start = m.cursor - maxRows + 1
	}
	end := min(len(m.filtered), start+maxRows)

	for i := start; i < end; i++ {
		s := m.filtered[i]
		name := s.Name
		if len(name) > 25 {
			name = name[:24] + "…"
		}
		peStr := naText
		if s.PE != nil {
			peStr = fmt.Sprintf("%6.1f", *s.PE)
		}
		dyStr := naText
		if s.DividendYield != nil {
			dyStr = fmt.Sprintf("%5.1f%%", *s.DividendYield)
		}
		value := s.Turnover
		if m.mode == "crossings" {
			value = crossingValue(s)
		}
		line := fmt.Sprintf("%-11s %-26s %9.2f %s %7s %7s %9s %9s",
			s.Symbol, name, s.Price, fmtPct(s.Pct), peStr, dyStr, fmtCompact(value), fmtCompact(s.MarketCap))
		if i == m.cursor {
			b.WriteString(selectedRow.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}

	// Inline Stock Detail Drawer when Enter is toggled
	if m.inspecting && m.cursor < len(m.filtered) {
		sel := m.filtered[m.cursor]
		rsi := naText
		if sel.RSI14 != nil {
			rsi = fmt.Sprintf("%.1f", *sel.RSI14)
		}
		pb := naText
		if sel.PB != nil {
			pb = fmt.Sprintf("%.2fx", *sel.PB)
		}
		detail := fmt.Sprintf(
			"%s  %s  (%s)\nDay Range: %.2f - %.2f  |  Vol: %d  |  P/B: %s  |  RSI-14: %s\n90D Trend: %s",
			amberStyle.Render(sel.Symbol), sel.Name, sel.Sector,
			sel.Low, sel.High, sel.Volume, pb, rsi,
			greenStyle.Render(asciiSparkline(sel.Sparkline90D)),
		)
		b.WriteString("\n" + boxStyle.Render(detail) + "\n")
	}

	b.WriteString("\n" + mutedStyle.Render("Keys: 1-5 tabs · ↑/↓ or j/k move · / filter · Enter inspect · r refresh · q quit"))
	return b.String()
}

func main() {
	apiBase := os.Getenv("CSE_API_URL")
	if apiBase == "" {
		apiBase = "http://localhost:8090"
	}
	m := model{
		apiBase:   strings.TrimRight(apiBase, "/"),
		mode:      "active",
		loading:   true,
		watchlist: make(map[string]bool),
	}
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		os.Exit(1)
	}
}
