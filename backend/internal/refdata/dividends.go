package refdata

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// DividendSyncOptions tunes a dividend sync.
type DividendSyncOptions struct {
	// Since skips dividend announcements dated before this day. Zero means
	// five years before now. The trailing-twelve-month figures need only
	// the last 13 months; older history feeds the dividend history table.
	Since time.Time
	// SkipLegacy skips pre-2019 ("old") announcements.
	SkipLegacy bool
	// Refetch re-requests announcement details already in the fetch log.
	Refetch bool
	// All syncs every active ordinary-share company in the security master
	// (about 285 companies; a full first run is roughly 2,000-3,000
	// requests). Without it an empty symbol list only recomputes metrics.
	All bool
}

// DividendSyncReport summarises a dividend sync.
type DividendSyncReport struct {
	Companies       int      `json:"companies"`
	Notices         int      `json:"dividendNotices"`
	Fetched         int      `json:"detailsFetched"`
	Parsed          int      `json:"parsed"`
	Unparsed        int      `json:"unparsed"`
	Events          int      `json:"events"`
	Requests        int      `json:"requests"`
	FailedCompanies []string `json:"failedCompanies,omitempty"`
	MetricsWritten  int      `json:"metricsWritten"`
}

// SyncDividends fetches dividend announcements for the given symbols (full
// symbols or company codes), parses CSE's structured announcement details
// (dividend per share by share class, interim/final type, XD, payment and
// record dates, scrip terms, WHT where stated), stores per-company dividend
// history, and recomputes trailing-twelve-month DPS for all securities.
// An empty symbol list makes no upstream requests and only recomputes the
// metrics, so a daily call with no new dividend notices is cheap; use
// SyncAllDividends for a full run.
//
// Each company costs one list request plus one request per dividend notice
// not yet in the fetch log. Schedule daily outside market hours with the
// symbols from DividendSymbolsFromAnnouncements, plus a periodic full run.
func (s *Service) SyncDividends(ctx context.Context, symbols []string) error {
	rep, err := s.SyncDividendsWithOptions(ctx, symbols, DividendSyncOptions{})
	if err != nil {
		return err
	}
	if len(rep.FailedCompanies) > 0 {
		return fmt.Errorf("dividend sync failed for %d of %d companies: %s", len(rep.FailedCompanies), rep.Companies, strings.Join(rep.FailedCompanies, ", "))
	}
	return nil
}

// SyncAllDividends runs SyncDividends for every active ordinary-share
// company in the security master. Use it for the initial backfill and an
// occasional (weekly) full refresh.
func (s *Service) SyncAllDividends(ctx context.Context) error {
	rep, err := s.SyncDividendsWithOptions(ctx, nil, DividendSyncOptions{All: true})
	if err != nil {
		return err
	}
	if len(rep.FailedCompanies) > 0 {
		return fmt.Errorf("dividend sync failed for %d of %d companies: %s", len(rep.FailedCompanies), rep.Companies, strings.Join(rep.FailedCompanies, ", "))
	}
	return nil
}

// SyncDividendsWithOptions is SyncDividends with options and a report.
func (s *Service) SyncDividendsWithOptions(ctx context.Context, symbols []string, opts DividendSyncOptions) (DividendSyncReport, error) {
	var rep DividendSyncReport
	if s.repo != nil && len(s.Securities()) == 0 {
		if err := s.Load(ctx); err != nil {
			return rep, err
		}
	}
	if len(symbols) == 0 && !opts.All {
		written, err := s.RecomputeDividendMetrics(ctx)
		rep.MetricsWritten = written
		return rep, err
	}
	if len(symbols) > 0 && opts.All {
		return rep, errors.New("pass symbols or All, not both")
	}
	targets := s.dividendTargets(symbols)
	if len(targets) == 0 {
		return rep, errors.New("no symbols to sync: run the security master sync first")
	}
	since := opts.Since
	if since.IsZero() {
		since = s.now().AddDate(-5, 0, 0)
	}
	sinceISO := since.Format("2006-01-02")

	for _, t := range targets {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		rep.Companies++
		n, err := s.syncCompanyDividends(ctx, t.code, t.symbol, sinceISO, opts, &rep)
		st := db.DividendSyncStatus{CompanyCode: t.code, SinceDate: sinceISO, DividendNotices: n}
		if err != nil {
			if ctx.Err() != nil {
				return rep, ctx.Err()
			}
			st.Error = err.Error()
			rep.FailedCompanies = append(rep.FailedCompanies, t.code)
			s.logf("dividends %s: %v", t.code, err)
		}
		if err := s.saveSyncStatus(ctx, st); err != nil {
			return rep, err
		}
	}

	written, err := s.RecomputeDividendMetrics(ctx)
	rep.MetricsWritten = written
	if err != nil {
		return rep, err
	}
	s.logf("dividends: %d companies, %d notices, %d fetched, %d parsed, %d unparsed, %d events, %d requests, %d failed",
		rep.Companies, rep.Notices, rep.Fetched, rep.Parsed, rep.Unparsed, rep.Events, rep.Requests, len(rep.FailedCompanies))
	return rep, nil
}

type dividendTarget struct{ code, symbol string }

func (s *Service) dividendTargets(symbols []string) []dividendTarget {
	seen := make(map[string]bool)
	var out []dividendTarget
	add := func(code, symbol string) {
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		out = append(out, dividendTarget{code: code, symbol: symbol})
	}
	if len(symbols) == 0 {
		secs := s.Securities()
		sort.Slice(secs, func(i, j int) bool { return secs[i].Symbol < secs[j].Symbol })
		for _, sec := range secs {
			if sec.IsEquity() && sec.ListingStatus == cse.ListingActive {
				if pref, ok := s.Security(sec.CompanyCode); ok {
					add(sec.CompanyCode, pref.Symbol)
				} else {
					add(sec.CompanyCode, sec.Symbol)
				}
			}
		}
		return out
	}
	for _, raw := range symbols {
		sym := strings.ToUpper(strings.TrimSpace(raw))
		if sym == "" {
			continue
		}
		code := cse.CompanyCode(sym)
		if pref, ok := s.Security(code); ok {
			add(code, pref.Symbol)
		} else if strings.Contains(sym, ".") {
			add(code, sym)
		} else {
			add(code, sym+".N0000")
		}
	}
	return out
}

func (s *Service) syncCompanyDividends(ctx context.Context, code, symbol, sinceISO string, opts DividendSyncOptions, rep *DividendSyncReport) (int, error) {
	rep.Requests++
	refs, err := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) ([]cse.AnnouncementRef, error) {
		return s.client.FetchCompanyAnnouncementRefs(ctx, symbol)
	})
	if err != nil {
		return 0, fmt.Errorf("list announcements: %w", err)
	}
	known, err := s.knownAnnouncements(ctx, code)
	if err != nil {
		return 0, err
	}

	notices := 0
	var fetchErrs int
	for _, ref := range refs {
		isSplit := cse.IsShareSplitCategory(ref.Category) && !ref.Legacy
		if !cse.IsDividendCategory(ref.Category) && !isSplit {
			continue
		}
		if ref.Legacy && opts.SkipLegacy {
			continue
		}
		if ref.DateISO != "" && ref.DateISO < sinceISO {
			continue
		}
		notices++
		rep.Notices++
		if known[db.DividendFetchKey(ref.Legacy, ref.AnnouncementID)] && !opts.Refetch {
			continue
		}
		rep.Requests++
		fetch := s.fetchDividendRecord
		if isSplit {
			fetch = s.fetchShareSplitRecord
		}
		rec, note, err := fetch(ctx, code, ref)
		if err != nil {
			fetchErrs++
			s.logf("dividends %s: announcement %d: %v", code, ref.AnnouncementID, err)
			continue
		}
		rep.Fetched++
		if rec != nil {
			rep.Parsed++
		} else {
			rep.Unparsed++
		}
		if err := s.saveAnnouncement(ctx, code, ref, rec, note); err != nil {
			return notices, err
		}
	}

	records, err := s.listRecords(ctx, code)
	if err != nil {
		return notices, err
	}
	events := cse.MergeDividendRecords(records)
	rep.Events += len(events)
	if err := s.saveHistory(ctx, code, events); err != nil {
		return notices, err
	}
	if fetchErrs > 0 {
		return notices, fmt.Errorf("%d announcement details could not be fetched", fetchErrs)
	}
	return notices, nil
}

// fetchDividendRecord fetches one announcement detail. It returns a nil
// record with a note when the detail exists but is not a parseable dividend,
// and an error only for transport failures (which are retried next sync).
func (s *Service) fetchDividendRecord(ctx context.Context, code string, ref cse.AnnouncementRef) (*cse.DividendRecord, string, error) {
	if ref.Legacy {
		la, err := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) (*cse.LegacyAnnouncement, error) {
			return s.client.FetchLegacyAnnouncement(ctx, ref.AnnouncementID)
		})
		if errors.Is(err, cse.ErrNotFound) {
			return nil, "not found upstream", nil
		}
		if err != nil {
			return nil, "", err
		}
		rec, perr := cse.ParseLegacyDividend(*la, code)
		if perr != nil {
			return nil, perr.Error(), nil
		}
		rec.AnnouncedOn = cse.PublicationDate(rec.AnnouncedOn, ref.DateISO)
		return &rec, "", nil
	}
	d, err := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) (*cse.DividendDetail, error) {
		return s.client.FetchDividendDetail(ctx, ref.AnnouncementID)
	})
	if errors.Is(err, cse.ErrNotFound) {
		return nil, "not found upstream", nil
	}
	if err != nil {
		return nil, "", err
	}
	if d.ID == 0 {
		d.ID = ref.AnnouncementID
	}
	rec, perr := cse.ParseDividendDetail(*d)
	if perr != nil {
		return nil, perr.Error(), nil
	}
	rec.CompanyCode = code
	rec.AnnouncedOn = cse.PublicationDate(rec.AnnouncedOn, ref.DateISO)
	return &rec, "", nil
}

// fetchShareSplitRecord fetches a share sub-division notice and stores it as a KindSplit record
// in the dividend fetch log, so pre-split dividends can be restated per current share.
func (s *Service) fetchShareSplitRecord(ctx context.Context, code string, ref cse.AnnouncementRef) (*cse.DividendRecord, string, error) {
	d, err := cse.Paced(ctx, s.pacer, 3, 2*time.Second, func(ctx context.Context) (*cse.ShareSplitDetail, error) {
		return s.client.FetchShareSplitDetail(ctx, ref.AnnouncementID)
	})
	if errors.Is(err, cse.ErrNotFound) {
		return nil, "not found upstream", nil
	}
	if err != nil {
		return nil, "", err
	}
	if d.ID == 0 {
		d.ID = ref.AnnouncementID
	}
	sp, perr := cse.ParseShareSplitDetail(*d)
	if perr != nil {
		return nil, perr.Error(), nil
	}
	sp.CompanyCode = code
	sp.AnnouncedOn = cse.PublicationDate(sp.AnnouncedOn, ref.DateISO)
	return &cse.DividendRecord{
		AnnouncementID: ref.AnnouncementID, CompanyCode: code, CompanyName: d.CompanyName, DType: d.DType,
		Kind: cse.KindSplit, AnnouncedOn: sp.AnnouncedOn, Remarks: sp.Remarks, Method: "cse_detail_structured", Split: &sp,
	}, "", nil
}

// RecomputeDividendMetrics recomputes trailing-twelve-month DPS for every
// ordinary-share security whose company has been through a dividend sync
// (flagged partial when that sync had fetch errors). Companies never synced
// get no metrics, so their yield stays unavailable rather than zero. It
// makes no upstream requests; run it daily so the window rolls forward.
func (s *Service) RecomputeDividendMetrics(ctx context.Context) (int, error) {
	history, status, err := s.allHistory(ctx)
	if err != nil {
		return 0, err
	}
	splits, err := s.allSplits(ctx)
	if err != nil {
		return 0, err
	}
	asOf := s.now()
	symbolsByCode := make(map[string][]string)
	sharesOf := make(map[string]int64)
	for _, sec := range s.Securities() {
		if sec.IsEquity() && sec.ListingStatus == cse.ListingActive {
			symbolsByCode[sec.CompanyCode] = append(symbolsByCode[sec.CompanyCode], sec.Symbol)
			if sec.SharesInIssue != nil {
				sharesOf[sec.Symbol] = *sec.SharesInIssue
			}
		}
	}
	metrics := make([]cse.DividendMetrics, 0, len(status))
	for code, st := range status {
		syms := symbolsByCode[code]
		if len(syms) == 0 {
			syms = []string{code + ".N0000"}
		}
		for _, sym := range syms {
			m := cse.ComputeDividendMetricsAdjusted(sym, history[code], splits[code], sharesOf[sym], asOf)
			if st.Error != "" {
				// Some notices could not be fetched on the last run; the
				// stored history may be incomplete.
				m.Partial = true
			}
			metrics = append(metrics, m)
		}
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].Symbol < metrics[j].Symbol })
	if s.repo != nil {
		if err := s.repo.ReplaceDividendMetrics(ctx, metrics); err != nil {
			return 0, err
		}
	}
	m := make(map[string]cse.DividendMetrics, len(metrics))
	for _, x := range metrics {
		m[x.Symbol] = x
	}
	s.mu.Lock()
	s.metrics = m
	s.mu.Unlock()
	return len(metrics), nil
}

// Storage helpers: PostgreSQL when configured, memory otherwise.

func (s *Service) knownAnnouncements(ctx context.Context, code string) (map[string]bool, error) {
	if s.repo != nil {
		return s.repo.KnownDividendAnnouncements(ctx, code)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]bool)
	for k := range s.memKnown {
		if strings.HasPrefix(k, code+"|") {
			out[strings.TrimPrefix(k, code+"|")] = true
		}
	}
	return out, nil
}

func (s *Service) saveAnnouncement(ctx context.Context, code string, ref cse.AnnouncementRef, rec *cse.DividendRecord, note string) error {
	if s.repo != nil {
		return s.repo.SaveDividendAnnouncement(ctx, code, ref, rec, note)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := code + "|" + db.DividendFetchKey(ref.Legacy, ref.AnnouncementID)
	if s.memKnown[key] {
		// Refetch: replace the earlier record.
		recs := s.memRecords[code][:0]
		for _, r := range s.memRecords[code] {
			if !(r.AnnouncementID == ref.AnnouncementID && r.Legacy == ref.Legacy) {
				recs = append(recs, r)
			}
		}
		s.memRecords[code] = recs
	}
	s.memKnown[key] = true
	if rec != nil {
		s.memRecords[code] = append(s.memRecords[code], *rec)
	}
	return nil
}

func (s *Service) listRecords(ctx context.Context, code string) ([]cse.DividendRecord, error) {
	if s.repo != nil {
		return s.repo.ListDividendRecords(ctx, code)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]cse.DividendRecord(nil), s.memRecords[code]...), nil
}

func (s *Service) saveHistory(ctx context.Context, code string, events []cse.DividendEvent) error {
	if s.repo != nil {
		return s.repo.ReplaceDividendHistory(ctx, code, events)
	}
	s.mu.Lock()
	s.memHistory[code] = events
	s.mu.Unlock()
	return nil
}

func (s *Service) saveSyncStatus(ctx context.Context, st db.DividendSyncStatus) error {
	if s.repo != nil {
		return s.repo.SaveDividendSyncStatus(ctx, st)
	}
	st.SyncedAt = s.now()
	s.mu.Lock()
	s.memStatus[st.CompanyCode] = st
	s.mu.Unlock()
	return nil
}

func (s *Service) allHistory(ctx context.Context) (map[string][]cse.DividendEvent, map[string]db.DividendSyncStatus, error) {
	if s.repo != nil {
		h, err := s.repo.ListAllDividendHistory(ctx)
		if err != nil {
			return nil, nil, err
		}
		st, err := s.repo.ListDividendSyncStatus(ctx)
		return h, st, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := make(map[string][]cse.DividendEvent, len(s.memHistory))
	for k, v := range s.memHistory {
		h[k] = v
	}
	st := make(map[string]db.DividendSyncStatus, len(s.memStatus))
	for k, v := range s.memStatus {
		st[k] = v
	}
	return h, st, nil
}

// allSplits returns the stored share sub-division notices by company code.
func (s *Service) allSplits(ctx context.Context) (map[string][]cse.ShareSplit, error) {
	if s.repo != nil {
		return s.repo.ListShareSplits(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string][]cse.ShareSplit)
	for code, recs := range s.memRecords {
		if sp := cse.SplitsFromRecords(recs); len(sp) > 0 {
			out[code] = sp
		}
	}
	return out, nil
}

// RebuildDividendHistory re-merges every synced company's stored notices
// into dividend events and recomputes TTM metrics. It makes no upstream
// requests; run it after the merge logic changes.
func (s *Service) RebuildDividendHistory(ctx context.Context) (companies int, err error) {
	_, status, err := s.allHistory(ctx)
	if err != nil {
		return 0, err
	}
	codes := make([]string, 0, len(status))
	for code := range status {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		records, err := s.listRecords(ctx, code)
		if err != nil {
			return companies, err
		}
		if err := s.saveHistory(ctx, code, cse.MergeDividendRecords(records)); err != nil {
			return companies, err
		}
		companies++
	}
	_, err = s.RecomputeDividendMetrics(ctx)
	return companies, err
}
