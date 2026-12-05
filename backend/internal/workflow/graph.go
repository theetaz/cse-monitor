// Package workflow executes research workflows (roadmap item 4.3, U14): a
// graph of source nodes (universe, watchlist, portfolio, screener preset,
// symbol list), filter nodes (scanner rules), transform nodes (rank, top N,
// combine) and output nodes (watchlist update, alert, in-app notification,
// report). The graph the user draws is the program that runs: every node
// is executed server-side in topological order against an Env, and every
// step is logged. The package is pure; internal/store implements Env.
package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/scanner"
)

// GraphVersion is the current graph format.
const GraphVersion = 2

// Limits.
const (
	MaxNodes   = 30
	MaxEdges   = 60
	MaxSymbols = 200 // symbols in a source.symbols node
	MaxTopN    = 200
)

// Node kinds.
const (
	KindUniverse     = "source.universe"
	KindWatchlist    = "source.watchlist"
	KindPortfolio    = "source.portfolio"
	KindScreener     = "source.screener"
	KindSymbols      = "source.symbols"
	KindRule         = "filter.rule"
	KindRank         = "transform.rank"
	KindTop          = "transform.top"
	KindCombine      = "transform.combine"
	KindOutWatchlist = "output.watchlist"
	KindOutAlert     = "output.alert"
	KindOutNotify    = "output.notification"
	KindOutReport    = "output.report"
)

// Position is a node's place on the editor canvas.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Node is one step.
type Node struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Label    string          `json:"label,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
	Position *Position       `json:"position,omitempty"`
}

// Edge feeds Source's output into Target.
type Edge struct {
	ID     string `json:"id,omitempty"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// Graph is a workflow program.
type Graph struct {
	Version int    `json:"version"`
	Nodes   []Node `json:"nodes"`
	Edges   []Edge `json:"edges"`
}

// Parameters of each node kind.
type (
	UniverseParams struct {
		Scope  string `json:"scope"` // all | sl20 | sector
		Sector string `json:"sector,omitempty"`
	}
	IDParams struct {
		ID int64 `json:"id"`
	}
	ScreenerParams struct {
		Preset string `json:"preset"`
	}
	SymbolsParams struct {
		Symbols []string `json:"symbols"`
	}
	RuleParams struct {
		ScannerID int64         `json:"scannerId,omitempty"` // a saved scanner rule
		Rule      *scanner.Rule `json:"rule,omitempty"`      // or an inline rule
	}
	RankParams struct {
		By  scanner.Operand `json:"by"`
		Dir string          `json:"dir"` // desc | asc
	}
	TopParams struct {
		N int `json:"n"`
	}
	CombineParams struct {
		Mode string `json:"mode"` // union | intersect
	}
	WatchlistOutParams struct {
		ID   int64  `json:"id"`
		Mode string `json:"mode"` // replace | add
	}
	AlertParams struct {
		Channels []string `json:"channels,omitempty"`
		Push     bool     `json:"push"`
	}
	ReportParams struct {
		Title string `json:"title,omitempty"`
	}
)

// NodeSpec describes a node kind for the editor palette.
type NodeSpec struct {
	Kind        string `json:"kind"`
	Group       string `json:"group"` // source | filter | transform | output
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Catalog lists the node kinds.
var Catalog = []NodeSpec{
	{KindUniverse, "source", "Universe", "All listed equities, the S&P SL20 or one official sector."},
	{KindWatchlist, "source", "Watchlist", "The symbols of one of your watchlists."},
	{KindPortfolio, "source", "Portfolio", "The stocks currently held in one of your portfolios."},
	{KindScreener, "source", "Screener preset", "Stocks matching a built-in screener preset today."},
	{KindSymbols, "source", "Symbol list", "A fixed list of tickers."},
	{KindRule, "filter", "Scanner rule", "Keeps stocks matching technical and metric conditions on the latest stored close."},
	{KindRank, "transform", "Rank", "Orders stocks by an indicator or screener metric."},
	{KindTop, "transform", "Top N", "Keeps the first N stocks."},
	{KindCombine, "transform", "Combine", "Union or intersection of several inputs."},
	{KindOutWatchlist, "output", "Update watchlist", "Replaces or adds to one of your watchlists."},
	{KindOutAlert, "output", "Alert", "Sends a notification to your devices and linked channels."},
	{KindOutNotify, "output", "In-app notification", "Adds a notification to the in-app alert inbox only."},
	{KindOutReport, "output", "Report", "Keeps a table of the result in the run history (downloadable as CSV)."},
}

func specOf(kind string) (NodeSpec, bool) {
	for _, s := range Catalog {
		if s.Kind == kind {
			return s, true
		}
	}
	return NodeSpec{}, false
}

func decode[T any](n Node) (T, error) {
	var v T
	if len(n.Params) == 0 || string(n.Params) == "null" {
		return v, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(n.Params)))
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("node %s (%s): invalid parameters: %w", n.ID, n.Kind, err)
	}
	return v, nil
}

func nodeName(n Node) string {
	if n.Label != "" {
		return fmt.Sprintf("%q", n.Label)
	}
	s, _ := specOf(n.Kind)
	return fmt.Sprintf("%s (%s)", s.Label, n.ID)
}

// Validate checks the graph's structure and every node's parameters, and
// normalises inline scanner rules. It returns the nodes in execution order.
func Validate(g *Graph) ([]Node, error) {
	if len(g.Nodes) == 0 {
		return nil, errors.New("the workflow has no nodes")
	}
	if len(g.Nodes) > MaxNodes || len(g.Edges) > MaxEdges {
		return nil, fmt.Errorf("at most %d nodes and %d connections", MaxNodes, MaxEdges)
	}
	byID := map[string]int{}
	for i, n := range g.Nodes {
		if n.ID == "" {
			return nil, errors.New("a node has no id")
		}
		if _, dup := byID[n.ID]; dup {
			return nil, fmt.Errorf("duplicate node id %s", n.ID)
		}
		if _, ok := specOf(n.Kind); !ok {
			return nil, fmt.Errorf("node %s has unknown kind %q", n.ID, n.Kind)
		}
		if len([]rune(n.Label)) > 60 {
			return nil, fmt.Errorf("node %s: label is longer than 60 characters", n.ID)
		}
		byID[n.ID] = i
	}
	in := map[string][]string{}
	out := map[string][]string{}
	seenEdge := map[string]bool{}
	for _, e := range g.Edges {
		if _, ok := byID[e.Source]; !ok {
			return nil, fmt.Errorf("a connection starts at unknown node %s", e.Source)
		}
		if _, ok := byID[e.Target]; !ok {
			return nil, fmt.Errorf("a connection ends at unknown node %s", e.Target)
		}
		if e.Source == e.Target {
			return nil, fmt.Errorf("node %s is connected to itself", e.Source)
		}
		k := e.Source + ">" + e.Target
		if seenEdge[k] {
			continue
		}
		seenEdge[k] = true
		in[e.Target] = append(in[e.Target], e.Source)
		out[e.Source] = append(out[e.Source], e.Target)
	}
	sources, outputs := 0, 0
	for i := range g.Nodes {
		n := &g.Nodes[i]
		spec, _ := specOf(n.Kind)
		switch spec.Group {
		case "source":
			sources++
			if len(in[n.ID]) > 0 {
				return nil, fmt.Errorf("%s is a source and cannot have inputs", nodeName(*n))
			}
			if len(out[n.ID]) == 0 {
				return nil, fmt.Errorf("%s is not connected to anything", nodeName(*n))
			}
		case "output":
			outputs++
			if len(in[n.ID]) == 0 {
				return nil, fmt.Errorf("%s has no input", nodeName(*n))
			}
			if len(out[n.ID]) > 0 {
				return nil, fmt.Errorf("%s is an output and cannot feed other nodes", nodeName(*n))
			}
		default:
			if len(in[n.ID]) == 0 {
				return nil, fmt.Errorf("%s has no input", nodeName(*n))
			}
			if len(out[n.ID]) == 0 {
				return nil, fmt.Errorf("%s does not lead to an output", nodeName(*n))
			}
		}
		if err := validateParams(n); err != nil {
			return nil, err
		}
	}
	if sources == 0 || outputs == 0 {
		return nil, errors.New("a workflow needs at least one source and one output")
	}
	// Kahn's algorithm, keeping the canvas order among ready nodes.
	indeg := map[string]int{}
	for _, n := range g.Nodes {
		indeg[n.ID] = len(in[n.ID])
	}
	var order []Node
	ready := []string{}
	for _, n := range g.Nodes {
		if indeg[n.ID] == 0 {
			ready = append(ready, n.ID)
		}
	}
	for len(ready) > 0 {
		sort.SliceStable(ready, func(a, b int) bool { return byID[ready[a]] < byID[ready[b]] })
		id := ready[0]
		ready = ready[1:]
		order = append(order, g.Nodes[byID[id]])
		for _, t := range out[id] {
			indeg[t]--
			if indeg[t] == 0 {
				ready = append(ready, t)
			}
		}
	}
	if len(order) != len(g.Nodes) {
		return nil, errors.New("the workflow has a loop; connections must flow from sources to outputs")
	}
	g.Version = GraphVersion
	return order, nil
}

func validateParams(n *Node) error {
	switch n.Kind {
	case KindUniverse:
		p, err := decode[UniverseParams](*n)
		if err != nil {
			return err
		}
		switch p.Scope {
		case "", "all", "sl20":
		case "sector":
			if strings.TrimSpace(p.Sector) == "" {
				return fmt.Errorf("%s: choose a sector", nodeName(*n))
			}
		default:
			return fmt.Errorf("%s: scope must be all, sl20 or sector", nodeName(*n))
		}
	case KindWatchlist, KindPortfolio:
		p, err := decode[IDParams](*n)
		if err != nil {
			return err
		}
		if p.ID <= 0 {
			return fmt.Errorf("%s: choose one", nodeName(*n))
		}
	case KindScreener:
		p, err := decode[ScreenerParams](*n)
		if err != nil {
			return err
		}
		if p.Preset == "" {
			return fmt.Errorf("%s: choose a preset", nodeName(*n))
		}
	case KindSymbols:
		p, err := decode[SymbolsParams](*n)
		if err != nil {
			return err
		}
		if len(p.Symbols) == 0 || len(p.Symbols) > MaxSymbols {
			return fmt.Errorf("%s: list 1 to %d symbols", nodeName(*n), MaxSymbols)
		}
	case KindRule:
		p, err := decode[RuleParams](*n)
		if err != nil {
			return err
		}
		if p.ScannerID <= 0 && p.Rule == nil {
			return fmt.Errorf("%s: pick a saved scanner rule or add conditions", nodeName(*n))
		}
		if p.Rule != nil && p.ScannerID <= 0 {
			if err := scanner.Normalize(p.Rule); err != nil {
				return fmt.Errorf("%s: %w", nodeName(*n), err)
			}
			raw, _ := json.Marshal(p)
			n.Params = raw
		}
	case KindRank:
		p, err := decode[RankParams](*n)
		if err != nil {
			return err
		}
		if p.By.Type != scanner.OperandIndicator && p.By.Type != scanner.OperandMetric {
			return fmt.Errorf("%s: rank by an indicator or a screener metric", nodeName(*n))
		}
		if p.Dir != "" && p.Dir != "asc" && p.Dir != "desc" {
			return fmt.Errorf("%s: direction must be asc or desc", nodeName(*n))
		}
		r := scanner.Rule{Conditions: []scanner.Condition{{Left: p.By, Op: scanner.OpGT, Right: scanner.Operand{Type: scanner.OperandNumber}}}}
		if err := scanner.Normalize(&r); err != nil {
			return fmt.Errorf("%s: %w", nodeName(*n), err)
		}
		p.By = r.Conditions[0].Left
		raw, _ := json.Marshal(p)
		n.Params = raw
	case KindTop:
		p, err := decode[TopParams](*n)
		if err != nil {
			return err
		}
		if p.N < 1 || p.N > MaxTopN {
			return fmt.Errorf("%s: N must be 1 to %d", nodeName(*n), MaxTopN)
		}
	case KindCombine:
		p, err := decode[CombineParams](*n)
		if err != nil {
			return err
		}
		if p.Mode != "" && p.Mode != "union" && p.Mode != "intersect" {
			return fmt.Errorf("%s: mode must be union or intersect", nodeName(*n))
		}
	case KindOutWatchlist:
		p, err := decode[WatchlistOutParams](*n)
		if err != nil {
			return err
		}
		if p.ID <= 0 {
			return fmt.Errorf("%s: choose a watchlist", nodeName(*n))
		}
		if p.Mode != "" && p.Mode != "replace" && p.Mode != "add" {
			return fmt.Errorf("%s: mode must be replace or add", nodeName(*n))
		}
	case KindOutAlert:
		p, err := decode[AlertParams](*n)
		if err != nil {
			return err
		}
		if len(p.Channels) > 5 {
			return fmt.Errorf("%s: too many channels", nodeName(*n))
		}
	case KindOutNotify, KindOutReport:
		if _, err := decode[ReportParams](*n); err != nil {
			return err
		}
	}
	return nil
}

// UpgradeLegacy converts the fixed five-node demo pipeline saved by the old
// Workflows desk (graph.params with turnover, market cap, change, RSI and
// yield thresholds) into an equivalent runnable graph. ok is false when raw is
// not a legacy graph.
func UpgradeLegacy(raw json.RawMessage) (Graph, bool) {
	var legacy struct {
		Version int `json:"version"`
		Params  *struct {
			MinTurnoverM  float64 `json:"minTurnoverM"`
			MinMarketCapB float64 `json:"minMarketCapB"`
			MinPct        string  `json:"minPct"`
			MaxPct        string  `json:"maxPct"`
			MaxRsi        string  `json:"maxRsi"`
			MinDy         string  `json:"minDy"`
		} `json:"params"`
	}
	if err := json.Unmarshal(raw, &legacy); err != nil || legacy.Version >= GraphVersion || legacy.Params == nil {
		return Graph{}, false
	}
	p := legacy.Params
	metric := func(key, op string, v float64) scanner.Condition {
		return scanner.Condition{Left: scanner.Operand{Type: scanner.OperandMetric, Key: key}, Op: op, Right: scanner.Operand{Type: scanner.OperandNumber, Value: v}}
	}
	var conds []scanner.Condition
	if p.MinTurnoverM > 0 {
		conds = append(conds, metric("turnover", scanner.OpGTE, p.MinTurnoverM*1e6))
	}
	if p.MinMarketCapB > 0 {
		conds = append(conds, metric("marketCap", scanner.OpGTE, p.MinMarketCapB*1e9))
	}
	num := func(s string) (float64, bool) {
		var v float64
		_, err := fmt.Sscan(strings.TrimSpace(s), &v)
		return v, err == nil && strings.TrimSpace(s) != ""
	}
	if v, ok := num(p.MinPct); ok {
		conds = append(conds, metric("pct", scanner.OpGTE, v))
	}
	if v, ok := num(p.MaxPct); ok {
		conds = append(conds, metric("pct", scanner.OpLTE, v))
	}
	if v, ok := num(p.MaxRsi); ok {
		conds = append(conds, metric("rsi14", scanner.OpLTE, v))
	}
	if v, ok := num(p.MinDy); ok {
		conds = append(conds, metric("dividendYield", scanner.OpGTE, v))
	}
	mk := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	g := Graph{Version: GraphVersion}
	g.Nodes = append(g.Nodes, Node{ID: "src", Kind: KindUniverse, Label: "All equities", Params: mk(UniverseParams{Scope: "all"}), Position: &Position{X: 0, Y: 80}})
	last := "src"
	if len(conds) > 0 {
		g.Nodes = append(g.Nodes, Node{ID: "rule", Kind: KindRule, Label: "Thresholds", Params: mk(RuleParams{Rule: &scanner.Rule{Combine: "all", Conditions: conds}}), Position: &Position{X: 260, Y: 80}})
		g.Edges = append(g.Edges, Edge{ID: "e1", Source: "src", Target: "rule"})
		last = "rule"
	}
	g.Nodes = append(g.Nodes,
		Node{ID: "rank", Kind: KindRank, Label: "By turnover", Params: mk(RankParams{By: scanner.Operand{Type: scanner.OperandMetric, Key: "turnover"}, Dir: "desc"}), Position: &Position{X: 520, Y: 80}},
		Node{ID: "out", Kind: KindOutReport, Label: "Report", Params: mk(ReportParams{}), Position: &Position{X: 780, Y: 80}})
	g.Edges = append(g.Edges, Edge{ID: "e2", Source: last, Target: "rank"}, Edge{ID: "e3", Source: "rank", Target: "out"})
	return g, true
}
