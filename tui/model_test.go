package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// run executes cmd and every command it produces, feeding messages back into
// the model, so a test sees the state after all requests finished. Ticks are
// dropped to keep the loop finite.
func run(m model, cmd tea.Cmd) model {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case nil, tickMsg, tea.QuitMsg:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			next, nc := m.Update(msg)
			m = next.(model)
			queue = append(queue, nc)
		}
	}
	return m
}

func key(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

func press(m model, keys ...string) model {
	for _, k := range keys {
		next, cmd := m.Update(key(k))
		m = run(next.(model), cmd)
	}
	return m
}

func screen(m model) string { return ansi.Strip(m.View()) }

func mustContain(t *testing.T, view string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(view, w) {
			t.Fatalf("view is missing %q:\n%s", w, view)
		}
	}
}

func startModel(t *testing.T, base string, w, h int) model {
	t.Helper()
	m := newModel(newClient(base, "", ""))
	m.refresh = time.Millisecond
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = next.(model)
	return run(m, m.Init())
}

func TestAllTabsRender(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 170, 45)
	if !m.session.Active || len(m.stocks) != 3 || len(m.watchlists) != 2 {
		t.Fatalf("init: session %+v stocks %d lists %d", m.session, len(m.stocks), len(m.watchlists))
	}
	mustContain(t, screen(m), "ASPI 21000.50", "USD/LKR 298.50 (CBSL)", "JKH.N0000", "JOHN KEELLS", "Capital Goods", "Banks*", "Sort: turnover")

	m = press(m, "2")
	mustContain(t, screen(m), "BNK", "Banks", "1000.50", "+0.50%")

	m = press(m, "3")
	mustContain(t, screen(m), "Preset: Most active (1/2)", "2 of 250 stocks", "3 excluded for missing data", "JKH.N0000", "12.3▼", "n/a")
	m = press(m, "]")
	mustContain(t, screen(m), "Low P/E", "Unavailable: no parsed filings")
	m = press(m, "v")
	mustContain(t, screen(m), "Columns: technical", "RSI14")

	m = press(m, "4")
	mustContain(t, screen(m), "[Core (2)]", "Banks (0)", "ZZZ.N0000", "not in today's quote list")
	m = press(m, "]")
	mustContain(t, screen(m), "This list is empty")

	m = press(m, "5")
	mustContain(t, screen(m), "[Main]", "Market value LKR 100,000.00", "1 holding(s) have no price", "OLD.N0000", "n/a")

	m = press(m, "6")
	mustContain(t, screen(m), "6:ALERTS (1)", "NOTIFICATIONS · 1 unread", "KEYWORD", "telegram ✓", "Price rises above 210", "→ telegram")

	m = press(m, "7")
	mustContain(t, screen(m), "[News]", "CBSL holds rates", "Daily FT", "Policy rates unchanged.")
	m = press(m, "]")
	mustContain(t, screen(m), "Dividend", "JOHN KEELLS HOLDINGS PLC", "Interim dividend of 1.00")
	m = press(m, "]")
	mustContain(t, screen(m), "Interim Financial Statements", "https://cdn.example.com/x.pdf")
	m = press(m, "/", "zzz", "enter")
	mustContain(t, screen(m), "filter “zzz”", "Nothing on the wire yet.")
}

func TestMarketKeys(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 170, 40)
	m = press(m, "s")
	mustContain(t, screen(m), "Sort: change % ↓")
	if m.tapeRows[0].Symbol != "JKH.N0000" {
		t.Fatalf("pct sort first = %s", m.tapeRows[0].Symbol)
	}
	m = press(m, "S")
	mustContain(t, screen(m), "Sort: change % ↑")

	m = press(m, "c")
	v := screen(m)
	mustContain(t, v, "crossings only", "CROSS VAL", "200.5K", "2 of 3")
	if len(m.tapeRows) != 2 || m.tapeRows[1].Symbol != "ABC.N0000" {
		t.Fatalf("crossings rows = %v", symbols(m.tapeRows))
	}
	m = press(m, "c")

	m = press(m, "/", "c", "o", "m", "m")
	if len(m.tapeRows) != 1 || m.tapeRows[0].Symbol != "COMB.N0000" {
		t.Fatalf("filtered rows = %v", symbols(m.tapeRows))
	}
	mustContain(t, screen(m), "filter: comm")
	m = press(m, "esc")
	if m.tape.query != "" || len(m.tapeRows) != 3 {
		t.Fatalf("esc should clear the filter: %q %d", m.tape.query, len(m.tapeRows))
	}

	m = press(m, "]")
	mustContain(t, screen(m), "Sector: Banks", "2 of 3")
	m = press(m, "j", "j", "j")
	if m.tapeList.cursor != 1 {
		t.Fatalf("cursor should stop at the last row: %d", m.tapeList.cursor)
	}
}

func TestStockDetail(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 160, 70)
	m = press(m, "enter")
	if m.detail == nil || m.detail.symbol != "JKH.N0000" || len(m.detail.pending) != 0 {
		t.Fatalf("detail = %+v", m.detail)
	}
	mustContain(t, screen(m), "▸ JKH.N0000", "LKR 200.50",
		"PRICE · daily close", "[1Y]", "250 sessions",
		"KEY FINANCIALS", "8 quarters parsed", "TTM Sep 2026", "Revenue: 250.00B (+8% YoY)", "ROE 7.5%", "ROA n/a",
		"VALUATION", "Capital Goods (8 members)", "Graham number n/a", "NAV per share not parsed", "margin -25%", "base 210.00",
		"OWNERSHIP", "Public float 68.2%", "15000 public holders", "Foreign n/a", "Top 20 60.0%", "S E Captain")
	m = press(m, "]")
	mustContain(t, screen(m), "[2Y]", "300 sessions", "only 300 stored sessions")
	m = press(m, "[")
	if strings.Contains(screen(m), "only 300 stored") {
		t.Fatal("a full 1Y window should not warn about missing history")
	}
	m = press(m, "]")
	m = press(m, "+")
	if len(api.posted) != 1 || api.posted[0] != "JKH.N0000" {
		t.Fatalf("add from detail posted %v", api.posted)
	}
	m = press(m, "esc")
	if m.detail != nil {
		t.Fatal("esc should close the detail view")
	}
}

func TestHelpOverlay(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 120, 50)
	m = press(m, "?")
	mustContain(t, screen(m), "Global", "Stock detail", "chart range 1M 3M 6M 1Y 2Y", "crossings only")
	m = press(m, "3") // keys are swallowed while help is open
	if m.tab != tabMarket || !m.help {
		t.Fatalf("help should swallow keys: tab %d help %v", m.tab, m.help)
	}
	m = press(m, "?")
	if m.help {
		t.Fatal("? should close help")
	}
}

func TestWatchlistAddRemove(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 140, 40)
	m = press(m, "4", "a", "h", "n", "b", ".", "n", "0", "0", "0", "0", "enter")
	if wl := m.currentWatchlist(); wl == nil || len(wl.Symbols) != 3 || wl.Symbols[2] != "HNB.N0000" {
		t.Fatalf("after add: %+v", m.currentWatchlist())
	}
	mustContain(t, screen(m), "Added HNB.N0000")
	m = press(m, "G", "d")
	if wl := m.currentWatchlist(); len(wl.Symbols) != 2 {
		t.Fatalf("after remove: %v", wl.Symbols)
	}
	mustContain(t, screen(m), "Removed HNB.N0000")
}

func TestMarkAllRead(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 140, 40)
	m = press(m, "6", "m")
	mustContain(t, screen(m), "Marked all notifications read")
	m = press(m, "f")
	if m.alertFocus != 1 {
		t.Fatal("f should focus the rules pane")
	}
}

func TestBackendDownShowsErrors(t *testing.T) {
	m := startModel(t, "http://127.0.0.1:1", 120, 30)
	v := screen(m)
	mustContain(t, v, "market data n/a", "Error:", "Press r to retry.")
	if strings.Contains(v, "ASPI 0.00") {
		t.Fatal("header must not show zeros for missing data")
	}
	for _, k := range []string{"2", "3", "4", "5", "6", "7"} {
		m = press(m, k)
		v := screen(m)
		if !strings.Contains(v, "Error") && !strings.Contains(v, "Could not start a session") {
			t.Fatalf("tab %s should show an error:\n%s", k, v)
		}
	}
	m = press(m, "1", "enter") // no rows: Enter does nothing
	if m.detail != nil {
		t.Fatal("detail opened without a selection")
	}
}

func TestNarrowWindowFits(t *testing.T) {
	api := newFakeAPI(t)
	m := startModel(t, api.srv.URL, 70, 18)
	for _, k := range []string{"1", "2", "3", "4", "5", "6", "7", "1", "enter"} {
		m = press(m, k)
		lines := strings.Split(m.View(), "\n")
		if len(lines) > 18 {
			t.Fatalf("tab %s: %d lines for an 18-line window", k, len(lines))
		}
		for _, l := range lines[2:] {
			if w := ansi.StringWidth(l); w > 70 {
				t.Fatalf("tab %s: line %d cells wide: %q", k, w, ansi.Strip(l))
			}
		}
	}
}
