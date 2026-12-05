package foreign

import (
	"fmt"
	"testing"
)

// Candles and security master rows for the nine securities validated against
// annual reports (values as stored on 4 Dec 2026).
var (
	goldenCandles = map[string][]Candle{"2026-12-04": {
		{Symbol: "CARS.N0000", Close: 685, Turnover: 9657516},
		{Symbol: "COMB.N0000", Close: 211, Turnover: 5087005.25},
		{Symbol: "COMB.X0000", Close: 189, Turnover: 2430193},
		{Symbol: "CTC.N0000", Close: 1830.25, Turnover: 997441.25},
		{Symbol: "DIAL.N0000", Close: 47.2, Turnover: 8652063.9},
		{Symbol: "HAYL.N0000", Close: 229.5, Turnover: 2115017.5},
		{Symbol: "JKH.N0000", Close: 18.6, Turnover: 30321628.7},
		{Symbol: "LOLC.N0000", Close: 404.25, Turnover: 2497308.5},
		{Symbol: "TYRE.N0000", Close: 82.5, Turnover: 215886.9},
	}}
	goldenSecurities = []Security{
		{Symbol: "CARS.N0000", CompanyCode: "CARS", CompanyName: "CARSON CUMBERBATCH PLC", ShareClass: "N", SharesInIssue: 196386914, Active: true},
		{Symbol: "COMB.N0000", CompanyCode: "COMB", CompanyName: "COMMERCIAL BANK OF CEYLON PLC", ShareClass: "N", SharesInIssue: 1557825864, Active: true},
		{Symbol: "COMB.X0000", CompanyCode: "COMB", CompanyName: "COMMERCIAL BANK OF CEYLON PLC", ShareClass: "X", SharesInIssue: 97325945, Active: true},
		{Symbol: "CTC.N0000", CompanyCode: "CTC", CompanyName: "CEYLON TOBACCO COMPANY PLC", ShareClass: "N", SharesInIssue: 187323751, Active: true},
		{Symbol: "DIAL.N0000", CompanyCode: "DIAL", CompanyName: "DIALOG AXIATA PLC", ShareClass: "N", SharesInIssue: 9200334994, Active: true},
		{Symbol: "HAYL.N0000", CompanyCode: "HAYL", CompanyName: "HAYLEYS PLC", ShareClass: "N", SharesInIssue: 795000000, Active: true},
		{Symbol: "HEXP.N0000", CompanyCode: "HEXP", CompanyName: "HAYLEYS FIBRE PLC", ShareClass: "N", SharesInIssue: 24000000, Active: true},
		{Symbol: "JKH.N0000", CompanyCode: "JKH", CompanyName: "JOHN KEELLS HOLDINGS PLC", ShareClass: "N", SharesInIssue: 17742162059, Active: true},
		{Symbol: "LOFC.N0000", CompanyCode: "LOFC", CompanyName: "LOLC FINANCE PLC", ShareClass: "N", SharesInIssue: 27261024605, Active: true},
		{Symbol: "LOLC.N0000", CompanyCode: "LOLC", CompanyName: "LOLC HOLDINGS PLC", ShareClass: "N", SharesInIssue: 475200000, Active: true},
		{Symbol: "SAMP.N0000", CompanyCode: "SAMP", CompanyName: "SAMPATH BANK PLC", ShareClass: "N", SharesInIssue: 1172700760, Active: true},
		{Symbol: "TYRE.N0000", CompanyCode: "TYRE", CompanyName: "KELANI TYRES PLC", ShareClass: "N", SharesInIssue: 80400000, Active: true},
	}
)

// The percentages validated against annual reports in the O3 research.
var validated = map[string]string{
	"JKH.N0000": "41.32", "COMB.N0000": "16.98", "COMB.X0000": "3.71", "CARS.N0000": "23.16", "CTC.N0000": "93.62",
	"LOLC.N0000": "0.49", "HAYL.N0000": "2.73", "DIAL.N0000": "89.58", "TYRE.N0000": "1.05",
}

func TestValidatedPercentages(t *testing.T) {
	p := loadFixture(t)
	ms := MapRows(MapInput{Rows: p.Rows, Caps: p.Caps, Candles: goldenCandles, Securities: goldenSecurities})
	hs := HoldingsFromMatches(ms, "2026-12-04", "upload_report_file/x.pdf")
	got := map[string]Holding{}
	for _, h := range hs {
		got[h.Symbol] = h
	}
	for sym, want := range validated {
		h, ok := got[sym]
		if !ok {
			t.Errorf("%s not mapped", sym)
			continue
		}
		pct := h.Pct()
		if pct == nil || fmt.Sprintf("%.2f", *pct) != want {
			t.Errorf("%s: want %s%%, got %v (quality %s)", sym, want, pct, h.Quality)
		}
		if h.MatchMethod != MethodTurnover {
			t.Errorf("%s matched by %s, want turnover", sym, h.MatchMethod)
		}
	}
	// CTC holds more foreign shares than CDS quantity: still a valid %.
	if got["CTC.N0000"].Quality != QualityAboveCDS {
		t.Errorf("CTC quality %s", got["CTC.N0000"].Quality)
	}
	// SAMPATH's report turnover includes a crossing, so it is matched by name
	// and listed shares instead; HAYLEYS FIBRE by name and listed shares too.
	for _, m := range ms {
		if m.Name == "SAMPATH" && (m.Symbol != "SAMP.N0000" || m.Method != MethodNameListed) {
			t.Errorf("SAMPATH -> %s (%s)", m.Symbol, m.Method)
		}
		if m.Name == "HAYLEYS FIBRE" && m.Symbol != "HEXP.N0000" {
			t.Errorf("HAYLEYS FIBRE -> %s (%s)", m.Symbol, m.Method)
		}
		if m.Name == "LOLC FINANCE" && m.Symbol != "LOFC.N0000" {
			t.Errorf("LOLC FINANCE -> %s (%s) %s", m.Symbol, m.Method, m.Note)
		}
	}
}

func TestMapWithoutCandles(t *testing.T) {
	p := loadFixture(t)
	ms := MapRows(MapInput{Rows: p.Rows, Caps: p.Caps, Securities: goldenSecurities})
	want := map[string]string{"JKH": "JKH.N0000", "L O L C HOLDINGS": "LOLC.N0000", "CEYLON TOBACCO": "CTC.N0000",
		"KELANI TYRES": "TYRE.N0000", "HAYLEYS": "HAYL.N0000"}
	for _, m := range ms {
		if s, ok := want[m.Name]; ok && m.Type == "N" {
			if m.Symbol != s {
				t.Errorf("%s -> %q (%s; %s), want %s", m.Name, m.Symbol, m.Method, m.Note, s)
			}
			delete(want, m.Name)
		}
	}
	if len(want) > 0 {
		t.Errorf("rows not found: %v", want)
	}
	// "CARSONS" shares nothing with CARSON CUMBERBATCH except the listed
	// shares, and without candles that is not enough.
	for _, m := range ms {
		if m.Name == "CARSONS" && m.Symbol != "" && m.Symbol != "CARS.N0000" {
			t.Errorf("CARSONS -> %s", m.Symbol)
		}
	}
}

func TestMapOverridesPriorAndCollisions(t *testing.T) {
	rows := []Row{
		{Name: "ALPHA", Type: "N", LastTradedDate: "2026-12-04", Turnover: 100, Close: 10},
		{Name: "ALPHA HOLD", Type: "N", LastTradedDate: "2026-12-04", Turnover: 999, Close: 5},
		{Name: "GAMMA", Type: "N", LastTradedDate: "2026-12-04", Turnover: 1, Close: 1},
	}
	secs := []Security{
		{Symbol: "ALP.N0000", CompanyCode: "ALP", CompanyName: "ALPHA HOLDINGS PLC", ShareClass: "N", Active: true},
	}
	candles := map[string][]Candle{"2026-12-04": {{Symbol: "ALP.N0000", Close: 10, Turnover: 100}}}
	ms := MapRows(MapInput{Rows: rows, Candles: candles, Securities: secs,
		Prior:     map[string]string{"GAMMA|N": "GAM.N0000"},
		Overrides: map[string]string{}})
	if ms[0].Symbol != "ALP.N0000" || ms[0].Method != MethodTurnover {
		t.Fatalf("turnover match %+v", ms[0])
	}
	if ms[1].Symbol != "" || ms[1].Note == "" {
		t.Fatalf("a weaker name match must lose the symbol to the turnover match: %+v", ms[1])
	}
	if ms[2].Symbol != "GAM.N0000" || ms[2].Method != MethodPrior {
		t.Fatalf("prior %+v", ms[2])
	}
	ms = MapRows(MapInput{Rows: rows[:1], Candles: candles, Securities: secs, Overrides: map[string]string{"ALPHA|N": "XYZ.N0000"}})
	if ms[0].Symbol != "XYZ.N0000" || ms[0].Method != MethodOverride {
		t.Fatalf("override %+v", ms[0])
	}
}

func TestMapTickerNameBeatsInitials(t *testing.T) {
	// 27 Nov 2026: JKH's turnover differed from the stored chart candle and
	// "JKH" is also the initials of John Keells Hotels.
	rows := []Row{{Name: "JKH", Type: "N", LastTradedDate: "2026-11-27", Turnover: 4632648.8, Close: 18.6}}
	secs := []Security{
		{Symbol: "JKH.N0000", CompanyCode: "JKH", CompanyName: "JOHN KEELLS HOLDINGS PLC", ShareClass: "N", Active: true},
		{Symbol: "KHL.N0000", CompanyCode: "KHL", CompanyName: "JOHN KEELLS HOTELS PLC", ShareClass: "N", Active: true},
		{Symbol: "JINS.N0000", CompanyCode: "JINS", CompanyName: "JANASHAKTHI INSURANCE PLC", ShareClass: "N", Active: true},
	}
	candles := map[string][]Candle{"2026-11-27": {{Symbol: "JKH.N0000", Close: 18.6, Turnover: 4637556.6}}}
	ms := MapRows(MapInput{Rows: rows, Candles: candles, Securities: secs})
	if ms[0].Symbol != "JKH.N0000" || ms[0].Method != MethodName {
		t.Fatalf("JKH -> %q (%s; %s)", ms[0].Symbol, ms[0].Method, ms[0].Note)
	}
	if NameScore("JKH", "JANASHAKTHI INSURANCE PLC", "JINS") >= 0.8 {
		t.Fatal("a three-letter name must not match as an abbreviation")
	}
}

func TestNameScore(t *testing.T) {
	cases := []struct {
		report, company, code string
		min, max              float64
	}{
		{"JKH", "JOHN KEELLS HOLDINGS PLC", "JKH", 1, 1},
		{"HNB", "HATTON NATIONAL BANK PLC", "HNB", 1, 1},
		{"COMMERCIAL BANK", "COMMERCIAL BANK OF CEYLON PLC", "COMB", 0.95, 0.95},
		{"L O L C HOLDINGS", "LOLC HOLDINGS PLC", "LOLC", 1, 1},
		{"NAT. DEV. BANK", "NATIONAL DEVELOPMENT BANK PLC", "NDB", 0.85, 0.9},
		{"CEYLON TEA BRKRS", "CEYLON TEA BROKERS PLC", "CTBL", 0.85, 0.95},
		{"DOCKYARD", "COLOMBO DOCKYARD PLC", "DOCK", 0.8, 0.8},
		{"LAUGFS GAS", "LAUGFS POWER PLC", "LPL", 0, 0.5},
		{"SAMPATH", "SEYLAN BANK PLC", "SEYB", 0, 0.3},
	}
	for _, c := range cases {
		got := NameScore(c.report, c.company, c.code)
		if got < c.min || got > c.max {
			t.Errorf("NameScore(%q, %q) = %.2f, want %.2f..%.2f", c.report, c.company, got, c.min, c.max)
		}
	}
}

func TestQualityOf(t *testing.T) {
	cases := []struct {
		foreign, listed, cds int64
		want                 string
	}{
		{100, 1000, 500, QualityOK},
		{-5, 1000, 500, QualityNegative},
		{100, 0, 500, QualityNoListed},
		{2000, 1000, 500, QualityExceedsListed},
		{600, 1000, 500, QualityAboveCDS},
	}
	for _, c := range cases {
		if got := QualityOf(c.foreign, c.listed, c.cds); got != c.want {
			t.Errorf("QualityOf(%d, %d, %d) = %s, want %s", c.foreign, c.listed, c.cds, got, c.want)
		}
	}
	h := Holding{ForeignShares: -168383, ListedShares: 415075366, Quality: QualityNegative}
	if h.Pct() != nil {
		t.Fatal("negative holdings must not get a percentage")
	}
}
