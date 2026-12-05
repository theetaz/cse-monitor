package filings

import (
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// crossHistory is two neighbouring quarterly filings (September 2025 and March 2026) of a
// company with quarterly revenue near 5 billion and total assets near 40 billion, in rupees.
func crossHistory() []db.FilingFact {
	sep, mar := "https://cdn.cse.lk/x-sep-2025.pdf", "https://cdn.cse.lk/x-mar-2026.pdf"
	h := func(url string, field, entity string, months int, end time.Time, v float64, comp bool) db.FilingFact {
		return db.FilingFact{PDFURL: url, Field: field, Entity: entity, Months: months, PeriodEnd: end, Value: v, Scale: 1000, Comparative: comp, Status: pdf.StatusOK}
	}
	return []db.FilingFact{
		h(sep, pdf.FieldRevenue, "group", 3, d(2025, 9, 30), 4.8e9, false),
		h(sep, pdf.FieldRevenue, "company", 3, d(2025, 9, 30), 1.9e9, false),
		h(sep, pdf.FieldTotalAssets, "group", 0, d(2025, 9, 30), 39e9, false),
		h(sep, pdf.FieldTotalEquity, "group", 0, d(2025, 9, 30), 20e9, false),
		h(mar, pdf.FieldRevenue, "group", 3, d(2026, 3, 31), 5.2e9, false),
		h(mar, pdf.FieldRevenue, "company", 3, d(2026, 3, 31), 2.1e9, false),
		h(mar, pdf.FieldTotalAssets, "group", 0, d(2026, 3, 31), 41e9, false),
		h(mar, pdf.FieldTotalEquity, "group", 0, d(2026, 3, 31), 21e9, false),
	}
}

// crossDecFacts is the December 2025 filing read in rupees although its figures are Rs '000.
func crossDecFacts(note string) []pdf.Fact {
	facts := []pdf.Fact{
		fact(pdf.FieldRevenue, "group", 3, d(2025, 12, 31), 5_010_000),
		fact(pdf.FieldRevenue, "company", 3, d(2025, 12, 31), 2_000_000),
		fact(pdf.FieldProfit, "group", 3, d(2025, 12, 31), 410_000),
		fact(pdf.FieldTotalAssets, "group", 0, d(2025, 12, 31), 40_100_000),
		fact(pdf.FieldTotalEquity, "group", 0, d(2025, 12, 31), 20_500_000),
	}
	for i := range facts {
		facts[i].Scale = 1
		if note != "" {
			facts[i].AddNote(pdf.StatusNeedsReview, note)
		}
	}
	return facts
}

func TestCrossPeriodCorrectsAssumedUnit(t *testing.T) {
	facts := crossDecFacts(pdf.NoteUnitAssumed)
	res := CheckCrossPeriod(facts, QuoteRef{}, crossHistory())
	if len(res) != 1 || res[0].Factor != 1000 {
		t.Fatalf("results %+v", res)
	}
	rev := findFact(facts, pdf.FieldRevenue, "group", 3, d(2025, 12, 31))
	if rev.Value != 5_010_000_000 || rev.Scale != 1000 || rev.Status != pdf.StatusOK {
		t.Fatalf("revenue %+v", rev)
	}
	// Facts that are not used to measure the offset move with their group.
	if p := findFact(facts, pdf.FieldProfit, "group", 3, d(2025, 12, 31)); p.Value != 410_000_000 {
		t.Fatalf("profit %v", p.Value)
	}
	notes := strings.Join(rev.Notes, "; ")
	if hasNote(rev, pdf.NoteUnitAssumed) || !strings.Contains(notes, "Rs '000 instead of rupees") {
		t.Fatalf("notes %q", notes)
	}
}

func TestCrossPeriodFlagsStatedUnitWithoutExactPeriods(t *testing.T) {
	// The filing states "Rs." and only neighbouring periods disagree: not enough to override it.
	facts := crossDecFacts("")
	res := CheckCrossPeriod(facts, QuoteRef{}, crossHistory())
	if len(res) != 1 || res[0].Factor != 0 || !res[0].Flagged {
		t.Fatalf("results %+v", res)
	}
	rev := findFact(facts, pdf.FieldRevenue, "group", 3, d(2025, 12, 31))
	if rev.Value != 5_010_000 || rev.Status != pdf.StatusNeedsReview {
		t.Fatalf("revenue %+v", rev)
	}
}

func TestCrossPeriodCorrectsStatedUnitWithExactPeriods(t *testing.T) {
	// KGAL: two other filings report the very same periods (as comparatives) 1,000× larger.
	facts := crossDecFacts("")
	for i := range facts {
		facts[i].PeriodEnd = d(2025, 9, 30)
	}
	facts[0].Comparative = false
	hist := crossHistory()
	for _, url := range []string{"https://cdn.cse.lk/x-sep-2026.pdf", "https://cdn.cse.lk/x-dec-2026.pdf"} {
		for _, h := range crossHistory()[:4] {
			h.PDFURL, h.Comparative = url, true
			hist = append(hist, h)
		}
	}
	// Their own current periods (so each counts as an independent filing).
	hist = append(hist,
		db.FilingFact{PDFURL: "https://cdn.cse.lk/x-sep-2026.pdf", Field: pdf.FieldRevenue, Entity: "group", Months: 3, PeriodEnd: d(2026, 9, 30), Value: 5.5e9, Status: pdf.StatusOK},
		db.FilingFact{PDFURL: "https://cdn.cse.lk/x-dec-2026.pdf", Field: pdf.FieldRevenue, Entity: "group", Months: 3, PeriodEnd: d(2026, 12, 31), Value: 5.6e9, Status: pdf.StatusOK},
	)
	// The September 2025 filing itself is another upload of this document.
	var others []db.FilingFact
	for _, h := range hist {
		if !strings.HasSuffix(h.PDFURL, "x-sep-2025.pdf") {
			others = append(others, h)
		}
	}
	res := CheckCrossPeriod(facts, QuoteRef{}, others)
	if len(res) != 1 || res[0].Factor != 1000 || res[0].Exact < 2 {
		t.Fatalf("results %+v", res)
	}
}

func TestCrossPeriodKeepsInferredUnit(t *testing.T) {
	// Per-share cross-checks established the unit; neighbours alone do not override that.
	facts := crossDecFacts(pdf.NoteUnitAssumed)
	for i := range facts {
		facts[i].Notes = []string{noteInferredPrefix + "Rs (EPS check)"}
		facts[i].Status = pdf.StatusOK
	}
	res := CheckCrossPeriod(facts, QuoteRef{}, crossHistory())
	if len(res) != 1 || res[0].Factor != 0 || !res[0].Flagged {
		t.Fatalf("results %+v", res)
	}
}

func TestCrossPeriodMarketCapDecides(t *testing.T) {
	// The stated-unit filing is corrected when its equity would imply P/B of 1,000.
	facts := crossDecFacts("")
	q := QuoteRef{Price: 100, Shares: 200_000_000, MarketCap: 20e9}
	res := CheckCrossPeriod(facts, q, crossHistory())
	if len(res) != 1 || res[0].Factor != 1000 {
		t.Fatalf("results %+v", res)
	}
}

func TestCrossPeriodFlagsSingleOutlier(t *testing.T) {
	// One balance-sheet total misread (241,910 for 40 billion) in an otherwise consistent filing.
	facts := crossDecFacts("")
	for i := range facts {
		facts[i].Value *= 1000
		facts[i].Scale = 1000
	}
	ta := findFact(facts, pdf.FieldTotalAssets, "group", 0, d(2025, 12, 31))
	ta.Value = 241_910
	if res := CheckCrossPeriod(facts, QuoteRef{}, crossHistory()); len(res) != 0 {
		t.Fatalf("results %+v", res)
	}
	if ta.Status != pdf.StatusNeedsReview || !strings.Contains(strings.Join(ta.Notes, ";"), "misread") {
		t.Fatalf("total assets %+v", ta)
	}
	if rev := findFact(facts, pdf.FieldRevenue, "group", 3, d(2025, 12, 31)); rev.Status != pdf.StatusOK {
		t.Fatalf("revenue flagged: %v", rev.Notes)
	}
	// A profit line between neighbours is never judged: quarterly profit swings too much.
	p := findFact(facts, pdf.FieldProfit, "group", 3, d(2025, 12, 31))
	p.Value, p.Notes, p.Status = 400, nil, pdf.StatusOK
	hist := append(crossHistory(),
		db.FilingFact{PDFURL: "https://cdn.cse.lk/x-sep-2025.pdf", Field: pdf.FieldProfit, Entity: "group", Months: 3, PeriodEnd: d(2025, 9, 30), Value: 4e8, Status: pdf.StatusOK},
		db.FilingFact{PDFURL: "https://cdn.cse.lk/x-mar-2026.pdf", Field: pdf.FieldProfit, Entity: "group", Months: 3, PeriodEnd: d(2026, 3, 31), Value: 4e8, Status: pdf.StatusOK},
	)
	CheckCrossPeriod(facts, QuoteRef{}, hist)
	if p.Status != pdf.StatusOK {
		t.Fatalf("profit flagged: %v", p.Notes)
	}
}

func TestCrossPeriodRecheckIsIdempotent(t *testing.T) {
	facts := crossDecFacts(pdf.NoteUnitAssumed)
	url := "https://cdn.cse.lk/x-dec-2025.pdf"
	stored := make([]db.FilingFact, 0, len(facts))
	for _, f := range facts {
		stored = append(stored, db.FilingFact{
			PDFURL: url, Field: f.Field, Entity: f.Entity, Months: f.Months, PeriodEnd: f.PeriodEnd, Comparative: f.Comparative,
			Value: f.Value, Unit: f.Unit, Scale: f.Scale, Status: f.Status, CheckNotes: strings.Join(f.Notes, "; "),
		})
	}
	doc := db.FilingDocument{PDFURL: url, Status: DocNeedsReview}
	doc, once, _ := RecheckDocument(doc, stored, QuoteRef{}, crossHistory())
	if once[0].Value != 5_010_000_000 || once[0].Status != pdf.StatusOK || !strings.Contains(doc.StatusReason, noteCrossPrefix) {
		t.Fatalf("first recheck %+v / %q", once[0], doc.StatusReason)
	}
	_, twice, _ := RecheckDocument(doc, once, QuoteRef{}, crossHistory())
	if factsChanged(once, twice) {
		t.Fatalf("second recheck changed facts:\n%+v\n%+v", once, twice)
	}
	// Restoring yields the parser's reading and doubt.
	v, s, notes, st := RestoreParserState(once[0].Value, once[0].Scale, once[0].CheckNotes)
	if v != 5_010_000 || s != 1 || st != pdf.StatusNeedsReview || len(notes) != 1 || notes[0] != pdf.NoteUnitAssumed {
		t.Fatalf("restored %v %v %v %v", v, s, notes, st)
	}
}

func TestRestoreKeepsOCRProvenance(t *testing.T) {
	// TKYO's scanned filing: a recheck must not promote OCR-read digits to verified.
	notes := pdf.NoteOCR + "; " + noteInferredPrefix + "Rs '000 (EPS check)"
	v, s, got, st := RestoreParserState(1_960_000, 1000, notes)
	if v != 1_960_000 || s != 1000 || st != pdf.StatusNeedsReview || !strings.Contains(strings.Join(got, ";"), pdf.NoteOCR) {
		t.Fatalf("restored %v %v %v %v", v, s, got, st)
	}
	if _, _, got, st := RestoreParserState(5, 1, ""); st != pdf.StatusOK || len(got) != 0 {
		t.Fatalf("plain fact %v %v", got, st)
	}
}
