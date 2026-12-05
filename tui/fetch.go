package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Messages carrying fetched data back into the update loop.

type marketMsg struct {
	overview overviewResp
	stocks   []stockRow
	err      error
}

type sectorsMsg struct {
	quotes []sectorQuote
	err    error
}

type presetsMsg struct {
	presets []presetInfo
	err     error
}

type screenerMsg struct {
	key    string
	result *screenerResult
	err    error
}

type sessionMsg struct {
	info sessionInfo
	err  error
}

type watchlistsMsg struct {
	lists    []watchlist
	personal bool
	err      error
}

type portfoliosMsg struct {
	list     []portfolio
	personal bool
	err      error
}

type pfSummaryMsg struct {
	id      int64
	summary *portfolioSummary
	err     error
}

type alertsMsg struct {
	rules    []alertRule
	personal bool
	events   []alertEvent
	unread   int
	err      error
}

type wireMsg struct {
	news   []newsItem
	anns   []announcement
	fins   []financialReport
	err    error
	annErr error
}

type detailMsg struct {
	symbol string
	part   string // candles | financials | valuation | ownership
	data   any
	err    error
}

// actionMsg reports the result of a write (watchlist edit, mark read).
type actionMsg struct {
	status string
	err    error
	reload func(m *model) tea.Cmd
}

type tickMsg time.Time

const requestTimeout = 20 * time.Second

func withTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), requestTimeout)
}

func fetchMarket(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var ov overviewResp
		if err := c.get(ctx, "/api/v1/market/overview", &ov); err != nil {
			return marketMsg{err: err}
		}
		var sr struct {
			Stocks []stockRow `json:"stocks"`
		}
		if err := c.get(ctx, "/api/v1/market/stocks", &sr); err != nil {
			return marketMsg{err: err}
		}
		return marketMsg{overview: ov, stocks: sr.Stocks}
	}
}

func fetchSectors(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var res struct {
			Sectors []sectorQuote `json:"sectors"`
		}
		err := c.get(ctx, "/api/v1/market/sectors", &res)
		return sectorsMsg{quotes: res.Sectors, err: err}
	}
}

func fetchPresets(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var res struct {
			Presets []presetInfo `json:"presets"`
		}
		err := c.get(ctx, "/api/v1/screener/presets", &res)
		return presetsMsg{presets: res.Presets, err: err}
	}
}

// screenerSpec is the subset of the backend screener spec the TUI sends.
type screenerSpec struct {
	Preset    string `json:"preset,omitempty"`
	Sort      string `json:"sort,omitempty"`
	Dir       string `json:"dir,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	IncludeNA bool   `json:"includeNa,omitempty"`
}

func (s screenerSpec) key() string {
	b, _ := json.Marshal(s)
	return string(b)
}

func fetchScreener(c *client, spec screenerSpec) tea.Cmd {
	key := spec.key()
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var res struct {
			Result screenerResult `json:"result"`
		}
		if err := c.get(ctx, "/api/v1/screener/query?spec="+url.QueryEscape(key), &res); err != nil {
			return screenerMsg{key: key, err: err}
		}
		return screenerMsg{key: key, result: &res.Result}
	}
}

func fetchSession(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		info, err := c.ensureSession(ctx)
		return sessionMsg{info: info, err: err}
	}
}

func fetchWatchlists(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var res struct {
			Watchlists []watchlist `json:"watchlists"`
			Personal   bool        `json:"personal"`
		}
		err := c.get(ctx, "/api/v1/watchlists", &res)
		return watchlistsMsg{lists: res.Watchlists, personal: res.Personal, err: err}
	}
}

func fetchPortfolios(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var res struct {
			Portfolios []portfolio `json:"portfolios"`
			Personal   bool        `json:"personal"`
		}
		err := c.get(ctx, "/api/v1/portfolios", &res)
		return portfoliosMsg{list: res.Portfolios, personal: res.Personal, err: err}
	}
}

func fetchPortfolioSummary(c *client, id int64) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var res portfolioSummary
		if err := c.get(ctx, fmt.Sprintf("/api/v1/portfolios/%d/summary", id), &res); err != nil {
			return pfSummaryMsg{id: id, err: err}
		}
		return pfSummaryMsg{id: id, summary: &res}
	}
}

func fetchAlerts(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var rules struct {
			Alerts   []alertRule `json:"alerts"`
			Personal bool        `json:"personal"`
		}
		if err := c.get(ctx, "/api/v1/alerts", &rules); err != nil {
			return alertsMsg{err: err}
		}
		var evs struct {
			Events []alertEvent `json:"events"`
			Unread int          `json:"unread"`
		}
		if err := c.get(ctx, "/api/v1/notifications?limit=100", &evs); err != nil {
			return alertsMsg{err: err}
		}
		return alertsMsg{rules: rules.Alerts, personal: rules.Personal, events: evs.Events, unread: evs.Unread}
	}
}

func fetchWire(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		var news struct {
			News []newsItem `json:"news"`
		}
		nerr := c.get(ctx, "/api/v1/wire/news", &news)
		var ann struct {
			Announcements []announcement    `json:"announcements"`
			Financials    []financialReport `json:"financials"`
		}
		aerr := c.get(ctx, "/api/v1/wire/announcements", &ann)
		return wireMsg{news: news.News, anns: ann.Announcements, fins: ann.Financials, err: nerr, annErr: aerr}
	}
}

// fetchDetail loads the four stock-detail parts concurrently; each arrives
// as its own message so partial data renders as soon as it is ready.
func fetchDetail(c *client, symbol string) tea.Cmd {
	sym := pathEscape(symbol)
	part := func(name, path string, out any) tea.Cmd {
		return func() tea.Msg {
			ctx, cancel := withTimeout()
			defer cancel()
			if err := c.get(ctx, path, out); err != nil {
				return detailMsg{symbol: symbol, part: name, err: err}
			}
			return detailMsg{symbol: symbol, part: name, data: out}
		}
	}
	return tea.Batch(
		part("candles", "/api/v1/stocks/"+sym+"/candles?limit=500", &struct {
			Candles []candle `json:"candles"`
		}{}),
		part("financials", "/api/v1/stocks/"+sym+"/financials", &financialsView{}),
		part("valuation", "/api/v1/stocks/"+sym+"/valuation", &valuationView{}),
		part("ownership", "/api/v1/stocks/"+sym+"/ownership", &ownershipView{}),
	)
}

func addToWatchlist(c *client, id int64, symbol string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		err := c.do(ctx, "POST", fmt.Sprintf("/api/v1/watchlists/%d/symbols", id), map[string]string{"symbol": symbol}, nil)
		return actionMsg{status: "Added " + symbol, err: err, reload: func(m *model) tea.Cmd { return fetchWatchlists(m.c) }}
	}
}

func removeFromWatchlist(c *client, id int64, symbol string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		err := c.do(ctx, "DELETE", fmt.Sprintf("/api/v1/watchlists/%d/symbols/%s", id, pathEscape(symbol)), nil, nil)
		return actionMsg{status: "Removed " + symbol, err: err, reload: func(m *model) tea.Cmd { return fetchWatchlists(m.c) }}
	}
}

func markAllRead(c *client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := withTimeout()
		defer cancel()
		err := c.do(ctx, "POST", "/api/v1/notifications/read", map[string]bool{"all": true}, nil)
		return actionMsg{status: "Marked all notifications read", err: err, reload: func(m *model) tea.Cmd { return fetchAlerts(m.c) }}
	}
}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}
