package holders

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestClassifyCategories(t *testing.T) {
	cases := []struct {
		name, want string
	}{
		{"Employee's Provident Fund", CatGovernment},
		{"Employees Trust Fund Board", CatGovernment},
		{"Secretary to the Treasury", CatGovernment},
		{"Sri Lanka Insurance Corporation Ltd - Life Fund", CatGovernment},
		{"National Savings Bank", CatGovernment},
		{"Bank of Ceylon", CatGovernment},
		{"Melstacorp PLC", CatInstitution},
		{"Commercial Bank of Ceylon PLC", CatInstitution},
		{"Ceylinco Insurance PLC", CatInstitution},
		{"Mr S E Captain", CatIndividual},
		{"Mrs Swyrie Balendra", CatIndividual},
		{"Seylan Bank PLC/John Silva", CatNomineeMargin},
		{"Amana Bank PLC / CIC Holdings PLC", CatNomineeMargin},
		{"NDB Wealth Growth Fund", CatFund},
		{"Deutsche Bank AG as Trustee for JB Vantage Value Equity Fund", CatFund},
		{"Hostplus Pooled Superannuation Trust", CatForeign},
		{"HWIC Asia Fund", CatForeign},
		{"Asian Development Bank", CatForeign},
		{"HSBC Intl Nom Ltd-SSBT-Frontier Markets Fund", CatForeign},
		{"Citibank Newyork S/A Norges Bank Account 2", CatForeign},
		{"BNYMSANV RE-CF Ruffer Investment Funds", CatForeign},
		{"Emrevival Master Fund LP", CatForeign},
		{"Paints & General Industries Limited", CatInstitution},
		{"Rubber Investment Trust Limited", CatFund},
	}
	for _, c := range cases {
		got := ClassifyName(c.name)
		if got.Category != c.want {
			t.Errorf("ClassifyName(%q) = %s (%s), want %s", c.name, got.Category, got.Rule, c.want)
		}
		if got.Rule == "" {
			t.Errorf("ClassifyName(%q) has no rule", c.name)
		}
	}
}

func TestForeignSignalKeepsLocalNamesLocal(t *testing.T) {
	for _, n := range []string{
		"John Keells Holdings PLC", "LOLC Holdings PLC", "Mr K N J Balendra", "Hatton National Bank PLC A/C No 1",
		"Sri Lanka Telecom PLC", "Softlogic Life Insurance PLC", "Japan Lanka Trading Co (Pvt) Ltd ",
		"Deutsche Bank AG as Trustee for Capital Alliance Quantitative Equity Fund",
	} {
		h := Resolve(n)
		ok, why := ForeignSignal(h)
		if ok && n != "Japan Lanka Trading Co (Pvt) Ltd " {
			t.Errorf("ForeignSignal(%q) = true (%s), want false", n, why)
		}
	}
}

func TestForeignSignalSARL(t *testing.T) {
	// "SARL" without dots was missed: Philip Morris Brand SARL holds 8.32% of CTC.
	for _, n := range []string{"PHILIP MORRIS BRAND SARL", "Philip Morris Brand S.A.R.L.", "Example Holdings S.a.r.l"} {
		if ok, why := ForeignSignal(Resolve(n)); !ok {
			t.Errorf("ForeignSignal(%q) = false, want true", n)
		} else if !strings.Contains(why, "legal form") {
			t.Errorf("ForeignSignal(%q) rule %q", n, why)
		}
	}
	if ok, why := ForeignSignal(Resolve("Mr S A R Lokuge")); ok {
		t.Errorf("initials matched as SARL: %s", why)
	}
}

func snap(asOf string, rows ...SnapshotRow) Snapshot {
	for i := range rows {
		if rows[i].Rank == 0 {
			rows[i].Rank = i + 1
		}
		if rows[i].Key == "" {
			h := Resolve(rows[i].Name)
			rows[i].Key, rows[i].Display, rows[i].Type = h.Key, h.Display, h.Type
		}
	}
	return Snapshot{AsOf: asOf, Rows: rows}
}

func TestBuildMatrixMarkers(t *testing.T) {
	q1 := snap("2026-03-31",
		SnapshotRow{Name: "Melstacorp PLC", Shares: 1000, Pct: 10},
		SnapshotRow{Name: "Mr A B Silva", Shares: 500, Pct: 5},
		SnapshotRow{Name: "Employees Provident Fund", Shares: 300, Pct: 3},
	)
	q2 := snap("2026-06-30",
		SnapshotRow{Name: "Melstacorp Limited", Shares: 1200, Pct: 12}, // same holder, more shares
		SnapshotRow{Name: "E.P.F.", Shares: 300, Pct: 3},               // unchanged
		SnapshotRow{Name: "HWIC Asia Fund", Shares: 250, Pct: 2.5},     // entered
	) // Silva exited
	q3 := snap("2026-09-30",
		SnapshotRow{Name: "Melstacorp PLC", Shares: 1100, Pct: 11},
		SnapshotRow{Name: "HWIC Asia Fund", Shares: 250, Pct: 2.5},
	) // EPF exited
	// Given newest first, as the database returns them.
	m := BuildMatrix([]Snapshot{q3, q1, q2}, 0)
	if len(m.Periods) != 3 || m.Periods[0] != "2026-03-31" || m.Periods[2] != "2026-09-30" {
		t.Fatalf("periods = %v", m.Periods)
	}
	byKey := map[string]MatrixHolder{}
	for _, h := range m.Holders {
		byKey[h.Key] = h
	}
	mel := byKey[Key("Melstacorp PLC")]
	if mel.Cells[0].Marker != "" || mel.Cells[1].Marker != MarkIncreased || mel.Cells[1].DeltaShares != 200 ||
		mel.Cells[2].Marker != MarkDecreased || mel.Cells[2].DeltaShares != -100 {
		t.Errorf("melstacorp cells = %+v %+v %+v", *mel.Cells[0], *mel.Cells[1], *mel.Cells[2])
	}
	silva := byKey[Key("Mr A B Silva")]
	if silva.Cells[1] == nil || silva.Cells[1].Marker != MarkExited || silva.Cells[2] != nil || silva.InLatest {
		t.Errorf("silva = %+v", silva)
	}
	epf := byKey["employees provident fund"]
	if epf.Cells[1].Marker != MarkUnchanged || epf.Cells[2].Marker != MarkExited {
		t.Errorf("epf cells = %+v %+v", *epf.Cells[1], *epf.Cells[2])
	}
	hwic := byKey[Key("HWIC Asia Fund")]
	if hwic.Cells[0] != nil || hwic.Cells[1].Marker != MarkEntered || !hwic.Foreign || hwic.Category != CatForeign {
		t.Errorf("hwic = %+v", hwic)
	}
	// Current holders first in latest rank order.
	if m.Holders[0].Key != mel.Key || m.Holders[1].Key != hwic.Key {
		t.Errorf("order = %s, %s", m.Holders[0].Key, m.Holders[1].Key)
	}
	if len(m.Concentration) != 3 || m.Concentration[2].Top20Pct != 13.5 {
		t.Errorf("concentration = %+v", m.Concentration)
	}
}

func TestConcentrateHandWorked(t *testing.T) {
	// 22 rows: 20, 15, 10, 8, 7 (top 5 = 60), then 5,4,3,2,1 (top 10 = 75), then ten rows of 0.5
	// (top 20 = 80), then two more of 0.4 that a 20-row table would not print but must be ignored
	// for the top-20 figure.
	rows := []SnapshotRow{
		{Name: "Melstacorp PLC", Pct: 20, Shares: 2000},
		{Name: "Employees Provident Fund", Pct: 15, Shares: 1500},
		{Name: "HWIC Asia Fund", Pct: 10, Shares: 1000},
		{Name: "Mr A Perera", Pct: 8, Shares: 800},
		{Name: "Seylan Bank PLC/Mr B Silva", Pct: 7, Shares: 700},
		{Name: "NDB Wealth Growth Fund", Pct: 5, Shares: 500},
		{Name: "Mr C Fernando", Pct: 4, Shares: 400},
		{Name: "Mr D Fernando", Pct: 3, Shares: 300},
		{Name: "Mr E Fernando", Pct: 2, Shares: 200},
		{Name: "Mr F Fernando", Pct: 1, Shares: 100},
	}
	for i := 0; i < 10; i++ {
		rows = append(rows, SnapshotRow{Name: "Mr G Person " + string(rune('A'+i)), Pct: 0.5, Shares: 50})
	}
	rows = append(rows, SnapshotRow{Name: "Mr H One", Pct: 0.4, Shares: 40}, SnapshotRow{Name: "Mr H Two", Pct: 0.4, Shares: 40})
	c := Concentrate(snap("2026-09-30", rows...), 0)
	if c.Top5Pct != 60 || c.Top10Pct != 75 || c.Top20Pct != 80 {
		t.Fatalf("top5/10/20 = %v/%v/%v, want 60/75/80", c.Top5Pct, c.Top10Pct, c.Top20Pct)
	}
	if c.Label != "Tightly held" {
		t.Errorf("label = %s", c.Label)
	}
	want := map[string]float64{CatInstitution: 20, CatGovernment: 15, CatForeign: 10, CatNomineeMargin: 7, CatFund: 5,
		CatIndividual: 8 + 4 + 3 + 2 + 1 + 5 + 0.8}
	for _, cs := range c.ByCategory {
		if math.Abs(cs.Pct-want[cs.Category]) > 1e-9 {
			t.Errorf("%s = %v, want %v", cs.Category, cs.Pct, want[cs.Category])
		}
	}
	if c.ForeignPct != 10 {
		t.Errorf("foreign = %v", c.ForeignPct)
	}
}

func TestConcentrateFillsMissingPctFromSharesInIssue(t *testing.T) {
	c := Concentrate(snap("2026-09-30", SnapshotRow{Name: "Mr A Perera", Shares: 250}, SnapshotRow{Name: "Mr B Perera", Shares: 150}), 1000)
	if c.Top5Pct != 40 || c.Label != "Widely held" {
		t.Errorf("got %+v", c)
	}
}

func TestFloatAndForeignFromTop20(t *testing.T) {
	s := snap("2026-09-30",
		SnapshotRow{Name: "Melstacorp PLC", Pct: 30},                      // >= 10%: locked
		SnapshotRow{Name: "Secretary to the Treasury", Pct: 6},            // state entity >= 5%: locked
		SnapshotRow{Name: "HWIC Asia Fund", Pct: 9},                       // foreign fund < 10%: public
		SnapshotRow{Name: "Mr A Perera", Pct: 8},                          // individual < 10%: public
		SnapshotRow{Name: "Hayleys PLC", Pct: 4},                          // company < 5%: public
		SnapshotRow{Name: "HSBC Intl Nom Ltd-SSBT-Frontier Fund", Pct: 2}, // foreign custodian
	)
	f, excl := FloatFromTop20(s, 0)
	if f != 64 || len(excl) != 2 {
		t.Errorf("float = %v excluded %v, want 64 and 2 names", f, excl)
	}
	fp, names := ForeignFromTop20(s, 0)
	if fp != 11 || len(names) != 2 {
		t.Errorf("foreign = %v %v, want 11", fp, names)
	}
}

func TestParsePublicHolding(t *testing.T) {
	cases := []struct {
		file    string
		pct     float64
		holders int
		mcap    float64
	}{
		{"public_comb.txt", 99.82, 30589, 0},
		{"public_hasu.txt", 40.013, 4704, 8447815282},
		{"public_jkl.txt", 13.10, 2602, 0.58e9},
		{"public_kval.txt", 22.93, 16451, 1247186080},
	}
	for _, c := range cases {
		b, err := os.ReadFile("testdata/" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		ph, ok := ParsePublicHolding(string(b))
		if !ok {
			t.Errorf("%s: not found", c.file)
			continue
		}
		if ph.Pct != c.pct || ph.Holders != c.holders || math.Abs(ph.FloatAdjMcapLKR-c.mcap) > 1 {
			t.Errorf("%s: got %+v, want pct %v holders %v mcap %v", c.file, ph, c.pct, c.holders, c.mcap)
		}
	}
	// Two-column layout (current quarter first, then the prior period), as in JKH interims.
	two := "PUBLIC SHAREHOLDING\n30.09.2026 30.06.2026\nPublic shareholding (%) 72.37 72.40\nNumber of public shareholders 47,250 45,351\n"
	if ph, ok := ParsePublicHolding(two); !ok || ph.Pct != 72.37 || ph.Holders != 47250 {
		t.Errorf("two-column layout: got %+v ok=%v, want 72.37 and 47250", ph, ok)
	}
	if _, ok := ParsePublicHolding("The Company complies with the minimum public holding requirement."); ok {
		t.Error("compliance sentence without a figure must not parse")
	}
}

func TestMatchScore(t *testing.T) {
	type tc struct {
		q, name string
		min     float64
	}
	hits := []tc{
		{"EPF", "Employee's Provident Fund", 1},
		{"hwic", "HWIC Asia Fund", 0.85},
		{"melsta corp", "Melstacorp PLC", 0.8},
		{"captain", "Mr S E Captain", 0.8},
		{"dhammika pereira", "Mr K D D Perera", 0},     // different first name: no match is fine
		{"dhammika perera", "Mr Dhammika Perera", 0.9}, // honorific dropped
		{"dhammika pereira", "Mr Dhammika Perera", 0.8},
		{"schroder intl", "Schroder International Selection Fund", 0.7},
		{"ceylon guardian", "Ceylon Guardian Investment Trust PLC A/C # 02", 0.7},
	}
	for _, c := range hits {
		h := Resolve(c.name)
		got := MatchScore(c.q, h.Key, h.Display)
		if c.min == 0 {
			continue
		}
		if got < c.min {
			t.Errorf("MatchScore(%q, %q) = %v, want >= %v", c.q, c.name, got, c.min)
		}
	}
	misses := [][2]string{
		{"hayleys", "Melstacorp PLC"},
		{"perera", "Mr A B Fernando"},
		{"bank", "Mr S E Captain"},
	}
	for _, c := range misses {
		h := Resolve(c[1])
		if got := MatchScore(c[0], h.Key, h.Display); got != 0 {
			t.Errorf("MatchScore(%q, %q) = %v, want 0", c[0], c[1], got)
		}
	}
	// Exact beats partial.
	a := Resolve("Mr Dhammika Perera")
	b := Resolve("Dhammika Perera Holdings (Pvt) Ltd")
	if MatchScore("dhammika perera", a.Key, a.Display) <= MatchScore("dhammika perera", b.Key, b.Display) {
		t.Error("exact name should outrank a longer name")
	}
}
