package store

import (
	"context"
	"errors"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
)

// Cache lifetimes for screener inputs. Extended technicals change once a day (the
// technicals job), filing growth when filings are parsed, the S&P SL20 basket
// twice a year.
const (
	screenerRowsTTL     = 10 * time.Second
	screenerExtTTL      = 10 * time.Minute
	screenerGrowthTTL   = 30 * time.Minute
	sl20TTL             = 12 * time.Hour
	sl20RetryAfterError = 15 * time.Minute
)

// Ownership is a stock's foreign holding and free-float proxy, supplied by an
// ownership data source (see SetOwnershipProvider).
type Ownership struct {
	ForeignPct *float64
	FloatPct   *float64
	AsOf       string
	Basis      string
	// ForeignSource is cse_daily or top20_estimate; the net flows are daily only.
	ForeignSource    string
	ForeignAsOf      string
	NetForeign1DLKR  *float64
	NetForeign5DLKR  *float64
	NetForeign20DLKR *float64
	NetForeign20DPct *float64 // net foreign shares over 20 report days, % of listed shares
}

// OwnershipFunc returns ownership figures for a symbol, or false when none.
type OwnershipFunc func(symbol string) (Ownership, bool)

// screenerState caches the screener's inputs. Its zero value is ready to use.
type screenerState struct {
	mu sync.Mutex

	ext       map[string]*analytics.ExtendedTechnicals
	extLoaded time.Time

	growth       map[string]*filings.Growth
	growthLoaded time.Time
	// filingDates is the newest stored financial-statement upload date per symbol.
	filingDates map[string]string

	sl20       map[string]bool
	sl20AsOf   time.Time
	sl20Err    string
	sl20Tried  time.Time
	sl20Source func(context.Context) ([]cse.IndexConstituent, error)

	ownership OwnershipFunc

	rows      []screener.Row
	rowsCtx   screener.Context
	rowsBuilt time.Time
}

// SetOwnershipProvider plugs in foreign-holding and free-float figures. Until one
// is set the screener shows those columns as n/a.
func (s *MarketStore) SetOwnershipProvider(fn OwnershipFunc) {
	s.screener.mu.Lock()
	s.screener.ownership = fn
	s.screener.rowsBuilt = time.Time{}
	s.screener.mu.Unlock()
}

// InvalidateScreener drops cached screener inputs, e.g. after the technicals job
// or a filings sync, so the next request reloads them.
func (s *MarketStore) InvalidateScreener() {
	s.screener.mu.Lock()
	s.screener.extLoaded, s.screener.growthLoaded, s.screener.rowsBuilt = time.Time{}, time.Time{}, time.Time{}
	s.screener.mu.Unlock()
}

func (s *MarketStore) loadExtended(ctx context.Context) map[string]*analytics.ExtendedTechnicals {
	st := &s.screener
	if st.ext != nil && time.Since(st.extLoaded) < screenerExtTTL {
		return st.ext
	}
	if s.repo == nil {
		return st.ext
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stored, err := s.repo.LoadScreenerMetrics(qctx)
	if err != nil {
		log.Printf("screener: load extended technicals: %v", err)
		st.extLoaded = time.Now().Add(-screenerExtTTL + time.Minute) // retry in a minute
		return st.ext
	}
	m := make(map[string]*analytics.ExtendedTechnicals, len(stored))
	for sym, e := range stored {
		m[strings.ToUpper(sym)] = e.Metrics
	}
	st.ext, st.extLoaded = m, time.Now()
	return m
}

func (s *MarketStore) loadGrowth(ctx context.Context) map[string]*filings.Growth {
	st := &s.screener
	if st.growth != nil && time.Since(st.growthLoaded) < screenerGrowthTTL {
		return st.growth
	}
	if s.repo == nil {
		return st.growth
	}
	qctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	all, err := s.repo.ListAllFilingFacts(qctx)
	if err != nil {
		log.Printf("screener: load filing facts: %v", err)
		st.growthLoaded = time.Now().Add(-screenerGrowthTTL + time.Minute)
		return st.growth
	}
	now := time.Now()
	m := make(map[string]*filings.Growth, len(all))
	dates := make(map[string]string, len(all))
	for sym, facts := range all {
		key := strings.ToUpper(sym)
		m[key] = filings.DeriveGrowth(sym, facts, now)
		for _, f := range facts {
			if d := isoDay(f.UploadedDate); d > dates[key] {
				dates[key] = d
			}
		}
	}
	st.growth, st.growthLoaded, st.filingDates = m, now, dates
	return m
}

// loadSL20 returns the S&P SL20 constituent set from CSE (cached; one upstream
// request per 12 hours through the shared rate limiter). On failure the last
// good list is kept.
func (s *MarketStore) loadSL20(ctx context.Context) (map[string]bool, screener.Context) {
	st := &s.screener
	sc := screener.Context{}
	fresh := st.sl20 != nil && time.Since(st.sl20AsOf) < sl20TTL
	retryOK := time.Since(st.sl20Tried) >= sl20RetryAfterError
	// No upstream request before the market snapshot has loaded (cold start, tests).
	warm := len(s.rawStocks()) > 0
	if !fresh && retryOK && warm && (s.cseClient != nil || st.sl20Source != nil) {
		st.sl20Tried = time.Now()
		src := st.sl20Source
		if src == nil {
			client := s.cseClient.WithLimiter(cse.SharedLimiter())
			src = func(c context.Context) ([]cse.IndexConstituent, error) {
				var out []cse.IndexConstituent
				err := cse.Backoff(c, 2, 2*time.Second, 10*time.Second, func(rc context.Context) error {
					var err error
					out, err = client.SPSL20Constituents(rc)
					return err
				})
				return out, err
			}
		}
		fctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		list, err := src(fctx)
		cancel()
		if err != nil {
			st.sl20Err = err.Error()
			log.Printf("screener: S&P SL20 constituents: %v", err)
		} else {
			syms := make([]string, 0, len(list))
			for _, c := range list {
				syms = append(syms, c.Symbol)
			}
			st.sl20, st.sl20AsOf, st.sl20Err = screener.SL20Lines(syms), time.Now(), ""
		}
	}
	if st.sl20 != nil {
		sc.SL20Available = true
		sc.SL20AsOf = st.sl20AsOf.In(marketcal.Colombo).Format("2006-01-02 15:04")
	} else {
		sc.SL20Reason = "the CSE constituent list could not be loaded"
		if !warm {
			sc.SL20Reason = "the market snapshot has not loaded yet"
		}
		if st.sl20Err != "" {
			sc.SL20Reason += " (" + st.sl20Err + ")"
		}
	}
	return st.sl20, sc
}

// ScreenerRows returns one screener row per listed security with every column,
// signals and sector verdicts, plus the context presets need. Rows are shared;
// callers must not modify them.
func (s *MarketStore) ScreenerRows(ctx context.Context) ([]screener.Row, screener.Context) {
	st := &s.screener
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.rows != nil && time.Since(st.rowsBuilt) < screenerRowsTTL {
		c := st.rowsCtx
		c.Now = time.Now().In(marketcal.Colombo)
		return st.rows, c
	}
	ext := s.loadExtended(ctx)
	growth := s.loadGrowth(ctx)
	sl20, sc := s.loadSL20(ctx)
	sc.Now = time.Now().In(marketcal.Colombo)
	own := st.ownership
	if own == nil {
		own = s.capitalOwnership
	}
	rows := s.buildScreenerRows(ext, growth, sl20, own)
	sc.FinancialsSince = screener.RecentFinancialsSince(rows, sc.Now)
	st.rows, st.rowsCtx, st.rowsBuilt = rows, sc, time.Now()
	return rows, sc
}

func (s *MarketStore) buildScreenerRows(ext map[string]*analytics.ExtendedTechnicals, growth map[string]*filings.Growth,
	sl20 map[string]bool, own OwnershipFunc) []screener.Row {
	quotes := s.Stocks()

	s.techMu.RLock()
	tech := make(map[string]*cse.TechnicalSummary, len(s.techBySymbol))
	for k, v := range s.techBySymbol {
		tech[k] = v
	}
	s.techMu.RUnlock()

	s.filings.mu.RLock()
	vals := make(map[string]*filings.Valuation, len(s.filings.vals))
	for k, v := range s.filings.vals {
		vals[k] = v
	}
	s.filings.mu.RUnlock()

	annc, fins := s.Announcements()
	lastAnn := map[string][2]string{} // issuer -> date, category
	for _, a := range annc {
		iss := s.issuerFor(a.Symbol)
		d := isoDay(a.DateISO)
		if iss == "" || d == "" {
			continue
		}
		if cur, ok := lastAnn[iss]; !ok || d > cur[0] {
			lastAnn[iss] = [2]string{d, a.Category}
		}
	}
	lastFin := map[string]string{}
	for _, f := range fins {
		iss := s.issuerFor(f.Symbol)
		d := isoDay(f.DateISO)
		if iss == "" || d == "" {
			continue
		}
		if d > lastFin[iss] {
			lastFin[iss] = d
		}
	}
	// Parsed filings in the database cover issuers beyond the recent-reports feed.
	for sym, d := range s.screener.filingDates {
		if iss := s.issuerFor(sym); iss != "" && d > lastFin[iss] {
			lastFin[iss] = d
		}
	}

	rows := make([]screener.Row, 0, len(quotes))
	for _, q := range quotes {
		sym := strings.ToUpper(q.Symbol)
		r := screener.Row{
			Symbol: q.Symbol, ShortSymbol: q.ShortSymbol, Name: q.Name, Sector: q.Sector,
			SectorSource: q.SectorSource, OfficialSector: q.SectorSource == cse.SectorSourceCSE && q.Sector != "",
			ShareClass: q.ShareClass,
			Price:      q.Price, Change: q.Change, Pct: q.Pct, Volume: q.Volume, Trades: q.Trades,
			Turnover: q.Turnover, MarketCap: q.MarketCap, CrossingVolume: q.CrossingVolume, CrossingValue: q.CrossingValue,
			Sparkline: q.Sparkline90D, RSI14: q.RSI14, SMA50GapPct: q.SMA50DiffPct, Return1M: q.Return1M, Return1Y: q.Return1Y,
			EPSTTM: q.EPSTTM, NAVPS: q.NAVPerShare, PE: q.PE, PEBasis: q.PEBasis, PB: q.PB, PBBasis: q.PBBasis,
			DividendYield: q.DividendYield, DPSTTM: q.DPSTTM, DividendYieldBasis: q.DividendYieldBasis,
			DividendYieldAsOf: q.DividendYieldAsOf, FundamentalsUnverified: q.FundamentalsUnverified,
			SL20: sl20[sym],
		}
		if r.OfficialSector {
			if g, ok := screener.CanonicalSector(q.Sector); ok {
				if g != q.Sector {
					r.Sector, r.SectorLabel = g, q.Sector
				}
			} else {
				r.OfficialSector = false // a legacy or cross-group label: no sector comparison
			}
		}
		if q.Volume > 0 && q.Turnover > 0 {
			v := round2(q.Turnover / float64(q.Volume))
			r.VWAP = &v
		}
		if t := tech[sym]; t != nil {
			na := map[string]bool{}
			for _, f := range t.Unavailable {
				na[f] = true
			}
			take := func(field string, v float64) *float64 {
				if na[field] {
					return nil
				}
				return &v
			}
			r.TechAsOf = t.AsOfDate
			r.Return1W = take("return1W", t.Return1W)
			r.Return3M = take("return3M", t.Return3M)
			r.ATR14Pct = take("atr14Pct", t.ATR14Pct)
			r.MACDHist = take("macd", t.MACDHist)
			if !na["macd"] {
				r.MACDBias = t.MACDBias
			}
		}
		if e := ext[sym]; e != nil {
			r.Return6M, r.High52W, r.Low52W, r.Pos52W = e.Return6M, e.High52W, e.Low52W, e.Pos52W
			r.SMA200GapPct, r.CrossState, r.CrossDate = e.SMA200GapPct, e.CrossState, e.CrossDate
			r.BollingerPctB, r.VWAP20, r.VWAP20GapPct, r.Beta1Y = e.BollingerPctB, e.VWAP20, e.VWAP20GapPct, e.Beta1Y
			r.TurnoverMedian20, r.VolumeZ = e.TurnoverMedian20, e.VolumeZ
			if r.TechAsOf == "" {
				r.TechAsOf = e.AsOfDate
			}
			if e.TurnoverMedian20 != nil && *e.TurnoverMedian20 > 0 {
				v := round2(q.Turnover / *e.TurnoverMedian20)
				r.TurnoverSurge = &v
				r.TurnoverSurgeNote = "today's turnover ÷ median turnover (close × volume) of the 20 sessions before " + e.AsOfDate
			}
		}
		if v := vals[sym]; v != nil {
			if fq := v.ForQuote(q.Symbol, q.ShareClass, q.Price); fq != nil && fq.ROE != nil {
				r.ROE, r.ROEBasis = fq.ROE, fq.ROEBasis
			}
		}
		if g := growth[sym]; g != nil && filings.OrdinaryClass(q.ShareClass, q.Symbol) {
			if r.EPSTTM != nil {
				r.EPSYoY, r.EPSYoYBasis = g.EPSYoY, g.EPSBasis
			}
			if r.NAVPS != nil {
				r.NAVYoY, r.NAVYoYBasis = g.NAVYoY, g.NAVBasis
			}
		}
		if own != nil {
			if o, ok := own(q.Symbol); ok {
				r.ForeignPct, r.FloatPct, r.OwnershipAsOf, r.OwnershipBasis = o.ForeignPct, o.FloatPct, o.AsOf, o.Basis
				r.ForeignSource, r.ForeignAsOf = o.ForeignSource, o.ForeignAsOf
				r.NetForeign1DLKR, r.NetForeign5DLKR, r.NetForeign20DLKR, r.NetForeign20DPct = o.NetForeign1DLKR, o.NetForeign5DLKR, o.NetForeign20DLKR, o.NetForeign20DPct
			}
		}
		iss := filings.IssuerPrefix(q.Symbol)
		if a, ok := lastAnn[iss]; ok {
			r.LastAnnouncement, r.LastAnnouncementCategory = a[0], a[1]
		}
		r.LastFinancial = lastFin[iss]
		rows = append(rows, r)
	}
	medians := screener.SectorMedians(rows)
	screener.ApplyVerdicts(rows, medians)
	for i := range rows {
		rows[i].Signals = screener.ComputeSignals(&rows[i])
	}
	return rows
}

func (s *MarketStore) issuerFor(sym string) string {
	sym = strings.TrimSpace(sym)
	if sym == "" {
		return ""
	}
	if q, ok := s.FindStock(sym); ok {
		return filings.IssuerPrefix(q.Symbol)
	}
	return filings.IssuerPrefix(sym)
}

func isoDay(iso string) string {
	if len(iso) < 10 {
		return ""
	}
	return iso[:10]
}

// ScreenerQuery evaluates a screener request on the current rows.
func (s *MarketStore) ScreenerQuery(ctx context.Context, spec screener.Spec) screener.Result {
	rows, sc := s.ScreenerRows(ctx)
	return screener.Query(rows, spec, sc)
}

// ScreenerPresets lists the built-in sections with their current counts.
func (s *MarketStore) ScreenerPresets(ctx context.Context) []screener.PresetInfo {
	rows, sc := s.ScreenerRows(ctx)
	return screener.PresetCatalog(rows, sc)
}

// SectorMedians returns valuation medians per official CSE sector (one line per
// issuer, at least screener.MinSectorSample issuers per median). Other features
// can call it with screener.MultipleVerdict to label a multiple against its sector.
func (s *MarketStore) SectorMedians(ctx context.Context) map[string]screener.SectorStats {
	rows, _ := s.ScreenerRows(ctx)
	return screener.SectorMedians(rows)
}

// PeersPayload is the official-sector peer table for one stock.
type PeersPayload struct {
	Symbol         string                `json:"symbol"`
	Sector         string                `json:"sector,omitempty"`
	SectorSource   string                `json:"sectorSource,omitempty"`
	OfficialSector bool                  `json:"officialSector"`
	Medians        *screener.SectorStats `json:"medians,omitempty"`
	Peers          []screener.Row        `json:"peers"`
	Note           string                `json:"note,omitempty"`
	VerdictNote    string                `json:"verdictNote"`
}

// OfficialGroup returns the CSE industry group of a quote when its sector comes
// from the security master and names exactly one group.
func (s *MarketStore) OfficialGroup(q cse.StockQuote) (string, bool) {
	if q.SectorSource != cse.SectorSourceCSE || q.Sector == "" {
		return "", false
	}
	return screener.CanonicalSector(q.Sector)
}

// ErrUnknownSymbol is returned for a symbol that is not listed.
var ErrUnknownSymbol = errors.New("unknown symbol")

// Peers returns every listed security in the stock's official CSE sector (all
// share lines, largest market cap first) with sector medians and verdicts.
func (s *MarketStore) Peers(ctx context.Context, symbol string) (PeersPayload, error) {
	q, ok := s.FindStock(symbol)
	if !ok {
		return PeersPayload{}, ErrUnknownSymbol
	}
	rows, _ := s.ScreenerRows(ctx)
	p := PeersPayload{Symbol: q.Symbol, Sector: q.Sector, SectorSource: q.SectorSource, Peers: []screener.Row{},
		VerdictNote: screener.VerdictNote}
	group, ok := s.OfficialGroup(q)
	p.OfficialSector = ok
	if !ok {
		p.Note = "This security has no official CSE industry group in the security master (or only a legacy label " +
			"spanning several groups), so peers are not shown; the heuristic sector map is not used for peer comparison."
		return p, nil
	}
	p.Sector = group
	medians := screener.SectorMedians(rows)
	if m, ok := medians[group]; ok {
		p.Medians = &m
	}
	for _, r := range rows {
		if r.OfficialSector && r.Sector == group {
			p.Peers = append(p.Peers, r)
		}
	}
	sort.SliceStable(p.Peers, func(i, j int) bool { return p.Peers[i].MarketCap > p.Peers[j].MarketCap })
	return p, nil
}
