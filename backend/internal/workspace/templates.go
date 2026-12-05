package workspace

// Role templates (row U8): starting layouts for the common kinds of CSE
// user. Each is an ordinary layout document; a user can save it under a name
// and change anything afterwards.

// Template is a named starting layout.
type Template struct {
	Role        string `json:"role"`
	Name        string `json:"name"`
	Description string `json:"description"`
	State       State  `json:"state"`
}

func panes(symbol string, mods ...string) []Pane {
	out := make([]Pane, len(mods))
	for i, m := range mods {
		out[i] = Pane{Module: m, Symbol: symbol, Group: "A"}
	}
	return out
}

func widget(id, typ string, w, h int, cfg WidgetConfig) Widget {
	return Widget{ID: id, Type: typ, W: w, H: h, Config: cfg}
}

// Templates returns the role templates, already sanitized.
func Templates() []Template {
	raw := []Template{
		{
			Role: "trader", Name: "Trader",
			Description: "Live tape, chart, movers and alerts: a session-focused desk.",
			State: State{
				Desk: "multiview", MarketView: "tape", Preset: "all", ProfileTab: "charts", LinkGroup: "A",
				PinnedDesks: []string{"markets", "multiview", "dashboard", "alerts", "explorer"},
				Panels:      Panels{Sidebar: false, Aside: true},
				MultiView:   MultiView{Layout: "focus12", Panes: panes("", "chart", "tape", "pulse", "wire")},
				Dashboard: Dashboard{Widgets: []Widget{
					widget("idx", "indices", 12, 1, WidgetConfig{}),
					widget("chart", "minichart", 8, 4, WidgetConfig{}),
					widget("gain", "movers", 4, 2, WidgetConfig{Mode: "gainers"}),
					widget("lose", "movers", 4, 2, WidgetConfig{Mode: "losers"}),
					widget("act", "movers", 4, 3, WidgetConfig{Mode: "active"}),
					widget("alerts", "notifications", 4, 3, WidgetConfig{}),
					widget("wl", "watchlist", 4, 3, WidgetConfig{}),
				}},
			},
		},
		{
			Role: "analyst", Name: "Analyst",
			Description: "Screener, company profile, financials and ownership for company research.",
			State: State{
				Desk: "markets", MarketView: "screener", Preset: "all", ProfileTab: "financials", LinkGroup: "A",
				PinnedDesks: []string{"markets", "explorer", "compare", "investors", "reports"},
				Panels:      Panels{Sidebar: true, Aside: true},
				MultiView:   MultiView{Layout: "quad", Panes: panes("", "profile", "chart", "investors", "insights")},
				Dashboard: Dashboard{Widgets: []Widget{
					widget("idx", "indices", 12, 1, WidgetConfig{}),
					widget("wl", "watchlist", 6, 3, WidgetConfig{}),
					widget("chart", "minichart", 6, 3, WidgetConfig{}),
					widget("ann", "news", 8, 3, WidgetConfig{Mode: "announcements"}),
					widget("ev", "events", 4, 3, WidgetConfig{}),
				}},
			},
		},
		{
			Role: "macro", Name: "Macro",
			Description: "Economics, market internals, sector heatmap and the calendar.",
			State: State{
				Desk: "economics", MarketView: "heatmap", Preset: "all", ProfileTab: "summary", LinkGroup: "A",
				PinnedDesks: []string{"economics", "dashboard", "markets", "calendar", "geopolitics"},
				Panels:      Panels{Sidebar: false, Aside: true},
				MultiView:   MultiView{Layout: "quad", Panes: panes("", "heatmap", "insights", "pulse", "wire")},
				Dashboard: Dashboard{Widgets: []Widget{
					widget("macro", "macro", 12, 1, WidgetConfig{}),
					widget("idx", "indices", 12, 1, WidgetConfig{}),
					widget("heat", "heatmap", 8, 4, WidgetConfig{}),
					widget("sent", "sentiment", 4, 4, WidgetConfig{}),
					widget("ev", "events", 6, 3, WidgetConfig{}),
					widget("news", "news", 6, 3, WidgetConfig{Mode: "news"}),
				}},
			},
		},
		{
			Role: "income", Name: "Income investor",
			Description: "Dividend screener, the dividend calendar and portfolio income.",
			State: State{
				Desk: "markets", MarketView: "tape", Preset: "dividend", ProfileTab: "financials", LinkGroup: "A",
				PinnedDesks: []string{"markets", "calendar", "portfolio", "dashboard", "explorer"},
				Panels:      Panels{Sidebar: true, Aside: true},
				MultiView:   MultiView{Layout: "split2", Panes: panes("", "tape", "profile", "wire", "pulse")},
				Dashboard: Dashboard{Widgets: []Widget{
					widget("idx", "indices", 12, 1, WidgetConfig{}),
					widget("pf", "portfolio", 6, 3, WidgetConfig{}),
					widget("ev", "events", 6, 3, WidgetConfig{}),
					widget("wl", "watchlist", 6, 3, WidgetConfig{}),
					widget("ann", "news", 6, 3, WidgetConfig{Mode: "announcements"}),
				}},
			},
		},
	}
	for i := range raw {
		s, err := Sanitize(raw[i].State)
		if err != nil {
			panic("workspace template " + raw[i].Role + ": " + err.Error())
		}
		raw[i].State = s
	}
	return raw
}

// TemplateFor returns the template of a role.
func TemplateFor(role string) (Template, bool) {
	for _, t := range Templates() {
		if t.Role == role {
			return t, true
		}
	}
	return Template{}, false
}
