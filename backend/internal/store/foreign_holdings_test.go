package store

import (
	"math"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
)

func TestApplyDailyForeign(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	est := 35.97
	lines := map[string]*CapitalLine{
		"JKH.N0000": {Symbol: "JKH.N0000", ForeignPct: &est, ForeignAsOf: "2026-09-30", ForeignSource: ForeignSourceTop20,
			ForeignHolders: []string{"HWIC"}, Top20AsOf: "2026-09-30"},
		"OLD.N0000": {Symbol: "OLD.N0000", ForeignPct: &est, ForeignAsOf: "2026-09-30", ForeignSource: ForeignSourceTop20, Top20AsOf: "2026-09-30"},
	}
	series := []foreign.Holding{
		{Symbol: "JKH.N0000", TradeDate: "2026-12-03", ForeignShares: 7330000000, ListedShares: 17742162059, Close: 18.4, Quality: foreign.QualityOK},
		{Symbol: "JKH.N0000", TradeDate: "2026-12-04", ForeignShares: 7330425135, ListedShares: 17742162059, Close: 18.6, Quality: foreign.QualityOK},
	}
	dates := []string{"2026-12-04", "2026-12-03"}
	daily := map[string]foreign.Summary{
		"JKH.N0000":  foreign.Summarize("JKH.N0000", series, dates),
		"COMB.X0000": foreign.Summarize("COMB.X0000", []foreign.Holding{{Symbol: "COMB.X0000", TradeDate: "2026-12-04", ForeignShares: 3612253, ListedShares: 97325945, Close: 189, Quality: foreign.QualityOK}}, dates),
		"OLD.N0000":  foreign.Summarize("OLD.N0000", []foreign.Holding{{Symbol: "OLD.N0000", TradeDate: "2026-11-01", ForeignShares: 1, ListedShares: 10, Quality: foreign.QualityOK}}, dates),
	}
	applyDailyForeign(lines, daily, now)

	jkh := lines["JKH.N0000"]
	if jkh.ForeignSource != ForeignSourceDaily || jkh.ForeignAsOf != "2026-12-04" || jkh.ForeignPct == nil || *jkh.ForeignPct != 41.32 {
		t.Fatalf("JKH line %+v", jkh)
	}
	if jkh.Top20ForeignPct == nil || *jkh.Top20ForeignPct != 35.97 || jkh.Top20ForeignAsOf != "2026-09-30" || jkh.ForeignHolders != nil {
		t.Fatalf("top-20 estimate not kept beside the daily figure: %+v", jkh)
	}
	if jkh.ForeignNet1D == nil || *jkh.ForeignNet1D.Shares != 425135 {
		t.Fatalf("1d flow %+v", jkh.ForeignNet1D)
	}
	if lines["OLD.N0000"].ForeignSource != ForeignSourceTop20 {
		t.Fatal("a stale daily figure must not replace the estimate")
	}
	x := lines["COMB.X0000"]
	if x == nil || x.ForeignSource != ForeignSourceDaily || x.Reason == "" {
		t.Fatalf("daily-only line %+v", x)
	}

	q := cse.StockQuote{Symbol: "JKH.N0000", Price: 18.7}
	applyDailyToQuote(&q, jkh)
	if q.ForeignSource != ForeignSourceDaily || q.ForeignShares == nil || *q.ForeignShares != 7330425135 ||
		q.ForeignValueLKR == nil || math.Abs(*q.ForeignValueLKR-137078950024.5) > 1 || q.NetForeign1DShares == nil || *q.NetForeign1DShares != 425135 {
		t.Fatalf("quote %+v", q)
	}
}
