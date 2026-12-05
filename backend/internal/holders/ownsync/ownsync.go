// Package ownsync walks each company's interim filings to collect ownership data: the Top-20
// shareholder table (stored only for quarters that have none yet) and the public-holding
// disclosure required by CSE listing rule 7.13. It reuses the filings text extraction and the
// shareholder-table parser unchanged.
package ownsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Source lists a company's filings (cse.Client satisfies it).
type Source interface {
	CompanyFinancials(ctx context.Context, symbol string) ([]cse.FinancialReport, error)
}

// Fetcher returns the text of a filing.
type Fetcher interface {
	Text(ctx context.Context, pdfURL string) (string, error)
}

// Store is the persistence used by the sync (*db.Repo satisfies it).
type Store interface {
	OwnershipDocDone(ctx context.Context, symbol, pdfURL string) (bool, error)
	SaveOwnershipDoc(ctx context.Context, d db.OwnershipDoc) error
	HasShareholderSnapshot(ctx context.Context, symbol string, asOf time.Time) (bool, error)
	SaveShareholderSnapshot(ctx context.Context, symbol string, asOf time.Time, rows []db.ShareholderSnapshotRow) error
	SavePublicHolding(ctx context.Context, p db.PublicHoldingRow) error
}

// Options tune a run.
type Options struct {
	MaxDocs int  // most recent interim filings per symbol (default 8: two years)
	Force   bool // re-read filings already read
}

// Report summarises a run.
type Report struct {
	Symbols        int      `json:"symbols"`
	Listed         int      `json:"listed"`
	Skipped        int      `json:"skipped"`
	Read           int      `json:"read"`
	Failed         int      `json:"failed"`
	TablesAdded    int      `json:"tablesAdded"`    // top-20 tables for quarters that had none
	TablesExisting int      `json:"tablesExisting"` // quarters already stored by the filings sync
	PublicHoldings int      `json:"publicHoldings"`
	Requests       int      `json:"requests"` // upstream requests (filing lists + PDFs)
	Errors         []string `json:"errors,omitempty"`
	Duration       string   `json:"duration"`
}

func (r *Report) errorf(format string, a ...any) {
	if len(r.Errors) < 50 {
		r.Errors = append(r.Errors, fmt.Sprintf(format, a...))
	}
}

// Syncer runs the ownership backfill.
type Syncer struct {
	Source  Source
	Fetcher Fetcher
	Store   Store
	Shared  *cse.Limiter // the process-wide CSE limiter; every upstream request waits on it
}

// sharedFetcher waits on the shared CSE limiter before each PDF download.
type sharedFetcher struct {
	lim   *cse.Limiter
	inner Fetcher
}

func (f sharedFetcher) Text(ctx context.Context, pdfURL string) (string, error) {
	if f.lim != nil {
		if err := f.lim.Wait(ctx); err != nil {
			return "", err
		}
	}
	return f.inner.Text(ctx, pdfURL)
}

// New wires a Syncer to cse.lk, cdn.cse.lk and PostgreSQL. The CSE client should already go
// through cse.SharedLimiter() (cse.NewClient().WithLimiter(cse.SharedLimiter())).
func New(client Source, store Store) *Syncer {
	shared := cse.SharedLimiter()
	inner := &filings.CDNFetcher{Client: &http.Client{Timeout: 90 * time.Second}, Limiter: filings.NewLimiter(0)}
	return &Syncer{Source: client, Fetcher: sharedFetcher{lim: shared, inner: inner}, Store: store, Shared: shared}
}

// Run walks the filings of each symbol.
func (s *Syncer) Run(ctx context.Context, symbols []string, opts Options) Report {
	start := time.Now()
	if opts.MaxDocs <= 0 {
		opts.MaxDocs = 8
	}
	rep := Report{}
	for _, raw := range symbols {
		if ctx.Err() != nil {
			rep.errorf("cancelled: %v", ctx.Err())
			break
		}
		sym := strings.ToUpper(strings.TrimSpace(raw))
		if sym == "" {
			continue
		}
		rep.Symbols++
		var all []cse.FinancialReport
		rep.Requests++
		err := cse.Backoff(ctx, 3, 2*time.Second, 20*time.Second, func(ctx context.Context) error {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			var e error
			all, e = s.Source.CompanyFinancials(cctx, sym)
			return e
		})
		if err != nil {
			rep.Failed++
			rep.errorf("%s: list filings: %v", sym, err)
			continue
		}
		docs := filings.SelectFilings(all, opts.MaxDocs, false)
		rep.Listed += len(docs)
		for _, f := range docs {
			if ctx.Err() != nil {
				break
			}
			if !opts.Force {
				done, err := s.Store.OwnershipDocDone(ctx, sym, f.PDFURL)
				if err == nil && done {
					rep.Skipped++
					continue
				}
			}
			rep.Requests++
			if err := s.readDocument(ctx, sym, f, &rep); err != nil {
				rep.Failed++
				rep.errorf("%s %s: %v", sym, f.PDFURL, err)
				continue
			}
			rep.Read++
		}
	}
	rep.Duration = time.Since(start).Round(time.Second).String()
	return rep
}

func (s *Syncer) readDocument(ctx context.Context, sym string, f cse.FinancialReport, rep *Report) error {
	rec := db.OwnershipDoc{Symbol: sym, PDFURL: f.PDFURL}
	text, err := s.Fetcher.Text(ctx, f.PDFURL)
	if err != nil {
		rec.Shareholders, rec.PublicHolding, rec.Reason = "failed", "failed", truncate(err.Error(), 300)
		if errors.Is(err, pdf.ErrNotFound) {
			rec.Shareholders, rec.PublicHolding, rec.Reason = "none", "none", "HTTP 404 on cdn.cse.lk"
		}
		_ = s.Store.SaveOwnershipDoc(ctx, rec)
		if rec.Shareholders == "none" {
			return nil
		}
		return err
	}
	res := Extract(sym, f, text)
	rec.PeriodEnd = res.PeriodEnd
	rec.Reason = res.Reason

	// Top-20 table: only for quarters the filings sync has not stored.
	switch {
	case res.Table == nil:
		rec.Shareholders = "none"
	case res.Table.AsOf.IsZero():
		rec.Shareholders = "needs_review"
	default:
		has, err := s.Store.HasShareholderSnapshot(ctx, sym, res.Table.AsOf)
		switch {
		case err != nil:
			rec.Shareholders = "failed"
		case has:
			rec.Shareholders = "exists"
			rep.TablesExisting++
		default:
			_, rows := filings.ShareholderSnapshot(sym, f.PDFURL, *res.Table)
			if err := s.Store.SaveShareholderSnapshot(ctx, sym, res.Table.AsOf, rows); err != nil {
				rec.Shareholders = "failed"
				rec.Reason = truncate("save table: "+err.Error(), 300)
			} else {
				rec.Shareholders = "stored"
				rep.TablesAdded++
			}
		}
	}

	if res.Public != nil {
		if err := s.Store.SavePublicHolding(ctx, *res.Public); err != nil {
			rec.PublicHolding = "failed"
		} else {
			rec.PublicHolding = "stored"
			rep.PublicHoldings++
		}
	} else {
		rec.PublicHolding = "none"
	}
	return s.Store.SaveOwnershipDoc(ctx, rec)
}

// Extracted is what one filing yields for ownership.
type Extracted struct {
	PeriodEnd *time.Time
	Table     *pdf.ShareholderTable
	Public    *db.PublicHoldingRow
	Reason    string
}

// Extract reads the Top-20 table and the public-holding disclosure from a filing's text. The
// disclosure is dated by the table date, else by the statements' period end; without either it is
// not stored.
func Extract(sym string, f cse.FinancialReport, text string) Extracted {
	var out Extracted
	parse := pdf.ParseFiling(f.Title, text)
	if parse.Statements != nil && !parse.Statements.PeriodEnd.IsZero() {
		pe := parse.Statements.PeriodEnd
		out.PeriodEnd = &pe
	}
	if t, ok := pdf.PickShareholderTable(parse.Shareholders, sym); ok {
		out.Table = &t
	}
	body := strings.TrimPrefix(text, pdf.OCRMarker)
	ph, ok := holders.ParsePublicHolding(body)
	if !ok {
		out.Reason = "no public-holding disclosure found"
		return out
	}
	var asOf time.Time
	switch {
	case out.Table != nil && !out.Table.AsOf.IsZero():
		asOf = out.Table.AsOf
	case out.PeriodEnd != nil:
		asOf = *out.PeriodEnd
	default:
		out.Reason = "public holding found but the filing date could not be read"
		return out
	}
	row := db.PublicHoldingRow{Symbol: sym, AsOfDate: asOf, PublicPct: ph.Pct, SourceLine: truncate(ph.Line, 300), SourcePDFURL: f.PDFURL}
	if ph.Holders > 0 {
		n := ph.Holders
		row.PublicHolders = &n
	}
	if ph.FloatAdjMcapLKR > 0 {
		v := ph.FloatAdjMcapLKR
		row.FloatAdjMcapLKR = &v
	}
	out.Public = &row
	return out
}

// PublicHoldingHook returns a filings text hook that stores the public-holding disclosure of every
// filing the filings sync reads, so no PDF is downloaded twice.
func PublicHoldingHook(store interface {
	SavePublicHolding(ctx context.Context, p db.PublicHoldingRow) error
}) func(ctx context.Context, sym string, f cse.FinancialReport, text string) {
	return func(ctx context.Context, sym string, f cse.FinancialReport, text string) {
		res := Extract(sym, f, text)
		if res.Public != nil {
			_ = store.SavePublicHolding(ctx, *res.Public)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
