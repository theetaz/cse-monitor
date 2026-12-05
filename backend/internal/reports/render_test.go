package reports

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"
)

var outlineRe = regexp.MustCompile(`(?s)/Parent \d+ 0 R.{0,200}?/Title <FEFF([0-9A-F]*)>`)

// outlines returns the bookmark titles of a PDF in file order.
func outlines(t *testing.T, pdf []byte) []string {
	t.Helper()
	var out []string
	for _, m := range outlineRe.FindAllSubmatch(pdf, -1) {
		raw, err := hex.DecodeString(string(m[1]))
		if err != nil {
			t.Fatalf("bad outline hex: %v", err)
		}
		u := make([]uint16, len(raw)/2)
		for i := range u {
			u[i] = uint16(raw[2*i])<<8 | uint16(raw[2*i+1])
		}
		out = append(out, string(utf16.Decode(u)))
	}
	return out
}

func checkPDF(t *testing.T, name string, r Rendered, want []string) {
	t.Helper()
	pdf := r.PDF
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf[len(pdf)-32:], []byte("%%EOF")) {
		t.Fatalf("%s: not a complete PDF", name)
	}
	if strings.Join(r.Sections, "|") != strings.Join(want, "|") {
		t.Errorf("%s sections = %v, want %v", name, r.Sections, want)
	}
	if got := outlines(t, pdf); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s bookmarks = %v, want %v", name, got, want)
	}
	if bytes.Contains(pdf, []byte("/Subtype /Image")) {
		t.Errorf("%s embeds a raster image; charts must be vector", name)
	}
	if n := bytes.Count(pdf, []byte("/Type /Page\n")) + bytes.Count(pdf, []byte("/Type /Page ")); n != r.Pages && n != 0 {
		t.Logf("%s: page objects %d, pages %d", name, n, r.Pages)
	}
	if r.Pages < 2 {
		t.Errorf("%s: %d pages, expected the report to run over at least two", name, r.Pages)
	}
	if dir := os.Getenv("REPORTS_SNAPSHOT_DIR"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, name+".pdf"), pdf, 0o644)
	}
}

func TestRenderTearSheetSnapshot(t *testing.T) {
	r, err := RenderTearSheet(BuildTearSheet(tearSheetFixture()))
	if err != nil {
		t.Fatal(err)
	}
	checkPDF(t, "tearsheet", r, TearSheetSections)
}

func TestRenderTearSheetWithoutData(t *testing.T) {
	ts := BuildTearSheet(TearSheetInputs{Symbol: "XYZ.N0000", Now: fixedNow, FinancialsErr: "no filings"})
	r, err := RenderTearSheet(ts)
	if err != nil {
		t.Fatal(err)
	}
	// Every section is still printed, with its reason.
	if strings.Join(r.Sections, "|") != strings.Join(TearSheetSections, "|") {
		t.Fatalf("sections = %v", r.Sections)
	}
}

func TestRenderMarketWrapSnapshot(t *testing.T) {
	r, err := RenderMarketWrap(BuildMarketWrap(wrapFixture()))
	if err != nil {
		t.Fatal(err)
	}
	checkPDF(t, "marketwrap", r, MarketWrapSections)
}
