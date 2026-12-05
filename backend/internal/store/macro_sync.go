package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cbsl"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// macroSyncState holds official CBSL data and the news aggregator. The zero
// value is ready to use; clients are created lazily.
type macroSyncState struct {
	initOnce sync.Once
	loadOnce sync.Once

	cbslClient *cbsl.Client
	news       *macro.NewsAggregator

	mu           sync.RWMutex
	policy       []cbsl.Observation
	indicators   []cbsl.Observation
	fx           []cbsl.Observation // newest first
	wei          *cbsl.WEIReport
	prevQuotes   map[string]float64 // instrument|tenor -> mid yield on prevQuotesAsOf
	prevQuotesAs string
	cbslSyncedAt time.Time
	cbslErrors   []string
	newsSyncedAt time.Time
	newsErr      string
	cbslFailures int
	cbslNextTry  time.Time
	newsNextTry  time.Time
	cbslRunning  atomic.Bool
	newsRunning  atomic.Bool

	// Crossing values from detailedTrades, refreshed only when the set of
	// crossings changes (see enrichCrossings).
	crossingsSig  string
	crossingsVals map[string]cse.StockQuote
	crossingsAt   time.Time
}

func (s *MarketStore) macro() *macroSyncState {
	m := &s.macroSync
	m.initOnce.Do(func() {
		m.cbslClient = cbsl.NewClient()
		m.news = macro.NewNewsAggregator(nil)
	})
	return m
}

func envDuration(key string, def time.Duration) time.Duration {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d
		}
	}
	return def
}

func macroAutoSyncEnabled() bool {
	v, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("MACRO_AUTO_SYNC")))
	return err != nil || v // default on
}

// maybeSyncMacro is called on every market refresh. It loads persisted macro
// data once, and when MACRO_AUTO_SYNC is not disabled it starts SyncCBSL and
// SyncNews in the background once their intervals (CBSL_SYNC_INTERVAL,
// default 6h; NEWS_SYNC_INTERVAL, default 10m) have elapsed. It never blocks.
func (s *MarketStore) maybeSyncMacro() {
	m := s.macro()
	m.loadOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		s.loadMacroFromDB(ctx)
	})
	if !macroAutoSyncEnabled() {
		return
	}
	now := time.Now()
	m.mu.RLock()
	cbslDue := now.After(m.cbslNextTry) && now.Sub(m.cbslSyncedAt) >= envDuration("CBSL_SYNC_INTERVAL", 6*time.Hour)
	newsDue := now.After(m.newsNextTry) && now.Sub(m.newsSyncedAt) >= envDuration("NEWS_SYNC_INTERVAL", 10*time.Minute)
	m.mu.RUnlock()

	if cbslDue && !m.cbslRunning.Load() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			if err := s.SyncCBSL(ctx); err != nil {
				log.Printf("cbsl sync: %v", err)
			}
		}()
	}
	if newsDue && !m.newsRunning.Load() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := s.SyncNews(ctx); err != nil {
				log.Printf("news sync: %v", err)
			}
		}()
	}
}

// SyncCBSL fetches CBSL policy rates, the indicative USD/LKR spot rate and the
// latest Weekly Economic Indicators report (AWPR, call money rate, reserves,
// CCPI, secondary-market Treasury quotes), keeps them in memory and persists
// them with their as-of dates. Partial failures keep the previous values for
// the failed parts and are returned as a joined error. Safe to call from a
// scheduler; concurrent calls are skipped.
//
// Upstream requests per call: 3 (policy rates) + 1 (FX) + 1 (WEI index page)
// + 1 (WEI PDF, only when a new report is listed), spaced by
// CBSL_MIN_REQUEST_INTERVAL_MS (default 1000 ms).
func (s *MarketStore) SyncCBSL(ctx context.Context) error {
	m := s.macro()
	if !m.cbslRunning.CompareAndSwap(false, true) {
		return nil
	}
	defer m.cbslRunning.Store(false)

	var errs []error
	var toPersist []cbsl.Observation

	policy, err := m.cbslClient.FetchPolicyRates(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("policy rates: %w", err))
	} else {
		toPersist = append(toPersist, policy...)
	}

	fx, err := m.cbslClient.FetchUSDLKR(ctx, 14)
	if err != nil {
		errs = append(errs, fmt.Errorf("usd/lkr: %w", err))
	} else {
		toPersist = append(toPersist, fx...)
	}

	var newWEI *cbsl.WEIReport
	weiOK := false
	link, err := m.cbslClient.LatestWEILink(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("wei index: %w", err))
	} else {
		m.mu.RLock()
		have := m.wei != nil && m.wei.URL == link.URL && len(m.wei.Bills) > 0
		m.mu.RUnlock()
		weiOK = have
		if !have {
			rep, err := m.cbslClient.FetchWEI(ctx, link)
			if err != nil {
				errs = append(errs, fmt.Errorf("wei %s: %w", link.Date, err))
			} else {
				newWEI = rep
				weiOK = true
				toPersist = append(toPersist, rep.Indicators...)
				for _, w := range rep.ParseWarning {
					errs = append(errs, fmt.Errorf("wei %s: %s", link.Date, w))
				}
			}
		}
	}

	m.mu.Lock()
	if len(policy) > 0 {
		m.policy = policy
	}
	if len(fx) > 0 {
		m.fx = fx
	}
	if newWEI != nil {
		if m.wei != nil && m.wei.QuotesAsOf != "" && m.wei.QuotesAsOf != newWEI.QuotesAsOf {
			m.prevQuotes = quoteMap(m.wei)
			m.prevQuotesAs = m.wei.QuotesAsOf
		}
		m.wei = newWEI
		if len(newWEI.Indicators) > 0 {
			m.indicators = newWEI.Indicators
		}
	}
	allFailed := len(policy) == 0 && len(fx) == 0 && !weiOK
	m.cbslErrors = errStrings(errs)
	if allFailed {
		m.cbslFailures++
		m.cbslNextTry = time.Now().Add(hostlimit.Backoff(m.cbslFailures, 5*time.Minute, 6*time.Hour))
	} else {
		m.cbslFailures = 0
		m.cbslSyncedAt = time.Now()
	}
	m.mu.Unlock()

	s.applyOfficialFX(ctx)

	if s.repo != nil {
		pctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.repo.UpsertMacroObservations(pctx, toDBObservations(toPersist)); err != nil {
			errs = append(errs, fmt.Errorf("persist observations: %w", err))
		}
		if newWEI != nil {
			if err := s.repo.UpsertYieldCurve(pctx, toDBCurve(newWEI)); err != nil {
				errs = append(errs, fmt.Errorf("persist curve: %w", err))
			}
		}
	}
	return errors.Join(errs...)
}

// applyOfficialFX publishes the newest CBSL USD/LKR rate on the overview. If
// CBSL has never answered, it falls back to the third-party relay, labelled
// as such.
func (s *MarketStore) applyOfficialFX(ctx context.Context) {
	m := s.macro()
	m.mu.RLock()
	var latest *cbsl.Observation
	if len(m.fx) > 0 {
		o := m.fx[0]
		latest = &o
	}
	m.mu.RUnlock()

	var rate *cse.FXRate
	if latest != nil {
		rate = &cse.FXRate{
			Pair: "USD/LKR", Rate: latest.Value, Date: latest.AsOf,
			Source: "CBSL indicative USD/LKR spot rate", SourceURL: latest.SourceURL, Official: true,
		}
	} else {
		s.mu.RLock()
		cur := s.overview.FXUSD
		s.mu.RUnlock()
		if cur != nil {
			return
		}
		fctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		if fb, err := s.macroClient.FetchThirdPartyUSDLKR(fctx); err == nil {
			rate = fb
		}
	}
	if rate == nil {
		return
	}
	s.mu.Lock()
	s.overview.FXUSD = rate
	s.mu.Unlock()
}

// SyncNews refreshes the market-wide news wire from every configured source,
// falling back per source to its last-known-good items, then persists the
// merged list. It returns an error only when every source failed.
func (s *MarketStore) SyncNews(ctx context.Context) error {
	m := s.macro()
	if !m.newsRunning.CompareAndSwap(false, true) {
		return nil
	}
	defer m.newsRunning.Store(false)

	items, err := m.news.Refresh(ctx)
	m.mu.Lock()
	if err != nil {
		m.newsErr = err.Error()
		m.newsNextTry = time.Now().Add(5 * time.Minute)
	} else {
		m.newsErr = ""
	}
	m.newsSyncedAt = time.Now()
	m.mu.Unlock()

	if len(items) > 0 {
		s.mu.Lock()
		s.news = items
		s.mu.Unlock()
		if s.repo != nil {
			pctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if perr := s.repo.UpsertNewsArticles(pctx, toDBNews(items)); perr != nil {
				log.Printf("persist news: %v", perr)
			}
		}
	}
	// store every source's items with tags, sentiment and clusters (news_store.go)
	ictx, icancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer icancel()
	if ierr := s.IngestNews(ictx); ierr != nil {
		log.Printf("news store: %v", ierr)
	}
	return err
}

// NewsSources reports per-source health of the news wire.
func (s *MarketStore) NewsSources() []macro.SourceStatus {
	return s.macro().news.Statuses()
}

func (s *MarketStore) loadMacroFromDB(ctx context.Context) {
	if s.repo == nil {
		return
	}
	m := s.macro()
	if latest, err := s.repo.LatestMacroObservations(ctx); err == nil {
		var policy, indicators []cbsl.Observation
		for _, o := range latest {
			co := fromDBObservation(o)
			switch o.SeriesID {
			case cbsl.SeriesOPR, cbsl.SeriesSDFR, cbsl.SeriesSLFR, cbsl.SeriesSRR:
				policy = append(policy, co)
			case cbsl.SeriesUSDLKRSpot:
			default:
				if strings.HasPrefix(o.SeriesID, "cbsl.") {
					indicators = append(indicators, co)
				}
			}
		}
		m.mu.Lock()
		if len(m.policy) == 0 {
			m.policy = policy
		}
		if len(m.indicators) == 0 {
			m.indicators = indicators
		}
		m.mu.Unlock()
	}
	if fx, err := s.repo.MacroSeries(ctx, cbsl.SeriesUSDLKRSpot, 30); err == nil && len(fx) > 0 {
		list := make([]cbsl.Observation, 0, len(fx))
		for _, o := range fx {
			list = append(list, fromDBObservation(o))
		}
		m.mu.Lock()
		if len(m.fx) == 0 {
			m.fx = list
		}
		m.mu.Unlock()
		s.applyOfficialFX(ctx)
	}
	if dates, err := s.repo.YieldCurveDates(ctx, 2); err == nil && len(dates) > 0 {
		if rows, err := s.repo.YieldCurveOn(ctx, dates[0]); err == nil && len(rows) > 0 {
			rep := weiFromDBRows(rows)
			m.mu.Lock()
			if m.wei == nil {
				m.wei = rep
			}
			m.mu.Unlock()
		}
		if len(dates) > 1 {
			if rows, err := s.repo.YieldCurveOn(ctx, dates[1]); err == nil && len(rows) > 0 {
				m.mu.Lock()
				if m.prevQuotes == nil {
					m.prevQuotes = quoteMap(weiFromDBRows(rows))
					m.prevQuotesAs = dates[1]
				}
				m.mu.Unlock()
			}
		}
	}
	if arts, err := s.repo.RecentNewsArticles(ctx, 80); err == nil && len(arts) > 0 {
		items := fromDBNews(arts)
		m.news.Seed(items)
		s.mu.Lock()
		if len(s.news) == 0 {
			s.news = macro.MergeNews(items, 80)
		}
		s.mu.Unlock()
	}
}

func quoteMap(rep *cbsl.WEIReport) map[string]float64 {
	out := map[string]float64{}
	if rep == nil {
		return out
	}
	for _, p := range rep.Bills {
		out[p.Instrument+"|"+p.Tenor] = p.MidYieldPct
	}
	for _, p := range rep.Bonds {
		out[p.Instrument+"|"+p.Tenor] = p.MidYieldPct
	}
	return out
}

func errStrings(errs []error) []string {
	out := make([]string, 0, len(errs))
	for _, e := range errs {
		out = append(out, e.Error())
	}
	return out
}

func toDBObservations(obs []cbsl.Observation) []db.MacroObservation {
	out := make([]db.MacroObservation, 0, len(obs))
	for _, o := range obs {
		if o.AsOf == "" {
			continue
		}
		out = append(out, db.MacroObservation{
			SeriesID: o.SeriesID, ObsDate: o.AsOf, Value: o.Value, Unit: o.Unit, Label: o.Label,
			AsOfBasis: o.AsOfBasis, Source: o.Source, SourceURL: o.SourceURL,
		})
	}
	return out
}

func fromDBObservation(o db.MacroObservation) cbsl.Observation {
	return cbsl.Observation{
		SeriesID: o.SeriesID, Label: o.Label, Value: o.Value, Unit: o.Unit, AsOf: o.ObsDate,
		AsOfBasis: o.AsOfBasis, Source: o.Source, SourceURL: o.SourceURL,
	}
}

func toDBCurve(rep *cbsl.WEIReport) []db.YieldCurveRow {
	asOf := rep.QuotesAsOf
	if asOf == "" {
		asOf = rep.ReportDate
	}
	src := cbsl.SourceName + " Weekly Economic Indicators " + rep.ReportDate + " (two-way quotes)"
	var out []db.YieldCurveRow
	for _, list := range [][]cbsl.CurvePoint{rep.Bills, rep.Bonds} {
		for _, p := range list {
			buy, sell := p.BuyYieldPct, p.SellYieldPct
			out = append(out, db.YieldCurveRow{
				AsOf: asOf, Market: p.Market, Instrument: p.Instrument, Tenor: p.Tenor, Days: p.Days,
				MaturityDate: p.MaturityDate, BuyYieldPct: &buy, SellYieldPct: &sell, MidYieldPct: p.MidYieldPct,
				Source: src, SourceURL: rep.URL,
			})
		}
	}
	return out
}

func weiFromDBRows(rows []db.YieldCurveRow) *cbsl.WEIReport {
	rep := &cbsl.WEIReport{}
	for _, r := range rows {
		p := cbsl.CurvePoint{
			Market: r.Market, Instrument: r.Instrument, Tenor: r.Tenor, Days: r.Days,
			MaturityDate: r.MaturityDate, MidYieldPct: r.MidYieldPct,
		}
		if r.BuyYieldPct != nil {
			p.BuyYieldPct = *r.BuyYieldPct
		}
		if r.SellYieldPct != nil {
			p.SellYieldPct = *r.SellYieldPct
		}
		rep.QuotesAsOf = r.AsOf
		rep.URL = r.SourceURL
		if r.Instrument == "T-Bill" {
			rep.Bills = append(rep.Bills, p)
		} else {
			rep.Bonds = append(rep.Bonds, p)
		}
	}
	if i := strings.Index(rows[0].Source, "Indicators "); i >= 0 {
		rest := strings.Fields(rows[0].Source[i+len("Indicators "):])
		if len(rest) > 0 {
			rep.ReportDate = rest[0]
		}
	}
	return rep
}

func toDBNews(items []cse.NewsItem) []db.NewsArticle {
	out := make([]db.NewsArticle, 0, len(items))
	for _, it := range items {
		key := macro.DedupeKey(it.Title)
		if key == "" {
			continue
		}
		a := db.NewsArticle{
			DedupeKey: key, Title: it.Title, Link: it.Link, Source: it.Source, SourceID: it.SourceID,
			Category: it.Category, Summary: it.Summary,
		}
		if t, err := time.Parse(time.RFC3339, it.PublishedAt); err == nil {
			a.PublishedAt = &t
		}
		out = append(out, a)
	}
	return out
}

func fromDBNews(arts []db.NewsArticle) []cse.NewsItem {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		loc = time.FixedZone("Asia/Colombo", 5*3600+1800)
	}
	out := make([]cse.NewsItem, 0, len(arts))
	for _, a := range arts {
		it := cse.NewsItem{
			Title: a.Title, Link: a.Link, Source: a.Source, SourceID: a.SourceID,
			Category: a.Category, Summary: a.Summary,
		}
		if a.PublishedAt != nil {
			it.PublishedAt = a.PublishedAt.UTC().Format(time.RFC3339)
			it.Date = a.PublishedAt.In(loc).Format("2006-01-02")
			it.DateISO = it.Date
		}
		out = append(out, it)
	}
	return out
}
