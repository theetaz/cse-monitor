package refdata

import (
	"context"
	"strings"
	"testing"
	"time"
)

// CDB sub-divided its voting and non-voting shares 1:10 (notice 35877, 24 Feb 2026). The LKR 7.50
// interim (XD 8 Jan 2026) predates it; the LKR 1.00 final (XD 1 Jul 2026) follows it. The sync must
// fetch the split notice with the dividends and restate the old dividend per current share, so the
// trailing DPS is 0.75 + 1.00, not 8.50 (which gave a 26% yield).
func TestSyncDividendsRestatesPreSplitDPS(t *testing.T) {
	svc, _ := fixtureService(t)
	ctx := context.Background()
	rep, err := svc.SyncDividendsWithOptions(ctx, []string{"CDB"}, DividendSyncOptions{Since: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	// Two dividends and one split parsed; the "(DATES)" follow-up notice is not a split notice.
	if rep.Parsed != 3 || len(rep.FailedCompanies) != 0 {
		t.Fatalf("report %+v", rep)
	}
	m, ok := svc.DividendMetrics("CDB.N0000")
	if !ok || m.DPSTTM != 1.75 || m.EventsTTM != 2 || m.Partial {
		t.Fatalf("CDB.N0000 metrics %+v (ok=%v)", m, ok)
	}
	if !strings.Contains(m.Basis, "divided by 10") {
		t.Fatalf("basis %q", m.Basis)
	}
	// The split is not a dividend event in the history.
	h, err := svc.DividendHistory(ctx, "CDB.N0000")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range h {
		if e.Kind == "split" {
			t.Fatalf("split in history: %+v", e)
		}
	}
}
