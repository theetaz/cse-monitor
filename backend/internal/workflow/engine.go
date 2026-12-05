package workflow

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/scanner"
)

// Env gives the engine access to market data and the user's objects. All
// methods act for the workflow's owner.
type Env interface {
	Universe(ctx context.Context, scope, sector string) ([]string, error)
	Watchlist(ctx context.Context, id int64) ([]string, error)
	Portfolio(ctx context.Context, id int64) ([]string, error)
	Screener(ctx context.Context, preset string) ([]string, error)
	ScannerRule(ctx context.Context, id int64) (scanner.Rule, string, error)
	Scan(ctx context.Context, rule scanner.Rule, symbols []string) (scanner.Result, error)
	Values(ctx context.Context, by scanner.Operand, symbols []string) (map[string]*float64, error)
	UpdateWatchlist(ctx context.Context, id int64, symbols []string, mode string) (string, error)
	Notify(ctx context.Context, n Notification) (string, error)
}

// Notification is what an alert or in-app notification output sends.
type Notification struct {
	Title    string
	Message  string
	Symbols  []string
	External bool     // push and channels (alert); false = inbox only
	Push     bool     // web push to the user's devices
	Channels []string // linked external channels
	Key      string   // dedupe key
}

// Item is one stock flowing through the graph with the values computed on it.
type Item struct {
	Symbol string          `json:"symbol"`
	Values []scanner.Value `json:"values,omitempty"`
}

// NodeLog records one node's execution.
type NodeLog struct {
	NodeID  string `json:"nodeId"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Status  string `json:"status"` // ok | failed | skipped | dry_run
	In      int    `json:"in"`
	Out     int    `json:"out"`
	Ms      int64  `json:"ms"`
	Message string `json:"message,omitempty"`
}

// Output is the result reaching an output node.
type Output struct {
	NodeID  string `json:"nodeId"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Title   string `json:"title,omitempty"`
	Items   []Item `json:"items"`
	Applied bool   `json:"applied"`
	Message string `json:"message,omitempty"`
}

// RunOptions configures a run.
type RunOptions struct {
	Name   string // workflow name, used in notifications
	RunKey string // unique per run (dedupes notifications)
	DryRun bool   // evaluate everything but perform no output side effects
}

// RunResult is a finished run.
type RunResult struct {
	Status  string    `json:"status"` // ok | failed
	Error   string    `json:"error,omitempty"`
	AsOf    string    `json:"asOf,omitempty"` // scan date of the latest rule node
	DryRun  bool      `json:"dryRun"`
	Log     []NodeLog `json:"log"`
	Outputs []Output  `json:"outputs"`
}

func label(n Node) string {
	if n.Label != "" {
		return n.Label
	}
	s, _ := specOf(n.Kind)
	return s.Label
}

func symbolsOf(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Symbol
	}
	return out
}

func fromSymbols(syms []string) []Item {
	seen := map[string]bool{}
	out := make([]Item, 0, len(syms))
	for _, s := range syms {
		s = strings.ToUpper(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, Item{Symbol: s})
	}
	return out
}

func mergeValues(a, b []scanner.Value) []scanner.Value {
	have := map[string]bool{}
	for _, v := range a {
		have[v.Label] = true
	}
	for _, v := range b {
		if !have[v.Label] {
			a = append(a, v)
			have[v.Label] = true
		}
	}
	return a
}

func union(inputs [][]Item) []Item {
	idx := map[string]int{}
	var out []Item
	for _, in := range inputs {
		for _, it := range in {
			if i, ok := idx[it.Symbol]; ok {
				out[i].Values = mergeValues(out[i].Values, it.Values)
				continue
			}
			idx[it.Symbol] = len(out)
			out = append(out, Item{Symbol: it.Symbol, Values: append([]scanner.Value(nil), it.Values...)})
		}
	}
	return out
}

func intersect(inputs [][]Item) []Item {
	if len(inputs) == 0 {
		return nil
	}
	count := map[string]int{}
	for _, in := range inputs {
		seen := map[string]bool{}
		for _, it := range in {
			if !seen[it.Symbol] {
				seen[it.Symbol] = true
				count[it.Symbol]++
			}
		}
	}
	all := union(inputs)
	var out []Item
	for _, it := range all {
		if count[it.Symbol] == len(inputs) {
			out = append(out, it)
		}
	}
	return out
}

// Run executes the graph. The graph must have passed Validate (Run calls
// it again). A node error stops the run; the nodes after it are logged as
// skipped. In a dry run, output nodes report what they would do.
func Run(ctx context.Context, g Graph, env Env, opts RunOptions) RunResult {
	res := RunResult{Status: "ok", DryRun: opts.DryRun, Log: []NodeLog{}, Outputs: []Output{}}
	order, err := Validate(&g)
	if err != nil {
		res.Status, res.Error = "failed", err.Error()
		return res
	}
	inputs := map[string][]string{}
	for _, e := range g.Edges {
		dup := false
		for _, s := range inputs[e.Target] {
			if s == e.Source {
				dup = true
			}
		}
		if !dup {
			inputs[e.Target] = append(inputs[e.Target], e.Source)
		}
	}
	results := map[string][]Item{}
	failed := false
	for _, n := range order {
		lg := NodeLog{NodeID: n.ID, Kind: n.Kind, Label: label(n), Status: "ok"}
		if failed || ctx.Err() != nil {
			lg.Status, lg.Message = "skipped", "an earlier step failed"
			if ctx.Err() != nil && !failed {
				lg.Message = "cancelled: " + ctx.Err().Error()
				res.Status, res.Error, failed = "failed", "the run was cancelled or timed out", true
			}
			res.Log = append(res.Log, lg)
			continue
		}
		var ins [][]Item
		for _, src := range inputs[n.ID] {
			ins = append(ins, results[src])
			lg.In += len(results[src])
		}
		start := time.Now()
		out, msg, err := runNode(ctx, n, ins, env, opts, &res)
		lg.Ms = time.Since(start).Milliseconds()
		lg.Out, lg.Message = len(out), msg
		if err != nil {
			lg.Status, lg.Message = "failed", err.Error()
			res.Status, res.Error, failed = "failed", fmt.Sprintf("%s: %v", label(n), err), true
		} else if opts.DryRun && strings.HasPrefix(n.Kind, "output.") {
			lg.Status = "dry_run"
		}
		results[n.ID] = out
		res.Log = append(res.Log, lg)
	}
	return res
}

func runNode(ctx context.Context, n Node, ins [][]Item, env Env, opts RunOptions, res *RunResult) ([]Item, string, error) {
	in := union(ins)
	switch n.Kind {
	case KindUniverse:
		p, _ := decode[UniverseParams](n)
		scope := p.Scope
		if scope == "" {
			scope = "all"
		}
		syms, err := env.Universe(ctx, scope, p.Sector)
		if err != nil {
			return nil, "", err
		}
		desc := map[string]string{"all": "all listed equities", "sl20": "S&P SL20 constituents", "sector": "sector " + p.Sector}[scope]
		return fromSymbols(syms), fmt.Sprintf("%d stocks (%s)", len(syms), desc), nil
	case KindWatchlist, KindPortfolio:
		p, _ := decode[IDParams](n)
		get := env.Watchlist
		if n.Kind == KindPortfolio {
			get = env.Portfolio
		}
		syms, err := get(ctx, p.ID)
		if err != nil {
			return nil, "", err
		}
		return fromSymbols(syms), fmt.Sprintf("%d symbols", len(syms)), nil
	case KindScreener:
		p, _ := decode[ScreenerParams](n)
		syms, err := env.Screener(ctx, p.Preset)
		if err != nil {
			return nil, "", err
		}
		return fromSymbols(syms), fmt.Sprintf("%d stocks match preset %s", len(syms), p.Preset), nil
	case KindSymbols:
		p, _ := decode[SymbolsParams](n)
		items := fromSymbols(p.Symbols)
		return items, fmt.Sprintf("%d symbols", len(items)), nil
	case KindRule:
		p, _ := decode[RuleParams](n)
		var rule scanner.Rule
		name := ""
		if p.ScannerID > 0 {
			r, nm, err := env.ScannerRule(ctx, p.ScannerID)
			if err != nil {
				return nil, "", err
			}
			rule, name = r, nm
		} else {
			rule = *p.Rule
		}
		if len(in) == 0 {
			return []Item{}, "no input stocks", nil
		}
		sr, err := env.Scan(ctx, rule, symbolsOf(in))
		if err != nil {
			return nil, "", err
		}
		if sr.AsOf > res.AsOf {
			res.AsOf = sr.AsOf
		}
		hit := map[string][]scanner.Value{}
		for _, h := range sr.Hits {
			hit[h.Symbol] = h.Values
		}
		var out []Item
		for _, it := range in {
			if v, ok := hit[it.Symbol]; ok {
				out = append(out, Item{Symbol: it.Symbol, Values: mergeValues(it.Values, v)})
			}
		}
		msg := fmt.Sprintf("%d of %d matched %s on %s", len(out), len(in), rule.Describe(), sr.AsOf)
		if name != "" {
			msg = fmt.Sprintf("%d of %d matched scanner %q on %s", len(out), len(in), name, sr.AsOf)
		}
		if sr.Stale > 0 {
			msg += fmt.Sprintf("; %d did not trade that day", sr.Stale)
		}
		if sr.NoHistory > 0 {
			msg += fmt.Sprintf("; %d lack history", sr.NoHistory)
		}
		return out, msg, nil
	case KindRank:
		p, _ := decode[RankParams](n)
		vals, err := env.Values(ctx, p.By, symbolsOf(in))
		if err != nil {
			return nil, "", err
		}
		lbl := p.By.Label()
		out := make([]Item, len(in))
		missing := 0
		for i, it := range in {
			out[i] = Item{Symbol: it.Symbol, Values: mergeValues(append([]scanner.Value(nil), it.Values...), []scanner.Value{{Label: lbl, Value: vals[it.Symbol]}})}
			if vals[it.Symbol] == nil {
				missing++
			}
		}
		asc := p.Dir == "asc"
		sort.SliceStable(out, func(a, b int) bool {
			va, vb := vals[out[a].Symbol], vals[out[b].Symbol]
			if va == nil || vb == nil {
				return va != nil
			}
			if asc {
				return *va < *vb
			}
			return *va > *vb
		})
		dir := "highest first"
		if asc {
			dir = "lowest first"
		}
		msg := fmt.Sprintf("ranked by %s, %s", lbl, dir)
		if missing > 0 {
			msg += fmt.Sprintf("; %d without a value placed last", missing)
		}
		return out, msg, nil
	case KindTop:
		p, _ := decode[TopParams](n)
		if len(in) > p.N {
			in = in[:p.N]
		}
		return in, fmt.Sprintf("kept the first %d", len(in)), nil
	case KindCombine:
		p, _ := decode[CombineParams](n)
		if p.Mode == "intersect" {
			out := intersect(ins)
			return out, fmt.Sprintf("%d in all %d inputs", len(out), len(ins)), nil
		}
		return in, fmt.Sprintf("union of %d inputs", len(ins)), nil
	}
	// Outputs.
	o := Output{NodeID: n.ID, Kind: n.Kind, Label: label(n), Items: in}
	if o.Items == nil {
		o.Items = []Item{}
	}
	defer func() { res.Outputs = append(res.Outputs, o) }()
	syms := symbolsOf(in)
	switch n.Kind {
	case KindOutReport:
		p, _ := decode[ReportParams](n)
		o.Title = p.Title
		if o.Title == "" {
			o.Title = opts.Name
		}
		o.Applied = !opts.DryRun
		o.Message = fmt.Sprintf("%d rows", len(in))
		return in, o.Message, nil
	case KindOutWatchlist:
		p, _ := decode[WatchlistOutParams](n)
		mode := p.Mode
		if mode == "" {
			mode = "replace"
		}
		if opts.DryRun {
			o.Message = fmt.Sprintf("would %s the watchlist with %d symbols", mode, len(syms))
			return in, o.Message, nil
		}
		msg, err := env.UpdateWatchlist(ctx, p.ID, syms, mode)
		if err != nil {
			return nil, "", err
		}
		o.Applied, o.Message = true, msg
		return in, msg, nil
	case KindOutAlert, KindOutNotify:
		p, _ := decode[AlertParams](n)
		if len(in) == 0 {
			o.Message = "nothing matched; no notification sent"
			return in, o.Message, nil
		}
		note := Notification{Title: fmt.Sprintf("%s: %d stock%s", opts.Name, len(in), plural(len(in))), Message: summary(in),
			Symbols: syms, External: n.Kind == KindOutAlert, Key: fmt.Sprintf("wf:%s:%s", opts.RunKey, n.ID)}
		if n.Kind == KindOutAlert {
			note.Push, note.Channels = p.Push, p.Channels
		}
		if opts.DryRun {
			o.Message = "would notify: " + note.Message
			return in, o.Message, nil
		}
		msg, err := env.Notify(ctx, note)
		if err != nil {
			return nil, "", err
		}
		o.Applied, o.Message = true, msg
		return in, msg, nil
	}
	return nil, "", fmt.Errorf("unknown node kind %s", n.Kind)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// summary lists the symbols (short codes) and the first value of each.
func summary(items []Item) string {
	var parts []string
	for i, it := range items {
		if i == 20 {
			parts = append(parts, fmt.Sprintf("and %d more", len(items)-20))
			break
		}
		s := strings.SplitN(it.Symbol, ".", 2)[0]
		if n := len(it.Values); n > 0 && it.Values[n-1].Value != nil {
			s += " (" + fmtShort(*it.Values[n-1].Value) + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, ", ")
}

func fmtShort(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return fmt.Sprintf("%.2fB", v/1e9)
	case a >= 1e6:
		return fmt.Sprintf("%.2fM", v/1e6)
	case a >= 100:
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}
