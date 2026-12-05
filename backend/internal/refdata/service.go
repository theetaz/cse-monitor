// Package refdata maintains CSE reference data: the security master
// (official industry group, board, share class, shares in issue), the
// company-name → symbol resolver, and per-company dividend history with
// trailing-twelve-month dividend per share.
//
// Batch jobs (SyncSecurityMaster, SyncDividends) call cse.lk through a
// cse.Pacer (CSE_RATE_LIMIT_RPS, default 1 request per second) with
// exponential backoff, and should be scheduled outside market hours.
package refdata

import (
	"context"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// Service owns reference data. It works with or without PostgreSQL; without
// a repository, data lives in memory for the life of the process.
type Service struct {
	client *cse.Client
	repo   *db.Repo
	pacer  *cse.Pacer

	// DetailMaxAge is how long companyProfile / companyInfoSummery details
	// stay fresh before SyncSecurityMaster re-fetches them.
	DetailMaxAge time.Duration
	// Now is the clock (overridable in tests).
	Now func() time.Time
	// Logf receives progress messages.
	Logf func(format string, args ...any)

	mu         sync.RWMutex
	securities map[string]cse.Security // by full symbol
	resolver   *cse.NameResolver
	metrics    map[string]cse.DividendMetrics // by full symbol
	loadedAt   time.Time

	// Memory-only dividend state (used when repo is nil).
	memRecords map[string][]cse.DividendRecord
	memKnown   map[string]bool
	memHistory map[string][]cse.DividendEvent
	memStatus  map[string]db.DividendSyncStatus

	reloading atomic.Bool
}

// NewService builds a reference-data service. repo may be nil.
func NewService(client *cse.Client, repo *db.Repo) *Service {
	return &Service{
		client:       client,
		repo:         repo,
		pacer:        cse.NewPacerFromEnv(),
		DetailMaxAge: 7 * 24 * time.Hour,
		Now:          time.Now,
		Logf:         log.Printf,
		securities:   make(map[string]cse.Security),
		resolver:     cse.NewNameResolver(nil),
		metrics:      make(map[string]cse.DividendMetrics),
		memRecords:   make(map[string][]cse.DividendRecord),
		memKnown:     make(map[string]bool),
		memHistory:   make(map[string][]cse.DividendEvent),
		memStatus:    make(map[string]db.DividendSyncStatus),
	}
}

// SetPacer replaces the upstream rate limiter.
func (s *Service) SetPacer(p *cse.Pacer) {
	if p != nil {
		s.pacer = p
	}
}

// Load reads the security master and dividend metrics from PostgreSQL.
func (s *Service) Load(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}
	secs, err := s.repo.ListSecurities(ctx)
	if err != nil {
		return err
	}
	metrics, err := s.repo.ListDividendMetrics(ctx)
	if err != nil {
		return err
	}
	// Rows stored before the industry-group mapping carry raw CSE labels
	// ("FOOD BEVERAGE & TOBACCO", "Banks Finance & Insurance"): map them now
	// and write the corrected rows back.
	var fixed []cse.Security
	for i := range secs {
		if normalizeSector(&secs[i]) {
			fixed = append(fixed, secs[i])
		}
	}
	if len(fixed) > 0 {
		if err := s.repo.UpsertSecuritySectors(ctx, fixed); err != nil {
			s.Logf("refdata: persist mapped sectors: %v", err)
		} else {
			s.Logf("refdata: mapped %d security sector labels to official industry groups", len(fixed))
		}
	}
	s.setSecurities(secs)
	s.mu.Lock()
	s.metrics = metrics
	s.loadedAt = time.Now()
	s.mu.Unlock()
	return nil
}

// ReloadIfStale re-reads PostgreSQL in the background when the in-memory
// copy is older than maxAge, so a separate backfill process's writes show up
// in a running server.
func (s *Service) ReloadIfStale(maxAge time.Duration) {
	if s == nil || s.repo == nil {
		return
	}
	s.mu.RLock()
	fresh := time.Since(s.loadedAt) < maxAge
	s.mu.RUnlock()
	if fresh || !s.reloading.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.reloading.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.Load(ctx); err != nil {
			s.Logf("refdata reload: %v", err)
			s.mu.Lock()
			s.loadedAt = time.Now() // back off until the next window
			s.mu.Unlock()
		}
	}()
}

func (s *Service) setSecurities(secs []cse.Security) {
	m := make(map[string]cse.Security, len(secs))
	for _, sec := range secs {
		m[sec.Symbol] = sec
	}
	r := cse.NewNameResolver(secs)
	s.mu.Lock()
	s.securities = m
	s.resolver = r
	s.mu.Unlock()
}

// Securities returns a copy of the security master.
func (s *Service) Securities() []cse.Security {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]cse.Security, 0, len(s.securities))
	for _, sec := range s.securities {
		out = append(out, sec)
	}
	return out
}

// Security looks up a security by full symbol ("COMB.X0000") or company
// code ("COMB", which returns the preferred voting line).
func (s *Service) Security(symbol string) (cse.Security, bool) {
	if s == nil {
		return cse.Security{}, false
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	s.mu.RLock()
	defer s.mu.RUnlock()
	if sec, ok := s.securities[sym]; ok {
		return sec, true
	}
	if !strings.Contains(sym, ".") {
		if syms := s.resolver.SymbolsForCode(sym); len(syms) > 0 {
			sec, ok := s.securities[syms[0]]
			return sec, ok
		}
	}
	return cse.Security{}, false
}

// Resolve maps a company name to its symbols.
func (s *Service) Resolve(name string) (cse.Resolution, bool) {
	if s == nil {
		return cse.Resolution{}, false
	}
	s.mu.RLock()
	r := s.resolver
	s.mu.RUnlock()
	return r.Resolve(name)
}

// FindMentions returns symbols of companies named in free text (news).
func (s *Service) FindMentions(text string) []string {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	r := s.resolver
	s.mu.RUnlock()
	return r.FindMentions(text)
}

// DividendMetrics returns the TTM dividend summary for a full symbol.
func (s *Service) DividendMetrics(symbol string) (cse.DividendMetrics, bool) {
	if s == nil {
		return cse.DividendMetrics{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.metrics[strings.ToUpper(strings.TrimSpace(symbol))]
	return m, ok
}

// DividendHistory returns a company's dividends, newest first. symbol may be
// a full symbol or a company code.
func (s *Service) DividendHistory(ctx context.Context, symbol string) ([]cse.DividendEvent, error) {
	code := cse.CompanyCode(symbol)
	if s.repo != nil {
		return s.repo.ListDividendHistory(ctx, code)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]cse.DividendEvent(nil), s.memHistory[code]...), nil
}

// TagAnnouncements fills Symbol on announcements that carry only a company
// name, using the resolver. Announcements that already have a symbol, or
// whose name does not resolve unambiguously, are left unchanged.
func (s *Service) TagAnnouncements(annc []cse.Announcement) {
	if s == nil {
		return
	}
	s.mu.RLock()
	r := s.resolver
	s.mu.RUnlock()
	if r.Len() == 0 {
		return
	}
	for i := range annc {
		if annc[i].Symbol != "" {
			continue
		}
		if res, ok := r.Resolve(annc[i].Company); ok {
			annc[i].Symbol = res.Symbol
			annc[i].SymbolSource = "name_resolver:" + res.Match
		}
	}
}

// DividendSymbolsFromAnnouncements returns the symbols of companies with a
// dividend announcement in the given list (typically the market-wide wire),
// for an incremental daily SyncDividends call.
func (s *Service) DividendSymbolsFromAnnouncements(annc []cse.Announcement) []string {
	seen := make(map[string]bool)
	var out []string
	for _, a := range annc {
		if !cse.IsDividendCategory(a.Category) {
			continue
		}
		sym := a.Symbol
		if sym == "" {
			if res, ok := s.Resolve(a.Company); ok {
				sym = res.Symbol
			}
		}
		if sym == "" || seen[cse.CompanyCode(sym)] {
			continue
		}
		seen[cse.CompanyCode(sym)] = true
		out = append(out, sym)
	}
	return out
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}
