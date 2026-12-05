package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound is returned by Download for an HTTP 404 (not worth retrying).
var ErrNotFound = errors.New("pdf not found")

// FilingParse is everything extracted from one CSE interim filing.
type FilingParse struct {
	Statements   *StatementParse    `json:"statements"`
	Shareholders []ShareholderTable `json:"shareholders"`
	TextChars    int                `json:"textChars"`
	OCR          bool               `json:"ocr"` // text was read by OCR from scanned pages
}

// ParseFiling extracts statements and Top-20 shareholder tables from pdftotext -layout output,
// or from OCRText output (which starts with OCRMarker). Every fact read by OCR carries NoteOCR
// and is flagged for review: OCR can misread a digit in a way no cross-check catches.
func ParseFiling(title, text string) *FilingParse {
	ocr := strings.HasPrefix(text, OCRMarker)
	if ocr {
		text = strings.TrimPrefix(strings.TrimPrefix(text, OCRMarker), "\n")
	}
	st := ParseStatements(title, text)
	if ocr {
		for i := range st.Facts {
			st.Facts[i].AddNote(StatusNeedsReview, NoteOCR)
		}
		st.Warnings = append(st.Warnings, "statements read by OCR from scanned pages")
	}
	return &FilingParse{
		Statements:   st,
		Shareholders: ParseShareholderTables(text, st.PeriodEnd),
		TextChars:    len(text),
		OCR:          ocr,
	}
}

// ClassifyDocType categorises a CSE filing title as "quarterly", "annual" or "other".
func ClassifyDocType(title string) string {
	low := strings.ToLower(title)
	if strings.Contains(low, "annual report") || strings.Contains(low, "annual financial") {
		return "annual"
	}
	if strings.Contains(low, "interim") || strings.Contains(low, "quarter") || strings.Contains(low, "3 months") ||
		strings.Contains(low, "6 months") || strings.Contains(low, "9 months") || strings.Contains(low, "financial statement") {
		return "quarterly"
	}
	return "other"
}

// Download fetches an official CSE PDF from cdn.cse.lk (other hosts are refused).
func Download(ctx context.Context, client *http.Client, pdfURL string) ([]byte, error) {
	if !strings.HasPrefix(pdfURL, "https://cdn.cse.lk/") {
		return nil, fmt.Errorf("only official https://cdn.cse.lk/ report URLs are allowed")
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pdfURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download pdf: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download pdf: http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPDFBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read pdf: %w", err)
	}
	if len(b) > maxPDFBytes {
		return nil, fmt.Errorf("pdf larger than %d MiB; skipped", maxPDFBytes>>20)
	}
	return b, nil
}

// ExtractText runs pdftotext -layout over the first maxPages pages. Pages are separated by \f.
func ExtractText(ctx context.Context, pdfBytes []byte, maxPages int) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found on PATH (install poppler / poppler-utils)")
	}
	if maxPages <= 0 {
		maxPages = 80
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-f", "1", "-l", strconv.Itoa(maxPages), "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(pdfBytes)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext failed: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}
