package foreign

import (
	"os"
	"strings"
	"testing"
)

// The fixture is a trimmed pdftotext -layout extract of CSE's Daily Market
// Movements report for 4 Dec 2026: the end of section 01, section 02 pages
// 3.1-3.3, 3.6 and 3.12 (wrapped names, Watch list and Second boards, X
// shares, negative Foreign Holding, stale last-traded dates, rows without
// prices), the start of section 03, and the section 05 rows for the same
// securities with their repeated page headers.
func loadFixture(t *testing.T) *Parsed {
	t.Helper()
	b, err := os.ReadFile("testdata/daily_2026-12-04_trimmed.txt")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func findRow(t *testing.T, p *Parsed, name, typ string) Row {
	t.Helper()
	for _, r := range p.Rows {
		if r.Name == name && r.Type == typ {
			return r
		}
	}
	t.Fatalf("row %s %s not parsed", name, typ)
	return Row{}
}

func TestParseFixture(t *testing.T) {
	p := loadFixture(t)
	if p.ReportDate != "2026-12-04" {
		t.Fatalf("report date %q", p.ReportDate)
	}
	if len(p.Rows) != 143 {
		t.Fatalf("want 143 section 02 rows, got %d", len(p.Rows))
	}
	if len(p.Skipped) != 2 || !strings.HasPrefix(p.Skipped[0], "CAPITAL LEASING N") || !strings.HasPrefix(p.Skipped[1], "FALCON VALLEY N") {
		t.Fatalf("skipped %q", p.Skipped)
	}
	if len(p.Caps) != 143 {
		t.Fatalf("want 143 section 05 rows, got %d", len(p.Caps))
	}
	// Every section 02 name, wrapped lines joined, matches its section 05 name.
	listed := ListedShares(p.Caps)
	for _, r := range p.Rows {
		if listed[RowKey(r.Name, r.Type)] == 0 {
			t.Errorf("row %q %s has no section 05 match", r.Name, r.Type)
		}
	}

	jkh := findRow(t, p, "JKH", "N")
	if jkh.Board != "Main" || jkh.Industry != "CAPITAL GOODS" || jkh.Close != 18.6 || jkh.LastTraded != 18.7 ||
		jkh.LastTradedDate != "2026-12-04" || jkh.High != 18.8 || jkh.Low != 18.4 || jkh.ForeignShares != 7330425135 ||
		jkh.Turnover != 30321628.7 || jkh.CDSQuantity != 17692341209 {
		t.Fatalf("JKH %+v", jkh)
	}
	// Name wrapped above and below the numeric row, N and X lines adjacent.
	combN := findRow(t, p, "COMMERCIAL BANK", "N")
	combX := findRow(t, p, "COMMERCIAL BANK", "X")
	if combN.ForeignShares != 264579792 || combX.ForeignShares != 3612253 || combX.Close != 189 {
		t.Fatalf("COMB %+v %+v", combN, combX)
	}
	// Industry wrapped over three lines, name over two.
	eml := findRow(t, p, "EML CONSULTANTS", "N")
	if eml.Industry != "COMMERCIAL & PROFESSIONAL SERVICES" || eml.Board != "Emp" {
		t.Fatalf("EML %+v", eml)
	}
	if r := findRow(t, p, "KELANI TYRES", "N"); r.Industry != "AUTOMOBILES & COMPONENTS" {
		t.Fatalf("industry wrapped around an unwrapped name: %+v", r)
	}
	if r := findRow(t, p, "SOFTLOGIC", "N"); r.Board != "Watch list" {
		t.Fatalf("Watch list board: %+v", r)
	}
	if r := findRow(t, p, "L O L C HOLDINGS", "N"); r.ForeignShares != 2341616 || r.Close != 404.25 {
		t.Fatalf("LOLC %+v", r)
	}
	if r := findRow(t, p, "LANKA ASHOK", "N"); r.Close != 3099.75 || r.High != 3191.75 || r.Low != 3020 {
		t.Fatalf("thousands separators: %+v", r)
	}
	// Negative balances are kept as printed.
	if r := findRow(t, p, "HAYLEYS FABRIC", "N"); r.ForeignShares != -168383 {
		t.Fatalf("negative %+v", r)
	}
	if r := findRow(t, p, "LAUGFS GAS", "X"); r.ForeignShares != -13559 {
		t.Fatalf("negative X %+v", r)
	}
	// Stale last-traded date.
	if r := findRow(t, p, "HOTEL SIGIRIYA", "N"); r.LastTradedDate != "2026-12-03" || r.Close != 70.6 || r.LastTraded != 70.5 {
		t.Fatalf("stale %+v", r)
	}
	// CTC: foreign shares above Quantity in CDS.
	if r := findRow(t, p, "CEYLON TOBACCO", "N"); r.ForeignShares != 175377412 || r.CDSQuantity != 12726417 {
		t.Fatalf("CTC %+v", r)
	}
	if r := findRow(t, p, "DIALOG", "N"); r.Industry != "TELECOMMUNICATION SERVICES" || r.Board != "Main" {
		t.Fatalf("DIALOG %+v", r)
	}
	if r := findRow(t, p, "DIALOG FINANCE", "N"); r.Industry != "DIVERSIFIED FINANCIALS" || r.Board != "Second" {
		t.Fatalf("row after an incomplete row kept its own wrapped industry: %+v", r)
	}
	// Section 05: listed shares and a name the industry column runs into.
	if listed[RowKey("JKH", "N")] != 17742162059 || listed[RowKey("COMMERCIAL BANK", "X")] != 97325945 {
		t.Fatalf("listed JKH %d COMB.X %d", listed[RowKey("JKH", "N")], listed[RowKey("COMMERCIAL BANK", "X")])
	}
	for _, c := range p.Caps {
		if c.Name == "SOFTLOGIC" && (c.Board != "Watch List" || c.Industry != "CAPITAL GOODS" || c.ListedShares != 1395257979) {
			t.Fatalf("cap row %+v", c)
		}
	}
}

func TestParseRejectsOtherText(t *testing.T) {
	if _, err := Parse("01. Daily Crossings Summary\nnothing here\n"); err == nil {
		t.Fatal("want an error when section 02 is missing")
	}
}

func TestParseHelpers(t *testing.T) {
	if v, err := ParseNumber("-7,330,425,135"); err != nil || v != -7330425135 {
		t.Fatalf("%v %v", v, err)
	}
	if d, err := ParseMDY("12/3/2026"); err != nil || d != "2026-12-03" {
		t.Fatalf("%v %v", d, err)
	}
	if got := canonicalIndustry("TELECOMMUNICA TION SERVICES"); got != "TELECOMMUNICATION SERVICES" {
		t.Fatal(got)
	}
}
