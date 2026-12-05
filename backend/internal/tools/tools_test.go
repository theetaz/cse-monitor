package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func testStore() *store.MarketStore {
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	st.ReplaceQuotesForTest([]cse.StockQuote{
		{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "JOHN KEELLS HOLDINGS PLC", Sector: "Capital Goods", Price: 20.5, Pct: 1.2, Turnover: 1.5e8,
			Sparkline90D: []float64{1, 2, 3}},
		{Symbol: "COMB.N0000", ShortSymbol: "COMB", Name: "COMMERCIAL BANK OF CEYLON PLC", Sector: "Banks", Price: 140, Pct: -0.5},
	})
	return st
}

func TestArgs(t *testing.T) {
	var a Args
	if err := json.Unmarshal([]byte(`{"s":"  x ","n":7.6,"ns":"12","b":true,"l":["a"," b ",""],"lc":"c, d","f":"1.5"}`), &a); err != nil {
		t.Fatal(err)
	}
	if a.String("s") != "x" || a.Int("n", 0, 0, 100) != 8 || a.Int("ns", 0, 0, 10) != 10 || a.Int("missing", 5, 0, 10) != 5 {
		t.Fatalf("scalars: %q %d %d", a.String("s"), a.Int("n", 0, 0, 100), a.Int("ns", 0, 0, 10))
	}
	if !a.Bool("b") || a.Bool("missing") {
		t.Fatal("bool")
	}
	if got := strings.Join(a.List("l"), "|"); got != "a|b" {
		t.Fatalf("list = %q", got)
	}
	if got := strings.Join(a.List("lc"), "|"); got != "c|d" {
		t.Fatalf("comma list = %q", got)
	}
	if f := a.Float("f"); f == nil || *f != 1.5 {
		t.Fatal("float")
	}
}

func TestResolveSymbol(t *testing.T) {
	st := testStore()
	for in, want := range map[string]string{"jkh": "JKH.N0000", "COMB.N0000": "COMB.N0000", "XYZ": "XYZ.N0000", "abc.x0000": "ABC.X0000"} {
		if got := ResolveSymbol(st, in); got != want {
			t.Errorf("ResolveSymbol(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScopesAndUserTools(t *testing.T) {
	reg := NewRegistry()
	st := testStore()
	anon := Env{Store: st, Scopes: []string{ScopeRead}}
	for _, tl := range reg.List(anon) {
		if tl.User || tl.Scope != ScopeRead {
			t.Fatalf("read-only caller sees %s", tl.Name)
		}
	}
	if _, err := reg.Call(context.Background(), anon, "my_portfolios", nil); !errors.Is(err, ErrNeedsUser) {
		t.Fatalf("anonymous my_portfolios err = %v", err)
	}
	user := Env{Store: st, UserID: "u1", Scopes: []string{ScopeRead}}
	if _, err := reg.Call(context.Background(), user, "my_watchlists", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("token without portfolio scope err = %v", err)
	}
	full := Env{Store: st, UserID: "u1", Scopes: []string{ScopeRead, ScopePortfolio}}
	names := map[string]bool{}
	for _, tl := range reg.List(full) {
		names[tl.Name] = true
	}
	if !names["my_portfolios"] || !names["my_watchlists"] || !names["cse_quote"] {
		t.Fatalf("full list misses tools: %v", names)
	}
	// Database-backed tools say so instead of failing obscurely.
	if _, err := reg.Call(context.Background(), full, "my_watchlists", nil); !errors.Is(err, store.ErrNoDatabase) {
		t.Fatalf("my_watchlists without db err = %v", err)
	}
	if _, err := reg.Call(context.Background(), anon, "nope", nil); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("unknown tool err = %v", err)
	}
	if _, err := reg.Call(context.Background(), anon, "cse_quote", json.RawMessage(`[1]`)); err == nil {
		t.Fatal("array arguments accepted")
	}
}

func TestEverySchemaIsAnObject(t *testing.T) {
	for _, tl := range NewRegistry().All() {
		if tl.Input["type"] != "object" || tl.Description == "" || tl.Run == nil || tl.Scope == "" {
			t.Errorf("%s: bad definition", tl.Name)
		}
		if !strings.HasPrefix(tl.Name, "cse_") && !strings.HasPrefix(tl.Name, "my_") {
			t.Errorf("%s: unexpected name", tl.Name)
		}
		if _, err := json.Marshal(tl.Spec()); err != nil {
			t.Errorf("%s: spec does not marshal: %v", tl.Name, err)
		}
	}
}

func TestQuotesAndOverviewCompact(t *testing.T) {
	reg := NewRegistry()
	env := Env{Store: testStore(), Scopes: []string{ScopeRead}}
	res, err := reg.Call(context.Background(), env, "cse_quote", json.RawMessage(`{"symbols":["jkh","NOPE"]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := string(res.JSON)
	if !strings.Contains(s, `"symbol":"JKH.N0000"`) || !strings.Contains(s, `"notFound":["NOPE.N0000"]`) {
		t.Fatalf("quote json = %s", s)
	}
	if strings.Contains(s, "sparkline") {
		t.Fatalf("bulky keys kept: %s", s)
	}
	if got := Describe(res.Tool, res.Args); got != "cse_quote(symbols=jkh,NOPE)" {
		t.Fatalf("Describe = %q", got)
	}
	res, err = reg.Call(context.Background(), env, "cse_market_overview", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.JSON), "No market snapshot has been loaded") {
		t.Fatalf("empty overview should say so: %s", res.JSON)
	}
	res, err = reg.Call(context.Background(), env, "cse_search", json.RawMessage(`{"query":"bank"}`))
	if err != nil || !strings.Contains(string(res.JSON), "COMB.N0000") || strings.Contains(string(res.JSON), "JKH.N0000") {
		t.Fatalf("search = %s, %v", res.JSON, err)
	}
}

func TestCompactJSONStripsNested(t *testing.T) {
	b, err := CompactJSON(map[string]any{"a": 1, "chart": []int{1}, "inner": []any{map[string]any{"sparkline90d": []int{1}, "k": "v"}}})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"a":1,"inner":[{"k":"v"}]}` {
		t.Fatalf("compact = %s", b)
	}
}
