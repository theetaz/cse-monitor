package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/quant"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// Portfolio maths over stored history: Monte Carlo, optimisation, stress
// tests, custom baskets and DCA. Positions come from the caller (the API
// layer replays the user's ledger); everything else is read from the
// database. Nothing here calls the CSE.

// MaxOptimiseAssets bounds the optimiser's universe (covariance is n²).
const MaxOptimiseAssets = 60

// ErrBadQuantInput marks a request the maths cannot run on (bad parameters,
// too little history); the API maps it to 422 with the message.
var ErrBadQuantInput = errors.New("quant input")

func badInput(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadQuantInput, fmt.Sprintf(format, a...))
}

func dedupeNotes(notes []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range notes {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// PortfolioMonteCarlo simulates the one-year (or req.HorizonDays) value of
// the positions from their stored daily returns.
func (s *MarketStore) PortfolioMonteCarlo(ctx context.Context, positions []quant.Position, lookbackDays int, req quant.MCRequest) (*quant.MCResult, error) {
	if len(positions) == 0 {
		return nil, badInput("the portfolio has no open positions")
	}
	syms := make([]string, 0, len(positions))
	for _, p := range positions {
		syms = append(syms, p.Symbol)
	}
	m, cal, adj, err := s.returnMatrix(ctx, syms, lookbackDays, quant.MinTradedDays)
	if err != nil {
		return nil, err
	}
	req.PeriodsPerY = sessionsPerYear(cal)
	res, err := quant.SimulatePortfolio(m, positions, req)
	if err != nil {
		if errors.Is(err, quant.ErrTooFewReturns) {
			return nil, badInput("%s", err.Error())
		}
		return nil, err
	}
	if len(adj) > 0 {
		res.Assumptions = append(res.Assumptions, "Prices are adjusted for share splits and bonus issues stored for: "+strings.Join(dedupeNotes(adj), "; "))
	}
	return res, nil
}

// OptimiseInput is what the optimiser runs over: current holdings (may be
// empty for a pure universe) plus extra candidate symbols.
type OptimiseInput struct {
	Holdings     []quant.Position
	Universe     []string
	LookbackDays int
	Request      quant.OptRequest
}

// Optimise builds long-only target weights over the holdings and universe
// with per-stock and liquidity caps.
func (s *MarketStore) Optimise(ctx context.Context, in OptimiseInput) (*quant.OptResult, error) {
	held := map[string]float64{}
	var syms []string
	add := func(sym string) {
		sym = strings.ToUpper(strings.TrimSpace(sym))
		if sym == "" {
			return
		}
		if _, ok := held[sym]; !ok {
			held[sym] = 0
			syms = append(syms, sym)
		}
	}
	total := 0.0
	for _, p := range in.Holdings {
		add(p.Symbol)
		held[strings.ToUpper(p.Symbol)] += p.Value
		total += p.Value
	}
	for _, u := range in.Universe {
		add(u)
	}
	if len(syms) < 2 {
		return nil, badInput("pick at least two stocks to optimise over")
	}
	if len(syms) > MaxOptimiseAssets {
		return nil, badInput("at most %d stocks can be optimised at once (%d given)", MaxOptimiseAssets, len(syms))
	}
	req := in.Request
	if req.Capital <= 0 {
		req.Capital = total
	}
	if req.Capital <= 0 {
		return nil, badInput("set the capital to allocate")
	}
	m, cal, adj, err := s.returnMatrix(ctx, syms, in.LookbackDays, quant.MinTradedDays)
	if err != nil {
		return nil, err
	}
	req.PeriodsPerYear = sessionsPerYear(cal)
	if req.RiskFreePct == nil {
		rf, label, err := s.quantRiskFree(ctx)
		if err != nil {
			return nil, err
		}
		req.RiskFreePct, req.RiskFreeLabel = rf, label
	}
	// Prices and turnover from the cached (unfiltered) history.
	bars, _, err := s.symbolHistory(ctx, syms, time.Now().AddDate(0, 0, -200).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	asOf := ""
	if len(cal) > 0 {
		asOf = cal[len(cal)-1]
	}
	assets := make([]quant.AssetInput, 0, len(syms))
	for _, sym := range syms {
		qb := toQuantBars(bars[sym])
		a := quant.AssetInput{Symbol: sym, CurrentValue: held[sym]}
		if n := len(qb); n > 0 {
			a.Price = qb[n-1].Close
		}
		if st, ok := s.StockBySymbol(sym); ok && st.Price > 0 {
			a.Price = st.Price
		}
		a.ADT, a.ADTSessions = quant.AverageTurnover(qb, cal, asOf, quant.OptTurnoverWindow)
		assets = append(assets, a)
	}
	res, err := quant.Optimize(m, assets, req)
	if err != nil {
		return nil, badInput("%s", err.Error())
	}
	if len(adj) > 0 {
		res.Assumptions = append(res.Assumptions, "Prices are adjusted for share splits and bonus issues stored for: "+strings.Join(dedupeNotes(adj), "; "))
	}
	return res, nil
}

// ---- Stress tests ----

var (
	scenarioMu  sync.RWMutex
	scenarioSrc quant.ScenarioSource = quant.BuiltinScenarios{}
)

// SetScenarioSource plugs in a scenario provider (for example a research
// scenario engine). nil restores the built-in templates.
func SetScenarioSource(src quant.ScenarioSource) {
	scenarioMu.Lock()
	defer scenarioMu.Unlock()
	if src == nil {
		src = quant.BuiltinScenarios{}
	}
	scenarioSrc = src
}

// StressScenarios lists the shock scenarios on offer.
func (s *MarketStore) StressScenarios(ctx context.Context) ([]quant.Scenario, error) {
	scenarioMu.RLock()
	src := scenarioSrc
	scenarioMu.RUnlock()
	return src.Scenarios(ctx)
}

// StressRequest selects what to run.
type StressRequest struct {
	Holdings    []quant.StressHolding
	Windows     int          // worst weeks and months to replay (default 3 each)
	ScenarioIDs []string     // empty = all offered scenarios
	Custom      *quant.Shock // a user-defined shock
	CustomName  string
}

// StressReport is the full stress-test answer.
type StressReport struct {
	AsOf          string               `json:"asOf"`
	StartValue    float64              `json:"startValue"`
	HistoryFrom   string               `json:"historyFrom,omitempty"`
	HistoryTo     string               `json:"historyTo,omitempty"`
	Sensitivities []quant.Sensitivity  `json:"sensitivities"`
	WorstWeeks    []quant.StressResult `json:"worstWeeks"`
	WorstMonths   []quant.StressResult `json:"worstMonths"`
	Scenarios     []quant.StressResult `json:"scenarios"`
	Custom        *quant.StressResult  `json:"custom,omitempty"`
	Assumptions   []string             `json:"assumptions"`
	Disclaimer    string               `json:"disclaimer"`
}

func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	return strings.ReplaceAll(b.String(), "and", "")
}

// sectorIndexCodes maps normalised official sector names to their stored
// sector index codes.
func (s *MarketStore) sectorIndexCodes(ctx context.Context) map[string]string {
	idx, err := s.repo.ListMarketIndices(ctx)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, i := range idx {
		if i.Kind == "sector" {
			out[normName(i.Name)] = i.Code
		}
	}
	return out
}

// holdingSector returns a holding's official sector name, if known.
func (s *MarketStore) holdingSector(sym string, rows map[string]string) string {
	if v := rows[sym]; v != "" {
		return v
	}
	if ref := s.RefData(); ref != nil {
		if sec, ok := ref.Security(sym); ok {
			return sec.Sector
		}
	}
	return ""
}

// StressTest replays the worst stored ASPI weeks and months on the
// holdings and applies shock scenarios through market and sector betas.
func (s *MarketStore) StressTest(ctx context.Context, req StressRequest) (*StressReport, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	if len(req.Holdings) == 0 {
		return nil, badInput("the portfolio has no open positions")
	}
	if req.Custom != nil {
		if err := req.Custom.Validate(); err != nil {
			return nil, badInput("%s", err.Error())
		}
	}
	k := req.Windows
	if k <= 0 {
		k = 3
	}
	if k > 10 {
		k = 10
	}
	aspiDates, aspiCloses, err := s.indexSeries(ctx, "ASPI", "1990-01-01")
	if err != nil {
		return nil, err
	}
	if len(aspiDates) < 30 {
		return nil, badInput("only %d ASPI sessions are stored; run the index history backfill first", len(aspiDates))
	}
	rep := &StressReport{
		AsOf:        aspiDates[len(aspiDates)-1],
		HistoryFrom: aspiDates[0],
		HistoryTo:   aspiDates[len(aspiDates)-1],
		Disclaimer:  "Hypothetical illustration from stored history and simple betas. Not a forecast and not investment advice.",
	}
	sectorRows := map[string]string{}
	for sym, r := range s.screenerIndex(ctx) {
		if r.OfficialSector {
			sectorRows[sym] = r.Sector
		}
	}
	codes := s.sectorIndexCodes(ctx)
	syms := make([]string, 0, len(req.Holdings))
	for i := range req.Holdings {
		h := &req.Holdings[i]
		h.Symbol = strings.ToUpper(h.Symbol)
		if h.Sector == "" {
			h.Sector = s.holdingSector(h.Symbol, sectorRows)
		}
		rep.StartValue += h.Value
		syms = append(syms, h.Symbol)
	}
	weeks := quant.WorstWindows(aspiDates, aspiCloses, 5, k)
	months := quant.WorstWindows(aspiDates, aspiCloses, 21, k)
	from := aspiDates[0]
	bars, adj, err := s.symbolHistory(ctx, syms, from)
	if err != nil {
		return nil, err
	}
	qbars := make(map[string][]quant.Bar, len(bars))
	for sym, b := range bars {
		qbars[sym] = toQuantBars(b)
	}
	// Betas over the last year of stored history.
	betaFrom := lookbackFrom(365)
	sectorSeries := map[string][2]any{}
	sens := map[string]quant.Sensitivity{}
	for _, h := range req.Holdings {
		sv := quant.Sensitivity{Symbol: h.Symbol}
		sv.BetaMarket, sv.MarketObs = quant.Beta(qbars[h.Symbol], aspiDates, aspiCloses, betaFrom)
		if code := codes[normName(h.Sector)]; code != "" {
			ser, ok := sectorSeries[code]
			if !ok {
				d, c, err := s.indexSeries(ctx, code, betaFrom)
				if err != nil {
					return nil, err
				}
				ser = [2]any{d, c}
				sectorSeries[code] = ser
			}
			sv.SectorIndex = code
			sv.BetaSector, sv.SectorObs = quant.Beta(qbars[h.Symbol], ser[0].([]string), ser[1].([]float64), betaFrom)
		}
		sens[h.Symbol] = sv
		rep.Sensitivities = append(rep.Sensitivities, sv)
	}
	for _, w := range weeks {
		r := quant.HistoricalStress(req.Holdings, qbars, sens, w)
		r.Name = fmt.Sprintf("ASPI week to %s", w.To)
		rep.WorstWeeks = append(rep.WorstWeeks, r)
	}
	for _, w := range months {
		r := quant.HistoricalStress(req.Holdings, qbars, sens, w)
		r.Name = fmt.Sprintf("ASPI month to %s", w.To)
		rep.WorstMonths = append(rep.WorstMonths, r)
	}
	scs, err := s.StressScenarios(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range req.ScenarioIDs {
		want[id] = true
	}
	for _, sc := range scs {
		if len(want) > 0 && !want[sc.ID] {
			continue
		}
		rep.Scenarios = append(rep.Scenarios, quant.ApplyShock(req.Holdings, sens, sc))
	}
	if req.Custom != nil {
		name := strings.TrimSpace(req.CustomName)
		if name == "" {
			name = "Custom shock"
		}
		r := quant.ApplyShock(req.Holdings, sens, quant.Scenario{ID: "custom", Name: name, Source: "user", Hypothetical: true, Shock: *req.Custom})
		rep.Custom = &r
	}
	rep.Assumptions = []string{
		fmt.Sprintf("Worst windows are non-overlapping 5-session (week) and 21-session (month) ASPI moves in the stored history %s to %s; a longer stored history may hold worse episodes.", rep.HistoryFrom, rep.HistoryTo),
		"Historical replays use each holding's own stored closes over the window; holdings without them are moved by their market beta times the ASPI move.",
		fmt.Sprintf("Betas are OLS slopes of daily log returns against ASPI and the holding's sector index, from %s, on sessions the stock traded (at least %d).", betaFrom, quant.MinBetaObservations),
		"Shocks move each holding by the stock shock if set, else the scenario engine's estimate for the stock if it has one, else sector beta × sector shock if a sector shock and beta exist, else market beta × market shock (beta 1 when unknown).",
		"Positions are held through the move; dividends, fees and liquidity are ignored.",
	}
	if len(adj) > 0 {
		rep.Assumptions = append(rep.Assumptions, "Prices are adjusted for share splits and bonus issues stored for: "+strings.Join(dedupeNotes(flattenNotes(adj)), "; "))
	}
	return rep, nil
}

func flattenNotes(m map[string][]string) []string {
	var out []string
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, m[k]...)
	}
	return out
}

// ---- Custom baskets ----

// MaxBasketSymbols bounds a basket's size.
const MaxBasketSymbols = 100

// BasketSeries computes a stored basket's daily index (base 1000).
func (s *MarketStore) BasketSeries(ctx context.Context, b db.Basket) (*quant.BasketResult, error) {
	if len(b.Symbols) == 0 {
		return nil, badInput("the basket has no symbols")
	}
	spec := quant.NormalizeBasketSpec(quant.BasketSpec{Weighting: b.Weighting, Rebalance: b.Rebalance, BaseDate: b.BaseDate})
	from := spec.BaseDate
	if from == "" {
		from = lookbackFrom(365)
	}
	cal, _, err := s.indexSeries(ctx, "ASPI", from)
	if err != nil {
		return nil, err
	}
	if len(cal) == 0 {
		return nil, badInput("no ASPI sessions are stored from %s; the basket uses ASPI's trading calendar", from)
	}
	bars, adj, err := s.symbolHistory(ctx, b.Symbols, mustDate(from).AddDate(0, 0, -20).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	rows := s.screenerIndex(ctx)
	ref := s.RefData()
	members := make([]quant.BasketMember, 0, len(b.Symbols))
	qbars := make(map[string][]quant.Bar, len(b.Symbols))
	for _, sym := range b.Symbols {
		m := quant.BasketMember{Symbol: sym}
		if ref != nil {
			if sec, ok := ref.Security(sym); ok && sec.SharesInIssue != nil && *sec.SharesInIssue > 0 {
				m.Shares = float64(*sec.SharesInIssue)
			}
		}
		if r := rows[sym]; r != nil {
			if m.Shares == 0 && r.MarketCap > 0 && r.Price > 0 {
				m.Shares = r.MarketCap / r.Price
			}
			if r.FloatPct != nil {
				v := *r.FloatPct
				m.FloatPct = &v
				m.FloatSrc = r.OwnershipBasis
			}
		}
		members = append(members, m)
		qbars[sym] = toQuantBars(bars[sym])
	}
	res := quant.ComputeBasket(spec, members, qbars, cal)
	if len(adj) > 0 {
		res.Notes = append(res.Notes, "Prices are adjusted for share splits and bonus issues stored for: "+strings.Join(dedupeNotes(flattenNotes(adj)), "; "))
	}
	if spec.Weighting != "equal" {
		res.Notes = append(res.Notes, "Share counts are the current shares in issue (CSE reference data); historical changes in issued shares other than splits are not tracked.")
	}
	return &res, nil
}

// ---- DCA ----

// SimulateDCA replays a fixed-amount purchase plan on stored closes.
func (s *MarketStore) SimulateDCA(ctx context.Context, req quant.DCARequest) (*quant.DCAResult, error) {
	req.Symbol = strings.ToUpper(strings.TrimSpace(req.Symbol))
	if req.Symbol == "" {
		return nil, badInput("pick a stock")
	}
	if req.From == "" {
		req.From = quant.DefaultDCAStart(tz.Now())
	}
	if _, err := time.Parse("2006-01-02", req.From); err != nil {
		return nil, badInput("from must be YYYY-MM-DD")
	}
	bars, adj, err := s.symbolHistory(ctx, []string{req.Symbol}, req.From)
	if err != nil {
		return nil, err
	}
	res, err := quant.SimulateDCA(req, toQuantBars(bars[req.Symbol]))
	if err != nil {
		return nil, badInput("%s", err.Error())
	}
	if n := adj[req.Symbol]; len(n) > 0 {
		res.Assumptions = append(res.Assumptions, "Prices are adjusted for: "+strings.Join(n, "; "))
	}
	return res, nil
}
