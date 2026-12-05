package filings

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// ParserVersion is stored with every parsed document; documents from an older parser are re-parsed.
const ParserVersion = pdf.StatementParserVersion

// Source lists a company's filings (cse.Client satisfies it).
type Source interface {
	CompanyFinancials(ctx context.Context, symbol string) ([]cse.FinancialReport, error)
}

// Fetcher returns the pdftotext -layout text of a filing.
type Fetcher interface {
	Text(ctx context.Context, pdfURL string) (string, error)
}

// Store is the persistence used by the sync job (*db.Repo satisfies it).
type Store interface {
	GetFilingDocument(ctx context.Context, symbol, pdfURL string) (*db.FilingDocument, error)
	SaveFilingParse(ctx context.Context, doc db.FilingDocument, facts []db.FilingFact) error
	ListFilingFacts(ctx context.Context, symbol string) ([]db.FilingFact, error)
	SaveShareholderSnapshot(ctx context.Context, symbol string, asOf time.Time, rows []db.ShareholderSnapshotRow) error
}

// Options tune a sync run. Zero values pick the defaults.
type Options struct {
	MaxDocs       int  // most recent filings per symbol (default 5, env FILINGS_MAX_DOCS)
	IncludeAnnual bool // also parse annual reports (large; off by default)
	Force         bool // re-parse documents already parsed by the current parser
	MaxPages      int  // pages handed to pdftotext (default 60)
}

func (o Options) withDefaults() Options {
	if o.MaxDocs <= 0 {
		o.MaxDocs = 5
		if v, err := strconv.Atoi(os.Getenv("FILINGS_MAX_DOCS")); err == nil && v > 0 && v <= 20 {
			o.MaxDocs = v
		}
	}
	if o.MaxPages <= 0 {
		o.MaxPages = 60
	}
	return o
}

// Report summarises a sync run.
type Report struct {
	Symbols      int            `json:"symbols"`
	Listed       int            `json:"listed"`  // filings considered
	Parsed       int            `json:"parsed"`  // documents parsed and stored
	Skipped      int            `json:"skipped"` // already parsed by the current parser
	Failed       int            `json:"failed"`
	Shareholders int            `json:"shareholders"` // Top-20 snapshots stored
	Requests     int            `json:"requests"`     // upstream requests (cse.lk + cdn.cse.lk)
	ByStatus     map[string]int `json:"byStatus"`
	Errors       []string       `json:"errors,omitempty"`
	Duration     string         `json:"duration"`
}

func (r *Report) errorf(format string, a ...any) {
	if len(r.Errors) < 50 {
		r.Errors = append(r.Errors, fmt.Sprintf(format, a...))
	}
}

// Syncer downloads, parses, checks and stores CSE filings. It is safe for concurrent use, but
// all upstream requests share one rate limiter.
type Syncer struct {
	Source  Source
	Fetcher Fetcher
	Store   Store
	Limiter *Limiter
	// Quotes returns market data for sanity checks (may be nil).
	Quotes func(symbol string) QuoteRef
	Now    func() time.Time
	// OnText, when set, receives the text of every filing read (used to store the public-holding
	// disclosure without downloading the PDF again).
	OnText func(ctx context.Context, sym string, f cse.FinancialReport, text string)

	mu       sync.Mutex
	textMemo map[string]string // pdf URL -> text, for share classes that list the same filing
}

// NewSyncer wires a Syncer to the CSE client, cdn.cse.lk and PostgreSQL. Its limiter defers to
// cse.SharedLimiter(), so filing lists and PDF downloads share the process-wide request budget.
func NewSyncer(src Source, store Store, quotes func(string) QuoteRef) *Syncer {
	lim := SharedLimiter()
	return &Syncer{
		Source:  src,
		Fetcher: &CDNFetcher{Client: &http.Client{Timeout: 90 * time.Second}, Limiter: lim, CacheDir: TextCacheDir()},
		Store:   store,
		Limiter: lim,
		Quotes:  quotes,
	}
}

// CDNFetcher downloads official PDFs from cdn.cse.lk under the shared limiter and runs pdftotext.
type CDNFetcher struct {
	Client   *http.Client
	Limiter  *Limiter
	MaxPages int
	// CacheDir, when set (env FILINGS_TEXT_CACHE), keeps the extracted text of every filing read
	// so a later re-parse (a new parser version, a forced run) reads it without downloading the
	// PDF again. It is a local development aid; the directory is never committed.
	CacheDir string
}

// TextCacheDir returns FILINGS_TEXT_CACHE (empty: no cache).
func TextCacheDir() string { return strings.TrimSpace(os.Getenv("FILINGS_TEXT_CACHE")) }

func (f *CDNFetcher) cachePath(pdfURL string, maxPages int) string {
	if f.CacheDir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pdfURL))
	return filepath.Join(f.CacheDir, fmt.Sprintf("%x_p%d.txt", sum[:10], maxPages))
}

// Text downloads a filing (rate limited, retried with backoff) and extracts its text.
func (f *CDNFetcher) Text(ctx context.Context, pdfURL string) (string, error) {
	maxPages := f.MaxPages
	if maxPages <= 0 {
		maxPages = 60
	}
	if p := f.cachePath(pdfURL, maxPages); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			return string(b), nil
		}
	}
	text, err := f.download(ctx, pdfURL, maxPages)
	if err == nil {
		if p := f.cachePath(pdfURL, maxPages); p != "" && os.MkdirAll(f.CacheDir, 0o755) == nil {
			if werr := os.WriteFile(p, []byte(text), 0o644); werr != nil {
				log.Printf("filings: text cache: %v", werr)
			}
		}
	}
	return text, err
}

func (f *CDNFetcher) download(ctx context.Context, pdfURL string, maxPages int) (string, error) {
	var body []byte
	err := withRetry(ctx, f.Limiter, 3, func() error {
		dctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		b, err := pdf.Download(dctx, f.Client, pdfURL)
		body = b
		return err
	})
	if err != nil {
		return "", err
	}
	ectx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	text, err := pdf.ExtractText(ectx, body, maxPages)
	if err != nil || !OCREnabled() || !pdf.NeedsOCR(text) {
		return text, err
	}
	// Scanned filing: read the statement pages by OCR (only image pages when some pages have text).
	var candidates []int
	if strings.TrimSpace(text) != "" && len(strings.Fields(text)) > 40 {
		candidates = pdf.ImagePages(text)
	}
	octx, ocancel := context.WithTimeout(ctx, 5*time.Minute)
	defer ocancel()
	ocr, oerr := pdf.OCRText(octx, body, candidates, maxPages)
	if oerr != nil {
		if !errors.Is(oerr, pdf.ErrOCRUnavailable) {
			log.Printf("filings: OCR of %s failed: %v", pdfURL, oerr)
		}
		return text, nil // stored as no_text / unsupported, retried on the next parser version
	}
	return pdf.MergeOCR(text, ocr), nil
}

// OCREnabled reports whether scanned filings are read by OCR: on unless FILINGS_OCR is "off",
// "0" or "false", and only when pdftoppm and tesseract are installed.
func OCREnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("FILINGS_OCR"))) {
	case "off", "0", "false", "no":
		return false
	}
	return pdf.OCRAvailable()
}

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Syncer) quote(symbol string) QuoteRef {
	if s.Quotes == nil {
		return QuoteRef{}
	}
	return s.Quotes(symbol)
}

// SyncFilings parses the most recent interim filings of each symbol, stores every extracted
// number with its provenance and check status, and stores the Top-20 shareholder table found in
// each filing. Documents already parsed by the current parser are skipped unless opts.Force.
func (s *Syncer) SyncFilings(ctx context.Context, symbols []string, opts Options) Report {
	return s.run(ctx, symbols, opts.withDefaults(), false)
}

// SyncShareholders parses only the latest interim filing of each symbol (the one carrying the
// current Top-20 table). Its statements are stored as well, since the parse is shared.
func (s *Syncer) SyncShareholders(ctx context.Context, symbols []string, opts Options) Report {
	opts = opts.withDefaults()
	opts.MaxDocs = 1
	return s.run(ctx, symbols, opts, true)
}

func (s *Syncer) run(ctx context.Context, symbols []string, opts Options, shareholdersOnly bool) Report {
	start := s.now()
	rep := Report{ByStatus: map[string]int{}}
	before := 0
	if s.Limiter != nil {
		before = s.Limiter.Requests()
	}
	s.mu.Lock()
	s.textMemo = map[string]string{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.textMemo = nil
		s.mu.Unlock()
	}()

	for _, raw := range symbols {
		if ctx.Err() != nil {
			rep.errorf("cancelled: %v", ctx.Err())
			break
		}
		sym := strings.ToUpper(strings.TrimSpace(raw))
		if sym == "" || CompanionLine(sym) {
			continue
		}
		rep.Symbols++
		docs, err := s.listFilings(ctx, sym, opts)
		if err != nil {
			rep.Failed++
			rep.errorf("%s: list filings: %v", sym, err)
			continue
		}
		rep.Listed += len(docs)
		for _, f := range docs {
			if ctx.Err() != nil {
				break
			}
			if !opts.Force {
				prev, err := s.Store.GetFilingDocument(ctx, sym, f.PDFURL)
				if err == nil && prev != nil && prev.ParserVersion >= ParserVersion && prev.Status != DocFailed &&
					(!shareholdersOnly || prev.ShareholdersStatus != "") {
					rep.Skipped++
					continue
				}
			}
			status, nSh, err := s.processDocument(ctx, sym, f, opts)
			rep.ByStatus[status]++
			rep.Shareholders += nSh
			if err != nil {
				rep.Failed++
				rep.errorf("%s %s: %v", sym, f.PDFURL, err)
				continue
			}
			rep.Parsed++
		}
	}
	if s.Limiter != nil {
		rep.Requests = s.Limiter.Requests() - before
	}
	rep.Duration = s.now().Sub(start).Round(time.Second).String()
	return rep
}

func (s *Syncer) listFilings(ctx context.Context, sym string, opts Options) ([]cse.FinancialReport, error) {
	var all []cse.FinancialReport
	call := func() error {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		var err error
		all, err = s.Source.CompanyFinancials(cctx, sym)
		return err
	}
	var err error
	if s.Limiter != nil {
		err = withRetry(ctx, s.Limiter, 3, call)
	} else {
		err = call()
	}
	if err != nil {
		return nil, err
	}
	return SelectFilings(all, opts.MaxDocs, opts.IncludeAnnual), nil
}

// CompanionLine reports a rights or warrant line (NTB.R0000, …). CSE lists the issuer's filings
// under it as well, but it has no statements or shareholder register of its own, so the sync
// skips it rather than store copies of the ordinary Top-20 table under it.
func CompanionLine(sym string) bool {
	switch cse.ParseShareClass(sym).Code {
	case "R", "W":
		return true
	}
	return false
}

// SelectFilings keeps official cdn.cse.lk interim filings (and annual reports when asked), newest
// upload first, at most max of them.
func SelectFilings(all []cse.FinancialReport, max int, includeAnnual bool) []cse.FinancialReport {
	var out []cse.FinancialReport
	seen := map[string]bool{}
	for _, f := range all {
		if !strings.HasPrefix(f.PDFURL, "https://cdn.cse.lk/") || seen[f.PDFURL] {
			continue
		}
		if f.Type == "annual" && !includeAnnual {
			continue
		}
		seen[f.PDFURL] = true
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UploadedDate > out[j].UploadedDate })
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

func (s *Syncer) text(ctx context.Context, pdfURL string) (string, error) {
	s.mu.Lock()
	if t, ok := s.textMemo[pdfURL]; ok {
		s.mu.Unlock()
		return t, nil
	}
	s.mu.Unlock()
	t, err := s.Fetcher.Text(ctx, pdfURL)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	if s.textMemo != nil && len(s.textMemo) < 64 {
		s.textMemo[pdfURL] = t
	}
	s.mu.Unlock()
	return t, nil
}

// ReparseDocument downloads (or reads from the text cache) and re-parses one stored filing
// without listing the company's filings first: one upstream request at most. It returns the
// stored document status.
func (s *Syncer) ReparseDocument(ctx context.Context, doc db.FilingDocument) (string, error) {
	f := cse.FinancialReport{ID: doc.CSEDocID, Title: doc.Title, PDFURL: doc.PDFURL, UploadedDate: doc.UploadedDate}
	if doc.DocType == "annual" {
		f.Type = "annual"
	}
	status, _, err := s.processDocument(ctx, strings.ToUpper(doc.Symbol), f, Options{}.withDefaults())
	return status, err
}

// processDocument parses one filing and stores its facts and shareholder table. It returns the
// stored document status and the number of shareholder snapshots saved.
func (s *Syncer) processDocument(ctx context.Context, sym string, f cse.FinancialReport, opts Options) (string, int, error) {
	docType := f.Type
	if docType != "annual" {
		docType = pdf.ClassifyDocType(f.Title)
		if docType == "other" {
			docType = "quarterly"
		}
	}
	doc := db.FilingDocument{
		Symbol: sym, PDFURL: f.PDFURL, CSEDocID: f.ID, DocType: docType, Title: f.Title,
		UploadedDate: f.UploadedDate, ParserVersion: ParserVersion,
	}
	text, err := s.text(ctx, f.PDFURL)
	if err != nil {
		doc.Status, doc.StatusReason = DocFailed, truncate(err.Error(), 300)
		if errors.Is(err, pdf.ErrNotFound) {
			doc.Status, doc.StatusReason = DocMissing, "HTTP 404 on cdn.cse.lk"
		}
		if serr := s.Store.SaveFilingParse(ctx, doc, nil); serr != nil {
			return doc.Status, 0, fmt.Errorf("%v (and saving the failure: %v)", err, serr)
		}
		if doc.Status == DocMissing {
			return doc.Status, 0, nil
		}
		return doc.Status, 0, err
	}

	if s.OnText != nil {
		s.OnText(ctx, sym, f, text)
	}
	parse := pdf.ParseFiling(f.Title, text)
	st := parse.Statements
	doc.Pages = st.Pages
	doc.Layout = st.Layout
	doc.FYEMonth = int(st.FYEMonth)
	if !st.PeriodEnd.IsZero() {
		pe := st.PeriodEnd
		doc.PeriodEnd = &pe
	}

	history, err := s.Store.ListFilingFacts(ctx, sym)
	if err != nil {
		return DocFailed, 0, fmt.Errorf("load history: %w", err)
	}
	var others []db.FilingFact
	for _, h := range history {
		if h.PDFURL != f.PDFURL {
			others = append(others, h)
		}
	}

	facts := st.Facts
	switch {
	case parse.TextChars < 200 || strings.HasPrefix(st.Reason, "no extractable text"):
		doc.Status, doc.StatusReason = DocNoText, "no text layer (scanned PDF); "+noTextOCRReason()
		facts = nil
	default:
		q := s.quote(sym)
		q.DocUploaded = f.UploadedDate
		doc.Status, doc.StatusReason = CheckFacts(facts, q, others)
		if !st.Supported {
			doc.Status = DocUnsupported
			doc.StatusReason = strings.TrimSpace(st.Reason + "; " + doc.StatusReason)
		}
	}
	if len(st.Warnings) > 0 && doc.Status == DocOK {
		doc.StatusReason = strings.Join(st.Warnings, "; ")
	}
	if parse.OCR && doc.Status != DocNoText {
		doc.StatusReason = strings.TrimSuffix(ocrDocReason+"; "+doc.StatusReason, "; ")
	}

	rows := make([]db.FilingFact, 0, len(facts))
	asOf := s.now().UTC()
	for _, ft := range facts {
		rows = append(rows, db.FilingFact{
			Symbol: sym, PDFURL: f.PDFURL, Field: ft.Field, Entity: ft.Entity, Months: ft.Months,
			PeriodEnd: ft.PeriodEnd, Comparative: ft.Comparative, Value: ft.Value, Unit: ft.Unit, Scale: ft.Scale,
			SourceLabel: truncate(ft.Label, 200), Page: ft.Page, Status: ft.Status,
			CheckNotes: truncate(strings.Join(ft.Notes, "; "), 500), AsOf: asOf,
		})
	}

	// Top-20 shareholders.
	nSh := 0
	table, ok := pdf.PickShareholderTable(parse.Shareholders, sym)
	switch {
	case !ok:
		doc.ShareholdersStatus = "none"
	case table.AsOf.IsZero():
		doc.ShareholdersStatus = "needs_review"
	default:
		shStatus, snap := ShareholderSnapshot(sym, f.PDFURL, table)
		doc.ShareholdersStatus = shStatus
		// The document row must exist first (facts reference it); snapshots do not, so save order is free.
		if err := s.Store.SaveShareholderSnapshot(ctx, sym, table.AsOf, snap); err != nil {
			log.Printf("filings: %s shareholders: %v", sym, err)
			doc.ShareholdersStatus = "failed"
		} else {
			nSh = 1
		}
	}

	if err := s.Store.SaveFilingParse(ctx, doc, rows); err != nil {
		return doc.Status, nSh, fmt.Errorf("save: %w", err)
	}
	return doc.Status, nSh, nil
}

// ocrDocReason starts the status reason of a filing whose statements were read by OCR.
const ocrDocReason = "statements read by OCR from scanned pages"

func noTextOCRReason() string {
	if OCREnabled() {
		return "OCR found no statement pages"
	}
	return "OCR not available (install tesseract and the English language data, or FILINGS_OCR is off)"
}

// ShareholderSnapshot converts a parsed Top-20 table into stored rows with resolved holder keys.
// The status is "ok" for a complete 20-row table and "needs_review" otherwise.
func ShareholderSnapshot(sym, pdfURL string, t pdf.ShareholderTable) (string, []db.ShareholderSnapshotRow) {
	status := "ok"
	if len(t.Rows) < 20 {
		status = "needs_review"
	}
	for _, w := range t.Warnings {
		if !strings.HasPrefix(w, "as-at date not printed") {
			status = "needs_review"
		}
	}
	out := make([]db.ShareholderSnapshotRow, 0, len(t.Rows))
	for _, r := range t.Rows {
		h := holders.Resolve(r.Name)
		out = append(out, db.ShareholderSnapshotRow{
			Symbol: sym, AsOfDate: t.AsOf, Rank: r.Rank, ShareClass: t.Class,
			HolderName: r.Name, HolderKey: h.Key, HolderDisplay: h.Display, HolderType: h.Type,
			Shares: r.Shares, PctHolding: r.Pct, SourcePDFURL: pdfURL, Status: status,
		})
	}
	return status, out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
