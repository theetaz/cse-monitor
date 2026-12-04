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
		Rate float64 `json:"rate"`
	} `json:"fxUsd"`
}

type stockRow struct {
	Symbol      string   `json:"symbol"`
	ShortSymbol string   `json:"shortSymbol"`
	Name        string   `json:"name"`
	Price       float64  `json:"price"`
	Pct         float64  `json:"pct"`
	Open        float64  `json:"open"`
	High        float64  `json:"high"`
	Low         float64  `json:"low"`
	Volume      int64    `json:"volume"`
	Turnover    float64  `json:"turnover"`
	MarketCap   float64  `json:"marketCap"`
	RSI14       *float64 `json:"rsi14"`
}

type dataMsg struct {
	overview overviewResp
	stocks   []stockRow
	err      error
}

type tickMsg time.Time

type model struct {
	apiBase  string
	overview overviewResp
	stocks   []stockRow
	filtered []stockRow
	mode     string // "active" | "gainers" | "losers"
	cursor   int
	width    int
	height   int
	loading  bool
	err      error
}

var (
	orangeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(lipgloss.Color("#FF8800")).Bold(true).Padding(0, 1)
	headerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF8800")).Bold(true)
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8B92A1"))
	posStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#10B981")).Bold(true)
	negStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F43F5E")).Bold(true)
	selRowStyle = lipgloss.NewStyle().Background(lipgloss.Color("#1E2430")).Foreground(lipgloss.Color("#FFFFFF")).Bold(true)
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("#2A2F3D")).Padding(0, 1)
)

func fetchAll(apiBase string) tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Timeout: 8 * time.Second}
		var ov overviewResp
		resp, err := client.Get(apiBase + "/api/v1/market/overview")
		if err != nil {
			return dataMsg{err: err}
		}
		_ = json.NewDecoder(resp.Body).Decode(&ov)
		resp.Body.Close()

		var stResp struct {
			Stocks []stockRow `json:"stocks"`
		}
		resp2, err := client.Get(apiBase + "/api/v1/market/stocks")
		if err != nil {
			return dataMsg{err: err}
		}
		_ = json.NewDecoder(resp2.Body).Decode(&stResp)
		resp2.Body.Close()

		return dataMsg{overview: ov, stocks: stResp.Stocks}
	}
}

func tickEvery() tea.Cmd {
	return tea.Tick(15*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) applyFilter() {
	list := append([]stockRow(nil), m.stocks...)
	switch m.mode {
	case "gainers":
		sort.Slice(list, func(i, j int) bool { return list[i].Pct > list[j].Pct })
	case "losers":
		sort.Slice(list, func(i, j int) bool { return list[i].Pct < list[j].Pct })
	default:
		sort.Slice(list, func(i, j int) bool { return list[i].Turnover > list[j].Turnover })
	}
	m.filtered = list
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(fetchAll(m.apiBase), tickEvery())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case dataMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.overview = msg.overview
			m.stocks = msg.stocks
			m.applyFilter()
		}
	case tickMsg:
		return m, tea.Batch(fetchAll(m.apiBase), tickEvery())
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "r":
			m.loading = true
			return m, fetchAll(m.apiBase)
		case "a":
			m.mode = "active"
			m.cursor = 0
			m.applyFilter()
		case "g":
			m.mode = "gainers"
			m.cursor = 0
			m.applyFilter()
		case "l":
			m.mode = "losers"
			m.cursor = 0
			m.applyFilter()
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

func (m model) View() string {
	var b strings.Builder

	fx := ""
	if m.overview.FXUSD != nil {
		fx = fmt.Sprintf("  |  USD/LKR %.2f", m.overview.FXUSD.Rate)
	}
	topBar := fmt.Sprintf("%s  ASPI %.2f (%+.2f%%)  |  SL20 %.2f (%+.2f%%)  |  T/O LKR %.2fB  |  %d▲/%d▼%s",
		orangeStyle.Render("CSE TERMINAL"),
		m.overview.ASPI.Value, m.overview.ASPI.Pct,
		m.overview.SNP.Value, m.overview.SNP.Pct,
		m.overview.Turnover/1e9,
		m.overview.Breadth.Advancers, m.overview.Breadth.Decliners,
		fx,
	)
	b.WriteString(topBar + "\n")
	b.WriteString(mutedStyle.Render(fmt.Sprintf("STATUS: %s  |  VIEW: %s  |  [a] Active  [g] Gainers  [l] Losers  [↑/↓] Select  [r] Refresh  [q] Quit",
		strings.ToUpper(m.overview.MarketStatus), strings.ToUpper(m.mode))) + "\n\n")

	if m.err != nil {
		b.WriteString(negStyle.Render(fmt.Sprintf("API Error (%s): %v — start backend with `make backend`", m.apiBase, m.err)) + "\n")
		return b.String()
	}

	b.WriteString(headerStyle.Render(fmt.Sprintf("%-9s %-28s %10s %9s %7s %11s %11s",
		"SYMBOL", "COMPANY", "PRICE", "CHG %", "RSI14", "TURNOVER", "MKT CAP")) + "\n")

	visible := 16
	if m.height > 14 {
		visible = max(6, m.height-11)
	}
	start := max(0, m.cursor-visible/2)
	end := min(len(m.filtered), start+visible)

	for i := start; i < end; i++ {
		s := m.filtered[i]
		name := s.Name
		if len(name) > 27 {
			name = name[:26] + "…"
		}
		rsiStr := "—"
		if s.RSI14 != nil {
			rsiStr = fmt.Sprintf("%.0f", *s.RSI14)
		}
		line := fmt.Sprintf("%-9s %-28s %10.2f %+8.2f%% %7s %10.1fM %10.1fB",
			s.ShortSymbol, name, s.Price, s.Pct, rsiStr, s.Turnover/1e6, s.MarketCap/1e9)
		if i == m.cursor {
			b.WriteString(selRowStyle.Render(line) + "\n")
		} else if s.Pct > 0 {
			b.WriteString(posStyle.Render(line) + "\n")
		} else if s.Pct < 0 {
			b.WriteString(negStyle.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}

	if len(m.filtered) > 0 && m.cursor < len(m.filtered) {
		sel := m.filtered[m.cursor]
		inspector := fmt.Sprintf("%s (%s)  |  Last: LKR %.2f (%+.2f%%)  |  O: %.2f  H: %.2f  L: %.2f  |  Vol: %d  |  T/O: LKR %.2fM",
			sel.Symbol, sel.Name, sel.Price, sel.Pct, sel.Open, sel.High, sel.Low, sel.Volume, sel.Turnover/1e6)
		b.WriteString("\n" + boxStyle.Render(inspector) + "\n")
	}

	return b.String()
}

func main() {
	apiBase := os.Getenv("CSE_API_URL")
	if apiBase == "" {
		apiBase = "http://localhost:8090"
	}
	m := model{apiBase: strings.TrimRight(apiBase, "/"), mode: "active", loading: true}
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		os.Exit(1)
	}
}
