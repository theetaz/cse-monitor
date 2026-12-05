// Package workspace validates the saved workspace layouts and keyboard
// shortcut bindings of the web terminal (roadmap item 3.10, rows U8 to U10).
//
// A layout is a JSON document owned by the web app. The backend stores it per
// user, but only after Sanitize has checked every field against the known
// desks, pane modules and widget types, so that a malformed or hostile
// payload cannot be stored and replayed into another client.
package workspace

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// StateVersion is the layout document version written by this backend.
const StateVersion = 1

// Limits on stored workspace data.
const (
	MaxLayoutsPerUser = 24
	MaxNameRunes      = 40
	MaxPanes          = 4
	MaxPopouts        = 8
	MaxWidgets        = 24
	MaxPinnedDesks    = 16
	MaxBindings       = 80
	GridColumns       = 12
	MaxWidgetHeight   = 8
)

// ErrInvalid wraps every validation failure so handlers can answer 400.
var ErrInvalid = errors.New("invalid workspace")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Enumerations shared with the web app (web/src/lib/workspace).
var (
	Desks = []string{"markets", "explorer", "compare", "investors", "multiview", "geopolitics", "economics",
		"calendar", "portfolio", "alerts", "ai", "backtest", "workflows", "dashboard", "reports", "research", "news"}
	MarketViews = []string{"tape", "heatmap", "screener", "insights"}
	Presets     = []string{"all", "watchlist", "gainers", "losers", "active", "crossings", "dividend", "best_pe", "best_pb"}
	PaneModules = []string{"chart", "tape", "heatmap", "geomap", "profile", "investors", "pulse", "wire", "insights"}
	GridLayouts = []string{"quad", "split2", "focus12", "cols3"}
	LinkGroups  = []string{"A", "B", "OFF"}
	ProfileTabs = []string{"summary", "charts", "signals", "financials", "valuation", "shareholders", "peers", "studies"}
	WidgetTypes = []string{"indices", "movers", "watchlist", "portfolio", "minichart", "heatmap", "macro",
		"sentiment", "notifications", "news", "events"}
	Roles = []string{"", "trader", "analyst", "macro", "income", "custom"}
)

// Pane is one window of the multi-view desk.
type Pane struct {
	ID       string `json:"id"`
	Module   string `json:"module"`
	Symbol   string `json:"symbol"`
	Investor string `json:"investor"`
	Group    string `json:"group"`
}

// MultiView is the multi-view desk grid.
type MultiView struct {
	Layout string `json:"layout"`
	Panes  []Pane `json:"panes"`
}

// Popout is a pop-out window that belongs to the layout.
type Popout struct {
	Module   string `json:"module"`
	Symbol   string `json:"symbol,omitempty"`
	Investor string `json:"investor,omitempty"`
	Group    string `json:"group"`
}

// WidgetConfig holds the few per-widget settings.
type WidgetConfig struct {
	Symbol string `json:"symbol,omitempty"` // mini chart
	Mode   string `json:"mode,omitempty"`   // movers: gainers | losers | active; news: announcements | news
}

// Widget is one tile of the dashboard desk. W is in grid columns (1-12) and
// H in grid rows (1-8).
type Widget struct {
	ID     string       `json:"id"`
	Type   string       `json:"type"`
	W      int          `json:"w"`
	H      int          `json:"h"`
	Config WidgetConfig `json:"config"`
}

// Dashboard is the widget grid of a layout.
type Dashboard struct {
	Widgets []Widget `json:"widgets"`
}

// Panels records which side panels of the markets desk are shown, and
// whether the scrolling ticker tape is on.
type Panels struct {
	Sidebar bool `json:"sidebar"`
	Aside   bool `json:"aside"`
	Ticker  bool `json:"ticker"`
}

// State is the stored layout document.
type State struct {
	Version     int       `json:"version"`
	Desk        string    `json:"desk"`
	MarketView  string    `json:"marketView"`
	Preset      string    `json:"preset"`
	ProfileTab  string    `json:"profileTab"`
	LinkGroup   string    `json:"linkGroup"`
	Symbol      string    `json:"symbol,omitempty"`
	PinnedDesks []string  `json:"pinnedDesks"`
	Panels      Panels    `json:"panels"`
	MultiView   MultiView `json:"multiview"`
	Popouts     []Popout  `json:"popouts"`
	Dashboard   Dashboard `json:"dashboard"`
}

var (
	symbolRe   = regexp.MustCompile(`^[A-Z0-9&\-]{1,12}(\.[A-Z0-9]{1,6})?$`)
	widgetIDRe = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,24}$`)
)

func oneOf(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func pick(field string, list []string, v, def string) (string, error) {
	if v == "" {
		return def, nil
	}
	if !oneOf(list, v) {
		return "", invalid("%s %q is not one of %s", field, v, strings.Join(list, ", "))
	}
	return v, nil
}

// CleanSymbol upper-cases a CSE symbol and checks its shape. An empty input
// returns "" without error.
func CleanSymbol(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	if !symbolRe.MatchString(s) {
		return "", invalid("symbol %q is not a CSE symbol", raw)
	}
	return s, nil
}

func cleanText(field, raw string, max int) (string, error) {
	s := strings.Join(strings.Fields(raw), " ")
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return "", invalid("%s must be at most %d characters", field, max)
	}
	return s, nil
}

// CleanName normalises a layout name.
func CleanName(raw string) (string, error) {
	n, err := cleanText("name", raw, MaxNameRunes)
	if err != nil {
		return "", err
	}
	if n == "" {
		return "", invalid("name is required")
	}
	return n, nil
}

// CleanRole checks a template role key.
func CleanRole(raw string) (string, error) {
	return pick("role", Roles, strings.ToLower(strings.TrimSpace(raw)), "")
}

// DefaultPanes is the multi-view grid of a new layout.
func DefaultPanes(symbol string) []Pane {
	if symbol == "" {
		symbol = "JKH.N0000"
	}
	mods := []string{"chart", "tape", "geomap", "heatmap"}
	out := make([]Pane, len(mods))
	for i, m := range mods {
		out[i] = Pane{ID: fmt.Sprintf("p%d", i+1), Module: m, Symbol: symbol, Investor: "", Group: "A"}
	}
	return out
}

// Sanitize validates a layout document, fills defaults and returns the clean
// copy. It never keeps fields it does not know.
func Sanitize(in State) (State, error) {
	var out State
	var err error
	out.Version = StateVersion
	if out.Desk, err = pick("desk", Desks, in.Desk, "markets"); err != nil {
		return out, err
	}
	if out.MarketView, err = pick("marketView", MarketViews, in.MarketView, "tape"); err != nil {
		return out, err
	}
	if out.Preset, err = pick("preset", Presets, in.Preset, "all"); err != nil {
		return out, err
	}
	if out.ProfileTab, err = pick("profileTab", ProfileTabs, in.ProfileTab, "summary"); err != nil {
		return out, err
	}
	if out.LinkGroup, err = pick("linkGroup", LinkGroups, in.LinkGroup, "A"); err != nil {
		return out, err
	}
	if out.Symbol, err = CleanSymbol(in.Symbol); err != nil {
		return out, err
	}
	out.Panels = in.Panels

	out.PinnedDesks = []string{}
	seen := map[string]bool{}
	for _, d := range in.PinnedDesks {
		if !oneOf(Desks, d) {
			return out, invalid("pinned desk %q is unknown", d)
		}
		if !seen[d] {
			seen[d] = true
			out.PinnedDesks = append(out.PinnedDesks, d)
		}
	}
	if len(out.PinnedDesks) > MaxPinnedDesks {
		return out, invalid("at most %d pinned desks", MaxPinnedDesks)
	}

	if out.MultiView.Layout, err = pick("multiview.layout", GridLayouts, in.MultiView.Layout, "quad"); err != nil {
		return out, err
	}
	if len(in.MultiView.Panes) > MaxPanes {
		return out, invalid("at most %d multi-view panes", MaxPanes)
	}
	defaults := DefaultPanes(out.Symbol)
	out.MultiView.Panes = make([]Pane, MaxPanes)
	for i := 0; i < MaxPanes; i++ {
		p := defaults[i]
		if i < len(in.MultiView.Panes) {
			src := in.MultiView.Panes[i]
			if p.Module, err = pick("pane module", PaneModules, src.Module, p.Module); err != nil {
				return out, err
			}
			if p.Group, err = pick("pane group", LinkGroups, src.Group, p.Group); err != nil {
				return out, err
			}
			sym, err := CleanSymbol(src.Symbol)
			if err != nil {
				return out, err
			}
			if sym != "" {
				p.Symbol = sym
			}
			if p.Investor, err = cleanText("pane investor", src.Investor, 120); err != nil {
				return out, err
			}
		}
		p.ID = fmt.Sprintf("p%d", i+1)
		out.MultiView.Panes[i] = p
	}

	if len(in.Popouts) > MaxPopouts {
		return out, invalid("at most %d pop-out windows", MaxPopouts)
	}
	out.Popouts = make([]Popout, 0, len(in.Popouts))
	for _, p := range in.Popouts {
		var c Popout
		if c.Module, err = pick("popout module", PaneModules, p.Module, ""); err != nil {
			return out, err
		}
		if c.Module == "" {
			return out, invalid("popout module is required")
		}
		if c.Group, err = pick("popout group", LinkGroups, p.Group, "A"); err != nil {
			return out, err
		}
		if c.Symbol, err = CleanSymbol(p.Symbol); err != nil {
			return out, err
		}
		if c.Investor, err = cleanText("popout investor", p.Investor, 120); err != nil {
			return out, err
		}
		out.Popouts = append(out.Popouts, c)
	}

	if out.Dashboard, err = sanitizeDashboard(in.Dashboard); err != nil {
		return out, err
	}
	return out, nil
}

func sanitizeDashboard(in Dashboard) (Dashboard, error) {
	if len(in.Widgets) > MaxWidgets {
		return Dashboard{}, invalid("at most %d widgets", MaxWidgets)
	}
	out := Dashboard{Widgets: make([]Widget, 0, len(in.Widgets))}
	ids := map[string]bool{}
	for i, w := range in.Widgets {
		if !oneOf(WidgetTypes, w.Type) {
			return out, invalid("widget type %q is unknown", w.Type)
		}
		id := w.ID
		if id == "" {
			id = fmt.Sprintf("w%d", i+1)
		}
		if !widgetIDRe.MatchString(id) || ids[id] {
			return out, invalid("widget id %q is invalid or repeated", w.ID)
		}
		ids[id] = true
		if w.W < 1 || w.W > GridColumns {
			return out, invalid("widget %s width must be 1 to %d columns", id, GridColumns)
		}
		if w.H < 1 || w.H > MaxWidgetHeight {
			return out, invalid("widget %s height must be 1 to %d rows", id, MaxWidgetHeight)
		}
		c := Widget{ID: id, Type: w.Type, W: w.W, H: w.H}
		sym, err := CleanSymbol(w.Config.Symbol)
		if err != nil {
			return out, err
		}
		c.Config.Symbol = sym
		switch w.Type {
		case "movers":
			c.Config.Mode, err = pick("movers mode", []string{"gainers", "losers", "active"}, w.Config.Mode, "gainers")
		case "news":
			c.Config.Mode, err = pick("news mode", []string{"announcements", "news"}, w.Config.Mode, "announcements")
		default:
			if w.Config.Mode != "" {
				err = invalid("widget %s does not take a mode", id)
			}
		}
		if err != nil {
			return out, err
		}
		out.Widgets = append(out.Widgets, c)
	}
	return out, nil
}
