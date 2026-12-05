package workspace

import (
	"errors"
	"strings"
	"testing"
)

func TestSanitizeFillsDefaults(t *testing.T) {
	s, err := Sanitize(State{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != StateVersion || s.Desk != "markets" || s.MarketView != "tape" || s.LinkGroup != "A" ||
		s.Preset != "all" || s.ProfileTab != "summary" || s.MultiView.Layout != "quad" {
		t.Fatalf("defaults wrong: %+v", s)
	}
	if len(s.MultiView.Panes) != MaxPanes || s.MultiView.Panes[0].Module != "chart" || s.MultiView.Panes[3].ID != "p4" {
		t.Fatalf("default panes wrong: %+v", s.MultiView.Panes)
	}
	if s.PinnedDesks == nil || s.Popouts == nil || s.Dashboard.Widgets == nil {
		t.Fatal("slices must be non-nil so the JSON has arrays, not null")
	}
}

func TestSanitizeCleansAndKeepsValues(t *testing.T) {
	in := State{
		Desk: "dashboard", MarketView: "heatmap", LinkGroup: "B", Symbol: " comb.n0000 ",
		PinnedDesks: []string{"markets", "markets", "reports"},
		MultiView: MultiView{Layout: "cols3", Panes: []Pane{
			{ID: "x", Module: "profile", Symbol: "hnb.n0000", Investor: "  Employees   Provident Fund ", Group: "OFF"},
		}},
		Popouts: []Popout{{Module: "chart", Symbol: "jkh.n0000"}},
		Dashboard: Dashboard{Widgets: []Widget{
			{Type: "movers", W: 4, H: 2},
			{ID: "c", Type: "minichart", W: 8, H: 3, Config: WidgetConfig{Symbol: "dial.n0000"}},
		}},
	}
	s, err := Sanitize(in)
	if err != nil {
		t.Fatal(err)
	}
	if s.Symbol != "COMB.N0000" {
		t.Errorf("symbol = %q", s.Symbol)
	}
	if strings.Join(s.PinnedDesks, ",") != "markets,reports" {
		t.Errorf("pinned = %v", s.PinnedDesks)
	}
	p := s.MultiView.Panes[0]
	if p.ID != "p1" || p.Module != "profile" || p.Symbol != "HNB.N0000" || p.Investor != "Employees Provident Fund" || p.Group != "OFF" {
		t.Errorf("pane 1 = %+v", p)
	}
	// Missing panes are filled with defaults on the layout symbol.
	if s.MultiView.Panes[1].Symbol != "COMB.N0000" || s.MultiView.Panes[1].Module != "tape" {
		t.Errorf("pane 2 = %+v", s.MultiView.Panes[1])
	}
	if s.Popouts[0].Symbol != "JKH.N0000" || s.Popouts[0].Group != "A" {
		t.Errorf("popout = %+v", s.Popouts[0])
	}
	w := s.Dashboard.Widgets
	if w[0].ID != "w1" || w[0].Config.Mode != "gainers" || w[1].Config.Symbol != "DIAL.N0000" {
		t.Errorf("widgets = %+v", w)
	}
}

func TestSanitizeRejects(t *testing.T) {
	cases := map[string]State{
		"unknown desk":     {Desk: "trading"},
		"bad symbol":       {Symbol: "JKH;DROP"},
		"unknown module":   {MultiView: MultiView{Panes: []Pane{{Module: "iframe"}}}},
		"too many panes":   {MultiView: MultiView{Panes: make([]Pane, 5)}},
		"unknown widget":   {Dashboard: Dashboard{Widgets: []Widget{{Type: "html", W: 2, H: 2}}}},
		"wide widget":      {Dashboard: Dashboard{Widgets: []Widget{{Type: "news", W: 13, H: 2}}}},
		"tall widget":      {Dashboard: Dashboard{Widgets: []Widget{{Type: "news", W: 4, H: 9}}}},
		"repeated id":      {Dashboard: Dashboard{Widgets: []Widget{{ID: "a", Type: "news", W: 4, H: 2}, {ID: "a", Type: "events", W: 4, H: 2}}}},
		"mode not allowed": {Dashboard: Dashboard{Widgets: []Widget{{Type: "events", W: 4, H: 2, Config: WidgetConfig{Mode: "x"}}}}},
		"bad mover mode":   {Dashboard: Dashboard{Widgets: []Widget{{Type: "movers", W: 4, H: 2, Config: WidgetConfig{Mode: "x"}}}}},
		"popout no module": {Popouts: []Popout{{Symbol: "JKH.N0000"}}},
		"long investor":    {MultiView: MultiView{Panes: []Pane{{Investor: strings.Repeat("x", 121)}}}},
	}
	for name, in := range cases {
		if _, err := Sanitize(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestCleanName(t *testing.T) {
	if n, err := CleanName("  My   trading\tdesk "); err != nil || n != "My trading desk" {
		t.Fatalf("CleanName = %q, %v", n, err)
	}
	if _, err := CleanName("   "); err == nil {
		t.Fatal("blank name accepted")
	}
	if _, err := CleanName(strings.Repeat("é", MaxNameRunes+1)); err == nil {
		t.Fatal("long name accepted")
	}
}

func TestTemplatesAreValidAndDistinct(t *testing.T) {
	ts := Templates()
	if len(ts) != 4 {
		t.Fatalf("want 4 role templates, got %d", len(ts))
	}
	want := map[string][]string{
		"trader":  {"minichart", "movers", "notifications"},
		"analyst": {"watchlist", "news"},
		"macro":   {"macro", "heatmap", "sentiment", "events"},
		"income":  {"portfolio", "events"},
	}
	for _, tpl := range ts {
		if _, err := Sanitize(tpl.State); err != nil {
			t.Errorf("%s: %v", tpl.Role, err)
		}
		have := map[string]bool{}
		for _, w := range tpl.State.Dashboard.Widgets {
			have[w.Type] = true
		}
		for _, typ := range want[tpl.Role] {
			if !have[typ] {
				t.Errorf("%s template lacks a %s widget", tpl.Role, typ)
			}
		}
	}
	if tpl, ok := TemplateFor("income"); !ok || tpl.State.Preset != "dividend" {
		t.Fatalf("income template should open the dividend screener: %+v", tpl.State)
	}
	if tpl, _ := TemplateFor("analyst"); tpl.State.MarketView != "screener" {
		t.Fatal("analyst template should open the screener")
	}
}

func TestNormalizeCombo(t *testing.T) {
	cases := map[string]string{
		"shift+S":      "Shift+s",
		"J":            "Shift+j",
		"Cmd+k":        "Mod+k",
		"alt+shift+1":  "Alt+Shift+1",
		"Shift+Ctrl+x": "Ctrl+Shift+x",
		"Shift+?":      "?",
		"[":            "[",
		"Ctrl++":       "Ctrl++",
		"space":        "Space",
		"ArrowDown":    "ArrowDown",
		"Mod+Shift+F2": "Mod+Shift+F2",
	}
	for in, want := range cases {
		got, err := NormalizeCombo(in)
		if err != nil || got != want {
			t.Errorf("NormalizeCombo(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "Hyper+k", "Shift+", "Ctrl+ArrowSideways", "kk"} {
		if _, err := NormalizeCombo(bad); err == nil {
			t.Errorf("NormalizeCombo(%q) accepted", bad)
		}
	}
}

func TestCheckComboRejectsBrowserKeys(t *testing.T) {
	for _, c := range []string{"Mod+t", "cmd+W", "Mod+5", "Ctrl+3", "Alt+ArrowLeft", "Tab", "Enter", "space", "F5", "Escape", "Mod+f", "'"} {
		if _, err := CheckCombo(c); !errors.Is(err, ErrInvalid) {
			t.Errorf("CheckCombo(%q) = %v, want reserved", c, err)
		}
	}
	for _, c := range []string{"1", "Shift+3", "c", "]", "?", "Mod+k", "Alt+w", "/"} {
		if _, err := CheckCombo(c); err != nil {
			t.Errorf("CheckCombo(%q) = %v", c, err)
		}
	}
}

func TestSanitizeBindings(t *testing.T) {
	out, err := SanitizeBindings(map[string]string{"desk.1": "1", "stock.next": "]", "profile.chart": "", "go.symbol": "shift+;"})
	if err != nil {
		t.Fatal(err)
	}
	if out["desk.1"] != "1" || out["profile.chart"] != "" || out["go.symbol"] != ";" {
		t.Fatalf("bindings = %v", out)
	}
	if _, err := SanitizeBindings(map[string]string{"a": "c", "b": "c"}); err == nil {
		t.Fatal("duplicate combination accepted")
	}
	if _, err := SanitizeBindings(map[string]string{"Bad Id": "c"}); err == nil {
		t.Fatal("bad action id accepted")
	}
	if _, err := SanitizeBindings(map[string]string{"a": "Mod+w"}); err == nil {
		t.Fatal("reserved combination accepted")
	}
}
