package store

import (
	"context"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/holders/ownsync"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// filingsHub holds valuations derived from stored filing facts and the lazily built sync job.
// Its zero value is ready to use.
type filingsHub struct {
	mu     sync.RWMutex
	vals   map[string]*filings.Valuation
	once   sync.Once
	syncer *filings.Syncer

	splitsMu sync.Mutex
	splits   map[string][]cse.ShareSplit // by company code, refreshed hourly
	splitsAt time.Time
}

// shareSplits returns the stored share sub-division notices by company code (cached for an hour).
func (s *MarketStore) shareSplits() map[string][]cse.ShareSplit {
	if s.repo == nil {
		return nil
	}
	h := &s.filings
	h.splitsMu.Lock()
	defer h.splitsMu.Unlock()
	if h.splits != nil && time.Since(h.splitsAt) < time.Hour {
		return h.splits
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m, err := s.repo.ListShareSplits(ctx)
	if err != nil {
		log.Printf("filings: share splits: %v", err)
		return h.splits
	}
	h.splits, h.splitsAt = m, time.Now()
	return m
}

// FilingQuoteRef returns the market data used to sanity-check a filing's values.
func (s *MarketStore) FilingQuoteRef(sym string) filings.QuoteRef {
	q := filings.QuoteRefFrom(s.rawStocks(), sym)
	if n := s.sharesInIssue()[filings.IssuerPrefix(sym)]; n > 0 {
		q.Shares = n
	}
	q.Splits = filings.SplitEventsFor(s.shareSplits()[cse.CompanyCode(sym)], "N")
	return q
}

// sharesInIssue returns ordinary shares in issue by issuer from the security master (empty when
// it is not loaded).
func (s *MarketStore) sharesInIssue() map[string]float64 {
	if s.ref == nil {
		return nil
	}
	return filings.SharesInIssueByIssuer(s.ref.Securities())
}

// issuedShares prefers the security master's shares in issue and falls back to market cap /
// price over the issuer's traded ordinary lines.
func issuedShares(bySecMaster map[string]float64, stocks []cse.StockQuote, sym string) float64 {
	if n := bySecMaster[filings.IssuerPrefix(sym)]; n > 0 {
		return n
	}
	return filings.IssuedShares(stocks, sym)
}

// rawStocks returns the latest quotes without fundamentals enrichment.
func (s *MarketStore) rawStocks() []cse.StockQuote {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]cse.StockQuote, len(s.stocks))
	copy(out, s.stocks)
	return out
}

func (s *MarketStore) filingsSyncer() *filings.Syncer {
	s.filings.once.Do(func() {
		if s.repo == nil {
			return
		}
		s.filings.syncer = filings.NewSyncer(s.cseClient, s.repo, s.FilingQuoteRef)
		s.filings.syncer.OnText = ownsync.PublicHoldingHook(s.repo)
	})
	return s.filings.syncer
}

// SyncFilings is the batch job for filing extraction (work item 1.7): it parses the most recent
// interim filings of the given symbols and refreshes their derived valuations. An empty list
// means every listed symbol. It needs PostgreSQL.
func (s *MarketStore) SyncFilings(ctx context.Context, symbols []string, opts filings.Options) filings.Report {
	sy := s.filingsSyncer()
	if sy == nil {
		return filings.Report{Errors: []string{"PostgreSQL is not configured"}}
	}
	if len(symbols) == 0 {
		symbols = s.allSymbols()
	}
	rep := sy.SyncFilings(ctx, symbols, opts)
	s.refreshValuations(ctx, symbols)
	log.Printf("filings sync: %d symbols, %d parsed, %d skipped, %d failed, %d upstream requests in %s",
		rep.Symbols, rep.Parsed, rep.Skipped, rep.Failed, rep.Requests, rep.Duration)
	return rep
}

// SyncShareholders is the batch job for Top-20 shareholder snapshots (work item 1.10): it parses
// the latest interim filing of each symbol. An empty list means every listed symbol.
func (s *MarketStore) SyncShareholders(ctx context.Context, symbols []string, opts filings.Options) filings.Report {
	sy := s.filingsSyncer()
	if sy == nil {
		return filings.Report{Errors: []string{"PostgreSQL is not configured"}}
	}
	if len(symbols) == 0 {
		symbols = s.allSymbols()
	}
	rep := sy.SyncShareholders(ctx, symbols, opts)
	s.refreshValuations(ctx, symbols)
	log.Printf("shareholders sync: %d symbols, %d parsed, %d snapshots, %d failed, %d upstream requests in %s",
		rep.Symbols, rep.Parsed, rep.Shareholders, rep.Failed, rep.Requests, rep.Duration)
	return rep
}

// allSymbols lists the ordinary share lines (filings of rights, warrants and other lines repeat
// the issuer's and would only cost upstream requests).
func (s *MarketStore) allSymbols() []string {
	stocks := s.rawStocks()
	out := make([]string, 0, len(stocks))
	for _, st := range stocks {
		if !filings.OrdinaryClass(st.ShareClass, st.Symbol) {
			continue
		}
		out = append(out, st.Symbol)
	}
	sort.Strings(out)
	return out
}

// ReloadValuations derives TTM EPS, NAV per share and ROE for every symbol from stored facts.
// It runs at startup and can be called after an external backfill.
func (s *MarketStore) ReloadValuations(ctx context.Context) {
	if s.repo == nil {
		return
	}
	all, err := s.repo.ListAllFilingFacts(ctx)
	if err != nil {
		log.Printf("reload valuations: %v", err)
		return
	}
	stocks := s.rawStocks()
	secShares := s.sharesInIssue()
	now := time.Now()
	vals := make(map[string]*filings.Valuation, len(all))
	for sym, facts := range all {
		vals[sym] = filings.Derive(sym, facts, issuedShares(secShares, stocks, sym), now)
	}
	s.filings.mu.Lock()
	s.filings.vals = vals
	s.filings.mu.Unlock()
	if len(vals) > 0 {
		log.Printf("derived filing valuations for %d symbols", len(vals))
	}
}

func (s *MarketStore) refreshValuations(ctx context.Context, symbols []string) {
	if s.repo == nil {
		return
	}
	stocks := s.rawStocks()
	secShares := s.sharesInIssue()
	now := time.Now()
	for _, sym := range symbols {
		sym = strings.ToUpper(strings.TrimSpace(sym))
		facts, err := s.repo.ListFilingFacts(ctx, sym)
		if err != nil {
			continue
		}
		v := filings.Derive(sym, facts, issuedShares(secShares, stocks, sym), now)
		s.filings.mu.Lock()
		if s.filings.vals == nil {
			s.filings.vals = map[string]*filings.Valuation{}
		}
		s.filings.vals[sym] = v
		s.filings.mu.Unlock()
	}
}

// Valuation returns the derived valuation for a symbol as it may be shown beside the current
// quote (per-share values withheld for non-ordinary lines and implausible multiples), or nil
// when no filing has been parsed.
func (s *MarketStore) Valuation(sym string) *filings.Valuation {
	sym = strings.ToUpper(strings.TrimSpace(sym))
	s.filings.mu.RLock()
	v := s.filings.vals[sym]
	s.filings.mu.RUnlock()
	if v == nil {
		return nil
	}
	q, _ := s.FindStock(sym)
	return v.ForQuote(sym, q.ShareClass, q.Price)
}

// applyValuations sets EPS (TTM), NAV per share, P/E and P/B on quotes from derived valuations.
// Values without a valuation stay nil (shown as n/a) rather than falling back to single filings.
func (s *MarketStore) applyValuations(out []cse.StockQuote) {
	s.filings.mu.RLock()
	defer s.filings.mu.RUnlock()
	for i := range out {
		out[i].EPSTTM, out[i].NAVPerShare, out[i].PE, out[i].PB = nil, nil, nil, nil
		v := s.filings.vals[strings.ToUpper(out[i].Symbol)]
		if v == nil {
			continue
		}
		v = v.ForQuote(out[i].Symbol, out[i].ShareClass, out[i].Price)
		out[i].EPSTTM = v.EPSTTM
		out[i].NAVPerShare = v.NAVPS
		if pe, basis := v.PE(out[i].Price); pe != nil {
			out[i].PE, out[i].PEBasis = pe, basis
		}
		if pb, basis := v.PB(out[i].Price); pb != nil {
			out[i].PB, out[i].PBBasis = pb, basis
		}
		out[i].FundamentalsUnverified = v.Unverified
	}
}

// FinancialRow is one parsed filing as shown on the profile Financials tab: the current-period
// figures of the reporting entity, with year-on-year changes from the comparative columns.
type FinancialRow struct {
	Symbol         string   `json:"symbol"`
	PDFURL         string   `json:"pdfUrl"`
	DocType        string   `json:"docType"`
	Title          string   `json:"title"`
	FilingDate     string   `json:"filingDate"`
	UploadedDate   string   `json:"uploadedDate"`
	PeriodEnd      string   `json:"periodEnd,omitempty"`
	Months         int      `json:"months,omitempty"` // length of the flow figures (3 = quarter)
	Entity         string   `json:"entity,omitempty"` // group | company
	Layout         string   `json:"layout,omitempty"` // corporate | bank | insurance
	Status         string   `json:"status"`           // ok | needs_review | rejected | unsupported | no_text | failed | missing
	StatusReason   string   `json:"statusReason,omitempty"`
	RevenueLabel   string   `json:"revenueLabel,omitempty"`
	RevenueLKR     *float64 `json:"revenueLkr,omitempty"`
	GrossProfitLKR *float64 `json:"grossProfitLkr,omitempty"`
	PBTLKR         *float64 `json:"pbtLkr,omitempty"`
	NetProfitLKR   *float64 `json:"netProfitLkr,omitempty"`
	GPMarginPct    *float64 `json:"gpMarginPct,omitempty"`
	NPMarginPct    *float64 `json:"npMarginPct,omitempty"`
	EPS            *float64 `json:"eps,omitempty"`
	NAV            *float64 `json:"nav,omitempty"`
	ROEPct         *float64 `json:"roePct,omitempty"`
	RevYoYPct      *float64 `json:"revYoyPct,omitempty"`
	PBTYoYPct      *float64 `json:"pbtYoyPct,omitempty"`
	NPYoYPct       *float64 `json:"npYoyPct,omitempty"`
	EPSYoYPct      *float64 `json:"epsYoyPct,omitempty"`
	Flags          []string `json:"flags,omitempty"` // values shown that are flagged for review
}

var revenueFields = []struct{ field, label string }{
	{pdf.FieldRevenue, "Revenue"},
	{pdf.FieldGrossIncome, "Gross income"},
	{pdf.FieldGWP, "Gross written premium"},
	{pdf.FieldNetEarnedPremium, "Net earned premium"},
}

// BuildFinancialRows turns stored documents and facts into one row per document, newest first.
// entity selects group or company figures; rejected values are never shown.
func BuildFinancialRows(docs []db.FilingDocument, facts []db.FilingFact, entity string) []FinancialRow {
	byDoc := map[string][]db.FilingFact{}
	for _, f := range facts {
		if f.Status == pdf.StatusRejected {
			continue
		}
		byDoc[f.PDFURL] = append(byDoc[f.PDFURL], f)
	}
	rows := make([]FinancialRow, 0, len(docs))
	for _, d := range docs {
		r := FinancialRow{
			Symbol: d.Symbol, PDFURL: d.PDFURL, DocType: d.DocType, Title: d.Title, FilingDate: d.UploadedDate,
			UploadedDate: d.UploadedDate, Layout: d.Layout, Status: d.Status, StatusReason: d.StatusReason,
		}
		if d.PeriodEnd != nil {
			r.PeriodEnd = d.PeriodEnd.Format("2006-01-02")
		}
		df := byDoc[d.PDFURL]
		ent := entity
		if !hasEntity(df, ent) {
			ent = otherEntity(ent)
		}
		if d.PeriodEnd == nil || !hasEntity(df, ent) {
			rows = append(rows, r)
			continue
		}
		r.Entity = ent
		end := *d.PeriodEnd
		get := func(field string, months int, at time.Time) *db.FilingFact {
			for i := range df {
				f := &df[i]
				if f.Field == field && f.Entity == ent && f.Months == months && f.PeriodEnd.Equal(at) {
					return f
				}
			}
			return nil
		}
		// Flow figures: prefer the discrete quarter, else the longest cumulative period.
		months := 0
		for _, m := range []int{3, 12, 9, 6} {
			for _, fld := range []string{pdf.FieldProfitParent, pdf.FieldProfit, pdf.FieldRevenue, pdf.FieldGrossIncome, pdf.FieldGWP, pdf.FieldEPSBasic} {
				if get(fld, m, end) != nil {
					months = m
					break
				}
			}
			if months != 0 {
				break
			}
		}
		r.Months = months
		prior := pdf.AddMonthsEnd(end, -12)
		take := func(field string, months int) (*float64, *float64) {
			cur := get(field, months, end)
			if cur == nil {
				return nil, nil
			}
			if cur.Status != pdf.StatusOK {
				note := field
				if cur.CheckNotes != "" {
					note += ": " + cur.CheckNotes
				}
				r.Flags = append(r.Flags, note)
			}
			v := cur.Value
			var yoy *float64
			if p := get(field, months, prior); p != nil && p.Value != 0 {
				y := round2((v - p.Value) / math.Abs(p.Value) * 100)
				yoy = &y
			}
			return &v, yoy
		}
		if months > 0 {
			for _, rf := range revenueFields {
				if v, y := take(rf.field, months); v != nil {
					r.RevenueLKR, r.RevYoYPct, r.RevenueLabel = v, y, rf.label
					break
				}
			}
			r.GrossProfitLKR, _ = take(pdf.FieldGrossProfit, months)
			r.PBTLKR, r.PBTYoYPct = take(pdf.FieldPBT, months)
			r.NetProfitLKR, r.NPYoYPct = take(pdf.FieldProfitParent, months)
			if r.NetProfitLKR == nil {
				r.NetProfitLKR, r.NPYoYPct = take(pdf.FieldProfit, months)
			}
			r.EPS, r.EPSYoYPct = take(pdf.FieldEPSBasic, months)
		}
		r.NAV, _ = take(pdf.FieldNAVPS, 0)
		if r.RevenueLKR != nil && *r.RevenueLKR > 0 {
			if r.GrossProfitLKR != nil {
				v := round2(*r.GrossProfitLKR / *r.RevenueLKR * 100)
				r.GPMarginPct = &v
			}
			if r.NetProfitLKR != nil && r.RevenueLabel == "Revenue" {
				v := round2(*r.NetProfitLKR / *r.RevenueLKR * 100)
				r.NPMarginPct = &v
			}
		}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].PeriodEnd != rows[j].PeriodEnd {
			return rows[i].PeriodEnd > rows[j].PeriodEnd
		}
		return rows[i].UploadedDate > rows[j].UploadedDate
	})
	return rows
}

func hasEntity(facts []db.FilingFact, ent string) bool {
	for _, f := range facts {
		if f.Entity == ent {
			return true
		}
	}
	return false
}

func otherEntity(e string) string {
	if e == pdf.EntityGroup {
		return pdf.EntityCompany
	}
	return pdf.EntityGroup
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
