package portfolio

import (
	"math"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func f(v float64) *float64 { return &v }

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.6f, want %.6f", name, got, want)
	}
}

// Hand-worked ledger:
//
//	2025-01-10 BUY 1000 @ 20.00 fees 224.00  -> cost 20,224.00
//	2025-03-05 BUY  500 @ 26.00 fees 145.60  -> cost 33,369.60, 1,500 sh, avg 22.2464
//	2025-05-02 SELL 600 @ 30.00 fees 201.60  -> proceeds 17,798.40, cost out 13,347.84, realised 4,450.56
//	2025-06-10 cash dividend LKR 2.50 on 900 sh (the BUY that day is ex) -> gross 2,250, WHT 15% 337.50, net 1,912.50
//	2025-06-10 BUY 100 @ 25.00 fees 28.00   -> 1,000 sh, cost 22,549.76
//	2025-07-01 split 1:2                    -> 2,000 sh, cost unchanged
//	2025-08-01 scrip 1 per 30 held @ 15.00  -> floor(2000/30) = 66 sh worth 990.00 -> 2,066 sh, cost 23,539.76
func handLedger() ([]Trade, []Action) {
	trades := []Trade{
		{ID: 1, Date: "2025-01-10", Symbol: "ABC.N0000", Side: SideBuy, Shares: 1000, Price: 20, Fees: 224},
		{ID: 2, Date: "2025-03-05", Symbol: "ABC.N0000", Side: SideBuy, Shares: 500, Price: 26, Fees: 145.6},
		{ID: 3, Date: "2025-05-02", Symbol: "ABC.N0000", Side: SideSell, Shares: 600, Price: 30, Fees: 201.6},
		{ID: 4, Date: "2025-06-10", Symbol: "ABC.N0000", Side: SideBuy, Shares: 100, Price: 25, Fees: 28},
	}
	actions := []Action{
		{ID: 11, Symbol: "ABC.N0000", Kind: KindCashDividend, ExDate: "2025-06-10", PayDate: "2025-06-25", DPS: f(2.5), Status: StatusApplied},
		{ID: 12, Symbol: "ABC.N0000", Kind: KindSplit, ExDate: "2025-07-01", Factor: f(2), Status: StatusApplied},
		{ID: 13, Symbol: "ABC.N0000", Kind: KindScripDividend, ExDate: "2025-08-01", RatioHeld: f(30), Price: f(15), Status: StatusApplied},
	}
	return trades, actions
}

func TestReplayHandWorked(t *testing.T) {
	trades, actions := handLedger()
	res := Replay(trades, actions, "2025-12-31", DefaultWHTPct)
	p := res.Positions["ABC.N0000"]
	if p == nil {
		t.Fatal("no position")
	}
	near(t, "shares", p.Shares, 2066, 1e-9)
	near(t, "cost", p.Cost, 23539.76, 1e-6)
	near(t, "realised", p.Realised, 4450.56, 1e-6)
	near(t, "dividends", p.Dividends, 1912.5, 1e-6)
	near(t, "wht", p.WHT, 337.5, 1e-6)
	near(t, "scrip", p.ScripValue, 990, 1e-6)
	near(t, "invested", p.Invested, 20224+13145.6+2528, 1e-6)

	var div Entry
	for _, e := range res.Entries {
		if e.ActionID == 11 {
			div = e
		}
	}
	near(t, "dividend entitlement", div.Before, 900, 1e-9)
	if div.Pending {
		t.Error("dividend paid before as-of should not be pending")
	}
}

func TestReplayPendingDividendAndReversal(t *testing.T) {
	trades, actions := handLedger()
	res := Replay(trades, actions, "2025-06-20", DefaultWHTPct)
	p := res.Positions["ABC.N0000"]
	near(t, "pending", p.DividendsPending, 1912.5, 1e-6)
	near(t, "paid", p.Dividends, 0, 1e-9)

	actions[1].Status = StatusReversed // split reversed
	actions[0].WHTPct = f(0)           // exempt dividend
	res = Replay(trades, actions, "2025-12-31", DefaultWHTPct)
	p = res.Positions["ABC.N0000"]
	near(t, "shares without split", p.Shares, 1000+33, 1e-9) // scrip floor(1000/30)=33
	near(t, "dividend at 0% WHT", p.Dividends, 2250, 1e-6)
}

func TestReplayOversellIsClamped(t *testing.T) {
	trades := []Trade{
		{ID: 1, Date: "2025-01-01", Symbol: "X.N0000", Side: SideBuy, Shares: 100, Price: 10},
		{ID: 2, Date: "2025-01-02", Symbol: "X.N0000", Side: SideSell, Shares: 150, Price: 12, Fees: 15},
	}
	res := Replay(trades, nil, "", 15)
	p := res.Positions["X.N0000"]
	near(t, "shares", p.Shares, 0, 1e-9)
	near(t, "realised", p.Realised, 100*12-10-1000, 1e-6) // fees pro-rated to 100/150
	if len(res.Warnings) != 1 {
		t.Errorf("warnings = %v", res.Warnings)
	}
}

func TestRightsAndBonus(t *testing.T) {
	trades := []Trade{{ID: 1, Date: "2025-01-01", Symbol: "R.N0000", Side: SideBuy, Shares: 1000, Price: 10}}
	actions := []Action{
		{ID: 1, Symbol: "R.N0000", Kind: KindBonus, ExDate: "2025-02-01", Factor: f(1.1), Status: StatusApplied},               // 1 for 10
		{ID: 2, Symbol: "R.N0000", Kind: KindRights, ExDate: "2025-03-01", Factor: f(0.2), Price: f(8), Status: StatusApplied}, // 1 for 5
	}
	res := Replay(trades, actions, "", 15)
	p := res.Positions["R.N0000"]
	near(t, "shares", p.Shares, 1100+220, 1e-9)
	near(t, "cost", p.Cost, 10000+220*8, 1e-6)
}

func TestNewEntitledActions(t *testing.T) {
	trades := []Trade{{ID: 1, Date: "2025-01-15", Symbol: "JKH.N0000", Side: SideBuy, Shares: 100, Price: 20}}
	events := []cse.DividendEvent{
		{CompanyCode: "JKH", EventKey: "e1", Kind: "cash", XDDate: "2024-12-01", VotingDPS: f(1)},                            // before holding
		{CompanyCode: "JKH", EventKey: "e2", Kind: "cash", XDDate: "2025-02-01", PaymentDate: "2025-02-20", VotingDPS: f(1)}, // entitled
		{CompanyCode: "JKH", EventKey: "e3", Kind: "cash", XDDate: "2099-01-01", VotingDPS: f(1)},                            // upcoming
		{CompanyCode: "JKH", EventKey: "e4", Kind: "scrip", XDDate: "2025-03-01", VotingDPS: f(2), ScripVotingPrice: f(40)},  // ratio 20
		{CompanyCode: "JKH", EventKey: "e5", Kind: "cash", XDDate: "2025-04-01", NonVotingDPS: f(1)},                         // non-voting only
	}
	cands := DividendActions("JKH.N0000", events, "2025-12-31")
	if len(cands) != 3 {
		t.Fatalf("candidates = %d, want 3 (e1, e2, e4)", len(cands))
	}
	if r := cands[2].RatioHeld; r == nil || *r != 20 {
		t.Errorf("scrip ratio from price/DPS = %v, want 20", r)
	}
	got := NewEntitledActions(trades, nil, cands)
	if len(got) != 2 || got[0].SourceKey != "div:JKH:e2:N" || got[1].Kind != KindScripDividend {
		t.Fatalf("entitled = %+v", got)
	}
	// A reversed action with the same key is never re-applied.
	existing := []Action{{ID: 9, Symbol: "JKH.N0000", Kind: KindCashDividend, ExDate: "2025-02-01", DPS: f(1), Status: StatusReversed, SourceKey: "div:JKH:e2:N"}}
	got = NewEntitledActions(trades, existing, cands)
	if len(got) != 1 || got[0].Kind != KindScripDividend {
		t.Fatalf("after reversal = %+v", got)
	}
}

func TestSplitActionsDates(t *testing.T) {
	splits := []cse.ShareSplit{
		{AnnouncementID: 1, AnnouncedOn: "2026-02-12", VotingFactor: 3, Proportion: "1:3"},
		{AnnouncementID: 2, AnnouncedOn: "2025-01-01", EffectiveOn: "2025-02-01", VotingFactor: 2},
	}
	// JINS-like series: announced 12 Feb, traded on the new basis from 9 Apr.
	bars := []Bar{{"2026-02-11", 135.75}, {"2026-02-13", 148.5}, {"2026-03-03", 133.5}, {"2026-04-08", 127.75}, {"2026-04-09", 46.3}, {"2026-04-10", 45}}
	acts := SplitActions("JINS.N0000", splits, "2026-12-31", bars)
	if len(acts) != 2 || acts[0].ExDate != "2026-04-09" || acts[1].ExDate != "2025-02-01" {
		t.Fatalf("split actions = %+v", acts)
	}
	// Announced but not yet effective: closes exist, no break yet.
	if acts := SplitActions("JINS.N0000", splits[:1], "2026-12-31", bars[:4]); len(acts) != 0 {
		t.Fatalf("pending split applied: %+v", acts)
	}
	// No closes stored at all: announcement date, flagged in the note.
	acts = SplitActions("JINS.N0000", splits[:1], "2026-12-31", nil)
	if len(acts) != 1 || acts[0].ExDate != "2026-02-12" || !strings.Contains(acts[0].Note, "announcement date used") {
		t.Fatalf("fallback = %+v", acts)
	}
}

func TestValuateMissingPrice(t *testing.T) {
	trades, actions := handLedger()
	res := Replay(trades, actions, "2025-12-31", DefaultWHTPct)
	s := Valuate(res, func(string) Quote { return Quote{} })
	if s.Totals.MissingPrices != 1 || !s.Holdings[0].PriceMissing || s.Holdings[0].Price != nil {
		t.Fatalf("missing price not flagged: %+v", s.Holdings[0])
	}
	s = Valuate(res, func(string) Quote { return Quote{OK: true, Price: 12, Change: 0.5, Sector: "Banks"} })
	h := s.Holdings[0]
	near(t, "market value", h.MarketValue, 2066*12, 1e-6)
	near(t, "unrealised", h.Unrealised, 24792-23539.76, 1e-6)
	near(t, "total return", s.Totals.TotalReturn, (24792-23539.76)+4450.56+1912.5, 1e-6)
	byStock, bySector := Allocation(s.Holdings)
	if len(byStock) != 1 || bySector[0].Key != "Banks" || bySector[0].Weight != 100 {
		t.Fatalf("allocation = %+v %+v", byStock, bySector)
	}
}
