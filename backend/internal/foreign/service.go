package foreign

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Store is the persistence the collector needs (implemented by db.Repo).
type Store interface {
	DailyReportRecords(ctx context.Context, limit int) ([]ReportRecord, error)
	SaveDailyReport(ctx context.Context, rec ReportRecord) error
	ReplaceForeignHoldings(ctx context.Context, tradeDate string, rows []Holding) error
	ForeignPriorMappings(ctx context.Context) (map[string]string, error)
	CandlesOnDates(ctx context.Context, dates []string) (map[string][]Candle, error)
	ListSecurities(ctx context.Context) ([]cse.Security, error)
}

// Source lists and downloads the reports (implemented by cse.Client with the
// shared limiter).
type Source interface {
	DailyReports(ctx context.Context) ([]cse.DailyReport, error)
	DownloadReport(ctx context.Context, url string, maxBytes int64) ([]byte, error)
}

// Service collects daily reports and stores foreign holdings.
type Service struct {
	Source   Source
	Store    Store
	Calendar *marketcal.Calendar
	// PDFText converts a report PDF to layout text (PDFToText by default).
	PDFText func(ctx context.Context, pdf []byte) (string, error)
	Now     func() time.Time
	// MaxBytes caps a download (cse.DefaultReportMaxBytes by default).
	MaxBytes int64
	// MaxAttempts is how often a failing report is retried (default 4).
	MaxAttempts int
	// MinRows is the fewest parsed rows accepted before a report is treated
	// as a format change and not stored (default 100).
	MinRows int
	Logf    func(format string, args ...any)
}

// NewService wires a collector with defaults.
func NewService(src Source, st Store, cal *marketcal.Calendar) *Service {
	return &Service{Source: src, Store: st, Calendar: cal}
}

// PublishedAfter is the Colombo time of day after which a trading day's report
// is expected (CSE uploads it at about 16:30 to 17:15).
const PublishedAfter = 17*time.Hour + 15*time.Minute

// ErrNotPublished means the latest expected report is not listed yet.
var ErrNotPublished = errors.New("the latest daily report is not published yet")

// CollectResult summarises one collection run.
type CollectResult struct {
	Expected   string         `json:"expected"`   // newest report date expected to be listed
	Listed     int            `json:"listed"`     // reports in cseDailyNew (0 when no request was made)
	Requests   int            `json:"requests"`   // CSE requests made (list + downloads)
	Downloaded int            `json:"downloaded"` // PDFs fetched
	Reports    []ReportRecord `json:"reports"`    // records written by this run
	Note       string         `json:"note,omitempty"`
}

func (s *Service) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
		return
	}
	log.Printf("foreign: "+format, args...)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ExpectedReportDate is the newest trading day whose report should be listed at t.
func ExpectedReportDate(cal *marketcal.Calendar, t time.Time) string {
	if cal == nil {
		cal = marketcal.Default()
	}
	lt := t.In(marketcal.Colombo)
	mid := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, marketcal.Colombo)
	if cal.IsTradingDay(lt) && lt.Sub(mid) >= PublishedAfter {
		return marketcal.DateString(mid)
	}
	return marketcal.DateString(cal.PreviousTradingDay(lt))
}

// Collect makes at most one list request plus one download per listed report
// that is not stored yet. When the expected report is already stored and no
// failed report is due a retry, it makes no request at all.
func (s *Service) Collect(ctx context.Context) (*CollectResult, error) {
	res := &CollectResult{Expected: ExpectedReportDate(s.Calendar, s.now())}
	recs, err := s.Store.DailyReportRecords(ctx, 200)
	if err != nil {
		return res, fmt.Errorf("load report records: %w", err)
	}
	maxAttempts := s.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 4
	}
	byPath := map[string]ReportRecord{}
	haveExpected, retryDue := false, false
	for _, r := range recs {
		byPath[r.SourcePath] = r
		if r.Status == ReportOK && r.ReportDate >= res.Expected {
			haveExpected = true
		}
		if r.Status != ReportOK && r.Attempts < maxAttempts {
			retryDue = true
		}
	}
	if haveExpected && !retryDue {
		res.Note = "report for " + res.Expected + " already stored"
		return res, nil
	}

	listed, err := s.Source.DailyReports(ctx)
	res.Requests++
	if err != nil {
		return res, fmt.Errorf("list daily reports: %w", err)
	}
	res.Listed = len(listed)
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].ReportDate < listed[j].ReportDate })
	var errs []string
	for _, rep := range listed {
		if rep.ReportDate >= res.Expected {
			haveExpected = true
		}
		if prev, ok := byPath[rep.Path]; ok && (prev.Status == ReportOK || prev.Attempts >= maxAttempts) {
			continue
		}
		rec, err := s.fetchAndIngest(ctx, rep)
		res.Requests++
		res.Downloaded++
		res.Reports = append(res.Reports, rec)
		if err != nil {
			errs = append(errs, rep.ReportDate+": "+err.Error())
		}
		if ctx.Err() != nil {
			break
		}
	}
	if len(errs) > 0 {
		return res, errors.New(strings.Join(errs, "; "))
	}
	if !haveExpected {
		return res, ErrNotPublished
	}
	return res, nil
}

func (s *Service) fetchAndIngest(ctx context.Context, rep cse.DailyReport) (ReportRecord, error) {
	rec := ReportRecord{SourcePath: rep.Path, ReportID: rep.ID, ReportDate: rep.ReportDate, URL: rep.URL,
		FileText: rep.FileText, Status: ReportFailed, Unmatched: []string{}}
	if !rep.UploadedAt.IsZero() {
		u := rep.UploadedAt
		rec.UploadedAt = &u
	}
	fail := func(err error) (ReportRecord, error) {
		rec.Error = err.Error()
		rec.FetchedAt = time.Now().UTC()
		if serr := s.Store.SaveDailyReport(ctx, rec); serr != nil {
			s.logf("save report record %s: %v", rep.Path, serr)
		}
		return rec, err
	}
	maxBytes := s.MaxBytes
	if maxBytes <= 0 {
		maxBytes = cse.DefaultReportMaxBytes
	}
	pdf, err := s.Source.DownloadReport(ctx, rep.URL, maxBytes)
	if err != nil {
		return fail(err)
	}
	rec.Bytes = int64(len(pdf))
	toText := s.PDFText
	if toText == nil {
		toText = PDFToText
	}
	text, err := toText(ctx, pdf)
	if err != nil {
		return fail(err)
	}
	out, err := s.Ingest(ctx, rec, text)
	if err != nil {
		return fail(err)
	}
	return out, nil
}

// Ingest parses report text, maps rows to symbols and stores the holdings
// and the report record. rec carries the report's identity (path, date, URL).
func (s *Service) Ingest(ctx context.Context, rec ReportRecord, text string) (ReportRecord, error) {
	parsed, err := Parse(text)
	if err != nil {
		return rec, err
	}
	minRows := s.MinRows
	if minRows <= 0 {
		minRows = 100
	}
	if len(parsed.Rows) < minRows {
		return rec, fmt.Errorf("only %d rows parsed from section 02 (want at least %d): report format may have changed", len(parsed.Rows), minRows)
	}
	if rec.ReportDate == "" {
		rec.ReportDate = parsed.ReportDate
	}
	if parsed.ReportDate != "" && parsed.ReportDate != rec.ReportDate {
		s.logf("%s: page header date %s differs from the listed date %s; using the listed date", rec.SourcePath, parsed.ReportDate, rec.ReportDate)
	}
	matches, err := s.Map(ctx, parsed)
	if err != nil {
		return rec, err
	}
	holdings := HoldingsFromMatches(matches, rec.ReportDate, rec.SourcePath)
	if err := s.Store.ReplaceForeignHoldings(ctx, rec.ReportDate, holdings); err != nil {
		return rec, fmt.Errorf("store holdings: %w", err)
	}
	rec.Status, rec.Error = ReportOK, ""
	rec.RowsParsed, rec.RowsMatched, rec.RowsSkipped = len(parsed.Rows), len(holdings), len(parsed.Skipped)
	rec.Unmatched = UnmatchedLines(matches)
	rec.FetchedAt = time.Now().UTC()
	if err := s.Store.SaveDailyReport(ctx, rec); err != nil {
		return rec, fmt.Errorf("save report record: %w", err)
	}
	s.logf("%s (%s): %d rows parsed, %d matched, %d unmatched, %d incomplete", rec.ReportDate, rec.SourcePath,
		rec.RowsParsed, rec.RowsMatched, len(rec.Unmatched), rec.RowsSkipped)
	return rec, nil
}

// Map loads candles, the security master and earlier mappings and maps the
// parsed rows to symbols.
func (s *Service) Map(ctx context.Context, parsed *Parsed) ([]Match, error) {
	dates := map[string]bool{}
	for _, r := range parsed.Rows {
		dates[r.LastTradedDate] = true
	}
	list := make([]string, 0, len(dates))
	for d := range dates {
		list = append(list, d)
	}
	candles, err := s.Store.CandlesOnDates(ctx, list)
	if err != nil {
		return nil, fmt.Errorf("load candles: %w", err)
	}
	raw, err := s.Store.ListSecurities(ctx)
	if err != nil {
		return nil, fmt.Errorf("load security master: %w", err)
	}
	secs := make([]Security, 0, len(raw))
	for _, r := range raw {
		secs = append(secs, SecurityFromCSE(r))
	}
	prior, err := s.Store.ForeignPriorMappings(ctx)
	if err != nil {
		return nil, fmt.Errorf("load earlier mappings: %w", err)
	}
	return MapRows(MapInput{Rows: parsed.Rows, Caps: parsed.Caps, Candles: candles, Securities: secs, Prior: prior}), nil
}

// UnmatchedLines describes the rows without a symbol.
func UnmatchedLines(matches []Match) []string {
	out := []string{}
	for _, m := range matches {
		if m.Symbol == "" {
			out = append(out, fmt.Sprintf("%s %s (%s, turnover %.1f, last traded %s): %s", m.Name, m.Type, m.Board,
				m.Turnover, m.LastTradedDate, m.Note))
		}
	}
	return out
}

// PDFToText runs pdftotext -layout over the whole document.
func PDFToText(ctx context.Context, pdf []byte) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found on PATH (install poppler / poppler-utils)")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(pdf)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}
