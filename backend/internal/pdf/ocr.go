package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// OCR fallback for scanned filings. pdftotext finds no text layer in about 4% of CSE interim
// filings (statements photographed or scanned). When pdftoppm and tesseract are installed, the
// statement pages of such a filing are located with a fast low-resolution pass, read again at
// 300 dpi, and rebuilt into the same column layout that `pdftotext -layout` produces, so the
// statement parser and every sanity check run unchanged. Facts read this way carry NoteOCR.

// ErrOCRUnavailable is returned when pdftoppm or tesseract is not on PATH.
var ErrOCRUnavailable = errors.New("OCR unavailable: pdftoppm and tesseract (eng) must be installed")

// OCRMarker starts text produced by OCRText. ParseFiling strips it and marks every fact read
// from such a document with NoteOCR.
const OCRMarker = "[[ocr:tesseract]]"

// NoteOCR is the provenance note attached to facts read by OCR.
const NoteOCR = "read by OCR (tesseract) from a scanned page; digits not verified against a text layer"

// OCR limits: low-resolution pages scanned to find statements, and statement pages read in full.
const (
	ocrMaxScanPages = 30
	ocrMaxPages     = 8
)

// OCRAvailable reports whether the OCR tools are installed.
func OCRAvailable() bool {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return false
	}
	_, err := exec.LookPath("tesseract")
	return err == nil
}

// NeedsOCR reports whether pdftotext output lacks the statements because pages are images:
// the document has almost no text, or it has image pages and no page with a statement heading
// and statement figures. A heading alone is not enough: a contents page lists "Statement of
// Profit or Loss ... 1" while the statements themselves are scanned (KZOO's filings do this).
func NeedsOCR(text string) bool {
	if nonSpace(text) < 200 {
		return true
	}
	for _, p := range strings.Split(text, "\f") {
		if statementHeadingRe.MatchString(p) && amountCount(p) >= minStatementAmounts {
			return false
		}
	}
	return len(imagePages(text)) >= 2
}

// minStatementAmounts is the fewest money amounts a text page needs to count as a statement.
const minStatementAmounts = 12

// amountRe matches amounts as statements print them: grouped thousands (1,234 or (12,345)) or
// a bare number of four or more digits that is not a year.
var amountRe = regexp.MustCompile(`\(?\d{1,3}(?:,\d{3})+(?:\.\d+)?\)?|\b\d{4,}(?:\.\d+)?\b`)

func amountCount(page string) int {
	n := 0
	for _, m := range amountRe.FindAllString(page, -1) {
		if len(m) == 4 && (strings.HasPrefix(m, "19") || strings.HasPrefix(m, "20")) {
			continue // a year such as 2026
		}
		n++
	}
	return n
}

var statementHeadingRe = regexp.MustCompile(`(?i)statements?\s+of\s+(?:profit|comprehensive|financial\s+position|income)|income\s+statement|balance\s+sheet`)

func nonSpace(s string) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// ImagePages returns the 1-based numbers of pages that are (almost certainly) images: no text,
// or only a few short lines without figures, such as the footnotes and "Page 2 of 9" footer
// that some companies type over a scanned statement.
func ImagePages(text string) []int { return imagePages(text) }

// MergeOCR replaces the pages of pdftotext output that OCRText read, keeping the text layer of
// every other page. The result starts with OCRMarker when any page was replaced.
func MergeOCR(text, ocr string) string {
	if !strings.HasPrefix(ocr, OCRMarker) {
		return text
	}
	op := strings.Split(strings.TrimPrefix(strings.TrimPrefix(ocr, OCRMarker), "\n"), "\f")
	tp := strings.Split(text, "\f")
	for len(tp) < len(op) {
		tp = append(tp, "")
	}
	replaced := false
	for i, p := range op {
		if strings.TrimSpace(p) != "" {
			tp[i] = p
			replaced = true
		}
	}
	if !replaced {
		return text
	}
	return OCRMarker + "\n" + strings.Join(tp, "\f")
}

// imagePages returns the 1-based numbers of pages with (almost) no text.
func imagePages(text string) []int {
	var out []int
	for i, p := range strings.Split(text, "\f") {
		if imageLike(p) {
			out = append(out, i+1)
		}
	}
	// pdftotext ends its output with a form feed: the empty tail is not a page.
	if n := len(out); n > 0 && out[n-1] == strings.Count(text, "\f")+1 && strings.HasSuffix(text, "\f") {
		out = out[:n-1]
	}
	return out
}

// imageLike reports whether a text-layer page carries too little to be the page's content: under
// 40 visible characters, or under 300 with at most six text lines and no more than two amounts.
func imageLike(page string) bool {
	ns := nonSpace(page)
	if ns < 40 {
		return true
	}
	if ns >= 300 || amountCount(page) > 2 {
		return false
	}
	lines := 0
	for _, l := range strings.Split(page, "\n") {
		if strings.TrimSpace(l) != "" {
			lines++
		}
	}
	return lines <= 6
}

// OCRText reads the statement pages of a scanned filing. candidates limits the pages considered
// (nil: the first maxPages pages); pages that are not statements are left empty, so page numbers
// match the PDF. The result starts with OCRMarker. It returns ErrOCRUnavailable when the tools
// are missing and an empty string when no statement page was found.
func OCRText(ctx context.Context, pdfBytes []byte, candidates []int, maxPages int) (string, error) {
	if !OCRAvailable() {
		return "", ErrOCRUnavailable
	}
	if maxPages <= 0 || maxPages > ocrMaxScanPages {
		maxPages = ocrMaxScanPages
	}
	dir, err := os.MkdirTemp("", "cse-ocr-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, pdfBytes, 0o600); err != nil {
		return "", err
	}

	if len(candidates) == 0 {
		for p := 1; p <= maxPages; p++ {
			candidates = append(candidates, p)
		}
	}
	// Pass 1: find statement pages at 100 dpi.
	var pages []int
	last := 0
	for _, p := range candidates {
		if p > maxPages {
			break
		}
		img, err := renderPage(ctx, in, dir, p, 100)
		if err != nil {
			if last > 0 && errors.Is(err, errNoPage) {
				break // past the last page
			}
			return "", err
		}
		last = p
		txt, err := tesseract(ctx, img, "3", false)
		if err != nil {
			return "", err
		}
		if isStatementPageOCR(txt) {
			pages = append(pages, p)
		}
		if len(pages) >= ocrMaxPages {
			break
		}
	}
	if len(pages) == 0 {
		return "", nil
	}
	// Pass 2: read the statement pages at 300 dpi with word positions.
	out := make([]string, pages[len(pages)-1])
	for _, p := range pages {
		img, err := renderPage(ctx, in, dir, p, 300)
		if err != nil {
			return "", err
		}
		tsv, err := tesseract(ctx, img, "6", true)
		if err != nil {
			return "", err
		}
		out[p-1] = layoutFromTSV(tsv)
	}
	return OCRMarker + "\n" + strings.Join(out, "\f"), nil
}

var errNoPage = errors.New("page not rendered")

// renderPage rasterises one page to a grayscale PNG and returns its path.
func renderPage(ctx context.Context, pdfPath, dir string, page, dpi int) (string, error) {
	prefix := filepath.Join(dir, fmt.Sprintf("p%d-%d", page, dpi))
	n := strconv.Itoa(page)
	cmd := exec.CommandContext(ctx, "pdftoppm", "-r", strconv.Itoa(dpi), "-gray", "-png", "-singlefile", "-f", n, "-l", n, pdfPath, prefix)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if strings.Contains(errBuf.String(), "Wrong page range") || strings.Contains(errBuf.String(), "first page") {
			return "", errNoPage
		}
		return "", fmt.Errorf("pdftoppm page %d: %v (%s)", page, err, strings.TrimSpace(errBuf.String()))
	}
	img := prefix + ".png"
	if _, err := os.Stat(img); err != nil {
		return "", errNoPage
	}
	return img, nil
}

// tesseract runs English OCR on one image with the given page segmentation mode, returning plain
// text or TSV word boxes. It runs single-threaded to stay gentle on a shared host.
func tesseract(ctx context.Context, img, psm string, tsv bool) (string, error) {
	args := []string{img, "stdout", "-l", "eng", "--psm", psm}
	if tsv {
		args = append(args, "tsv")
	}
	cmd := exec.CommandContext(ctx, "tesseract", args...)
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("tesseract: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

var ocrHeadingRe = regexp.MustCompile(`(?i)statement\s*of\s*(?:the\s*)?([a-z ]{0,40})|income\s*statement|balance\s*sheet`)

// isStatementPageOCR recognises an income statement or statement of financial position in a
// rough low-resolution OCR reading ("STATEMENT OF FROFIT Of LOSS" still counts) that also
// carries a table of figures.
func isStatementPageOCR(txt string) bool {
	digits := 0
	for _, r := range txt {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	if digits < 80 {
		return false
	}
	for _, m := range ocrHeadingRe.FindAllStringSubmatch(txt, -1) {
		if len(m[1]) == 0 {
			return true // "income statement" / "balance sheet"
		}
		w := strings.ToLower(m[1])
		if strings.Contains(w, "cash") || strings.Contains(w, "chang") || strings.Contains(w, "equity") {
			continue
		}
		for _, k := range []string{"loss", "income", "position", "rofit", "comprehensive", "financial"} {
			if strings.Contains(w, k) {
				return true
			}
		}
	}
	return false
}

type ocrWord struct {
	left, top, width, height int
	text                     string
}

// layoutFromTSV rebuilds a page of `pdftotext -layout`-like text from tesseract TSV output:
// words are grouped into tesseract's lines and placed at the character column given by their
// x position, so numbers in the same table column line up across rows.
func layoutFromTSV(tsv string) string {
	type lineKey struct{ block, par, line int }
	lines := map[lineKey][]ocrWord{}
	var widths []float64
	for _, row := range strings.Split(tsv, "\n") {
		f := strings.Split(row, "\t")
		if len(f) < 12 || f[0] != "5" {
			continue
		}
		text := cleanOCRWord(strings.TrimSpace(f[11]))
		if text == "" {
			continue
		}
		atoi := func(s string) int { v, _ := strconv.Atoi(s); return v }
		w := ocrWord{left: atoi(f[6]), top: atoi(f[7]), width: atoi(f[8]), height: atoi(f[9]), text: text}
		k := lineKey{atoi(f[2]), atoi(f[3]), atoi(f[4])}
		lines[k] = append(lines[k], w)
		if n := utf8.RuneCountInString(text); n >= 3 && w.width > 0 {
			widths = append(widths, float64(w.width)/float64(n))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	charW := 20.0
	if len(widths) > 0 {
		sort.Float64s(widths)
		charW = widths[len(widths)/2]
	}
	type outLine struct {
		top   int
		words []ocrWord
	}
	var ls []outLine
	for _, ws := range lines {
		sort.Slice(ws, func(i, j int) bool { return ws[i].left < ws[j].left })
		top := ws[0].top
		for _, w := range ws {
			if w.top < top {
				top = w.top
			}
		}
		ls = append(ls, outLine{top, ws})
	}
	sort.Slice(ls, func(i, j int) bool { return ls[i].top < ls[j].top })
	var b strings.Builder
	for _, l := range ls {
		var line []rune
		for _, w := range l.words {
			col := int(math.Round(float64(w.left) / charW))
			// Right-align numbers on their right edge, as pdftotext does for table columns.
			if _, ok := parseNumericField(field{Text: w.text}); ok {
				end := int(math.Round(float64(w.left+w.width) / charW))
				if c := end - utf8.RuneCountInString(w.text); c > 0 {
					col = c
				}
			}
			if len(line) > 0 && col < len(line)+1 {
				col = len(line) + 1
			}
			for len(line) < col {
				line = append(line, ' ')
			}
			line = append(line, []rune(w.text)...)
		}
		b.WriteString(string(line))
		b.WriteByte('\n')
	}
	return b.String()
}

var ocrDotThousandsRe = regexp.MustCompile(`^\(?\d{1,3}(?:\.\d{3}){2,}\)?$`)

// cleanOCRWord fixes OCR misreadings that would stop a cell from parsing: "1.234.567" for
// "1,234,567", "=" or "_" for a nil dash, and table rules read as "|" or "!" around a number.
// Words that are only rule marks come back empty and are dropped.
func cleanOCRWord(s string) string {
	switch s {
	case "=", "_", "—", "–", "--":
		return "-"
	}
	s = strings.Trim(s, "|!¦[]{}")
	if s == "" {
		return ""
	}
	if ocrDotThousandsRe.MatchString(s) {
		return strings.ReplaceAll(s, ".", ",")
	}
	return s
}
