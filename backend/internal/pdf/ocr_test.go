package pdf

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

const q2026SepPeriod = "Interim Financial Statements for the Period ended 30th September 2026"

// GEST Q2 2026/27 is a scanned filing with no text layer. The fixture is tesseract's TSV output
// (word boxes) for the group half of its income statement page, rendered at 300 dpi.
func TestOCRLayoutFromTSV(t *testing.T) {
	page := layoutFromTSV(loadFixture(t, "gest_q2_p2.tsv"))
	if !strings.Contains(page, "STATEMENT") || !strings.Contains(page, "573,250,592") {
		t.Fatalf("layout:\n%s", page)
	}
	fp := ParseFiling(q2026SepPeriod, OCRMarker+"\n"+page)
	if !fp.OCR || !fp.Statements.Supported {
		t.Fatalf("ocr %v supported %v (%s)", fp.OCR, fp.Statements.Supported, fp.Statements.Reason)
	}
	res := fp.Statements
	checkFacts(t, res, []wantFact{
		{FieldRevenue, EntityGroup, 3, d(2026, 9, 30), 573_250_592},
		{FieldRevenue, EntityGroup, 6, d(2026, 9, 30), 1_054_034_650},
		{FieldRevenue, EntityGroup, 12, d(2026, 3, 31), 1_947_403_865},
		{FieldProfit, EntityGroup, 6, d(2026, 9, 30), 37_415_636},
		{FieldEPSBasic, EntityGroup, 3, d(2026, 9, 30), 8.34},
		{FieldEPSBasic, EntityGroup, 6, d(2026, 9, 30), 14.08},
		{FieldEPSBasic, EntityGroup, 6, d(2025, 9, 30), 7.66},
		{FieldEPSBasic, EntityGroup, 12, d(2026, 3, 31), 38.78},
	})
	for _, f := range res.Facts {
		if f.Status != StatusNeedsReview || !strings.Contains(strings.Join(f.Notes, "; "), NoteOCR) {
			t.Errorf("OCR fact without OCR provenance: %+v", f)
		}
		if !PerShareField(f.Field) && f.Scale != 1 {
			t.Errorf("%s scale %v: \"All amounts in Sri Lankan Rupees\" states rupees", f.Field, f.Scale)
		}
	}
}

func TestOCRHelpers(t *testing.T) {
	for in, want := range map[string]string{
		"1.054.034.650": "1,054,034,650", "(1.250.957)": "(1,250,957)", "=": "-", "|": "",
		"1,463,985|": "1,463,985", "8.34": "8.34", "30.09.2026": "30.09.2026",
	} {
		if got := cleanOCRWord(in); got != want {
			t.Errorf("cleanOCRWord(%q) = %q, want %q", in, got, want)
		}
	}
	if !isStatementPageOCR("STATEMENT OF FROFIT Of LOSS AND OTHER COMPREHENSIVE INCOME " + strings.Repeat("1,234 ", 30)) {
		t.Error("misread income statement heading not recognised")
	}
	if isStatementPageOCR("STATEMENT OF CASH FLOWS " + strings.Repeat("1,234 ", 30)) {
		t.Error("cash flow statement taken for a primary statement")
	}
	if isStatementPageOCR("STATEMENT OF FINANCIAL POSITION (narrative page)") {
		t.Error("page without figures taken for a statement")
	}
	if !NeedsOCR("\f\f  \f") || NeedsOCR(loadFixture(t, "calt_q2.txt")) {
		t.Error("NeedsOCR")
	}
	text := "cover letter with enough words " + strings.Repeat("word ", 60) + "\f\f\fnotes page " + strings.Repeat("word ", 30) + "\f"
	if !NeedsOCR(text) || len(ImagePages(text)) != 2 {
		t.Errorf("partly scanned: NeedsOCR %v image pages %v", NeedsOCR(text), ImagePages(text))
	}
	merged := MergeOCR(text, OCRMarker+"\n\fOCR PAGE TWO\f")
	if !strings.HasPrefix(merged, OCRMarker+"\n") || !strings.Contains(merged, "\fOCR PAGE TWO\f") || !strings.Contains(merged, "cover letter") {
		t.Errorf("merge: %q", merged)
	}
	if MergeOCR(text, "") != text {
		t.Error("empty OCR result must leave the text unchanged")
	}
}

// TestOCRTextScannedPDF runs the real tools when OCR_TEST_PDF names a scanned filing (skipped
// otherwise; CI has no tesseract and no PDFs are committed).
func TestOCRTextScannedPDF(t *testing.T) {
	path := os.Getenv("OCR_TEST_PDF")
	if path == "" {
		t.Skip("set OCR_TEST_PDF to a scanned CSE filing to run")
	}
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract not installed")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	txt, err := OCRText(context.Background(), b, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	fp := ParseFiling(q2026SepPeriod, txt)
	if !fp.OCR || len(fp.Statements.Facts) == 0 {
		t.Fatalf("ocr %v facts %d (%s)", fp.OCR, len(fp.Statements.Facts), fp.Statements.Reason)
	}
}
