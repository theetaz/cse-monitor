package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/scanner"
)

type fakeEnv struct {
	universe  []string
	watch     map[int64][]string
	values    map[string]float64
	matches   map[string]bool
	updated   []string
	notified  []Notification
	scanCalls int
}

func (f *fakeEnv) Universe(_ context.Context, scope, _ string) ([]string, error) {
	return f.universe, nil
}
func (f *fakeEnv) Watchlist(_ context.Context, id int64) ([]string, error) {
	w, ok := f.watch[id]
	if !ok {
		return nil, errors.New("watchlist not found")
	}
	return w, nil
}
func (f *fakeEnv) Portfolio(context.Context, int64) ([]string, error) {
	return []string{"PF.N0000"}, nil
}
func (f *fakeEnv) Screener(context.Context, string) ([]string, error) { return f.universe[:1], nil }
func (f *fakeEnv) ScannerRule(context.Context, int64) (scanner.Rule, string, error) {
	return scanner.Rule{}, "", errors.New("no saved rules")
}
func (f *fakeEnv) Scan(_ context.Context, r scanner.Rule, syms []string) (scanner.Result, error) {
	f.scanCalls++
	res := scanner.Result{AsOf: "2026-12-04"}
	for _, s := range syms {
		if f.matches[s] {
			v := f.values[s]
			res.Hits = append(res.Hits, scanner.Hit{Symbol: s, Values: []scanner.Value{{Label: "RSI(14)", Value: &v}}})
		}
	}
	return res, nil
}
func (f *fakeEnv) Values(_ context.Context, _ scanner.Operand, syms []string) (map[string]*float64, error) {
	out := map[string]*float64{}
	for _, s := range syms {
		if v, ok := f.values[s]; ok {
			x := v
			out[s] = &x
		}
	}
	return out, nil
}
func (f *fakeEnv) UpdateWatchlist(_ context.Context, _ int64, syms []string, mode string) (string, error) {
	f.updated = syms
	return mode + "d", nil
}
func (f *fakeEnv) Notify(_ context.Context, n Notification) (string, error) {
	f.notified = append(f.notified, n)
	return "sent", nil
}

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

func sampleGraph() Graph {
	rule := scanner.Rule{Conditions: []scanner.Condition{{Left: scanner.Operand{Type: scanner.OperandIndicator, Field: "rsi"}, Op: scanner.OpLT, Right: scanner.Operand{Type: scanner.OperandNumber, Value: 30}}}}
	return Graph{
		Nodes: []Node{
			{ID: "out", Kind: KindOutWatchlist, Params: raw(WatchlistOutParams{ID: 9})},
			{ID: "u", Kind: KindUniverse, Params: raw(UniverseParams{Scope: "all"})},
			{ID: "w", Kind: KindWatchlist, Params: raw(IDParams{ID: 1})},
			{ID: "c", Kind: KindCombine, Params: raw(CombineParams{Mode: "union"})},
			{ID: "r", Kind: KindRule, Params: raw(RuleParams{Rule: &rule})},
			{ID: "rank", Kind: KindRank, Params: raw(RankParams{By: scanner.Operand{Type: scanner.OperandMetric, Key: "turnover"}})},
			{ID: "top", Kind: KindTop, Params: raw(TopParams{N: 2})},
			{ID: "alert", Kind: KindOutAlert, Params: raw(AlertParams{Push: true, Channels: []string{"telegram"}})},
		},
		Edges: []Edge{{Source: "u", Target: "c"}, {Source: "w", Target: "c"}, {Source: "c", Target: "r"}, {Source: "r", Target: "rank"},
			{Source: "rank", Target: "top"}, {Source: "top", Target: "out"}, {Source: "top", Target: "alert"}},
	}
}

func TestRunFollowsTheGraph(t *testing.T) {
	env := &fakeEnv{
		universe: []string{"A.N0000", "B.N0000", "C.N0000"},
		watch:    map[int64][]string{1: {"d.n0000", "A.N0000"}},
		values:   map[string]float64{"A.N0000": 5, "B.N0000": 50, "C.N0000": 20, "D.N0000": 30},
		matches:  map[string]bool{"A.N0000": true, "C.N0000": true, "D.N0000": true},
	}
	res := Run(context.Background(), sampleGraph(), env, RunOptions{Name: "Oversold", RunKey: "7"})
	if res.Status != "ok" {
		t.Fatalf("%+v", res)
	}
	// Execution order puts sources first and the outputs last.
	if res.Log[0].NodeID != "u" || res.Log[1].NodeID != "w" {
		t.Fatalf("order %+v", res.Log)
	}
	// Union of 3 + 2 (A shared) = 4; rule keeps A, C, D; rank by value desc = D(30), C(20), A(5); top 2.
	if strings.Join(env.updated, ",") != "D.N0000,C.N0000" {
		t.Fatalf("watchlist update %v", env.updated)
	}
	if len(env.notified) != 1 || !env.notified[0].External || env.notified[0].Key != "wf:7:alert" ||
		env.notified[0].Message != "D (30.00), C (20.00)" || env.notified[0].Title != "Oversold: 2 stocks" {
		t.Fatalf("notify %+v", env.notified)
	}
	if res.AsOf != "2026-12-04" || len(res.Outputs) != 2 {
		t.Fatalf("asOf %q outputs %d", res.AsOf, len(res.Outputs))
	}
}

func TestDryRunHasNoSideEffects(t *testing.T) {
	env := &fakeEnv{universe: []string{"A.N0000"}, watch: map[int64][]string{1: {}}, matches: map[string]bool{"A.N0000": true}, values: map[string]float64{"A.N0000": 1}}
	res := Run(context.Background(), sampleGraph(), env, RunOptions{Name: "x", RunKey: "1", DryRun: true})
	if res.Status != "ok" || env.updated != nil || len(env.notified) != 0 {
		t.Fatalf("dry run touched outputs: %+v %v %v", res, env.updated, env.notified)
	}
	if res.Log[len(res.Log)-1].Status != "dry_run" || !strings.HasPrefix(res.Outputs[0].Message, "would") {
		t.Fatalf("%+v", res.Log)
	}
}

func TestNodeErrorStopsTheRun(t *testing.T) {
	g := sampleGraph()
	g.Nodes[2].Params = raw(IDParams{ID: 404})
	env := &fakeEnv{universe: []string{"A.N0000"}, watch: map[int64][]string{1: {}}}
	res := Run(context.Background(), g, env, RunOptions{Name: "x"})
	if res.Status != "failed" || !strings.Contains(res.Error, "watchlist not found") || env.scanCalls != 0 {
		t.Fatalf("%+v", res)
	}
	if res.Log[len(res.Log)-1].Status != "skipped" {
		t.Fatal("later nodes should be skipped")
	}
}

func TestValidateRejectsBadGraphs(t *testing.T) {
	src := Node{ID: "s", Kind: KindSymbols, Params: raw(SymbolsParams{Symbols: []string{"A"}})}
	out := Node{ID: "o", Kind: KindOutReport}
	top := Node{ID: "t", Kind: KindTop, Params: raw(TopParams{N: 3})}
	cases := map[string]Graph{
		"empty":          {},
		"no output":      {Nodes: []Node{src, top}, Edges: []Edge{{Source: "s", Target: "t"}}},
		"dangling":       {Nodes: []Node{src, out, top}, Edges: []Edge{{Source: "s", Target: "o"}}},
		"cycle":          {Nodes: []Node{src, out, top, {ID: "t2", Kind: KindTop, Params: raw(TopParams{N: 1})}}, Edges: []Edge{{Source: "s", Target: "t"}, {Source: "t", Target: "t2"}, {Source: "t2", Target: "t"}, {Source: "t2", Target: "o"}}},
		"input to src":   {Nodes: []Node{src, out, {ID: "s2", Kind: KindSymbols, Params: raw(SymbolsParams{Symbols: []string{"B"}})}}, Edges: []Edge{{Source: "s", Target: "s2"}, {Source: "s2", Target: "o"}}},
		"bad top":        {Nodes: []Node{src, out, {ID: "t", Kind: KindTop, Params: raw(TopParams{N: 0})}}, Edges: []Edge{{Source: "s", Target: "t"}, {Source: "t", Target: "o"}}},
		"unknown kind":   {Nodes: []Node{src, out, {ID: "x", Kind: "filter.magic"}}, Edges: []Edge{{Source: "s", Target: "x"}, {Source: "x", Target: "o"}}},
		"bad rule":       {Nodes: []Node{src, out, {ID: "r", Kind: KindRule, Params: raw(RuleParams{Rule: &scanner.Rule{}})}}, Edges: []Edge{{Source: "s", Target: "r"}, {Source: "r", Target: "o"}}},
		"output chained": {Nodes: []Node{src, out, {ID: "o2", Kind: KindOutReport}}, Edges: []Edge{{Source: "s", Target: "o"}, {Source: "o", Target: "o2"}}},
	}
	for name, g := range cases {
		if _, err := Validate(&g); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	ok := Graph{Nodes: []Node{src, out}, Edges: []Edge{{Source: "s", Target: "o"}}}
	if _, err := Validate(&ok); err != nil || ok.Version != GraphVersion {
		t.Fatalf("%v %d", err, ok.Version)
	}
}

func TestUpgradeLegacyDemo(t *testing.T) {
	legacy := json.RawMessage(`{"params":{"minTurnoverM":5,"minMarketCapB":0,"minPct":"1","maxPct":"","maxRsi":"","minDy":""},"nodes":[],"edges":[]}`)
	g, ok := UpgradeLegacy(legacy)
	if !ok {
		t.Fatal("legacy graph not recognised")
	}
	if _, err := Validate(&g); err != nil {
		t.Fatal(err)
	}
	var p RuleParams
	_ = json.Unmarshal(g.Nodes[1].Params, &p)
	if len(p.Rule.Conditions) != 2 || p.Rule.Conditions[0].Right.Value != 5e6 || p.Rule.Conditions[1].Left.Key != "pct" {
		t.Fatalf("%+v", p.Rule)
	}
	if _, ok := UpgradeLegacy(json.RawMessage(`{"version":2,"nodes":[]}`)); ok {
		t.Fatal("v2 graphs are not legacy")
	}
}
