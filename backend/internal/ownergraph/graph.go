// Package ownergraph builds the market-wide ownership graph: companies, the
// holders printed in their current top-20 shareholder tables, and board
// members (from CSE company profiles and director dealing notices), with
// server-side pruning so a neighbourhood of any size can be sent to a browser.
package ownergraph

import (
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// Node kinds.
const (
	KindCompany  = "company"
	KindHolder   = "holder"
	KindDirector = "director"
)

// Edge kinds.
const (
	EdgeHolds    = "holds"    // holder -> company, from the top-20 table
	EdgeDirector = "director" // director -> company board seat
)

// Company describes one listed company.
type Company struct {
	Symbol    string
	Name      string
	Sector    string
	MarketCap float64
}

// Holding is one row of a company's current top-20 table.
type Holding struct {
	HolderKey string
	Holder    string
	Category  string
	Foreign   bool
	Symbol    string
	Shares    int64
	Pct       float64
	Rank      int
	ValueLKR  float64
	AsOf      string
}

// Seat is one person on one company's board.
type Seat struct {
	Symbol string
	Name   string
	Role   string
	Source string // board (CSE company profile) | dealing (director dealing notice)
}

// Input is everything the graph is built from.
type Input struct {
	Companies map[string]Company
	Holdings  []Holding
	Seats     []Seat
}

// Node is a vertex of the graph.
type Node struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Label     string  `json:"label"`
	Symbol    string  `json:"symbol,omitempty"`
	Name      string  `json:"name,omitempty"`
	Sector    string  `json:"sector,omitempty"`
	Category  string  `json:"category,omitempty"`
	Foreign   bool    `json:"foreign,omitempty"`
	ValueLKR  float64 `json:"valueLkr"` // holders: estimated value of top-20 stakes; companies: market cap
	Companies int     `json:"companies,omitempty"`
	Holders   int     `json:"holders,omitempty"`
	Directors int     `json:"directors,omitempty"`
	// IsDirector marks a holder whose name matches a board member (initials and surname).
	IsDirector bool   `json:"isDirector,omitempty"`
	PersonKey  string `json:"personKey,omitempty"`
	Degree     int    `json:"degree"`
	Depth      int    `json:"depth"`
	Hidden     int    `json:"hidden"` // neighbours not included in this view
}

// Edge is a holding or a board seat.
type Edge struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Target   string  `json:"target"`
	Kind     string  `json:"kind"`
	Pct      float64 `json:"pct,omitempty"`
	Shares   int64   `json:"shares,omitempty"`
	ValueLKR float64 `json:"valueLkr,omitempty"`
	Rank     int     `json:"rank,omitempty"`
	Role     string  `json:"role,omitempty"`
	Via      string  `json:"via,omitempty"` // seat source
	AsOf     string  `json:"asOf,omitempty"`
}

// Graph is the full market graph.
type Graph struct {
	nodes map[string]*Node
	adj   map[string][]*Edge
}

// CompanyID, HolderID and DirectorID build node ids.
func CompanyID(sym string) string  { return "c:" + strings.ToUpper(sym) }
func HolderID(key string) string   { return "h:" + key }
func DirectorID(key string) string { return "d:" + key }

// Build assembles the graph. A board member whose PersonKey matches an
// individual holder becomes that holder's node (flagged IsDirector).
func Build(in Input) *Graph {
	g := &Graph{nodes: map[string]*Node{}, adj: map[string][]*Edge{}}
	company := func(sym string) *Node {
		id := CompanyID(sym)
		if n := g.nodes[id]; n != nil {
			return n
		}
		c := in.Companies[strings.ToUpper(sym)]
		short := strings.Split(strings.ToUpper(sym), ".")[0]
		n := &Node{ID: id, Kind: KindCompany, Label: short, Symbol: strings.ToUpper(sym), Name: c.Name, Sector: c.Sector, ValueLKR: c.MarketCap}
		g.nodes[id] = n
		return n
	}
	// Every listed company is a node, so one without a stored table or board
	// can still be focused (it shows as isolated).
	for sym := range in.Companies {
		company(sym)
	}
	personHolder := map[string]string{} // person key -> holder node id (individuals only)
	for _, h := range in.Holdings {
		cn := company(h.Symbol)
		hid := HolderID(h.HolderKey)
		hn := g.nodes[hid]
		if hn == nil {
			hn = &Node{ID: hid, Kind: KindHolder, Label: h.Holder, Category: h.Category, Foreign: h.Foreign}
			g.nodes[hid] = hn
			if h.Category == holders.CatIndividual {
				if pk := PersonKey(h.Holder); pk != "" {
					if _, taken := personHolder[pk]; !taken {
						personHolder[pk] = hid
						hn.PersonKey = pk
					}
				}
			}
		}
		hn.ValueLKR += h.ValueLKR
		e := &Edge{ID: hid + ">" + cn.ID, Source: hid, Target: cn.ID, Kind: EdgeHolds, Pct: h.Pct, Shares: h.Shares,
			ValueLKR: h.ValueLKR, Rank: h.Rank, AsOf: h.AsOf}
		g.addEdge(e)
	}
	seen := map[string]bool{}
	for _, s := range in.Seats {
		pk := PersonKey(s.Name)
		if pk == "" {
			continue
		}
		cn := company(s.Symbol)
		pid, ok := personHolder[pk]
		if !ok {
			pid = DirectorID(pk)
			if g.nodes[pid] == nil {
				g.nodes[pid] = &Node{ID: pid, Kind: KindDirector, Label: s.Name, PersonKey: pk}
			}
		} else {
			g.nodes[pid].IsDirector = true
		}
		eid := pid + "~" + cn.ID
		if seen[eid] {
			// Keep the board-list role over a dealing notice.
			if s.Source == "board" {
				for _, e := range g.adj[pid] {
					if e.ID == eid && e.Via != "board" {
						e.Role, e.Via = s.Role, s.Source
					}
				}
			}
			continue
		}
		seen[eid] = true
		g.addEdge(&Edge{ID: eid, Source: pid, Target: cn.ID, Kind: EdgeDirector, Role: s.Role, Via: s.Source})
	}
	for id, n := range g.nodes {
		n.Degree = len(g.adj[id])
		for _, e := range g.adj[id] {
			switch {
			case n.Kind == KindCompany && e.Kind == EdgeHolds:
				n.Holders++
			case n.Kind == KindCompany && e.Kind == EdgeDirector:
				n.Directors++
			default:
				n.Companies++
			}
		}
	}
	return g
}

func (g *Graph) addEdge(e *Edge) {
	g.adj[e.Source] = append(g.adj[e.Source], e)
	g.adj[e.Target] = append(g.adj[e.Target], e)
}

// Node returns a node by id.
func (g *Graph) Node(id string) (*Node, bool) {
	n, ok := g.nodes[id]
	return n, ok
}

// Stats counts the graph.
func (g *Graph) Stats() map[string]int {
	out := map[string]int{"companies": 0, "holders": 0, "directors": 0, "edges": 0, "holderDirectors": 0}
	edges := 0
	for _, n := range g.nodes {
		switch n.Kind {
		case KindCompany:
			out["companies"]++
		case KindHolder:
			out["holders"]++
			if n.IsDirector {
				out["holderDirectors"]++
			}
		case KindDirector:
			out["directors"]++
		}
		edges += len(g.adj[n.ID])
	}
	out["edges"] = edges / 2
	return out
}

func other(e *Edge, id string) string {
	if e.Source == id {
		return e.Target
	}
	return e.Source
}

// Options control pruning.
type Options struct {
	Depth      int      // 1..3 hops from the focus
	MaxNodes   int      // hard cap on nodes returned
	PerNode    int      // neighbours expanded per node at the first hop (halved at each further hop)
	MinPct     float64  // holding edges below this stake are dropped
	Categories []string // holder categories to keep (empty = all)
	Directors  bool     // include board seats
	Holders    bool     // include holding edges
}

func (o *Options) normalise() {
	if o.Depth < 1 {
		o.Depth = 1
	}
	if o.Depth > 3 {
		o.Depth = 3
	}
	if o.MaxNodes <= 0 {
		o.MaxNodes = 150
	}
	if o.MaxNodes > 500 {
		o.MaxNodes = 500
	}
	if o.PerNode <= 0 {
		o.PerNode = 25
	}
	if o.PerNode > 100 {
		o.PerNode = 100
	}
	if !o.Directors && !o.Holders {
		o.Directors, o.Holders = true, true
	}
}

// View is a pruned subgraph.
type View struct {
	Focus     string  `json:"focus,omitempty"`
	Nodes     []*Node `json:"nodes"`
	Edges     []*Edge `json:"edges"`
	Truncated bool    `json:"truncated"`
	Pruned    int     `json:"pruned"` // neighbour links left out by the per-node and total caps
}

func (g *Graph) keep(e *Edge, o Options) bool {
	switch e.Kind {
	case EdgeHolds:
		if !o.Holders || e.Pct < o.MinPct {
			return false
		}
		if len(o.Categories) > 0 {
			h := g.nodes[e.Source]
			ok := false
			for _, c := range o.Categories {
				if h.Category == c {
					ok = true
				}
			}
			// A holder that is also a director stays reachable through its seats.
			return ok
		}
		return true
	case EdgeDirector:
		return o.Directors
	}
	return false
}

func weight(e *Edge) float64 {
	if e.Kind == EdgeDirector {
		return 1e18 // board seats first: there are few per company
	}
	if e.ValueLKR > 0 {
		return e.ValueLKR
	}
	return e.Pct
}

// Expand returns the pruned neighbourhood of the seed nodes.
func (g *Graph) Expand(seeds []string, o Options) View {
	o.normalise()
	depth := map[string]int{}
	var order []string
	v := View{}
	for _, s := range seeds {
		if _, ok := g.nodes[s]; ok {
			if _, dup := depth[s]; !dup {
				depth[s] = 0
				order = append(order, s)
			}
		}
	}
	frontier := append([]string{}, order...)
	for d := 0; d < o.Depth && len(frontier) > 0; d++ {
		per := o.PerNode >> d
		if per < 1 {
			per = 1
		}
		var next []string
		for _, id := range frontier {
			var es []*Edge
			for _, e := range g.adj[id] {
				if g.keep(e, o) {
					es = append(es, e)
				}
			}
			sort.Slice(es, func(i, j int) bool {
				if wi, wj := weight(es[i]), weight(es[j]); wi != wj {
					return wi > wj
				}
				return es[i].ID < es[j].ID
			})
			taken := 0
			for _, e := range es {
				nb := other(e, id)
				if _, ok := depth[nb]; ok {
					continue
				}
				if taken >= per || len(order) >= o.MaxNodes {
					v.Pruned++
					if len(order) >= o.MaxNodes {
						v.Truncated = true
					}
					continue
				}
				depth[nb] = d + 1
				order = append(order, nb)
				next = append(next, nb)
				taken++
			}
		}
		frontier = next
	}
	in := map[string]bool{}
	for _, id := range order {
		in[id] = true
	}
	edgeSeen := map[string]bool{}
	visible := map[string]int{}
	for _, id := range order {
		for _, e := range g.adj[id] {
			if edgeSeen[e.ID] || !in[e.Source] || !in[e.Target] || !g.keep(e, o) {
				continue
			}
			edgeSeen[e.ID] = true
			v.Edges = append(v.Edges, e)
			visible[e.Source]++
			visible[e.Target]++
		}
	}
	for _, id := range order {
		n := *g.nodes[id]
		n.Depth = depth[id]
		n.Hidden = n.Degree - visible[id]
		if n.Hidden < 0 {
			n.Hidden = 0
		}
		v.Nodes = append(v.Nodes, &n)
	}
	if v.Nodes == nil {
		v.Nodes = []*Node{}
	}
	if v.Edges == nil {
		v.Edges = []*Edge{}
	}
	if len(seeds) == 1 {
		v.Focus = seeds[0]
	}
	return v
}

// Hubs returns the ids of the holders and directors linked to the most
// companies (at least two), most connected first.
func (g *Graph) Hubs(limit int, o Options) []string {
	o.normalise()
	type hub struct {
		id string
		n  int
		v  float64
	}
	var hs []hub
	for id, n := range g.nodes {
		if n.Kind == KindCompany {
			continue
		}
		cos := map[string]bool{}
		for _, e := range g.adj[id] {
			if g.keep(e, o) {
				cos[e.Target] = true
			}
		}
		if len(cos) >= 2 {
			hs = append(hs, hub{id, len(cos), n.ValueLKR})
		}
	}
	sort.Slice(hs, func(i, j int) bool {
		if hs[i].n != hs[j].n {
			return hs[i].n > hs[j].n
		}
		if hs[i].v != hs[j].v {
			return hs[i].v > hs[j].v
		}
		return hs[i].id < hs[j].id
	})
	if len(hs) > limit {
		hs = hs[:limit]
	}
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.id
	}
	return out
}

// Related is a node linked to the focus through shared neighbours.
type Related struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	Kind   string   `json:"kind"`
	Shared int      `json:"shared"`
	Via    []string `json:"via"` // labels of the shared neighbours (up to 8)
}

// RelatedTo lists nodes of the same kind that share neighbours with the focus:
// companies with shared holders or directors, or holders and directors with
// shared companies (co-investors and board interlocks).
func (g *Graph) RelatedTo(id string, o Options, limit int) []Related {
	o.normalise()
	if _, ok := g.nodes[id]; !ok {
		return []Related{}
	}
	shared := map[string][]string{}
	for _, e := range g.adj[id] {
		if !g.keep(e, o) {
			continue
		}
		mid := other(e, id)
		for _, e2 := range g.adj[mid] {
			if !g.keep(e2, o) {
				continue
			}
			x := other(e2, mid)
			if x == id {
				continue
			}
			if (g.nodes[x].Kind == KindCompany) != (g.nodes[id].Kind == KindCompany) {
				continue
			}
			shared[x] = append(shared[x], g.nodes[mid].Label)
		}
	}
	out := make([]Related, 0, len(shared))
	for x, via := range shared {
		sort.Strings(via)
		uniq := via[:0]
		for i, s := range via {
			if i == 0 || s != via[i-1] {
				uniq = append(uniq, s)
			}
		}
		r := Related{ID: x, Label: g.nodes[x].Label, Kind: g.nodes[x].Kind, Shared: len(uniq), Via: uniq}
		if len(r.Via) > 8 {
			r.Via = r.Via[:8]
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Shared != out[j].Shared {
			return out[i].Shared > out[j].Shared
		}
		return out[i].Label < out[j].Label
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Interlock is a person on two or more boards.
type Interlock struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	PersonKey  string   `json:"personKey"`
	Companies  []string `json:"companies"`
	IsHolder   bool     `json:"isHolder"`
	HolderName string   `json:"holderName,omitempty"`
}

// Interlocks lists people with board seats at two or more companies.
func (g *Graph) Interlocks() []Interlock {
	var out []Interlock
	for id, n := range g.nodes {
		if n.Kind == KindCompany {
			continue
		}
		var cos []string
		for _, e := range g.adj[id] {
			if e.Kind == EdgeDirector {
				cos = append(cos, g.nodes[e.Target].Symbol)
			}
		}
		if len(cos) < 2 {
			continue
		}
		sort.Strings(cos)
		il := Interlock{ID: id, Name: n.Label, PersonKey: n.PersonKey, Companies: cos, IsHolder: n.Kind == KindHolder}
		if il.IsHolder {
			il.HolderName = n.Label
		}
		out = append(out, il)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Companies) != len(out[j].Companies) {
			return len(out[i].Companies) > len(out[j].Companies)
		}
		return out[i].Name < out[j].Name
	})
	if out == nil {
		out = []Interlock{}
	}
	return out
}

// Search finds nodes by symbol, company name, holder or director name.
func (g *Graph) Search(q string, limit int) []*Node {
	q = strings.TrimSpace(q)
	if q == "" {
		return []*Node{}
	}
	lq := strings.ToLower(q)
	pk := PersonKey(q)
	type hit struct {
		n *Node
		s float64
	}
	var hits []hit
	for _, n := range g.nodes {
		s := 0.0
		switch n.Kind {
		case KindCompany:
			short := strings.ToLower(n.Label)
			switch {
			case short == lq || strings.ToLower(n.Symbol) == lq:
				s = 2
			case strings.HasPrefix(short, lq):
				s = 1.5
			case strings.Contains(strings.ToLower(n.Name), lq):
				s = 1.2
			}
		default:
			if pk != "" && n.PersonKey == pk {
				s = 1.9
			} else if strings.Contains(strings.ToLower(n.Label), lq) {
				s = 1.1
			} else if len(lq) >= 4 {
				if ms := holders.MatchScore(q, strings.TrimPrefix(n.ID, "h:"), n.Label); ms >= 0.8 {
					s = ms
				}
			}
		}
		if s > 0 {
			hits = append(hits, hit{n, s + float64(n.Degree)/1e6})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].s != hits[j].s {
			return hits[i].s > hits[j].s
		}
		return hits[i].n.ID < hits[j].n.ID
	})
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]*Node, len(hits))
	for i, h := range hits {
		c := *h.n
		out[i] = &c
	}
	return out
}
