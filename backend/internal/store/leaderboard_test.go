package store

import (
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

func snap(asOf string, rows ...holders.SnapshotRow) holders.Snapshot {
	return holders.Snapshot{AsOf: asOf, Rows: rows}
}

func TestLeaderboardQoQHandWorked(t *testing.T) {
	x := func(sh int64) holders.SnapshotRow {
		return holders.SnapshotRow{Rank: 1, Name: "X Holdings Ltd", Key: "x", Shares: sh}
	}
	other := holders.SnapshotRow{Rank: 1, Name: "Other", Key: "other", Shares: 1}
	snaps := map[string][]holders.Snapshot{
		"A.N0000": {snap("2026-09-30", x(1000)), snap("2026-06-30", x(800))},
		"B.N0000": {snap("2026-09-30", x(500))},
		"C.N0000": {snap("2026-09-30", other), snap("2026-06-30", x(300))},
		// The newest D table is unverified, so the verified older one is current
		// and has no previous table.
		"D.N0000": {snap("2026-10-31", x(9)), snap("2026-06-30", x(100))},
	}
	status := map[string]map[string]string{
		"A.N0000": {"2026-09-30": "ok", "2026-06-30": "ok"},
		"B.N0000": {"2026-09-30": "ok"},
		"C.N0000": {"2026-09-30": "ok", "2026-06-30": "ok"},
		"D.N0000": {"2026-10-31": "unverified", "2026-06-30": "ok"},
	}
	idx := buildHolderIndex(snaps, status)
	var e *holderIndexEntry
	for i := range idx {
		if idx[i].Key == "x" {
			e = &idx[i]
		}
	}
	if e == nil {
		t.Fatal("holder x not indexed")
	}
	prev := prevSnapshotAsOf(snaps, status)
	if prev["A.N0000"] != "2026-06-30" || prev["B.N0000"] != "" || prev["D.N0000"] != "" {
		t.Fatalf("prev as-of %v", prev)
	}
	cur := map[string]string{"A.N0000": "2026-09-30", "B.N0000": "2026-09-30", "C.N0000": "2026-09-30", "D.N0000": "2026-06-30"}
	stocks := map[string]cse.StockQuote{
		"A.N0000": {Price: 10}, "B.N0000": {Price: 5}, "C.N0000": {Price: 20}, "D.N0000": {Price: 1},
	}
	le, ok := leaderboardEntry(e, prev, cur, stocks)
	if !ok {
		t.Fatal("no entry")
	}
	// Current: A 1000 x 10 + B 500 x 5 + D 100 x 1 = 12,600 over three companies.
	if le.TotalWealthLKR != 12600 || le.CompanyCount != 3 {
		t.Fatalf("value %v companies %d", le.TotalWealthLKR, le.CompanyCount)
	}
	// QoQ over continuing positions: A +200 x 10 = +2,000 on 800 x 10 = 8,000
	// => +25%. C's exit (300 x 20 = 6,000) is reported apart.
	if le.QoQChangeLKR == nil || *le.QoQChangeLKR != 2000 || le.QoQChangePct == nil || *le.QoQChangePct != 25 {
		t.Fatalf("qoq %v %v", le.QoQChangeLKR, le.QoQChangePct)
	}
	if le.ExitedLKR != 6000 || le.EnteredLKR != 0 {
		t.Fatalf("exit value %v entry value %v", le.ExitedLKR, le.EnteredLKR)
	}
	if le.QoQCompared != 1 || le.Exited != 1 || le.Increased != 1 || le.Entered != 0 {
		t.Fatalf("counts %+v", le)
	}

	all := []LeaderboardEntry{le, {InvestorSummary: InvestorSummary{Key: "y", TotalWealthLKR: 99999, CompanyCount: 1}}}
	sortLeaderboard(all, "qoq")
	if all[0].Key != "x" {
		t.Fatal("qoq sort should put a known change before a holder without one")
	}
	sortLeaderboard(all, "value")
	if all[0].Key != "y" {
		t.Fatal("value sort")
	}
}
