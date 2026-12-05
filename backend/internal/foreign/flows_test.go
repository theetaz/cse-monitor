package foreign

import "testing"

func h(date string, foreign, listed int64, close float64, q string) Holding {
	return Holding{Symbol: "AAA.N0000", TradeDate: date, ForeignShares: foreign, ListedShares: listed, Close: close, Quality: q}
}

func TestPointsAndWindows(t *testing.T) {
	series := []Holding{
		h("2026-11-27", 1000, 10000, 10, QualityOK),
		h("2026-11-30", 1100, 10000, 11, QualityOK),     // +100 @ 11
		h("2026-12-01", 2300, 20000, 6, QualityOK),      // listed doubled: corporate action
		h("2026-12-02", 2200, 20000, 6, QualityOK),      // -100 @ 6
		h("2026-12-03", -50, 20000, 6, QualityNegative), // unusable
		h("2026-12-04", 2400, 20000, 7, QualityOK),      // prev unusable: skipped
	}
	pts := Points(series)
	if pts[1].NetShares == nil || *pts[1].NetShares != 100 || *pts[1].NetLKR != 1100 {
		t.Fatalf("day 2 %+v", pts[1])
	}
	if !pts[2].CorporateAction || pts[2].NetShares != nil {
		t.Fatalf("corporate action %+v", pts[2])
	}
	if pts[4].Pct != nil || pts[4].ValueLKR != nil || pts[4].NetShares != nil || pts[5].NetShares != nil {
		t.Fatal("negative rows must not feed % or flow")
	}
	if pts[0].Pct == nil || *pts[0].Pct != 10 || *pts[0].ValueLKR != 10000 {
		t.Fatalf("pct/value %+v", pts[0])
	}
	dates := []string{"2026-12-04", "2026-12-03", "2026-12-02", "2026-12-01", "2026-11-30", "2026-11-27"}
	f := WindowFlow(pts, dates, 5)
	if f.Shares == nil || *f.Shares != 0 || *f.LKR != 500 || f.Days != 2 || f.Skipped != 3 {
		t.Fatalf("5d %+v shares=%v lkr=%v", f, deref(f.Shares), derefF(f.LKR))
	}
	if f1 := WindowFlow(pts, dates, 1); f1.Shares != nil || f1.Skipped != 1 {
		t.Fatalf("1d %+v", f1)
	}
	s := Summarize("AAA.N0000", series[:4], dates[2:])
	if s.AsOf != "2026-12-02" || s.Net1D.Shares == nil || *s.Net1D.Shares != -100 || *s.Net1D.LKR != -600 {
		t.Fatalf("summary %+v", s)
	}
}

func TestRankFlows(t *testing.T) {
	dates := []string{"2026-12-04", "2026-12-03"}
	rows := []Holding{
		{Symbol: "AAA.N0000", TradeDate: "2026-12-03", ForeignShares: 100, ListedShares: 1000, Close: 10, Quality: QualityOK},
		{Symbol: "AAA.N0000", TradeDate: "2026-12-04", ForeignShares: 150, ListedShares: 1000, Close: 10, Quality: QualityOK},
		{Symbol: "BBB.N0000", TradeDate: "2026-12-03", ForeignShares: 500, ListedShares: 1000, Close: 2, Quality: QualityOK},
		{Symbol: "BBB.N0000", TradeDate: "2026-12-04", ForeignShares: 400, ListedShares: 1000, Close: 2, Quality: QualityOK},
		{Symbol: "CCC.N0000", TradeDate: "2026-12-04", ForeignShares: 400, ListedShares: 1000, Close: 2, Quality: QualityOK},
	}
	sums := SummarizeAll(rows, dates)
	buyers, sellers := RankFlows(sums, "1d", 10)
	if len(buyers) != 1 || buyers[0].Symbol != "AAA.N0000" || buyers[0].NetLKR != 500 || buyers[0].NetShares != 50 {
		t.Fatalf("buyers %+v", buyers)
	}
	if len(sellers) != 1 || sellers[0].Symbol != "BBB.N0000" || sellers[0].NetLKR != -200 || *sellers[0].NetPctOfListed != -10 {
		t.Fatalf("sellers %+v", sellers)
	}
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func derefF(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}
