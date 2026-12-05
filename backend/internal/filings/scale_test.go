package filings

import (
	"regexp"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// withoutUnitNotes removes the "(All amounts in ... Rupees ...)" lines from a real filing, which
// reproduces the many CSE filings that print no unit at all.
var unitLineRe = regexp.MustCompile(`(?im)^.*\ball (?:amounts|figures|values) (?:are )?in\b.*$`)

func withoutUnitNotes(t *testing.T, name string) string {
	t.Helper()
	s := fixture(t, name)
	out := unitLineRe.ReplaceAllString(s, "")
	if out == s {
		t.Fatalf("%s: no unit line removed", name)
	}
	return out
}

// Market data on 4 Dec 2026 (tradeSummary; issued shares from the security master).
var (
	chotQuote = QuoteRef{Price: 28.1, MarketCap: 5_058_869_470, Shares: 180_030_942}
	liocQuote = QuoteRef{Price: 126, MarketCap: 67_090_678_830, Shares: 532_465_705}
)

func TestInferScaleFromEPSOnRealFiling(t *testing.T) {
	// CHOT Q2 2026/27 without its unit line: the parser assumes rupees and the EPS cross-check
	// used to reject the reported EPS ("EPS 0.13 vs profit / issued shares 0.00 (ratio 996)").
	st := pdf.ParseStatements(titleQ, withoutUnitNotes(t, "chot_q2.txt"))
	end := d(2026, 9, 30)
	pg := findFact(st.Facts, pdf.FieldProfitParent, pdf.EntityGroup, 6, end)
	if pg == nil || pg.Value != 23_491 || pg.Scale != 1 || !unitAssumed(pg) {
		t.Fatalf("precondition: parser should assume rupees, got %+v", pg)
	}

	status, reason := CheckFacts(st.Facts, chotQuote, nil)
	pg = findFact(st.Facts, pdf.FieldProfitParent, pdf.EntityGroup, 6, end)
	if pg.Value != 23_491_000 || pg.Scale != 1000 {
		t.Fatalf("profit not rescaled: %+v", pg)
	}
	if !strings.Contains(strings.Join(pg.Notes, "; "), "unit inferred from EPS and NAV-per-share cross-checks: Rs '000 instead of the assumed rupees") {
		t.Fatalf("notes %v", pg.Notes)
	}
	for _, f := range st.Facts {
		if f.Field == pdf.FieldEPSBasic && f.Status == pdf.StatusRejected {
			t.Errorf("reported EPS rejected after inference: %+v", f)
		}
		if !pdf.PerShareField(f.Field) && f.Scale != 1000 {
			t.Errorf("%s not rescaled", f.Field)
		}
	}
	eps := findFact(st.Facts, pdf.FieldEPSBasic, pdf.EntityGroup, 6, end)
	if eps == nil || eps.Status != pdf.StatusOK || eps.Value != 0.13 {
		t.Fatalf("group 6M EPS %+v", eps)
	}
	if status == DocRejected || !strings.HasPrefix(reason, "unit inferred from") {
		t.Fatalf("doc %s %q", status, reason)
	}

	// The derived valuation now uses the reported EPS and is not zero.
	v := Derive("CHOT.N0000", toDB("u", "2026-11-12", st.Facts), chotQuote.Shares, today)
	if v.NAVPS == nil || *v.NAVPS != 45.71 {
		t.Fatalf("NAVPS %v", v.NAVPS)
	}
}

func TestInferScaleFromMarketCapOnRealFiling(t *testing.T) {
	// LIOC Q2 2026/27 balance sheet (the fixture page before the income statement) without its unit line: no per-share
	// figures parse, so market cap / equity decides (P/B 730 in rupees, 0.73 in Rs '000).
	st := pdf.ParseStatements(titleQ, strings.Split(withoutUnitNotes(t, "lioc_q2.txt"), "\f")[1])
	inf := InferScale(st.Facts, liocQuote)
	if inf.Scale != 1000 || inf.Method != "market_cap" || !inf.Rescaled() {
		t.Fatalf("inference %+v", inf)
	}
	te := findFact(st.Facts, pdf.FieldTotalEquity, pdf.EntityCompany, 0, d(2026, 9, 30))
	if te == nil || te.Value != 91_868_783_000 || te.Status != pdf.StatusOK {
		t.Fatalf("total equity %+v", te)
	}
	if !strings.Contains(te.Notes[0], "market-cap plausibility") {
		t.Fatalf("note %v", te.Notes)
	}
}

func TestInferScaleCorrectsBorrowedUnit(t *testing.T) {
	// JKL: the parser borrowed "Rs million" from elsewhere in the document (a shareholder named
	// "Mrs. M.L." read as "Rs. M"), so profit / shares was 1,000x the reported EPS.
	end := d(2026, 9, 30)
	borrowed := func(f pdf.Fact, scale float64) pdf.Fact {
		f.Value *= scale
		f.Scale = scale
		f.AddNote(pdf.StatusNeedsReview, pdf.NoteUnitFromElsewhere)
		return f
	}
	facts := []pdf.Fact{
		fact(pdf.FieldEPSBasic, pdf.EntityCompany, 3, end, 0.40),
		fact(pdf.FieldEPSBasic, pdf.EntityCompany, 6, end, 0.88),
		borrowed(fact(pdf.FieldProfitParent, pdf.EntityCompany, 3, end, 24_255), 1e6),
		borrowed(fact(pdf.FieldProfitParent, pdf.EntityCompany, 6, end, 53_658), 1e6),
		fact(pdf.FieldNAVPS, pdf.EntityCompany, 0, end, 64.20),
		borrowed(fact(pdf.FieldTotalEquity, pdf.EntityCompany, 0, end, 3_971_333), 1e6),
	}
	q := QuoteRef{Price: 71.5, MarketCap: 4_347_200_000, Shares: 60_800_000}
	status, _ := CheckFacts(facts, q, nil)
	p := findFact(facts, pdf.FieldProfitParent, pdf.EntityCompany, 6, end)
	if p.Scale != 1000 || p.Value != 53_658_000 || p.Status != pdf.StatusOK {
		t.Fatalf("profit %+v", p)
	}
	if !strings.Contains(p.Notes[0], "Rs '000 instead of Rs million stated elsewhere in the document") {
		t.Fatalf("note %v", p.Notes)
	}
	if e := findFact(facts, pdf.FieldEPSBasic, pdf.EntityCompany, 6, end); e.Status != pdf.StatusOK {
		t.Fatalf("EPS %+v", e)
	}
	if status != DocOK {
		t.Fatalf("status %s", status)
	}
}

func TestInferScaleConfirmsRupees(t *testing.T) {
	end := d(2026, 9, 30)
	assumed := func(f pdf.Fact) pdf.Fact {
		f.AddNote(pdf.StatusNeedsReview, pdf.NoteUnitAssumed)
		f.Scale = 1
		return f
	}
	facts := []pdf.Fact{
		fact(pdf.FieldEPSBasic, pdf.EntityGroup, 6, end, 2.10),
		assumed(fact(pdf.FieldProfitParent, pdf.EntityGroup, 6, end, 21_500_000)),
	}
	inf := InferScale(facts, QuoteRef{Shares: 10_000_000, MarketCap: 300_000_000})
	if inf.Scale != 1 || inf.Rescaled() || facts[1].Value != 21_500_000 || facts[1].Status != pdf.StatusOK {
		t.Fatalf("%+v %+v", inf, facts[1])
	}
	if !strings.Contains(facts[1].Notes[0], "rupees confirmed by EPS cross-check") {
		t.Fatalf("note %v", facts[1].Notes)
	}
}

func TestInferScaleInconclusiveLeavesFacts(t *testing.T) {
	end := d(2026, 9, 30)
	p := fact(pdf.FieldProfitParent, pdf.EntityGroup, 6, end, 50_000)
	p.AddNote(pdf.StatusNeedsReview, pdf.NoteUnitAssumed)
	facts := []pdf.Fact{fact(pdf.FieldEPSBasic, pdf.EntityGroup, 6, end, 0.15), p} // ratio 30
	inf := InferScale(facts, QuoteRef{Shares: 10_000_000})
	if inf.Scale != 0 || facts[1].Value != 50_000 || facts[1].Status != pdf.StatusNeedsReview || len(facts[1].Notes) != 1 {
		t.Fatalf("%+v %+v", inf, facts[1])
	}
	// The EPS check then doubts the profit (whose unit is unknown), not the reported EPS.
	CheckFacts(facts, QuoteRef{Shares: 10_000_000}, nil)
	if facts[0].Status != pdf.StatusOK {
		t.Fatalf("reported EPS %+v", facts[0])
	}
	if !strings.Contains(strings.Join(facts[1].Notes, "; "), "unit uncertain") {
		t.Fatalf("profit notes %v", facts[1].Notes)
	}
}

func TestYearReadAsPerShareValueIsRejected(t *testing.T) {
	// JKL Q1: "2026" from a column header was stored as the group's net assets per share.
	end := d(2026, 6, 30)
	facts := []pdf.Fact{fact(pdf.FieldNAVPS, pdf.EntityGroup, 0, end, 2026), fact(pdf.FieldNAVPS, pdf.EntityCompany, 0, end, 65.29)}
	CheckFacts(facts, QuoteRef{Price: 71.5}, nil)
	if facts[0].Status != pdf.StatusRejected || facts[1].Status != pdf.StatusOK {
		t.Fatalf("%+v", facts)
	}
}

// Stored facts from the version 3 parser (unit assumed, EPS rejected) are corrected by
// RecheckDocument without downloading the PDF, and a second recheck changes nothing.
func TestRecheckDocumentStoredFacts(t *testing.T) {
	st := pdf.ParseStatements(titleQ, withoutUnitNotes(t, "chot_q2.txt"))
	// What the old code stored: checks ran without inference.
	old := append([]pdf.Fact(nil), st.Facts...)
	for i := range old {
		old[i].Notes = append([]string(nil), st.Facts[i].Notes...)
	}
	for i := range old {
		if old[i].Field == pdf.FieldEPSBasic && old[i].Entity == pdf.EntityGroup {
			old[i].AddNote(pdf.StatusRejected, "EPS 0.13 vs profit / issued shares 0.00 (ratio 996.30)")
		}
	}
	stored := make([]db.FilingFact, 0, len(old))
	for _, f := range old {
		stored = append(stored, db.FilingFact{Symbol: "CHOT.N0000", PDFURL: "u", Field: f.Field, Entity: f.Entity, Months: f.Months,
			PeriodEnd: f.PeriodEnd, Comparative: f.Comparative, Value: f.Value, Unit: f.Unit, Scale: f.Scale, Status: f.Status,
			CheckNotes: strings.Join(f.Notes, "; ")})
	}
	doc := db.FilingDocument{Symbol: "CHOT.N0000", PDFURL: "u", Status: DocRejected}

	nd, nf, inf := RecheckDocument(doc, stored, chotQuote, nil)
	if !inf.Rescaled() || inf.Scale != 1000 || nd.Status == DocRejected {
		t.Fatalf("inference %+v status %s", inf, nd.Status)
	}
	for _, f := range nf {
		if f.Field == pdf.FieldEPSBasic && f.Status != pdf.StatusOK {
			t.Errorf("EPS still %s: %s", f.Status, f.CheckNotes)
		}
		if f.Field == pdf.FieldProfitParent && f.Entity == pdf.EntityGroup && f.Months == 6 && f.PeriodEnd.Equal(d(2026, 9, 30)) && f.Value != 23_491_000 {
			t.Errorf("profit %v", f.Value)
		}
	}
	nd2, nf2, _ := RecheckDocument(nd, nf, chotQuote, nil)
	if factsChanged(nf, nf2) || nd2.Status != nd.Status || nd2.StatusReason != nd.StatusReason {
		t.Fatal("recheck is not idempotent")
	}
}

func TestRestoreParserState(t *testing.T) {
	v, s, notes, st := RestoreParserState(23_491_000, 1000, "unit inferred from EPS cross-check: Rs '000 instead of the assumed rupees (median ratio 998 over 4 values); annualised x")
	if v != 23_491 || s != 1 || len(notes) != 1 || notes[0] != pdf.NoteUnitAssumed || st != pdf.StatusNeedsReview {
		t.Fatalf("%v %v %v %v", v, s, notes, st)
	}
	v, s, notes, _ = RestoreParserState(53_658_000, 1000, "unit inferred from EPS cross-check: Rs '000 instead of Rs million stated elsewhere in the document (median ratio 0.001 over 3 values)")
	if v != 53_658_000_000 || s != 1e6 || notes[0] != pdf.NoteUnitFromElsewhere {
		t.Fatalf("%v %v %v", v, s, notes)
	}
	v, s, notes, st = RestoreParserState(5, 1, "EPS 0.13 vs profit / issued shares 0.00 (ratio 996.30)")
	if v != 5 || s != 1 || len(notes) != 0 || st != pdf.StatusOK {
		t.Fatalf("%v %v %v %v", v, s, notes, st)
	}
}
