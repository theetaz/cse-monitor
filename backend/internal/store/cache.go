package store

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cache"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/intel"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
)

type ttlEntry[T any] struct {
	value     T
	expiresAt time.Time
}

// SSEEvent is pushed to connected frontend / TUI clients on market refresh.
type SSEEvent struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   any       `json:"payload"`
}

// MarketStore caches live market snapshots, serves on-demand stock explorer payloads,
// and fans out live SSE events to subscribers.
type MarketStore struct {
	cseClient   *cse.Client
	macroClient *macro.Client
	intelClient *intel.Client
	repo        *db.Repo
	redis       *cache.Redis
	ref         *refdata.Service

	mu            sync.RWMutex
	overview      cse.MarketOverview
	stocks        []cse.StockQuote
	stockBySymbol map[string]cse.StockQuote
	sectors       []cse.SectorQuote
	announcements []cse.Announcement
	financials    []cse.FinancialReport
	news          []cse.NewsItem
	lastSync      time.Time
	lastErr       string

	explorerMu    sync.RWMutex
	explorerCache map[string]ttlEntry[*cse.StockExplorerPayload]

	techMu       sync.RWMutex
	techBySymbol map[string]*cse.TechnicalSummary

	fundMu       sync.RWMutex
	fundBySymbol map[string]db.FundamentalRecord

	filings filingsHub // valuations derived from parsed filings (valuations.go)

	screener screenerState // screener inputs and rows (screener_view.go)
	own ownershipHub // top-20 tables, float and foreign estimates (ownership.go)

	intelMu      sync.RWMutex
	econCache    ttlEntry[*intel.EconomicsPayload]
	geoEvents    ttlEntry[[]intel.GeoEvent]

	subMu       sync.Mutex
	subscribers map[chan []byte]struct{}

	alertHub alertHub // per-user alert fan-out; see alerts_eval.go
	// macroSync holds CBSL data, the news wire aggregator and crossing
	// values (see macro_sync.go and crossings.go).
	macroSync macroSyncState
	// internals holds daily market statistics, external macro series and
	// market-internals analytics (see market_internals.go).
	internals internalsState
	// eventsAI holds the news tagger, calendar and AI summary caches (news_tags.go, calendar.go).
	eventsAI eventsAIHub
	// newsHub holds the news store, user feeds and story views (news_store.go).
	newsHub newsHub
}

// NewMarketStore constructs a MarketStore backed by the CSE and macro clients.
func NewMarketStore(cseClient *cse.Client, macroClient *macro.Client) *MarketStore {
	return &MarketStore{
		cseClient:     cseClient,
		macroClient:   macroClient,
		intelClient:   intel.NewClient(),
		stockBySymbol: make(map[string]cse.StockQuote),
		explorerCache: make(map[string]ttlEntry[*cse.StockExplorerPayload]),
		techBySymbol:  make(map[string]*cse.TechnicalSummary),
		fundBySymbol:  make(map[string]db.FundamentalRecord),
		subscribers:   make(map[chan []byte]struct{}),
	}
}

// SetRepo attaches a PostgreSQL / TimescaleDB repository for durable persistence.
func (s *MarketStore) SetRepo(repo *db.Repo) {
	s.repo = repo
}

// Repo returns the attached PostgreSQL repository, or nil in memory-only mode.
func (s *MarketStore) Repo() *db.Repo {
	return s.repo
}

// SetRedis attaches an optional Redis cache layer.
func (s *MarketStore) SetRedis(r *cache.Redis) {
	s.redis = r
}

// Start runs an immediate initial refresh and starts the background market-hours poller.
func (s *MarketStore) Start(ctx context.Context) {
	// Initial synchronous warm-up (bounded to 20s so startup stays snappy).
	initCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	s.loadFundamentalsFromDB(initCtx)
	s.RefreshAll(initCtx)
	s.ReloadValuations(initCtx)
	cancel()

	go s.pollLoop(ctx)
	s.startBackgroundBackfill(ctx)
}

func (s *MarketStore) pollLoop(ctx context.Context) {
	backoff := 0
	for {
		interval := s.pollInterval(time.Now())
		if backoff > 0 {
			interval = min(10*time.Minute, time.Duration(backoff)*30*time.Second)
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			err := s.RefreshAll(reqCtx)
			cancel()
			if err != nil {
				backoff = min(backoff+1, 10)
			} else {
				backoff = 0
			}
		}
	}
}

// RefreshAll concurrently polls CSE and updates the snapshot store. CBSL data
// and the news wire are refreshed on their own cadence (SyncCBSL, SyncNews).
func (s *MarketStore) RefreshAll(ctx context.Context) error {
	var (
		wg          sync.WaitGroup
		statusStr   string
		isOpen      bool
		turnover    float64
		shareVol    int64
		trades      int64
		tradeDate   int64
		aspi        cse.IndexQuote
		snp         cse.IndexQuote
		aspiChart   []cse.ChartPoint
		stocks      []cse.StockQuote
		breadth     cse.MarketBreadth
		sectors     []cse.SectorQuote
		annc        []cse.Announcement
		fins        []cse.FinancialReport
		errMu       sync.Mutex
		firstErr    error
	)

	recordErr := func(label string, err error) {
		if err == nil {
			return
		}
		log.Printf("refresh %s: %v", label, err)
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
	}

	s.maybeSyncMacro()

	wg.Add(9)
	go func() {
		defer wg.Done()
		var err error
		statusStr, isOpen, err = s.cseClient.MarketStatus(ctx)
		recordErr("marketStatus", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		turnover, shareVol, trades, tradeDate, err = s.cseClient.MarketSummary(ctx)
		recordErr("marketSummary", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		aspi, err = s.cseClient.ASPIData(ctx)
		recordErr("aspiData", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		snp, err = s.cseClient.SNPData(ctx)
		recordErr("snpData", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		aspiChart, err = s.cseClient.ASPIChart(ctx)
		recordErr("aspiChart", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		stocks, breadth, err = s.cseClient.TradeSummary(ctx)
		recordErr("tradeSummary", err)
		if err == nil {
			s.enrichCrossings(ctx, stocks)
		}
	}()
	go func() {
		defer wg.Done()
		var err error
		sectors, err = s.cseClient.AllSectors(ctx)
		recordErr("allSectors", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		annc, err = s.cseClient.ApprovedAnnouncements(ctx)
		recordErr("approvedAnnouncements", err)
	}()
	go func() {
		defer wg.Done()
		var err error
		fins, err = s.cseClient.FinancialAnnouncements(ctx)
		recordErr("financialAnnouncements", err)
	}()

	wg.Wait()
	s.applySecurityMaster(stocks)
	s.tagAnnouncementSymbols(annc)

	now := time.Now().UTC()
	s.mu.Lock()
	if statusStr != "" {
		s.overview.MarketStatus = statusStr
		s.overview.IsOpen = isOpen
	}
	if turnover > 0 {
		s.overview.Turnover = turnover
		s.overview.ShareVolume = shareVol
		s.overview.Trades = trades
		s.overview.TradeDateMs = tradeDate
	}
	if aspi.Value > 0 {
		s.overview.ASPI = aspi
	}
	if snp.Value > 0 {
		s.overview.SNP = snp
	}
	if len(aspiChart) > 0 {
		s.overview.ASPIChart = downsampleChart(aspiChart, 90)
	}
	if len(stocks) > 0 {
		s.stocks = stocks
		s.overview.Breadth = breadth
		idx := make(map[string]cse.StockQuote, len(stocks))
		for _, st := range stocks {
			idx[strings.ToUpper(st.Symbol)] = st
			idx[strings.ToUpper(st.ShortSymbol)] = st
		}
		s.stockBySymbol = idx
	}
	if len(sectors) > 0 {
		s.sectors = sectors
	}
	if len(annc) > 0 {
		s.announcements = annc
	}
	if len(fins) > 0 {
		s.financials = fins
	}
	s.overview.CapturedAt = now
	s.lastSync = now
	if firstErr != nil {
		s.lastErr = firstErr.Error()
	} else {
		s.lastErr = ""
	}
	overviewCopy := s.overview
	stocksCopy := append([]cse.StockQuote(nil), s.stocks...)
	stockMapCopy := make(map[string]cse.StockQuote, len(s.stockBySymbol))
	for k, v := range s.stockBySymbol {
		stockMapCopy[k] = v
	}
	s.mu.Unlock()

	if s.repo != nil {
		go s.persistRefresh(overviewCopy, stocksCopy, stockMapCopy)
	}

	s.broadcast(SSEEvent{
		Type:      "market_update",
		Timestamp: now,
		Payload:   overviewCopy,
	})
	return firstErr
}

func (s *MarketStore) persistRefresh(ov cse.MarketOverview, stocks []cse.StockQuote, stockMap map[string]cse.StockQuote) {
	pCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.repo.RecordIndexSnapshots(pCtx, ov); err != nil {
		log.Printf("postgres RecordIndexSnapshots: %v", err)
	}
	tradeDate := sessionDate(ov)
	if err := s.repo.UpsertDailyQuotes(pCtx, tradeDate, stocks); err != nil {
		log.Printf("postgres UpsertDailyQuotes: %v", err)
	}
	if err := s.repo.UpsertStockSectors(pCtx, stocks); err != nil {
		log.Printf("postgres UpsertStockSectors: %v", err)
	}
	if err := s.repo.UpsertMarketCrossings(pCtx, tradeDate, stocks); err != nil {
		log.Printf("postgres UpsertMarketCrossings: %v", err)
	}
	s.recordIntraday(pCtx, ov, stocks)
	// Alerts are evaluated exactly once per poll cycle.
	s.evaluateLiveAlerts(pCtx, stockMap)
	if s.redis != nil {
		_ = s.redis.SetJSON(pCtx, "cse:overview", ov, 2*time.Minute)
	}
}

// IsMarketOpen returns whether CSE reported an open market.
func (s *MarketStore) IsMarketOpen() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.overview.IsOpen
}

// Health returns sync and database diagnostics.
func (s *MarketStore) Health() map[string]any {
	s.mu.RLock()
	out := map[string]any{
		"status":       "ok",
		"marketStatus": s.overview.MarketStatus,
		"isOpen":       s.overview.IsOpen,
		"stockCount":   len(s.stocks),
		"sectorCount":  len(s.sectors),
		"lastSync":     s.lastSync,
		"lastError":    s.lastErr,
		"database":     "memory-only",
		"redis":        "disabled",
	}
	s.mu.RUnlock()

	if s.redis != nil {
		out["redis"] = "connected"
	}

	if s.repo != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if candles, snaps, alerts, err := s.repo.Stats(ctx); err == nil {
			out["database"] = "postgres"
			out["storedCandles"] = candles
			out["storedSnapshots"] = snaps
			out["alertCount"] = alerts
		} else {
			out["database"] = "postgres-error"
		}
	}
	return out
}

// Overview returns the latest MarketOverview snapshot.
func (s *MarketStore) Overview() cse.MarketOverview {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.overview
}

// Stocks returns all normalized equity quotes, enriched with cached technicals & 90D sparklines.
func (s *MarketStore) Stocks() []cse.StockQuote {
	s.mu.RLock()
	out := make([]cse.StockQuote, len(s.stocks))
	copy(out, s.stocks)
	s.mu.RUnlock()

	s.techMu.RLock()
	if len(s.techBySymbol) > 0 {
		for i := range out {
			if t, ok := s.techBySymbol[strings.ToUpper(out[i].Symbol)]; ok && t != nil {
				applyTechnicals(&out[i], t)
			}
		}
	}
	s.techMu.RUnlock()

	// EPS, NAV, P/E and P/B come only from valuations derived from parsed filings.
	s.applyValuations(out)
	s.applyDividendMetrics(out)
	s.applyOwnership(out)
	return out
}

// FindStock resolves either full ("JKH.N0000") or short ("JKH") symbols.
func (s *MarketStore) FindStock(symbol string) (cse.StockQuote, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q, ok := s.stockBySymbol[strings.ToUpper(strings.TrimSpace(symbol))]
	return q, ok
}

// Sectors returns all normalized GICS sector quotes.
func (s *MarketStore) Sectors() []cse.SectorQuote {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]cse.SectorQuote, len(s.sectors))
	copy(out, s.sectors)
	return out
}

// Movers derives top gainers, top losers, most active by turnover, and crossings.
func (s *MarketStore) Movers(limit int) cse.MarketMovers {
	stocks := s.Stocks()
	byPctDesc := append([]cse.StockQuote(nil), stocks...)
	sort.Slice(byPctDesc, func(i, j int) bool { return byPctDesc[i].Pct > byPctDesc[j].Pct })

	byPctAsc := append([]cse.StockQuote(nil), stocks...)
	sort.Slice(byPctAsc, func(i, j int) bool { return byPctAsc[i].Pct < byPctAsc[j].Pct })

	byTurn := append([]cse.StockQuote(nil), stocks...)
	sort.Slice(byTurn, func(i, j int) bool { return byTurn[i].Turnover > byTurn[j].Turnover })

	// Crossings: negotiated block trades only (CrossingVolume excludes
	// on-board volume), largest crossing value first.
	var crossings []cse.StockQuote
	for _, st := range stocks {
		if st.CrossingVolume > 0 {
			crossings = append(crossings, st)
		}
	}
	sort.Slice(crossings, func(i, j int) bool { return crossings[i].CrossingValue > crossings[j].CrossingValue })

	take := func(list []cse.StockQuote) []cse.StockQuote {
		if len(list) > limit {
			return list[:limit]
		}
		return list
	}
	return cse.MarketMovers{
		Gainers:   take(byPctDesc),
		Losers:    take(byPctAsc),
		Active:    take(byTurn),
		Crossings: take(crossings),
	}
}

// Announcements returns market-wide corporate disclosures and financial PDF filings.
func (s *MarketStore) Announcements() ([]cse.Announcement, []cse.FinancialReport) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a := append([]cse.Announcement(nil), s.announcements...)
	f := append([]cse.FinancialReport(nil), s.financials...)
	return a, f
}

// News returns the merged, de-duplicated Sri Lankan business news wire.
func (s *MarketStore) News() []cse.NewsItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]cse.NewsItem(nil), s.news...)
}

// StockExplorer builds (and short-TTL caches) the complete Stock Explorer view:
// tearsheet, chart, technicals, correlated news/filing events, and quarterly/annual PDF reports.
func (s *MarketStore) StockExplorer(ctx context.Context, rawSymbol string, period string) (*cse.StockExplorerPayload, error) {
	period = strings.ToUpper(strings.TrimSpace(period))
	if period == "" {
		period = "1Y"
	}

	resolved := strings.ToUpper(strings.TrimSpace(rawSymbol))
	var quotePtr *cse.StockQuote
	if q, ok := s.FindStock(resolved); ok {
		resolved = q.Symbol
		qCopy := q
		quotePtr = &qCopy
	} else if !strings.Contains(resolved, ".") {
		resolved = resolved + ".N0000"
	}

	cacheKey := resolved + "|" + period
	s.explorerMu.RLock()
	if entry, ok := s.explorerCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		s.explorerMu.RUnlock()
		return entry.value, nil
	}
	s.explorerMu.RUnlock()

	if s.redis != nil {
		var cached cse.StockExplorerPayload
		if hit, err := s.redis.GetJSON(ctx, "cse:explorer:"+cacheKey, &cached); err == nil && hit {
			return &cached, nil
		}
	}

	detail, err := s.cseClient.CompanyInfo(ctx, resolved)
	if err != nil {
		return nil, err
	}

	stockID := detail.ID
	if stockID == 0 && quotePtr != nil {
		stockID = quotePtr.ID
	}

	var (
		wg        sync.WaitGroup
		chartPts  []cse.ChartPoint
		chartMeta *cse.ChartMeta
		yearPts   []cse.ChartPoint
		annc      []cse.Announcement
		fins      []cse.FinancialReport
		newsItems []cse.NewsItem
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		// Daily periods come from stored candles (CSE fallback); 1D is intraday.
		if period == "1D" {
			if stockID > 0 {
				if pts, err := s.cseClient.StockChart(ctx, stockID, period); err == nil {
					chartPts, chartMeta = intradayChart(pts)
				}
			}
		} else {
			chartPts, chartMeta = s.dailyBars(ctx, resolved, stockID, period)
		}
		if period != "1Y" {
			yearPts, _ = s.dailyBars(ctx, resolved, stockID, "1Y")
		}
	}()
	go func() {
		defer wg.Done()
		if list, err := s.cseClient.CompanyAnnouncements(ctx, resolved); err == nil {
			annc = list
		}
	}()
	go func() {
		defer wg.Done()
		if list, err := s.cseClient.CompanyFinancials(ctx, resolved); err == nil {
			fins = list
		}
	}()
	go func() {
		defer wg.Done()
		newsItems = s.CompanyNewsItems(ctx, resolved, 18)
	}()
	wg.Wait()

	if period == "1Y" {
		yearPts = chartPts
	}

	tech := computeExplorerTechnicals(yearPts, detail.TodayTurnover)

	// Detect & correlate price swings with official CSE filings and dated news.
	var events []cse.CorrelatedEvent
	if period != "1D" {
		events = analytics.DetectAndCorrelateEvents(chartPts, annc, newsItems)
	}

	if len(annc) > 40 {
		annc = annc[:40]
	}
	if len(fins) > 20 {
		fins = fins[:20]
	}

	payload := &cse.StockExplorerPayload{
		Symbol:        resolved,
		Period:        period,
		Quote:         quotePtr,
		Detail:        detail,
		Chart:         chartPts,
		ChartMeta:     chartMeta,
		Technicals:    tech,
		Events:        events,
		Announcements: annc,
		Financials:    fins,
		News:          newsItems,
		CapturedAt:    time.Now().UTC(),
	}
	if period != "1D" {
		if bench := s.benchmarkFor(ctx, chartPts); len(bench) > 0 {
			payload.Benchmark = bench
			payload.BenchmarkLabel = "^ASPI"
		}
	}

	ttl := 3 * time.Minute
	if period == "1D" && s.IsMarketOpen() {
		ttl = 30 * time.Second
	}
	s.explorerMu.Lock()
	s.explorerCache[cacheKey] = ttlEntry[*cse.StockExplorerPayload]{
		value:     payload,
		expiresAt: time.Now().Add(ttl),
	}
	s.explorerMu.Unlock()
	if s.redis != nil {
		_ = s.redis.SetJSON(ctx, "cse:explorer:"+cacheKey, payload, ttl)
	}

	return payload, nil
}

// AnnouncementDetail proxies expanded announcement details by announcementId.
func (s *MarketStore) AnnouncementDetail(ctx context.Context, id int64) (*cse.AnnouncementDetail, error) {
	return s.cseClient.AnnouncementByID(ctx, id)
}

// Economics returns Sri Lanka macro series from World Bank combined with CBSL FX (cached 1h).
func (s *MarketStore) Economics(ctx context.Context) *intel.EconomicsPayload {
	s.intelMu.RLock()
	if s.econCache.value != nil && time.Now().Before(s.econCache.expiresAt) {
		val := *s.econCache.value
		s.intelMu.RUnlock()
		// FX is synced separately; always report the current rate and source.
		if fx := s.Overview().FXUSD; fx != nil {
			val.USDToLKR, val.FXDate, val.FXSource, val.FXOfficial = fx.Rate, fx.Date, fx.Source, fx.Official
		}
		return &val
	}
	s.intelMu.RUnlock()

	ov := s.Overview()
	rate, fxDate := 0.0, ""
	if ov.FXUSD != nil {
		rate = ov.FXUSD.Rate
		fxDate = ov.FXUSD.Date
	}
	payload := s.intelClient.FetchSriLankaEconomics(ctx, rate, fxDate)
	if ov.FXUSD != nil && payload != nil {
		payload.FXSource = ov.FXUSD.Source
		payload.FXOfficial = ov.FXUSD.Official
	}

	s.intelMu.Lock()
	s.econCache = ttlEntry[*intel.EconomicsPayload]{
		value:     payload,
		expiresAt: time.Now().Add(1 * time.Hour),
	}
	s.intelMu.Unlock()
	return payload
}

// Geopolitics returns live Sri Lanka political/policy events and Shock -> CSE Sector -> Stock
// scenarios hydrated with live CSE stock and sector prices.
func (s *MarketStore) Geopolitics(ctx context.Context) *intel.GeopoliticsPayload {
	if p := s.storedGeopolitics(ctx); p != nil {
		return p
	}
	s.intelMu.RLock()
	var events []intel.GeoEvent
	hasCached := len(s.geoEvents.value) > 0 && time.Now().Before(s.geoEvents.expiresAt)
	if hasCached {
		events = s.geoEvents.value
	}
	s.intelMu.RUnlock()

	if !hasCached {
		events = s.intelClient.FetchGeopoliticalEvents(ctx)
		s.intelMu.Lock()
		s.geoEvents = ttlEntry[[]intel.GeoEvent]{
			value:     events,
			expiresAt: time.Now().Add(10 * time.Minute),
		}
		s.intelMu.Unlock()
	}

	return intel.BuildGeopoliticsPayload(events, s.EngineScenarios(ctx), s.Stocks(), s.Sectors())
}

// Backtest runs a trading strategy simulation on full daily bars (stored candles,
// CSE fallback) for req.Days calendar days (default 365). Bars are never thinned.
func (s *MarketStore) Backtest(ctx context.Context, req analytics.BacktestRequest) (*analytics.BacktestResult, error) {
	sym := strings.ToUpper(strings.TrimSpace(req.Symbol))
	var stockID int64
	if q, ok := s.FindStock(sym); ok {
		sym, stockID = q.Symbol, q.ID
	} else if !strings.Contains(sym, ".") {
		sym += ".N0000"
	}
	if stockID == 0 {
		if detail, err := s.cseClient.CompanyInfo(ctx, sym); err == nil {
			stockID = detail.ID
		}
	}
	days := req.Days
	if days <= 0 {
		days = 365
	}
	bars, meta := s.backtestBars(ctx, sym, stockID, days)
	req.Symbol = sym
	res, err := analytics.RunBacktest(bars, req)
	if err != nil {
		return nil, err
	}
	if meta != nil {
		res.DataSource, res.FromDate, res.ToDate = meta.Source, meta.From, meta.To
	}
	return res, nil
}

// Subscribe registers an SSE subscriber channel.
func (s *MarketStore) Subscribe() chan []byte {
	ch := make(chan []byte, 8)
	s.subMu.Lock()
	s.subscribers[ch] = struct{}{}
	s.subMu.Unlock()
	return ch
}

// Unsubscribe removes an SSE subscriber channel.
func (s *MarketStore) Unsubscribe(ch chan []byte) {
	s.subMu.Lock()
	delete(s.subscribers, ch)
	s.subMu.Unlock()
	close(ch)
}

func (s *MarketStore) broadcast(ev SSEEvent) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for ch := range s.subscribers {
		select {
		case ch <- b:
		default:
		}
	}
}

func downsampleChart(pts []cse.ChartPoint, maxN int) []cse.ChartPoint {
	if len(pts) <= maxN || maxN < 2 {
		return pts
	}
	out := make([]cse.ChartPoint, 0, maxN)
	step := float64(len(pts)) / float64(maxN)
	for i := 0; i < maxN-1; i++ {
		out = append(out, pts[int(float64(i)*step)])
	}
	out = append(out, pts[len(pts)-1])
	return out
}
