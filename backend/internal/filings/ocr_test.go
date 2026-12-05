package filings

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// A filing whose statements were read by OCR is stored with OCR provenance on every fact and
// on the document, and goes through the same checks (here: flagged for review).
func TestSyncStoresOCRProvenance(t *testing.T) {
	t.Setenv("FILINGS_OCR", "off") // the fake fetcher stands in for OCR; never call the tools
	src := fakeSource{
		"CALT.N0000": {{ID: 7, Type: "quarterly", Title: titleQ, UploadedDate: "2026-10-27", PDFURL: cdn + "calt.pdf"}},
		"SCAN.N0000": {{ID: 6, Type: "quarterly", Title: titleQ, UploadedDate: "2026-11-12", PDFURL: cdn + "scan.pdf"}},
	}
	fetch := &fakeFetcher{calls: map[string]int{}, texts: map[string]string{
		cdn + "calt.pdf": pdf.OCRMarker + "\n" + fixture(t, "calt_q2.txt"),
		cdn + "scan.pdf": " \f \f ",
	}}
	store := newFakeStore()
	sy := &Syncer{Source: src, Fetcher: fetch, Store: store,
		Quotes: func(string) QuoteRef {
			return QuoteRef{Price: 43.1, MarketCap: 43.1 * 329_400_000, Shares: 329_400_000}
		},
		Now: func() time.Time { return d(2026, 12, 5) }}
	rep := sy.SyncFilings(context.Background(), []string{"CALT.N0000", "SCAN.N0000"}, Options{MaxDocs: 5})
	if rep.Failed != 0 {
		t.Fatalf("report %+v", rep)
	}
	doc := store.docs["CALT.N0000|"+cdn+"calt.pdf"]
	if doc.Status != DocNeedsReview || !strings.HasPrefix(doc.StatusReason, "statements read by OCR") {
		t.Fatalf("doc %s %q", doc.Status, doc.StatusReason)
	}
	facts := store.facts["CALT.N0000|"+cdn+"calt.pdf"]
	if len(facts) < 10 {
		t.Fatalf("%d facts", len(facts))
	}
	for _, f := range facts {
		if f.Status == pdf.StatusOK || !strings.Contains(f.CheckNotes, pdf.NoteOCR) {
			t.Fatalf("fact without OCR provenance: %+v", f)
		}
	}
	if s := store.docs["SCAN.N0000|"+cdn+"scan.pdf"]; s.Status != DocNoText || !strings.Contains(s.StatusReason, "OCR not available") {
		t.Fatalf("scan doc %s %q", s.Status, s.StatusReason)
	}
}
