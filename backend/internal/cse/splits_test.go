package cse

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func splitFixture(t *testing.T, id string) ShareSplit {
	t.Helper()
	var raw struct {
		ReqBaseAnnouncement ShareSplitDetail `json:"reqBaseAnnouncement"`
	}
	if err := json.Unmarshal(readFixture(t, "dividend_detail_"+id+".json"), &raw); err != nil {
		t.Fatal(err)
	}
	s, err := ParseShareSplitDetail(raw.ReqBaseAnnouncement)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestParseShareSplitDetail(t *testing.T) {
	// JINS, notice 35701 (12 Feb 2026): 226,526,153 voting shares become 679,578,459 ("1:3").
	j := splitFixture(t, "35701")
	if j.CompanyCode != "JINS" || j.AnnouncedOn != "2026-02-12" || j.VotingFactor != 3 || j.NonVotingFactor != 0 ||
		j.VotingExisting != 226_526_153 || j.VotingResulting != 679_578_459 || j.Proportion != "1:3" {
		t.Fatalf("JINS %+v", j)
	}
	// CDB, notice 35877 (24 Feb 2026): voting and non-voting shares sub-divided 1 into 10, the
	// proportion given only in prose.
	c := splitFixture(t, "35877")
	if c.CompanyCode != "CDB" || c.AnnouncedOn != "2026-02-24" || c.VotingFactor != 10 || c.NonVotingFactor != 10 {
		t.Fatalf("CDB %+v", c)
	}
}

func TestProportionFactor(t *testing.T) {
	cases := map[string]float64{
		"1:3": 3, " 2 : 1 ": 0.5, "N/A": 0, "": 0,
		"One (1) Ordinary Voting Share to be subdivided to Ten (10) Ordinary Voting Shares": 10,
		"every 5 shares consolidated into 1 share":                                          0.2,
	}
	for in, want := range cases {
		if got := proportionFactor(in); math.Abs(got-want) > 1e-9 {
			t.Errorf("proportionFactor(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestIsShareSplitCategory(t *testing.T) {
	for c, want := range map[string]bool{
		"SUB-DIVISION OF SHARES":         true,
		"SUB-DIVISION OF SHARES (DATES)": false, // carries no terms (and getAnnouncementById returns 204)
		"CONSOLIDATION OF SHARES":        true,
		"CASH DIVIDEND":                  false,
		"RIGHTS ISSUE":                   false,
	} {
		if IsShareSplitCategory(c) != want {
			t.Errorf("%q", c)
		}
	}
}

var asOf = time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)

// JINS dividends from CSE announcement details (34855, 40173): LKR 10.00 with XD 24 Dec 2025,
// before the 1:3 sub-division, and LKR 7.95 with XD 4 Dec 2026, after it. The unadjusted TTM DPS
// of 17.95 gave a 47.74% yield at LKR 37.60; per current share it is 10/3 + 7.95.
func TestDividendMetricsAdjustForSubDivision(t *testing.T) {
	events := []DividendEvent{
		{Kind: "cash", PeriodType: PeriodFirstInterim, VotingDPS: f64(7.95), XDDate: "2026-12-04"},
		{Kind: "cash", PeriodType: PeriodSecondInterim, VotingDPS: f64(10), XDDate: "2025-12-24"},
		{Kind: "cash", PeriodType: PeriodFirstInterim, VotingDPS: f64(5), XDDate: "2025-07-02"},
	}
	split := splitFixture(t, "35701")
	m := ComputeDividendMetricsAdjusted("JINS.N0000", events, []ShareSplit{split}, 679_578_459, asOf)
	if m.DPSTTM != 11.2833 || m.EventsTTM != 2 || m.Partial {
		t.Fatalf("%+v", m)
	}
	if !strings.Contains(m.Basis, "DPS with XD before the 1:3 share sub-division (notice 2026-02-12) divided by 3") {
		t.Fatalf("basis %q", m.Basis)
	}
	if y := DividendYieldPct(m.DPSTTM, 37.6); *y != 30.01 {
		t.Fatalf("yield %v", *y)
	}
	// Shares in issue still at the pre-split count: the split has not taken effect, no adjustment.
	if m := ComputeDividendMetricsAdjusted("JINS.N0000", events, []ShareSplit{split}, 226_526_153, asOf); m.DPSTTM != 17.95 {
		t.Fatalf("pending split adjusted: %+v", m)
	}
	// No splits: the plain function is unchanged.
	if m := ComputeDividendMetrics("JINS.N0000", events, asOf); m.DPSTTM != 17.95 || m.Basis != DividendYieldBasis {
		t.Fatalf("%+v", m)
	}
}

// CDB: LKR 7.50 interim (XD 8 Jan 2026) before the 1:10 sub-division, LKR 1.00 final (XD 1 Jul
// 2026) after it, for both voting and non-voting shares (yields were 26.48% and 29.62%).
func TestDividendMetricsSubDivisionBothClasses(t *testing.T) {
	events := []DividendEvent{
		{Kind: "cash", PeriodType: PeriodFinal, VotingDPS: f64(1), NonVotingDPS: f64(1), XDDate: "2026-07-01"},
		{Kind: "cash", PeriodType: PeriodFirstInterim, VotingDPS: f64(7.5), NonVotingDPS: f64(7.5), XDDate: "2026-01-08"},
	}
	split := splitFixture(t, "35877")
	n := ComputeDividendMetricsAdjusted("CDB.N0000", events, []ShareSplit{split}, 623_303_390, asOf)
	x := ComputeDividendMetricsAdjusted("CDB.X0000", events, []ShareSplit{split}, 103_436_680, asOf)
	if n.DPSTTM != 1.75 || x.DPSTTM != 1.75 {
		t.Fatalf("N %+v X %+v", n, x)
	}
	if *DividendYieldPct(n.DPSTTM, 32.1) != 5.45 || *DividendYieldPct(x.DPSTTM, 28.7) != 6.1 {
		t.Fatal("yields")
	}
}

func TestDividendMetricsSplitAmbiguityAndSpecial(t *testing.T) {
	split := ShareSplit{AnnouncedOn: "2026-06-01", VotingFactor: 2}
	events := []DividendEvent{
		{Kind: "cash", PeriodType: PeriodInterim, VotingDPS: f64(4), XDDate: "2026-07-15"}, // 44 days after the notice
		{Kind: "cash", PeriodType: PeriodSpecial, VotingDPS: f64(6), XDDate: "2026-11-20"},
	}
	m := ComputeDividendMetricsAdjusted("ABC.N0000", events, []ShareSplit{split}, 0, asOf)
	if m.DPSTTM != 10 || !m.Partial {
		t.Fatalf("%+v", m)
	}
	if !strings.Contains(m.Basis, "close to the share sub-division of 2026-06-01; counted as declared") ||
		!strings.Contains(m.Basis, "includes a special (one-off) dividend of 6 with XD 2026-11-20") {
		t.Fatalf("basis %q", m.Basis)
	}
	// A known effective date decides exactly.
	split.EffectiveOn = "2026-07-20"
	if m := ComputeDividendMetricsAdjusted("ABC.N0000", events, []ShareSplit{split}, 0, asOf); m.DPSTTM != 8 || m.Partial {
		t.Fatalf("%+v", m)
	}
}

func TestMergeSkipsSplitRecords(t *testing.T) {
	sp := ShareSplit{CompanyCode: "JINS", AnnouncedOn: "2026-02-12", VotingFactor: 3}
	recs := []DividendRecord{
		{AnnouncementID: 1, CompanyCode: "JINS", Kind: "cash", PeriodType: PeriodFinal, FinancialYear: "2025", VotingDPS: f64(10), XDDate: "2025-12-24"},
		{AnnouncementID: 2, CompanyCode: "JINS", Kind: KindSplit, Split: &sp},
	}
	if ev := MergeDividendRecords(recs); len(ev) != 1 || ev[0].Kind != "cash" {
		t.Fatalf("%+v", ev)
	}
	if s := SplitsFromRecords(recs); len(s) != 1 || s[0].VotingFactor != 3 {
		t.Fatalf("%+v", s)
	}
}
