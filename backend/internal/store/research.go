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
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/research"
)

// Research views (roadmap 3.12 and 3.14): seasonality, price reaction around
// filings and dividends, sector regimes, the scenario engine and company
// locations. Everything is computed from stored data; the only upstream
// requests are the factor-history and calendar syncs, which never touch CSE.

// SeriesOPREffective holds the CBSL Overnight Policy Rate by effective date
// (from the CBSL policy-rate history workbook), used as the policy factor.
const SeriesOPREffective = "cbsl.opr_effective"

const (
	researchInputsTTL = 10 * time.Minute
	researchEngineTTL = time.Hour
)

type researchState struct {
	mu          sync.Mutex
	inputs      *researchInputs
	inputsBuilt time.Time

	engMu       sync.Mutex
	engine      *research.Engine
	engineBuilt time.Time

	reactMu    sync.Mutex
	reactCache map[int]cachedReactions

	calSyncing    atomic.Bool
	calAutoTried  atomic.Bool
	factorSyncing atomic.Bool
}

type cachedReactions struct {
	rows  []ResultReaction
	built time.Time
}

// researchStates keeps per-store state without widening MarketStore.
var researchStates sync.Map

func (s *MarketStore) rs() *researchState {
	v, _ := researchStates.LoadOrStore(s, &researchState{})
	return v.(*researchState)
}

type researchStock struct {
	Symbol, Name, Company, Class string
	SectorCode, SectorName       string
	MarketCap                    float64
	Closes                       []research.Point
}

type researchInputs struct {
	From         string
	ASPI         []research.Point
	SectorNames  map[string]string // index code → name
	SectorCloses map[string][]research.Point
	GroupCode    map[string]string // industry group → index code
	Stocks       map[string]*researchStock
	Dividends    map[string][]db.DividendRow // company code → rows
}

func toPoints(sp []intel.SeriesPoint) []research.Point {
	out := make([]research.Point, 0, len(sp))
	for _, p := range sp {
		out = append(out, research.Point{Date: p.Date, Value: p.Value})
	}
	return out
}

func companyOf(sym string) string {
	return strings.SplitN(strings.ToUpper(sym), ".", 2)[0]
}

func classOf(sym string) string {
	parts := strings.SplitN(strings.ToUpper(sym), ".", 2)
	if len(parts) < 2 || parts[1] == "" {
		return ""
	}
	return parts[1][:1]
}

// loadResearchInputs gathers stored closes, sectors and dividends.
func (s *MarketStore) loadResearchInputs(ctx context.Context) (*researchInputs, error) {
	rs := s.rs()
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.inputs != nil && time.Since(rs.inputsBuilt) < researchInputsTTL {
		return rs.inputs, nil
	}
	if s.repo == nil {
		return nil, errors.New("research views need PostgreSQL (stored daily candles and index history)")
	}
	s.ensureInternals()
	st := s.mi()
	st.mu.RLock()
	bars, closes, names := st.bars, st.indexCloses, st.indexNames
	st.mu.RUnlock()
	if len(closes["ASPI"]) == 0 {
		return nil, errors.New("no stored ASPI history yet (run the price backfill)")
	}
	in := &researchInputs{ASPI: toPoints(closes["ASPI"]), SectorNames: map[string]string{},
		SectorCloses: map[string][]research.Point{}, GroupCode: map[string]string{},
		Stocks: map[string]*researchStock{}, Dividends: map[string][]db.DividendRow{}}
	in.From = in.ASPI[0].Date
	for code, name := range names {
		if code == "ASPI" || code == "SL20" {
			continue
		}
		g, _, ok := cse.CanonicalIndustryGroup(name)
		if !ok || len(closes[code]) == 0 {
			continue
		}
		in.SectorNames[code] = name
		in.SectorCloses[code] = toPoints(closes[code])
		in.GroupCode[g] = code
	}
	rows, _ := s.ScreenerRows(ctx)
	meta := map[string]int{}
	for i := range rows {
		meta[strings.ToUpper(rows[i].Symbol)] = i
	}
	for sym, list := range bars {
		u := strings.ToUpper(sym)
		rsk := &researchStock{Symbol: u, Company: companyOf(u), Class: classOf(u)}
		for _, b := range list {
			if b.Close > 0 {
				rsk.Closes = append(rsk.Closes, research.Point{Date: b.Date, Value: b.Close})
			}
		}
		if i, ok := meta[u]; ok {
			r := &rows[i]
			rsk.Name, rsk.MarketCap = r.Name, r.MarketCap
			if r.OfficialSector && r.Sector != "" {
				rsk.SectorCode = in.GroupCode[r.Sector]
				rsk.SectorName = r.Sector
			}
		}
		if len(rsk.Closes) > 0 {
			in.Stocks[u] = rsk
		}
	}
	qctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	divs, err := s.repo.ListDividendsSince(qctx, in.From)
	if err != nil {
		return nil, fmt.Errorf("load dividends: %w", err)
	}
	for _, d := range divs {
		in.Dividends[d.CompanyCode] = append(in.Dividends[d.CompanyCode], d)
	}
	rs.inputs, rs.inputsBuilt = in, time.Now()
	return in, nil
}

// dividendAdds returns cash dividends per share by ex-date for a share line.
func (in *researchInputs) dividendAdds(sym string) map[string]float64 {
	out := map[string]float64{}
	cls := classOf(sym)
	for _, d := range in.Dividends[companyOf(sym)] {
		if d.Kind != "cash" || d.XDDate == "" {
			continue
		}
		v := d.VotingDPS
		if cls == "X" {
			v = d.NonVotingDPS
		} else if cls != "N" {
			continue
		}
		if v != nil && *v > 0 {
			out[d.XDDate] += *v
		}
	}
	return out
}

// resolveStock accepts a full symbol or a company code (preferring N then X).
func (in *researchInputs) resolveStock(target string) *researchStock {
	t := strings.ToUpper(strings.TrimSpace(target))
	if st := in.Stocks[t]; st != nil {
		return st
	}
	for _, suffix := range []string{".N0000", ".X0000"} {
		if st := in.Stocks[t+suffix]; st != nil {
			return st
		}
	}
	return nil
}

// ------------------------------------------------------------- C9 seasonality

// SeasonalityView is the /research/seasonality payload.
type SeasonalityView struct {
	Kind        string               `json:"kind"` // index | sector | stock
	Code        string               `json:"code"`
	Name        string               `json:"name"`
	Seasonality research.Seasonality `json:"seasonality"`
	Basis       string               `json:"basis"`
	SampleNote  string               `json:"sampleNote"`
	Sectors     []SectorOption       `json:"sectors"`
}

// SectorOption is a selectable sector index.
type SectorOption struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (in *researchInputs) sectorOptions() []SectorOption {
	out := make([]SectorOption, 0, len(in.SectorNames))
	for c, n := range in.SectorNames {
		out = append(out, SectorOption{Code: c, Name: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Seasonality computes the seasonality of ASPI (target "" or "ASPI"), a
// sector index (its code) or a stock (symbol or company code).
func (s *MarketStore) Seasonality(ctx context.Context, target string) (SeasonalityView, error) {
	in, err := s.loadResearchInputs(ctx)
	if err != nil {
		return SeasonalityView{}, err
	}
	t := strings.ToUpper(strings.TrimSpace(target))
	v := SeasonalityView{Sectors: in.sectorOptions()}
	var series []research.Point
	switch {
	case t == "" || t == "ASPI":
		v.Kind, v.Code, v.Name = "index", "ASPI", "All Share Price Index"
		series = in.ASPI
		v.Basis = "ASPI daily closes (price index) from stored CSE index history."
	case in.SectorNames[t] != "":
		v.Kind, v.Code, v.Name = "sector", t, in.SectorNames[t]
		series = in.SectorCloses[t]
		v.Basis = "S&P/CSE industry group index daily closes from stored CSE index history."
	default:
		st := in.resolveStock(t)
		if st == nil {
			return v, fmt.Errorf("no stored daily candles for %q", target)
		}
		v.Kind, v.Code, v.Name = "stock", st.Symbol, st.Name
		series = research.Index(st.Closes, in.dividendAdds(st.Symbol), true)
		v.Basis = "Total return from stored daily closes with cash dividends added back on the ex-date; one-session moves above 35% are treated as unadjusted corporate actions and excluded; days without a trade carry the last close."
	}
	v.Seasonality = research.ComputeSeasonality(series)
	ss := v.Seasonality
	v.SampleNote = fmt.Sprintf("Sample: %s to %s (%.1f years, %d sessions, %d full months). Month-of-year averages are shown "+
		"only with at least %d years of that month and weekday averages with at least %d sessions; the CSE price history "+
		"stored here starts in %s and grows by one session a day, so most averages stay hidden for now. Seasonal patterns "+
		"in short samples are mostly noise.", ss.From, ss.To, ss.Years, ss.Sessions, ss.FullMonths, research.MinMonthOfYearObs,
		research.MinWeekdayObs, in.From)
	return v, nil
}

// ----------------------------------------------------------- F8 reactions

// EventReaction is one filing or dividend with its price reaction.
type EventReaction struct {
	Kind         string            `json:"kind"` // results | dividend
	Date         string            `json:"date"`
	Title        string            `json:"title"`
	PeriodEnd    string            `json:"periodEnd,omitempty"`
	Status       string            `json:"status,omitempty"` // filing parse status
	PDFURL       string            `json:"pdfUrl,omitempty"`
	EPS          *float64          `json:"eps,omitempty"`
	EPSPrior     *float64          `json:"epsPrior,omitempty"`
	EPSChangePct *float64          `json:"epsChangePct,omitempty"`
	DPS          *float64          `json:"dps,omitempty"`
	DividendKind string            `json:"dividendKind,omitempty"`
	XDDate       string            `json:"xdDate,omitempty"`
	Reaction     research.Reaction `json:"reaction"`
}

// StockReactionsView is the /research/reactions/{symbol} payload.
type StockReactionsView struct {
	Symbol        string                 `json:"symbol"`
	Name          string                 `json:"name"`
	Events        []EventReaction        `json:"events"`
	AvgResults    []research.AveragePath `json:"avgResults"`
	AvgDividends  []research.AveragePath `json:"avgDividends"`
	ResultsCount  int                    `json:"resultsCount"`
	DividendCount int                    `json:"dividendCount"`
	HistoryFrom   string                 `json:"historyFrom"`
	Basis         string                 `json:"basis"`
}

func epsChange(eps, prior *float64) *float64 {
	if eps == nil || prior == nil || *prior == 0 {
		return nil
	}
	v := math.Round((*eps-*prior)/math.Abs(*prior)*1000) / 10
	return &v
}

// StockReactions measures the price reaction around each parsed quarterly
// filing and dividend announcement of a stock inside the stored history.
func (s *MarketStore) StockReactions(ctx context.Context, symbol string) (StockReactionsView, error) {
	in, err := s.loadResearchInputs(ctx)
	if err != nil {
		return StockReactionsView{}, err
	}
	st := in.resolveStock(symbol)
	if st == nil {
		return StockReactionsView{}, fmt.Errorf("no stored daily candles for %q", symbol)
	}
	v := StockReactionsView{Symbol: st.Symbol, Name: st.Name, HistoryFrom: in.From, Basis: research.EventStudyBasis,
		Events: []EventReaction{}, AvgResults: []research.AveragePath{}, AvgDividends: []research.AveragePath{}}
	mkt := research.NewEventMarket(in.ASPI)
	series := mkt.PrepareStock(st.Closes, in.dividendAdds(st.Symbol))
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	filings, err := s.repo.ListFilingEvents(qctx, in.From, st.Symbol)
	if err != nil {
		return v, fmt.Errorf("load filings: %w", err)
	}
	var results, divs []research.Reaction
	for _, f := range filings {
		r := mkt.React(series, f.UploadedDate)
		v.Events = append(v.Events, EventReaction{Kind: "results", Date: f.UploadedDate, Title: f.Title, PeriodEnd: f.PeriodEnd,
			Status: f.Status, PDFURL: f.PDFURL, EPS: f.EPS, EPSPrior: f.EPSPrior, EPSChangePct: epsChange(f.EPS, f.EPSPrior), Reaction: r})
		if r.CAR01 != nil {
			results = append(results, r)
		}
	}
	cls := st.Class
	for _, d := range in.Dividends[st.Company] {
		if d.AnnouncedOn == "" || d.AnnouncedOn < in.From {
			continue
		}
		dps := d.VotingDPS
		if cls == "X" {
			dps = d.NonVotingDPS
		}
		title := "Dividend announcement"
		switch {
		case d.Kind == "scrip":
			title = "Scrip dividend announcement"
		case dps != nil:
			title = fmt.Sprintf("Cash dividend LKR %.2f per share", *dps)
		}
		if d.PeriodType != "" {
			title += " (" + strings.ReplaceAll(d.PeriodType, "_", " ") + ")"
		}
		r := mkt.React(series, d.AnnouncedOn)
		v.Events = append(v.Events, EventReaction{Kind: "dividend", Date: d.AnnouncedOn, Title: title, DPS: dps,
			DividendKind: d.Kind, XDDate: d.XDDate, Reaction: r})
		if r.CAR01 != nil {
			divs = append(divs, r)
		}
	}
	sort.SliceStable(v.Events, func(i, j int) bool { return v.Events[i].Date > v.Events[j].Date })
	v.AvgResults, v.AvgDividends = research.AverageCAR(results), research.AverageCAR(divs)
	v.ResultsCount, v.DividendCount = len(results), len(divs)
	return v, nil
}

// ResultReaction is one row of the market-wide results reactions view.
type ResultReaction struct {
	Symbol       string   `json:"symbol"`
	Name         string   `json:"name"`
	Sector       string   `json:"sector,omitempty"`
	MarketCap    float64  `json:"marketCap,omitempty"`
	Date         string   `json:"date"`
	Day0         string   `json:"day0"`
	Title        string   `json:"title"`
	PeriodEnd    string   `json:"periodEnd,omitempty"`
	Status       string   `json:"status"`
	EPS          *float64 `json:"eps,omitempty"`
	EPSPrior     *float64 `json:"epsPrior,omitempty"`
	EPSChangePct *float64 `json:"epsChangePct,omitempty"`
	CAR01        *float64 `json:"car01"`
	CAR05        *float64 `json:"car05"`
	CAR020       *float64 `json:"car020"`
	Ret01        *float64 `json:"ret01"`
	PreCAR       *float64 `json:"preCar"`
	Traded       int      `json:"tradedSessions"`
}

// ResultsReactionsView is the /research/results-reactions payload.
type ResultsReactionsView struct {
	Days     int              `json:"days"`
	Window   string           `json:"window"` // car01 | car05 | car020
	Rows     []ResultReaction `json:"rows"`
	Total    int              `json:"total"` // filings measured in the period
	Summary  []ReactionGroup  `json:"summary"`
	Basis    string           `json:"basis"`
	From     string           `json:"from"`
	MinTrade int              `json:"minTradedSessions"`
}

// ReactionGroup averages reactions of filings grouped by EPS direction.
type ReactionGroup struct {
	Group  string   `json:"group"` // eps_up | eps_down | eps_na
	Label  string   `json:"label"`
	N      int      `json:"n"`
	AvgCAR *float64 `json:"avgCar"`
	MedCAR *float64 `json:"medianCar"`
}

func (s *MarketStore) allResultReactions(ctx context.Context, in *researchInputs) ([]ResultReaction, error) {
	rs := s.rs()
	rs.reactMu.Lock()
	defer rs.reactMu.Unlock()
	if c, ok := rs.reactCache[0]; ok && time.Since(c.built) < researchInputsTTL {
		return c.rows, nil
	}
	qctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	filings, err := s.repo.ListFilingEvents(qctx, in.From, "")
	if err != nil {
		return nil, fmt.Errorf("load filings: %w", err)
	}
	mkt := research.NewEventMarket(in.ASPI)
	prepared := map[string]research.StockSeries{}
	var out []ResultReaction
	for _, f := range filings {
		st := in.Stocks[strings.ToUpper(f.Symbol)]
		if st == nil {
			continue
		}
		ser, ok := prepared[st.Symbol]
		if !ok {
			ser = mkt.PrepareStock(st.Closes, in.dividendAdds(st.Symbol))
			prepared[st.Symbol] = ser
		}
		r := mkt.React(ser, f.UploadedDate)
		if r.CAR01 == nil {
			continue
		}
		out = append(out, ResultReaction{Symbol: st.Symbol, Name: st.Name, Sector: st.SectorName, MarketCap: st.MarketCap,
			Date: f.UploadedDate, Day0: r.Day0, Title: f.Title, PeriodEnd: f.PeriodEnd, Status: f.Status,
			EPS: f.EPS, EPSPrior: f.EPSPrior, EPSChangePct: epsChange(f.EPS, f.EPSPrior),
			CAR01: r.CAR01, CAR05: r.CAR05, CAR020: r.CAR020, Ret01: r.Ret01, PreCAR: r.PreCAR, Traded: r.TradedSessions})
	}
	if rs.reactCache == nil {
		rs.reactCache = map[int]cachedReactions{}
	}
	rs.reactCache[0] = cachedReactions{rows: out, built: time.Now()}
	return out, nil
}

// ResultsReactions lists the largest price reactions to quarterly results
// uploaded in the last `days` calendar days.
func (s *MarketStore) ResultsReactions(ctx context.Context, days int, window string, minTraded, limit int) (ResultsReactionsView, error) {
	days = clampDays(days, 120, 400)
	if limit <= 0 || limit > 300 {
		limit = 60
	}
	if minTraded < 0 || minTraded > 6 {
		minTraded = 0
	}
	switch window {
	case "car01", "car05", "car020":
	default:
		window = "car01"
	}
	v := ResultsReactionsView{Days: days, Window: window, Rows: []ResultReaction{}, Basis: research.EventStudyBasis, MinTrade: minTraded}
	in, err := s.loadResearchInputs(ctx)
	if err != nil {
		return v, err
	}
	all, err := s.allResultReactions(ctx, in)
	if err != nil {
		return v, err
	}
	v.From = time.Now().In(marketcal.Colombo).AddDate(0, 0, -days).Format("2006-01-02")
	pick := func(r ResultReaction) *float64 {
		switch window {
		case "car05":
			return r.CAR05
		case "car020":
			return r.CAR020
		}
		return r.CAR01
	}
	groups := map[string][]float64{}
	var rows []ResultReaction
	for _, r := range all {
		if r.Date < v.From || r.Traded < minTraded || pick(r) == nil {
			continue
		}
		rows = append(rows, r)
		g := "eps_na"
		if r.EPSChangePct != nil {
			if *r.EPSChangePct >= 0 {
				g = "eps_up"
			} else {
				g = "eps_down"
			}
		}
		groups[g] = append(groups[g], *pick(r))
	}
	v.Total = len(rows)
	sort.SliceStable(rows, func(i, j int) bool { return math.Abs(*pick(rows[i])) > math.Abs(*pick(rows[j])) })
	if len(rows) > limit {
		rows = rows[:limit]
	}
	v.Rows = rows
	labels := map[string]string{"eps_up": "Quarterly EPS up year on year", "eps_down": "Quarterly EPS down year on year",
		"eps_na": "EPS comparison not available"}
	for _, g := range []string{"eps_up", "eps_down", "eps_na"} {
		vals := groups[g]
		rg := ReactionGroup{Group: g, Label: labels[g], N: len(vals)}
		if len(vals) > 0 {
			sum := 0.0
			for _, x := range vals {
				sum += x
			}
			a := math.Round(sum/float64(len(vals))*100) / 100
			rg.AvgCAR = &a
			c := append([]float64(nil), vals...)
			sort.Float64s(c)
			m := c[len(c)/2]
			if len(c)%2 == 0 {
				m = (c[len(c)/2-1] + c[len(c)/2]) / 2
			}
			m = math.Round(m*100) / 100
			rg.MedCAR = &m
		}
		v.Summary = append(v.Summary, rg)
	}
	return v, nil
}

// ------------------------------------------------------------- MA7 regimes

// SectorRegimesView is the /research/sector-regimes payload.
type SectorRegimesView struct {
	Sectors    []research.SectorRegime `json:"sectors"`
	MarketPE   *float64                `json:"marketPe"`
	Rule       string                  `json:"rule"`
	Basis      string                  `json:"basis"`
	Heuristic  bool                    `json:"heuristic"`
	Thresholds map[string]float64      `json:"thresholds"`
}

// SectorRegimes places each official sector on P/E vs TTM earnings growth
// and labels it with the heuristic regime rule.
func (s *MarketStore) SectorRegimes(ctx context.Context) SectorRegimesView {
	fund := s.SectorFundamentals(ctx)
	rows, _ := s.ScreenerRows(ctx)
	s.screener.mu.Lock()
	growth := s.screener.growth
	s.screener.mu.Unlock()
	var lines []research.EarningsLine
	for i := range rows {
		r := &rows[i]
		if !r.OfficialSector || r.Sector == "" || !isOrdinaryLine(r.Symbol) {
			continue
		}
		l := research.EarningsLine{Sector: r.Sector, Issuer: companyOf(r.Symbol), MarketCap: r.MarketCap, Price: r.Price, EPSTTM: r.EPSTTM}
		if g := growth[strings.ToUpper(r.Symbol)]; g != nil && r.EPSTTM != nil && g.EPSTTM != nil &&
			math.Abs(*g.EPSTTM-*r.EPSTTM) < 1e-9 {
			l.EPSPrior = g.EPSTTMPrior
		}
		lines = append(lines, l)
	}
	gr := research.AggregateGrowth(lines)
	var in []research.SectorInput
	for _, f := range fund.Sectors {
		in = append(in, research.SectorInput{Sector: f.Sector, IndexCode: f.IndexCode, MarketCap: f.MarketCap, PE: f.PE,
			PEMedian: f.PEMedian, PECoverage: f.PECoveragePct, PENote: f.PENote, Return1Y: f.Return1Y})
	}
	out, mpe := research.ClassifyRegimes(in, gr, intel.PEMeaningfulMax)
	if out == nil {
		out = []research.SectorRegime{}
	}
	return SectorRegimesView{Sectors: out, MarketPE: mpe, Rule: research.RegimeRule, Heuristic: true,
		Basis: "Sector P/E is the aggregate (combined market cap ÷ combined TTM earnings) from the sector fundamentals table; " +
			"earnings growth compares combined TTM earnings with the TTM ending twelve months earlier from parsed filings. " +
			"The market P/E combines every sector with a positive aggregate P/E.",
		Thresholds: map[string]float64{"garpMinGrowth": research.RegimeGARPMinGrowth, "garpMaxPeg": research.RegimeGARPMaxPEG,
			"valueRelPe": research.RegimeValueRelPE, "expensiveRelPe": research.RegimeExpensiveRelPE, "minCoverage": research.RegimeMinCoverage}}
}

// ------------------------------------------------------------- MA16 engine

func pointsFromObs(obs []db.MacroObservation) []research.Point {
	out := make([]research.Point, 0, len(obs))
	for _, o := range obs {
		out = append(out, research.Point{Date: o.ObsDate, Value: o.Value})
	}
	return out
}

func lastSource(obs []db.MacroObservation, def string) (string, string) {
	if len(obs) == 0 {
		return def, ""
	}
	o := obs[len(obs)-1]
	return o.Source, o.SourceURL
}

// scenarioEngine returns the measured engine, rebuilt hourly.
func (s *MarketStore) scenarioEngine(ctx context.Context) (*research.Engine, error) {
	rs := s.rs()
	rs.engMu.Lock()
	defer rs.engMu.Unlock()
	if rs.engine != nil && time.Since(rs.engineBuilt) < researchEngineTTL {
		return rs.engine, nil
	}
	in, err := s.loadResearchInputs(ctx)
	if err != nil {
		return nil, err
	}
	qctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	from := mustShift(in.From, -14)
	fx, _ := s.repo.MacroSeriesSince(qctx, cbsl.SeriesUSDLKRSpot, from)
	brent, _ := s.repo.MacroSeriesSince(qctx, macro.SeriesBrent, from)
	opr, _ := s.repo.MacroSeriesSince(qctx, SeriesOPREffective, "1990-01-01")
	ei := research.EngineInput{ASPI: in.ASPI, FX: pointsFromObs(fx), Brent: pointsFromObs(brent)}
	for i, o := range opr {
		if i == 0 {
			continue
		}
		ei.Policy = append(ei.Policy, research.PolicyChange{Date: o.ObsDate, Level: o.Value, DeltaBP: math.Round((o.Value-opr[i-1].Value)*10000) / 100})
	}
	src, url := lastSource(fx, "Central Bank of Sri Lanka (indicative USD/LKR spot rate)")
	ei.FXInfo = research.FactorInfo{Label: "USD/LKR", Source: src, SourceURL: url}
	src, url = lastSource(brent, macro.SourceFRED)
	ei.BrentInfo = research.FactorInfo{Label: "Brent crude", Source: src, SourceURL: url}
	src, url = lastSource(opr, "Central Bank of Sri Lanka policy-rate history workbook")
	ei.PolicyInfo = research.FactorInfo{Label: "CBSL Overnight Policy Rate", Source: src, SourceURL: url}
	for code, name := range in.SectorNames {
		ei.Sectors = append(ei.Sectors, research.SeriesInput{Code: code, Name: name, Closes: in.SectorCloses[code]})
	}
	for _, st := range in.Stocks {
		if !isOrdinaryLine(st.Symbol) {
			continue
		}
		ei.Stocks = append(ei.Stocks, research.SeriesInput{Code: st.Symbol, Name: st.Name, Sector: st.SectorCode,
			MarketCap: st.MarketCap, Closes: st.Closes, Dividends: in.dividendAdds(st.Symbol)})
	}
	rs.engine, rs.engineBuilt = research.BuildEngine(ei), time.Now()
	return rs.engine, nil
}

func mustShift(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

// ScenarioView is the /research/scenario payload.
type ScenarioView struct {
	research.Result
	Preset        *research.Preset          `json:"preset,omitempty"`
	Presets       []research.Preset         `json:"presets"`
	SectorOptions []SectorOption            `json:"sectorOptions"`
	Portfolio     *research.PortfolioImpact `json:"portfolio,omitempty"`
	PortfolioName string                    `json:"portfolioName,omitempty"`
}

// ScenarioInputError marks an invalid preset or shock (HTTP 400).
type ScenarioInputError struct{ Msg string }

func (e ScenarioInputError) Error() string { return e.Msg }

// RunScenario applies shocks (or a preset when shocks is empty and preset
// names one) and, when holdings are given, the portfolio impact.
func (s *MarketStore) RunScenario(ctx context.Context, presetID string, shocks []research.Shock, holdings []research.Holding) (ScenarioView, error) {
	v := ScenarioView{Presets: research.Presets}
	e, err := s.scenarioEngine(ctx)
	if err != nil {
		return v, err
	}
	for _, c := range e.SectorCodes() {
		v.SectorOptions = append(v.SectorOptions, SectorOption{Code: c, Name: e.SectorName(c)})
	}
	if len(shocks) == 0 {
		if presetID == "" {
			presetID = research.Presets[0].ID
		}
		p, ok := research.PresetByID(presetID)
		if !ok {
			return v, ScenarioInputError{fmt.Sprintf("unknown scenario %q", presetID)}
		}
		v.Preset = &p
		shocks = p.Shocks
	}
	if len(shocks) > 8 {
		return v, ScenarioInputError{"at most 8 shocks"}
	}
	for _, sh := range shocks {
		if err := e.Validate(sh); err != nil {
			return v, ScenarioInputError{err.Error()}
		}
	}
	v.Result = e.Run(shocks)
	if holdings != nil {
		p := research.Portfolio(v.Result, holdings)
		v.Portfolio = &p
	}
	return v, nil
}

// ScenarioFactors returns the factor coverage of the engine.
func (s *MarketStore) ScenarioFactors(ctx context.Context) ([]research.FactorInfo, error) {
	e, err := s.scenarioEngine(ctx)
	if err != nil {
		return nil, err
	}
	return e.Factors, nil
}

func direction(v *float64) string {
	switch {
	case v == nil:
		return "unmeasured"
	case *v >= 0.25:
		return "positive"
	case *v <= -0.25:
		return "negative"
	}
	return "mixed"
}

// EngineScenarios turns the presets into the Geopolitics desk scenarios with
// measured sector and stock impacts (empty impacts with a note when the
// engine cannot be built).
func (s *MarketStore) EngineScenarios(ctx context.Context) []intel.ShockScenario {
	e, err := s.scenarioEngine(ctx)
	out := make([]intel.ShockScenario, 0, len(research.Presets))
	for _, p := range research.Presets {
		sc := intel.ShockScenario{ID: p.ID, Title: p.Title, Category: p.Category, Summary: p.Summary,
			MacroChannels: p.Channels, Sectors: []intel.ImpactSector{}, Stocks: []intel.ImpactStock{}, Severity: "medium"}
		if err != nil {
			sc.Note = "Impacts unavailable: " + err.Error()
			out = append(out, sc)
			continue
		}
		res := e.Run(p.Shocks)
		sc.Shocks, sc.Notes, sc.Basis = res.Labels, res.Notes, res.Basis
		sc.ASPIImpact = res.ASPI.Impact
		if res.ASPI.Impact != nil && math.Abs(*res.ASPI.Impact) >= 3 {
			sc.Severity = "high"
		}
		secs := append([]research.Impact(nil), res.Sectors...)
		sort.SliceStable(secs, func(i, j int) bool { return absImpact(secs[i].Impact) > absImpact(secs[j].Impact) })
		for _, x := range secs {
			if len(sc.Sectors) >= 6 {
				break
			}
			sc.Sectors = append(sc.Sectors, intel.ImpactSector{Name: x.Name, Code: x.Code, Direction: direction(x.Impact),
				Mechanism: mechanism(x, res.Labels), Impact: x.Impact, LowConfidence: x.LowConf})
		}
		stocks := make([]research.Impact, 0, len(res.Stocks))
		for _, x := range res.Stocks {
			if x.Impact != nil && !x.SectorLevel && x.MarketCap > 0 {
				stocks = append(stocks, x)
			}
		}
		// The 60 largest stocks with their own measured sensitivity, by size of impact.
		sort.SliceStable(stocks, func(i, j int) bool { return stocks[i].MarketCap > stocks[j].MarketCap })
		if len(stocks) > 60 {
			stocks = stocks[:60]
		}
		sort.SliceStable(stocks, func(i, j int) bool { return absImpact(stocks[i].Impact) > absImpact(stocks[j].Impact) })
		for _, x := range stocks {
			if len(sc.Stocks) >= 6 {
				break
			}
			sc.Stocks = append(sc.Stocks, intel.ImpactStock{Symbol: x.Code, Short: companyOf(x.Code), Name: x.Name,
				Direction: direction(x.Impact), Reason: mechanism(x, res.Labels), Impact: x.Impact, LowConfidence: x.LowConf})
		}
		out = append(out, sc)
	}
	return out
}

func absImpact(v *float64) float64 {
	if v == nil {
		return -1
	}
	return math.Abs(*v)
}

func mechanism(x research.Impact, labels []string) string {
	var parts []string
	for _, c := range x.Components {
		name := ""
		if c.Shock >= 0 && c.Shock < len(labels) {
			name = labels[c.Shock] + ": "
		}
		if c.Sens.Beta == nil {
			parts = append(parts, name+"not measured")
			continue
		}
		p := name + fmt.Sprintf("β %.2f", *c.Sens.Beta)
		if c.Sens.TStat != nil {
			p += fmt.Sprintf(" (t %.1f, n %d)", *c.Sens.TStat, c.Sens.N)
		} else {
			p += fmt.Sprintf(" (n %d)", c.Sens.N)
		}
		if c.Sens.Basis == "sector" {
			p += ", sector-level"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "; ")
}

// FactorSyncReport summarises a factor-history sync.
type FactorSyncReport struct {
	USDLKR int      `json:"usdLkr"`
	Brent  int      `json:"brent"`
	OPR    int      `json:"opr"`
	Errors []string `json:"errors,omitempty"`
}

// SyncResearchFactors stores the factor histories the scenario engine
// measures from: CBSL indicative USD/LKR spot rates and the OPR history
// workbook (two cbsl.gov.lk requests) and Brent from FRED (one request).
// days bounds the USD/LKR and Brent history (default 800 calendar days).
func (s *MarketStore) SyncResearchFactors(ctx context.Context, days int) (FactorSyncReport, error) {
	if s.repo == nil {
		return FactorSyncReport{}, errors.New("factor history needs a database")
	}
	rs := s.rs()
	if !rs.factorSyncing.CompareAndSwap(false, true) {
		return FactorSyncReport{}, errors.New("a factor sync is already running")
	}
	defer rs.factorSyncing.Store(false)
	rep, err := SyncFactorHistory(ctx, s.repo, days)
	rs.engMu.Lock()
	rs.engine = nil
	rs.engMu.Unlock()
	return rep, err
}

// SyncFactorHistory is SyncResearchFactors without a store (backfill CLI).
func SyncFactorHistory(ctx context.Context, repo *db.Repo, days int) (FactorSyncReport, error) {
	var rep FactorSyncReport
	if days <= 0 || days > 3000 {
		days = 800
	}
	var obs []db.MacroObservation
	cb := cbsl.NewClient()
	if fx, err := cb.FetchUSDLKR(ctx, days); err != nil {
		rep.Errors = append(rep.Errors, "usd/lkr: "+err.Error())
	} else {
		obs = append(obs, toDBObservations(fx)...)
		rep.USDLKR = len(fx)
	}
	if hist, err := cb.FetchPolicyRateHistory(ctx); err != nil {
		rep.Errors = append(rep.Errors, "opr history: "+err.Error())
	} else {
		for _, h := range hist {
			obs = append(obs, db.MacroObservation{SeriesID: SeriesOPREffective, ObsDate: h.Date, Value: h.Value, Unit: "pct",
				Label: "Overnight Policy Rate (effective date)", AsOfBasis: "effective date",
				Source: "Central Bank of Sri Lanka policy-rate history workbook", SourceURL: cb.URL(cbsl.PathPolicyRateHistory)})
		}
		rep.OPR = len(hist)
	}
	from := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	if br, err := macro.NewExternalClient().FetchBrent(ctx, from); err != nil {
		rep.Errors = append(rep.Errors, "brent: "+err.Error())
	} else {
		for _, p := range br {
			obs = append(obs, db.MacroObservation{SeriesID: macro.SeriesBrent, ObsDate: p.Date, Value: p.Value, Unit: "usd_bbl",
				Label: "Brent crude, spot (Europe Brent FOB)", AsOfBasis: "trade date", Source: macro.SourceFRED, SourceURL: macro.FREDBrentPage})
		}
		rep.Brent = len(br)
	}
	if len(obs) > 0 {
		pctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := repo.UpsertMacroObservations(pctx, obs); err != nil {
			return rep, fmt.Errorf("persist factor history: %w", err)
		}
	}
	log.Printf("research factors: usd/lkr %d, brent %d, opr %d, errors %v", rep.USDLKR, rep.Brent, rep.OPR, rep.Errors)
	if len(rep.Errors) == 3 {
		return rep, errors.New(strings.Join(rep.Errors, "; "))
	}
	return rep, nil
}

// InvalidateResearch drops cached research inputs (after a price backfill).
func (s *MarketStore) InvalidateResearch() {
	rs := s.rs()
	rs.mu.Lock()
	rs.inputs = nil
	rs.mu.Unlock()
	rs.engMu.Lock()
	rs.engine = nil
	rs.engMu.Unlock()
	rs.reactMu.Lock()
	rs.reactCache = nil
	rs.reactMu.Unlock()
}
