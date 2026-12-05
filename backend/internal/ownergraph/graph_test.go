package ownergraph

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

func sample() *Graph {
	return Build(Input{
		Companies: map[string]Company{
			"AAA.N0000": {Symbol: "AAA.N0000", Name: "Alpha PLC", Sector: "Banks"},
			"BBB.N0000": {Symbol: "BBB.N0000", Name: "Beta PLC"},
			"CCC.N0000": {Symbol: "CCC.N0000", Name: "Gamma PLC"},
		},
		Holdings: []Holding{
			{HolderKey: "epf", Holder: "Employees Provident Fund", Category: holders.CatGovernment, Symbol: "AAA.N0000", Pct: 9, ValueLKR: 900},
			{HolderKey: "epf", Holder: "Employees Provident Fund", Category: holders.CatGovernment, Symbol: "BBB.N0000", Pct: 4, ValueLKR: 400},
			{HolderKey: "epf", Holder: "Employees Provident Fund", Category: holders.CatGovernment, Symbol: "CCC.N0000", Pct: 1, ValueLKR: 100},
			{HolderKey: "sc ganegoda", Holder: "Mr. S.C. Ganegoda", Category: holders.CatIndividual, Symbol: "AAA.N0000", Pct: 2, ValueLKR: 200},
		},
		Seats: []Seat{
			{Symbol: "AAA.N0000", Name: "S.C. Ganegoda", Role: "Executive Director", Source: "board"},
			{Symbol: "BBB.N0000", Name: "S.C. Ganegoda", Role: "Non-Executive Director", Source: "board"},
			{Symbol: "BBB.N0000", Name: "P.Y.S. Perera", Source: "dealing"},
			{Symbol: "BBB.N0000", Name: "P.Y.S. Perera", Role: "Senior Independent Director", Source: "board"},
			{Symbol: "CCC.N0000", Name: "Mr. P Y S Perera", Source: "dealing"},
			{Symbol: "CCC.N0000", Name: "Hayleys PLC", Source: "dealing"}, // not a person: ignored
		},
	})
}

func TestBuildMergesDirectorIntoHolder(t *testing.T) {
	g := sample()
	st := g.Stats()
	if st["companies"] != 3 || st["holders"] != 2 || st["directors"] != 1 || st["holderDirectors"] != 1 || st["edges"] != 8 {
		t.Fatalf("stats %v", st)
	}
	n, ok := g.Node(HolderID("sc ganegoda"))
	if !ok || !n.IsDirector || n.Companies != 3 || n.Degree != 3 {
		t.Fatalf("ganegoda %+v", n)
	}
	p, _ := g.Node(DirectorID("pys perera"))
	for _, e := range g.adj[p.ID] {
		if e.Target == CompanyID("BBB.N0000") && (e.Via != "board" || e.Role != "Senior Independent Director") {
			t.Fatalf("board role should win over dealing: %+v", e)
		}
	}
	ils := g.Interlocks()
	if len(ils) != 2 || ils[0].Name != "P.Y.S. Perera" && ils[0].Name != "Mr. S.C. Ganegoda" {
		t.Fatalf("interlocks %+v", ils)
	}
}

func TestExpandDepthAndPruning(t *testing.T) {
	g := sample()
	v := g.Expand([]string{CompanyID("AAA.N0000")}, Options{Depth: 1})
	if len(v.Nodes) != 3 || v.Nodes[0].ID != CompanyID("AAA.N0000") || v.Nodes[0].Depth != 0 {
		t.Fatalf("depth 1: %+v", v.Nodes)
	}
	v = g.Expand([]string{CompanyID("AAA.N0000")}, Options{Depth: 2})
	if len(v.Nodes) != 5 { // + BBB, CCC; Perera is three hops away
		t.Fatalf("depth 2: %d nodes", len(v.Nodes))
	}
	// One neighbour per node: the board seat wins, EPF is pruned.
	v = g.Expand([]string{CompanyID("AAA.N0000")}, Options{Depth: 1, PerNode: 1})
	if len(v.Nodes) != 2 || v.Nodes[1].ID != HolderID("sc ganegoda") || v.Pruned != 1 {
		t.Fatalf("per node: %+v pruned=%d", v.Nodes, v.Pruned)
	}
	if v.Nodes[0].Hidden != 1 {
		t.Fatalf("hidden count %d", v.Nodes[0].Hidden)
	}
	v = g.Expand([]string{HolderID("epf")}, Options{Depth: 1, MaxNodes: 2})
	if len(v.Nodes) != 2 || !v.Truncated {
		t.Fatalf("max nodes: %d truncated=%v", len(v.Nodes), v.Truncated)
	}
	v = g.Expand([]string{HolderID("epf")}, Options{Depth: 1, MinPct: 5, Holders: true})
	if len(v.Nodes) != 2 || len(v.Edges) != 1 {
		t.Fatalf("min pct: %+v", v.Nodes)
	}
	v = g.Expand([]string{CompanyID("AAA.N0000")}, Options{Depth: 1, Categories: []string{holders.CatGovernment}, Holders: true})
	if len(v.Nodes) != 2 {
		t.Fatalf("category filter: %+v", v.Nodes)
	}
}

func TestRelatedAndSearch(t *testing.T) {
	g := sample()
	rel := g.RelatedTo(CompanyID("AAA.N0000"), Options{}, 10)
	if len(rel) != 2 || rel[0].ID != CompanyID("BBB.N0000") || rel[0].Shared != 2 || rel[1].Shared != 1 {
		t.Fatalf("related %+v", rel)
	}
	hits := g.Search("Ganegoda", 5)
	if len(hits) != 1 || hits[0].ID != HolderID("sc ganegoda") {
		t.Fatalf("search %+v", hits)
	}
	if hits := g.Search("aaa", 5); len(hits) == 0 || hits[0].Kind != KindCompany {
		t.Fatalf("symbol search %+v", hits)
	}
	if hubs := g.Hubs(5, Options{}); len(hubs) != 3 || hubs[0] != HolderID("epf") {
		t.Fatalf("hubs %v", hubs)
	}
}
