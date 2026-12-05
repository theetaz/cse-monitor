package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cbsl"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/intel"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// internalsLookback is how much stored history the market-internals views load.
const internalsLookback = 400 * 24 * time.Hour

// internalsState holds CSE daily market statistics, external macro series and
// the market-internals analytics derived from stored candles. The zero value
// is ready to use.
type internalsState struct {
	initOnce sync.Once
	loadOnce sync.Once
	cse      *cse.Client
	ext      *macro.ExternalClient

	mu               sync.RWMutex
	stats            []db.StoredMarketStats // ascending
	statsSyncedAt    time.Time
	statsErr         string
	brent            []macro.Point // ascending
	ncpi             *db.MacroObservation
	ncpiIndex        *db.MacroObservation
	externalSyncedAt time.Time
	externalErrs     []string

	bars         map[string][]intel.Bar
	sessions     []string
	breadth      []intel.BreadthDay
	turnover     map[string]float64 // equity turnover per session from stored candles
	volume       map[string]int64
	indexCloses  map[string][]intel.SeriesPoint
	indexNames   map[string]string // index code -> name
	crossings    map[string]float64
	computedAt   time.Time
	computeErr   string
	computing    atomic.Bool
	statsSyncing atomic.Bool
	extSyncing   atomic.Bool
}

func (s *MarketStore) mi() *internalsState {
	st := &s.internals
	st.initOnce.Do(func() {
		st.cse = cse.NewClient().WithLimiter(cse.SharedLimiter())
		st.ext = macro.NewExternalClient()
	})
	return st
}

// ensureInternals loads stored internals the first time a view needs them.
func (s *MarketStore) ensureInternals() {
	st := s.mi()
	st.loadOnce.Do(func() {
		if s.repo == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if err := s.RecomputeMarketInternals(ctx); err != nil {
			log.Printf("market internals: %v", err)
		}
	})
}

// SyncMarketStats fetches CSE's daily market statistics (the latest two
// sessions; one request through the shared CSE limiter) and stores them.
func (s *MarketStore) SyncMarketStats(ctx context.Context) error {
	st := s.mi()
	if !st.statsSyncing.CompareAndSwap(false, true) {
		return nil
	}
	defer st.statsSyncing.Store(false)
	var rows []cse.DailyMarketStats
	err := cse.Backoff(ctx, 3, 5*time.Second, time.Minute, func(ctx context.Context) error {
		var ferr error
		rows, ferr = st.cse.FetchDailyMarketSummary(ctx)
		return ferr
	})
	if err == nil && len(rows) == 0 {
		err = errors.New("dailyMarketSummery returned no sessions")
	}
	if err != nil {
		st.mu.Lock()
		st.statsErr = err.Error()
		st.mu.Unlock()
		return fmt.Errorf("daily market statistics: %w", err)
	}
	const source = "CSE daily market statistics (dailyMarketSummery)"
	if s.repo != nil {
		if err := s.repo.UpsertDailyMarketStats(ctx, rows, source, cse.DailyMarketSummaryURL); err != nil {
			return fmt.Errorf("persist daily market statistics: %w", err)
		}
	}
	now := time.Now()
	st.mu.Lock()
	byDate := map[string]db.StoredMarketStats{}
	for _, r := range st.stats {
		byDate[r.TradeDate] = r
	}
	for _, r := range rows {
		byDate[r.TradeDate] = db.StoredMarketStats{DailyMarketStats: r, Source: source, SourceURL: cse.DailyMarketSummaryURL, FetchedAt: now}
	}
	st.stats = sortedStats(byDate)
	st.statsSyncedAt, st.statsErr = now, ""
	st.mu.Unlock()
	return nil
}

func sortedStats(m map[string]db.StoredMarketStats) []db.StoredMarketStats {
	out := make([]db.StoredMarketStats, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TradeDate < out[j].TradeDate })
	return out
}

// SyncExternalMacro refreshes the Brent spot series (FRED) and the latest
// NCPI print (DCS) and stores them as macro observations. Two requests.
func (s *MarketStore) SyncExternalMacro(ctx context.Context) error {
	st := s.mi()
	if !st.extSyncing.CompareAndSwap(false, true) {
		return nil
	}
	defer st.extSyncing.Store(false)
	var errs []error
	var obs []db.MacroObservation
	from := time.Now().AddDate(0, 0, -45).Format("2006-01-02")
	brent, err := st.ext.FetchBrent(ctx, from)
	if err != nil {
		errs = append(errs, fmt.Errorf("brent: %w", err))
	}
	for _, p := range brent {
		obs = append(obs, db.MacroObservation{SeriesID: macro.SeriesBrent, ObsDate: p.Date, Value: p.Value, Unit: "usd_bbl",
			Label: "Brent crude, spot (Europe Brent FOB)", AsOfBasis: "trade date", Source: macro.SourceFRED, SourceURL: macro.FREDBrentPage})
	}
	ncpi, err := st.ext.FetchNCPI(ctx)
	if err != nil {
		errs = append(errs, fmt.Errorf("ncpi: %w", err))
	} else {
		obs = append(obs,
			db.MacroObservation{SeriesID: macro.SeriesNCPI, ObsDate: ncpi.Month, Value: ncpi.YoYPct, Unit: "pct",
				Label: "NCPI headline inflation (Y-o-Y)", AsOfBasis: "month", Source: macro.SourceDCS, SourceURL: macro.DCSNCPIPage},
			db.MacroObservation{SeriesID: macro.SeriesNCPIIdx, ObsDate: ncpi.Month, Value: ncpi.Index, Unit: "index",
				Label: "NCPI (2021=100)", AsOfBasis: "month", Source: macro.SourceDCS, SourceURL: macro.DCSNCPIPage})
	}
	if s.repo != nil && len(obs) > 0 {
		pctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.repo.UpsertMacroObservations(pctx, obs); err != nil {
			errs = append(errs, fmt.Errorf("persist: %w", err))
		}
	}
	st.mu.Lock()
	if len(brent) > 0 {
		st.brent = mergePoints(st.brent, brent)
	}
	for i := range obs {
		o := obs[i]
		switch o.SeriesID {
		case macro.SeriesNCPI:
			st.ncpi = &o
		case macro.SeriesNCPIIdx:
			st.ncpiIndex = &o
		}
	}
	st.externalSyncedAt = time.Now()
	st.externalErrs = errStrings(errs)
	st.mu.Unlock()
	return errors.Join(errs...)
}

func mergePoints(a, b []macro.Point) []macro.Point {
	m := map[string]float64{}
	for _, p := range a {
		m[p.Date] = p.Value
	}
	for _, p := range b {
		m[p.Date] = p.Value
	}
	out := make([]macro.Point, 0, len(m))
	for d, v := range m {
		out = append(out, macro.Point{Date: d, Value: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	if len(out) > 120 {
		out = out[len(out)-120:]
	}
	return out
}

// RecomputeMarketInternals reloads stored candles, index closes, crossings,
// daily statistics and external macro series, recomputes breadth for every
// stored session and persists the breadth history. Database only (no
// upstream requests).
func (s *MarketStore) RecomputeMarketInternals(ctx context.Context) error {
	if s.repo == nil {
		return errors.New("market internals need a database")
	}
	st := s.mi()
	if !st.computing.CompareAndSwap(false, true) {
		return nil
	}
	defer st.computing.Store(false)
	from := time.Now().Add(-internalsLookback).Format("2006-01-02")

	candles, err := s.repo.CandlesSince(ctx, from)
	if err != nil {
		st.mu.Lock()
		st.computeErr = err.Error()
		st.mu.Unlock()
		return fmt.Errorf("load candles: %w", err)
	}
	bars := map[string][]intel.Bar{}
	turnover := map[string]float64{}
	volume := map[string]int64{}
	for _, c := range candles {
		bars[c.Symbol] = append(bars[c.Symbol], intel.Bar{Date: c.Date, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume, Turnover: c.Turnover})
		turnover[c.Date] += c.Turnover
		volume[c.Date] += c.Volume
	}
	sessions := intel.Sessions(bars)
	breadth := []intel.BreadthDay{}
	if len(sessions) > 0 {
		breadth = intel.ComputeBreadth(bars, sessions, sessions[0])
	}

	idx, err := s.repo.IndexClosesSince(ctx, from)
	if err != nil {
		return fmt.Errorf("load index closes: %w", err)
	}
	closes := map[string][]intel.SeriesPoint{}
	for code, rows := range idx {
		for _, r := range rows {
			closes[code] = append(closes[code], intel.SeriesPoint{Date: r.Date, Value: r.Close})
		}
	}
	names := map[string]string{}
	if list, err := s.repo.ListMarketIndices(ctx); err == nil {
		for _, ix := range list {
			names[ix.Code] = ix.Name
		}
	}
	crossings, _ := s.repo.CrossingTotalsSince(ctx, from)
	stats, err := s.repo.DailyMarketStatsSince(ctx, from)
	if err != nil {
		return fmt.Errorf("load daily market statistics: %w", err)
	}
	brentObs, _ := s.repo.MacroSeries(ctx, macro.SeriesBrent, 120)
	ncpiObs, _ := s.repo.MacroSeries(ctx, macro.SeriesNCPI, 1)
	ncpiIdx, _ := s.repo.MacroSeries(ctx, macro.SeriesNCPIIdx, 1)

	// Persist the last year of breadth (the history the API serves).
	keep := breadth
	if len(keep) > 260 {
		keep = keep[len(keep)-260:]
	}
	rows := make([]db.BreadthRow, 0, len(keep))
	for _, b := range keep {
		rows = append(rows, db.BreadthRow{TradeDate: b.Date, Advancers: b.Advancers, Decliners: b.Decliners,
			Unchanged: b.Unchanged, Traded: b.Traded, AboveSMA20: b.AboveSMA20, SMA20N: b.SMA20N,
			AboveSMA50: b.AboveSMA50, SMA50N: b.SMA50N, AboveSMA200: b.AboveSMA200, SMA200N: b.SMA200N,
			NewHighs: b.NewHighs, NewLows: b.NewLows, HighsLowsN: b.HighsLowsN})
	}
	var persistErr error
	if len(rows) > 0 {
		persistErr = s.repo.UpsertBreadth(ctx, rows)
	}

	st.mu.Lock()
	st.bars, st.sessions, st.breadth = bars, sessions, breadth
	st.turnover, st.volume = turnover, volume
	st.indexCloses, st.indexNames, st.crossings = closes, names, crossings
	if len(stats) > 0 || st.stats == nil {
		st.stats = stats
	}
	if len(brentObs) > 0 {
		pts := make([]macro.Point, 0, len(brentObs))
		for _, o := range brentObs {
			pts = append(pts, macro.Point{Date: o.ObsDate, Value: o.Value})
		}
		st.brent = mergePoints(st.brent, pts)
	}
	if len(ncpiObs) > 0 && st.ncpi == nil {
		o := ncpiObs[0]
		st.ncpi = &o
	}
	if len(ncpiIdx) > 0 && st.ncpiIndex == nil {
		o := ncpiIdx[0]
		st.ncpiIndex = &o
	}
	st.computedAt = time.Now()
	st.computeErr = ""
	if persistErr != nil {
		st.computeErr = "persist breadth: " + persistErr.Error()
	}
	st.mu.Unlock()
	if persistErr != nil {
		return fmt.Errorf("persist breadth: %w", persistErr)
	}
	return nil
}

// ---------------------------------------------------------------- views

// MacroTickerItem is one value on the macro ticker. Value is nil (shown as
// n/a) with a Reason when the source has not been fetched.
type MacroTickerItem struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Value      *float64 `json:"value"`
	Unit       string   `json:"unit"` // pct | lkr_per_usd | usd_mn | usd_bbl | lkr | x
	Change     *float64 `json:"change,omitempty"`
	ChangeUnit string   `json:"changeUnit,omitempty"` // abs | bps
	AsOf       string   `json:"asOf,omitempty"`
	AsOfBasis  string   `json:"asOfBasis,omitempty"`
	Source     string   `json:"source"`
	SourceURL  string   `json:"sourceUrl,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

// MacroTickerView is the /macro/ticker payload.
type MacroTickerView struct {
	Items       []MacroTickerItem `json:"items"`
	GeneratedAt time.Time         `json:"generatedAt"`
	Errors      []string          `json:"errors,omitempty"`
}

// MacroTicker gathers the latest official macro and market values.
func (s *MarketStore) MacroTicker() MacroTickerView {
	s.ensureInternals()
	m := s.macro()
	m.mu.RLock()
	fx := append([]cbsl.Observation(nil), m.fx...)
	policy := append([]cbsl.Observation(nil), m.policy...)
	indicators := append([]cbsl.Observation(nil), m.indicators...)
	var wei *weiQuotes
	if m.wei != nil {
		wei = &weiQuotes{asOf: m.wei.QuotesAsOf, url: m.wei.URL, report: m.wei.ReportDate, bills: map[string]float64{}}
		for _, b := range m.wei.Bills {
			wei.bills[b.Tenor] = b.MidYieldPct
		}
	}
	prev := m.prevQuotes
	cbslErrs := append([]string(nil), m.cbslErrors...)
	m.mu.RUnlock()

	st := s.mi()
	st.mu.RLock()
	brent := append([]macro.Point(nil), st.brent...)
	ncpi := st.ncpi
	var latest *db.StoredMarketStats
	if n := len(st.stats); n > 0 {
		l := st.stats[n-1]
		latest = &l
	}
	extErrs := append([]string(nil), st.externalErrs...)
	statsErr := st.statsErr
	st.mu.RUnlock()

	return BuildMacroTicker(fx, policy, indicators, wei, prev, brent, ncpi, latest, append(append(cbslErrs, extErrs...), nonEmpty(statsErr)...))
}

func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

type weiQuotes struct {
	asOf, url, report string
	bills             map[string]float64 // tenor ("3M") -> mid yield
}

// BuildMacroTicker is the pure part of MacroTicker (exposed for tests).
func BuildMacroTicker(fx, policy, indicators []cbsl.Observation, wei *weiQuotes, prevQuotes map[string]float64,
	brent []macro.Point, ncpi *db.MacroObservation, stats *db.StoredMarketStats, errs []string) MacroTickerView {
	v := MacroTickerView{GeneratedAt: time.Now(), Errors: errs}
	find := func(list []cbsl.Observation, id string) *cbsl.Observation {
		for i := range list {
			if list[i].SeriesID == id {
				return &list[i]
			}
		}
		return nil
	}
	fromObs := func(id, label string, o *cbsl.Observation, reason string) MacroTickerItem {
		it := MacroTickerItem{ID: id, Label: label, Source: "Central Bank of Sri Lanka"}
		if o == nil {
			it.Reason = reason
			return it
		}
		val := o.Value
		it.Value, it.Unit, it.AsOf, it.AsOfBasis, it.Source, it.SourceURL = &val, o.Unit, o.AsOf, o.AsOfBasis, o.Source, o.SourceURL
		return it
	}
	const cbslPending = "CBSL data has not been fetched yet or the last CBSL sync failed."

	// USD/LKR (newest first) with the change from the previous fixing.
	usd := MacroTickerItem{ID: "usd_lkr", Label: "USD/LKR", Unit: "lkr_per_usd", Source: "Central Bank of Sri Lanka"}
	if len(fx) > 0 {
		usd = fromObs("usd_lkr", "USD/LKR", &fx[0], "")
		usd.Label = "USD/LKR"
		if len(fx) > 1 {
			c := round4(fx[0].Value - fx[1].Value)
			usd.Change, usd.ChangeUnit = &c, "abs"
		}
	} else {
		usd.Reason = cbslPending
	}
	items := []MacroTickerItem{usd,
		fromObs("opr", "OPR", find(policy, cbsl.SeriesOPR), cbslPending),
		fromObs("awpr", "AWPR", find(indicators, cbsl.SeriesAWPR), "Not in the last parsed CBSL Weekly Economic Indicators report."),
	}
	for _, t := range []struct{ tenor, label string }{{"3M", "T-bill 3M"}, {"6M", "T-bill 6M"}, {"12M", "T-bill 12M"}} {
		it := MacroTickerItem{ID: "tbill_" + strings.ToLower(t.tenor), Label: t.label, Unit: "pct", Source: "Central Bank of Sri Lanka"}
		if wei != nil {
			if y, ok := wei.bills[t.tenor]; ok {
				val := y
				it.Value, it.AsOf = &val, wei.asOf
				it.AsOfBasis = "secondary-market mid yield, two-way quotes"
				it.Source = "Central Bank of Sri Lanka, Weekly Economic Indicators " + wei.report
				it.SourceURL = wei.url
				if pv, ok := prevQuotes["T-Bill|"+t.tenor]; ok {
					bps := math.Round((y - pv) * 100)
					it.Change, it.ChangeUnit = &bps, "bps"
				}
			}
		}
		if it.Value == nil {
			it.Reason = "CBSL Treasury bill quotes have not been fetched yet."
		}
		items = append(items, it)
	}
	items = append(items,
		fromObs("ccpi", "CCPI YoY", find(indicators, cbsl.SeriesCCPI), "Not in the last parsed CBSL Weekly Economic Indicators report."),
		fromObs("ccpi_core", "CCPI core YoY", find(indicators, cbsl.SeriesCCPICore), "Not in the last parsed CBSL Weekly Economic Indicators report."),
	)
	nc := MacroTickerItem{ID: "ncpi", Label: "NCPI YoY", Unit: "pct", Source: macro.SourceDCS, SourceURL: macro.DCSNCPIPage}
	if ncpi != nil {
		val := ncpi.Value
		nc.Value, nc.AsOf, nc.AsOfBasis = &val, ncpi.ObsDate, macro.SourceDCSBasis
	} else {
		nc.Reason = "The DCS NCPI page has not been read yet."
	}
	items = append(items, nc,
		fromObs("reserves", "Gross reserves", find(indicators, cbsl.SeriesReserves), "Not in the last parsed CBSL Weekly Economic Indicators report."))

	br := MacroTickerItem{ID: "brent", Label: "Brent", Unit: "usd_bbl", Source: macro.SourceFRED, SourceURL: macro.FREDBrentPage}
	if n := len(brent); n > 0 {
		val := brent[n-1].Value
		br.Value, br.AsOf, br.AsOfBasis = &val, brent[n-1].Date, "daily spot close (published with a lag of a few days)"
		if n > 1 {
			c := round4(brent[n-1].Value - brent[n-2].Value)
			br.Change, br.ChangeUnit = &c, "abs"
		}
	} else {
		br.Reason = "The FRED Brent series has not been fetched yet."
	}
	items = append(items, br)

	nf := MacroTickerItem{ID: "net_foreign", Label: "Net foreign", Unit: "lkr", Source: "Colombo Stock Exchange daily market statistics", SourceURL: cse.DailyMarketSummaryURL}
	pe := MacroTickerItem{ID: "market_pe", Label: "Market P/E", Unit: "x", Source: nf.Source, SourceURL: nf.SourceURL}
	if stats != nil {
		if x := stats.NetForeign(); x != nil {
			val := math.Round(*x)
			nf.Value, nf.AsOf, nf.AsOfBasis = &val, stats.TradeDate, "foreign purchases minus foreign sales, equity, session"
		}
		if stats.MarketPE != nil {
			val := *stats.MarketPE
			pe.Value, pe.AsOf, pe.AsOfBasis = &val, stats.TradeDate, "as published by CSE"
		}
	}
	if nf.Value == nil {
		nf.Reason = "CSE daily market statistics have not been fetched yet."
	}
	if pe.Value == nil {
		pe.Reason = "CSE daily market statistics have not been fetched yet."
	}
	v.Items = append(items, nf, pe)
	return v
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
