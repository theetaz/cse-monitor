package screener

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestMostActiveKeepsTopByTurnover(t *testing.T) {
	// Outside market hours every line in the trade summary traded in the last session.
	var rows []Row
	for i := 0; i < 288; i++ {
		rows = append(rows, Row{Symbol: fmt.Sprintf("S%03d.N0000", i), Turnover: float64(1000 + i)})
	}
	res := Query(rows, Spec{Preset: "active"}, Context{})
	if len(res.Rows) != MostActiveTop || res.Rows[0].Symbol != "S287.N0000" || res.Rows[MostActiveTop-1].Turnover != float64(1000+288-MostActiveTop) {
		t.Fatalf("%d rows, first %s", len(res.Rows), res.Rows[0].Symbol)
	}
	for _, info := range PresetCatalog(rows, Context{}) {
		if info.ID == "active" && (info.Count == nil || *info.Count != MostActiveTop) {
			t.Fatalf("catalog count %v", info.Count)
		}
	}
}

func TestRecentFinancialsWidensOutsideSeason(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	var rows []Row
	for i := 0; i < 40; i++ {
		rows = append(rows, Row{Symbol: fmt.Sprintf("S%02d.N0000", i), LastFinancial: "2026-11-13"})
	}
	rows = append(rows, Row{Symbol: "LATE.N0000", LastFinancial: "2026-11-25"}, Row{Symbol: "OLD.N0000", LastFinancial: "2026-08-14"})
	since := RecentFinancialsSince(rows, now)
	if since != "2026-10-21" {
		t.Fatalf("since %s", since)
	}
	ctx := Context{Now: now, FinancialsSince: since}
	res := Query(rows, Spec{Preset: "financials"}, ctx)
	if len(res.Rows) != 41 || res.Rows[0].Symbol != "LATE.N0000" {
		t.Fatalf("%d rows", len(res.Rows))
	}
	if !strings.Contains(res.Preset.Description, "since 2026-10-21") {
		t.Fatalf("description %q", res.Preset.Description)
	}
	// In season the 14-day window stands.
	if s := RecentFinancialsSince(rows, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)); s != "2026-11-06" {
		t.Fatalf("in-season since %s", s)
	}
}
