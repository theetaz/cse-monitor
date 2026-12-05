package store

import (
	"errors"
	"testing"
	"time"
)

func TestNormNameMatchesSectorIndexNames(t *testing.T) {
	cases := [][2]string{
		{"Real Estate Management & Development", "Real Estate Management&Development"},
		{"Food, Beverage & Tobacco", "Food Beverage and Tobacco"},
		{"Banks", "BANKS"},
	}
	for _, c := range cases {
		if normName(c[0]) != normName(c[1]) {
			t.Fatalf("%q and %q should match (%q vs %q)", c[0], c[1], normName(c[0]), normName(c[1]))
		}
	}
	if normName("Banks") == normName("Insurance") {
		t.Fatal("different sectors matched")
	}
}

func TestSessionsPerYear(t *testing.T) {
	var dates []string
	d := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 400; i++ {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			dates = append(dates, d.Format("2006-01-02"))
		}
		d = d.AddDate(0, 0, 1)
	}
	// 2025-02-04 .. 2026-02-04 (exclusive start): 261 weekdays.
	if got := sessionsPerYear(dates); got < 260 || got > 262 {
		t.Fatalf("sessions per year = %v", got)
	}
	if got := sessionsPerYear(dates[:100]); got != 242 {
		t.Fatalf("short history should use the default, got %v", got)
	}
}

func TestNormalizeUniverse(t *testing.T) {
	u := ScanUniverse{}
	if err := NormalizeUniverse(&u); err != nil || u.Scope != "all" {
		t.Fatalf("empty scope = %+v %v", u, err)
	}
	u = ScanUniverse{Scope: "symbols", Symbols: []string{" jkh.n0000", "JKH.N0000", "", "com.n0000"}}
	if err := NormalizeUniverse(&u); err != nil || len(u.Symbols) != 2 || u.Symbols[0] != "JKH.N0000" {
		t.Fatalf("symbols = %+v %v", u, err)
	}
	for _, bad := range []ScanUniverse{{Scope: "sector"}, {Scope: "watchlist"}, {Scope: "symbols"}, {Scope: "galaxy"}} {
		if err := NormalizeUniverse(&bad); !errors.Is(err, ErrBadQuantInput) {
			t.Fatalf("%+v should be rejected, got %v", bad, err)
		}
	}
}

func TestParseWorkflowGraphRejectsBadGraphs(t *testing.T) {
	if _, err := ParseWorkflowGraph([]byte(`{`)); !errors.Is(err, ErrBadQuantInput) {
		t.Fatalf("bad JSON err = %v", err)
	}
	if _, err := ParseWorkflowGraph([]byte(`{"version":2,"nodes":[],"edges":[]}`)); !errors.Is(err, ErrBadQuantInput) {
		t.Fatalf("empty graph err = %v", err)
	}
	legacy := []byte(`{"version":1,"params":{"minTurnoverM":5,"minMarketCapB":1,"minPct":"","maxPct":"","maxRsi":"70","minDy":""}}`)
	g, err := ParseWorkflowGraph(legacy)
	if err != nil || len(g.Nodes) == 0 {
		t.Fatalf("legacy graph = %+v %v", g, err)
	}
}
