package api

import (
	"testing"
)

func TestValidTrade(t *testing.T) {
	zero := 0.0
	tr, err := validTrade(tradeBody{Date: "2026-11-03", Symbol: "jkh", Side: "buy", Shares: 100, Price: 20, Fees: &zero}, "2026-12-05")
	if err != nil || tr.Symbol != "JKH.N0000" || tr.Side != "BUY" || tr.Fees != 0 {
		t.Fatalf("validTrade = %+v, %v", tr, err)
	}
	tr, err = validTrade(tradeBody{Symbol: "COMB", Side: "S", Shares: 10, Price: 150}, "2026-12-05")
	if err != nil || tr.Date != "2026-12-05" || tr.Fees != 16.8 {
		t.Fatalf("defaults = %+v, %v", tr, err)
	}
	for _, bad := range []tradeBody{
		{Symbol: "JKH", Side: "BUY", Shares: 1.5, Price: 20},
		{Symbol: "JKH", Side: "HOLD", Shares: 1, Price: 20},
		{Symbol: "JKH", Side: "BUY", Shares: 1, Price: 0},
		{Symbol: "JKH", Side: "BUY", Shares: 1, Price: 20, Date: "2099-01-01"},
		{Symbol: "!!", Side: "BUY", Shares: 1, Price: 20},
	} {
		if _, err := validTrade(bad, "2026-12-05"); err == nil {
			t.Errorf("validTrade(%+v) accepted", bad)
		}
	}
}

func TestManualAction(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	a, err := manualAction("HNB", "bonus", "2026-01-10", "", nil, f(1), f(10), nil, nil, nil, "", "2026-12-05")
	if err != nil || *a.Factor != 1.1 {
		t.Fatalf("bonus = %+v, %v", a, err)
	}
	a, err = manualAction("HNB", "scrip_dividend", "2026-01-10", "", nil, f(1), f(25), f(180), nil, nil, "", "2026-12-05")
	if err != nil || *a.RatioHeld != 25 || *a.Price != 180 {
		t.Fatalf("scrip = %+v, %v", a, err)
	}
	a, err = manualAction("HNB", "rights", "2026-01-10", "", nil, nil, nil, f(150), f(40), nil, "", "2026-12-05")
	if err != nil || *a.Shares != 40 {
		t.Fatalf("rights = %+v, %v", a, err)
	}
	if _, err := manualAction("HNB", "rights", "2026-01-10", "", nil, nil, nil, f(150), f(40.5), nil, "", "2026-12-05"); err == nil {
		t.Error("fractional rights accepted")
	}
	if _, err := manualAction("HNB", "cash_dividend", "2026-01-10", "2026-01-01", f(2), nil, nil, nil, nil, nil, "", "2026-12-05"); err == nil {
		t.Error("payment before ex date accepted")
	}
	if _, err := manualAction("HNB", "merger", "2026-01-10", "", nil, nil, nil, nil, nil, nil, "", "2026-12-05"); err == nil {
		t.Error("unknown kind accepted")
	}
}
