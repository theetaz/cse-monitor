package agent

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/tools"
)

func TestPersonasAreComplete(t *testing.T) {
	reg := tools.NewRegistry()
	seen := map[string]bool{}
	for _, p := range Personas {
		if p.ID == "" || seen[p.ID] || p.Name == "" || p.Prompt == "" || len(p.Template) < 3 || len(p.Suggestions) == 0 || len(p.StockSuggestions) == 0 {
			t.Errorf("incomplete persona %+v", p)
		}
		seen[p.ID] = true
		if len(p.Tools) < 4 {
			t.Errorf("%s: only %d preferred tools", p.ID, len(p.Tools))
		}
		for _, name := range p.Tools {
			if _, ok := reg.Get(name); !ok {
				t.Errorf("%s: preferred tool %q does not exist", p.ID, name)
			}
		}
		sec := p.Section()
		for _, want := range []string{p.Name, p.Tools[0], p.Template[0], "Preferred tools"} {
			if !strings.Contains(sec, want) {
				t.Errorf("%s: section lacks %q", p.ID, want)
			}
		}
	}
	for _, id := range []string{"value", "dividend", "technical", "macro", "risk"} {
		if !seen[id] {
			t.Errorf("persona %s missing", id)
		}
	}
	if _, ok := PersonaByID(" Value "); !ok {
		t.Error("PersonaByID is not case and space tolerant")
	}
	if _, ok := PersonaByID("oracle"); ok {
		t.Error("unknown persona found")
	}
}

func TestExecutorOffersPreferredToolsFirst(t *testing.T) {
	reg := tools.NewRegistry()
	env := tools.Env{UserID: "u", Scopes: []string{tools.ScopeRead, tools.ScopePortfolio}}
	risk, _ := PersonaByID("risk")
	defs := (&Executor{Reg: reg, Env: env, Prefer: risk.Tools}).Defs()
	if len(defs) != len(reg.List(env)) {
		t.Fatalf("ordering changed the tool count: %d vs %d", len(defs), len(reg.List(env)))
	}
	for i, name := range risk.Tools {
		if defs[i].Name != name {
			t.Fatalf("def %d = %s, want %s", i, defs[i].Name, name)
		}
	}
	// Without the portfolio scope, portfolio tools are left out even when preferred.
	anon := (&Executor{Reg: reg, Env: tools.Env{Scopes: []string{tools.ScopeRead}}, Prefer: risk.Tools}).Defs()
	for _, d := range anon {
		if strings.HasPrefix(d.Name, "my_") {
			t.Fatalf("portfolio tool %s offered without the scope", d.Name)
		}
	}
	if anon[0].Name != "cse_scenario" {
		t.Fatalf("first available preferred tool = %s", anon[0].Name)
	}
}
