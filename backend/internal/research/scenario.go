package research

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Scenario factors.
const (
	FactorASPI   = "aspi"   // ASPI move, per cent
	FactorUSDLKR = "usdlkr" // USD/LKR move, per cent (positive = rupee depreciation)
	FactorBrent  = "brent"  // Brent crude move, per cent
	FactorOPR    = "opr"    // CBSL Overnight Policy Rate change, basis points
	FactorSector = "sector" // one official sector index move, per cent
)

// Minimum sample before a sensitivity is used.
const (
	MinWeeklyObs       = 26 // overlapping ISO weeks with a non-zero stock or index return
	MinPolicyEvents    = 4  // policy-rate changes inside the stored price history
	PolicyPreSessions  = 2  // window starts at the close two sessions before the effective date
	PolicyPostSessions = 5  // and ends five sessions after it
)

// ScenarioBasis explains the engine.
const ScenarioBasis = "Estimated impact = measured sensitivity × shock, summed across shocks (linear; interactions and " +
	"second-round effects are ignored). Sensitivities are OLS betas of weekly (ISO week) total returns on the weekly % " +
	"change of the factor over the stored history: ASPI and sector indices from CSE, USD/LKR from the CBSL indicative " +
	"spot series, Brent from FRED (DCOILBRENTEU). The policy-rate response is the cumulative return from two sessions " +
	"before to five sessions after each change in the CBSL Overnight Policy Rate, regressed through the origin on the " +
	"change in basis points and quoted per 100 bp. A stock without enough active weeks of its own uses its official " +
	"sector index (labelled sector-level); a factor without enough history is reported as not measured. Betas with " +
	"|t| below 2 are flagged low confidence. Estimates describe the past co-movement in a short sample, not a forecast."

// FactorInfo describes a factor's series.
type FactorInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Unit      string `json:"unit"` // pct | bp
	Source    string `json:"source"`
	SourceURL string `json:"sourceUrl,omitempty"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Obs       int    `json:"obs"` // weekly returns, or policy changes for opr
	Measured  bool   `json:"measured"`
	Reason    string `json:"reason,omitempty"`
	// MaxMove is the largest absolute weekly move in the sample (per cent),
	// or the largest policy-rate change (basis points) for opr.
	MaxMove *float64 `json:"maxMove,omitempty"`
}

// ExtrapolationRatio flags shocks larger than this multiple of the largest
// move in the sample: the linear sensitivities are then extrapolated.
const ExtrapolationRatio = 2.0

func maxAbsPct(w map[string]float64, keys []string) *float64 {
	m := 0.0
	for _, k := range keys {
		if v := math.Abs(w[k]) * 100; v > m {
			m = v
		}
	}
	if m == 0 {
		return nil
	}
	return ptr(round(m, 2))
}

// PolicyChange is one change of the policy rate.
type PolicyChange struct {
	Date    string  `json:"date"` // effective date
	Level   float64 `json:"level"`
	DeltaBP float64 `json:"deltaBp"`
}

// Sensitivity is a measured beta. For opr it is the % move per +100 bp; for
// the other factors the % move per +1% move of the factor.
type Sensitivity struct {
	Beta    *float64 `json:"beta"`
	SE      *float64 `json:"se,omitempty"`
	TStat   *float64 `json:"tStat,omitempty"`
	R2      *float64 `json:"r2,omitempty"`
	N       int      `json:"n"`
	Basis   string   `json:"basis"` // stock | sector | index | none
	LowConf bool     `json:"lowConfidence,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

func (s Sensitivity) ok() bool { return s.Beta != nil }

// SeriesInput is a named daily level series (an index or a stock).
type SeriesInput struct {
	Code      string
	Name      string
	Sector    string // stocks: index code of the official sector
	MarketCap float64
	Closes    []Point
	Dividends map[string]float64
	Stock     bool
}

// EngineInput is everything the engine measures from.
type EngineInput struct {
	ASPI                          []Point
	Sectors                       []SeriesInput
	Stocks                        []SeriesInput
	FX                            []Point // USD/LKR, LKR per USD
	Brent                         []Point
	Policy                        []PolicyChange
	FXInfo, BrentInfo, PolicyInfo FactorInfo
}

type exposure struct {
	code, name, sector string
	cap                float64
	stock              bool
	weekly             map[string]float64
	daily              map[string]float64 // level on market sessions
	active             int                // weeks with a non-zero return
	betas              map[string]Sensitivity
}

// Engine holds measured sensitivities.
type Engine struct {
	Factors   []FactorInfo
	aspi      *exposure
	sectors   map[string]*exposure
	stocks    map[string]*exposure
	cross     map[string]map[string]Sensitivity // sector j → shocked sector k → beta of j on k
	ownSector map[string]Sensitivity            // stock → beta on own sector index
	sessions  []string
}

// BuildEngine measures every sensitivity.
func BuildEngine(in EngineInput) *Engine {
	e := &Engine{sectors: map[string]*exposure{}, stocks: map[string]*exposure{},
		cross: map[string]map[string]Sensitivity{}, ownSector: map[string]Sensitivity{}}
	for _, p := range in.ASPI {
		if p.Value > 0 {
			e.sessions = append(e.sessions, p.Date)
		}
	}
	sort.Strings(e.sessions)
	mk := func(s SeriesInput, guard bool) *exposure {
		idx := Index(s.Closes, s.Dividends, guard)
		x := &exposure{code: s.Code, name: s.Name, sector: s.Sector, cap: s.MarketCap, stock: s.Stock,
			weekly: WeeklyReturns(idx), daily: map[string]float64{}, betas: map[string]Sensitivity{}}
		for _, p := range OnCalendar(idx, e.sessions) {
			x.daily[p.Date] = p.Value
		}
		for _, r := range x.weekly {
			if r != 0 {
				x.active++
			}
		}
		return x
	}
	e.aspi = mk(SeriesInput{Code: "ASPI", Name: "All Share Price Index", Closes: in.ASPI}, false)
	for _, s := range in.Sectors {
		e.sectors[s.Code] = mk(s, false)
	}
	for _, s := range in.Stocks {
		s.Stock = true
		e.stocks[s.Code] = mk(s, true)
	}

	fxW := WeeklyReturns(in.FX)
	brW := WeeklyReturns(in.Brent)
	factorWeekly := map[string]map[string]float64{FactorASPI: e.aspi.weekly, FactorUSDLKR: fxW, FactorBrent: brW}

	aspiInfo := FactorInfo{ID: FactorASPI, Label: "ASPI", Unit: "pct", Source: "CSE All Share Price Index (stored daily closes)",
		Obs: len(e.aspi.weekly)}
	if len(in.ASPI) > 0 {
		aspiInfo.From, aspiInfo.To = in.ASPI[0].Date, in.ASPI[len(in.ASPI)-1].Date
	}
	fxInfo, brInfo, polInfo := in.FXInfo, in.BrentInfo, in.PolicyInfo
	fxInfo.ID, fxInfo.Unit, brInfo.ID, brInfo.Unit, polInfo.ID, polInfo.Unit = FactorUSDLKR, "pct", FactorBrent, "pct", FactorOPR, "bp"
	fill := func(fi *FactorInfo, series []Point, weekly map[string]float64) {
		if len(series) > 0 {
			fi.From, fi.To = series[0].Date, series[len(series)-1].Date
		}
		_, _, keys := Align(e.aspi.weekly, weekly)
		fi.Obs = len(keys)
		fi.MaxMove = maxAbsPct(weekly, keys)
		fi.Measured = fi.Obs >= MinWeeklyObs
		if !fi.Measured {
			fi.Reason = fmt.Sprintf("%d weeks overlap the stored price history; %d are needed", fi.Obs, MinWeeklyObs)
		}
	}
	aspiKeys := make([]string, 0, len(e.aspi.weekly))
	for k := range e.aspi.weekly {
		aspiKeys = append(aspiKeys, k)
	}
	aspiInfo.MaxMove = maxAbsPct(e.aspi.weekly, aspiKeys)
	aspiInfo.Measured = aspiInfo.Obs >= MinWeeklyObs
	if !aspiInfo.Measured {
		aspiInfo.Reason = fmt.Sprintf("%d weeks of ASPI history; %d are needed", aspiInfo.Obs, MinWeeklyObs)
	}
	fill(&fxInfo, in.FX, fxW)
	fill(&brInfo, in.Brent, brW)
	events := e.policyEvents(in.Policy)
	polInfo.Obs = len(events)
	for _, ev := range events {
		if d := math.Abs(ev.deltaBP); polInfo.MaxMove == nil || d > *polInfo.MaxMove {
			polInfo.MaxMove = ptr(d)
		}
	}
	polInfo.Measured = len(events) >= MinPolicyEvents
	if !polInfo.Measured {
		polInfo.Reason = fmt.Sprintf("%d policy-rate changes inside the stored price history; %d are needed", len(events), MinPolicyEvents)
	}
	if len(in.Policy) > 0 {
		polInfo.From, polInfo.To = in.Policy[0].Date, in.Policy[len(in.Policy)-1].Date
	}
	e.Factors = []FactorInfo{aspiInfo, fxInfo, brInfo, polInfo,
		{ID: FactorSector, Label: "Sector index", Unit: "pct", Source: "S&P/CSE industry group indices (stored daily closes)",
			Obs: aspiInfo.Obs, Measured: aspiInfo.Measured, From: aspiInfo.From, To: aspiInfo.To}}

	all := []*exposure{e.aspi}
	for _, x := range e.sectors {
		all = append(all, x)
	}
	for _, x := range e.stocks {
		all = append(all, x)
	}
	for _, x := range all {
		for f, w := range factorWeekly {
			if f == FactorASPI && x == e.aspi {
				x.betas[f] = Sensitivity{Beta: ptr(1), N: len(w), Basis: "index"}
				continue
			}
			x.betas[f] = weeklyBeta(x, w)
		}
		x.betas[FactorOPR] = e.policyBeta(x, events)
	}
	// Sector cross-betas and each stock's beta on its own sector index.
	for j, xj := range e.sectors {
		e.cross[j] = map[string]Sensitivity{}
		for k, xk := range e.sectors {
			if j == k {
				e.cross[j][k] = Sensitivity{Beta: ptr(1), N: len(xk.weekly), Basis: "index"}
				continue
			}
			e.cross[j][k] = weeklyBeta(xj, xk.weekly)
		}
	}
	e.cross["ASPI"] = map[string]Sensitivity{}
	for k, xk := range e.sectors {
		e.cross["ASPI"][k] = weeklyBeta(e.aspi, xk.weekly)
	}
	for sym, x := range e.stocks {
		if sec := e.sectors[x.sector]; sec != nil {
			e.ownSector[sym] = weeklyBeta(x, sec.weekly)
		}
	}
	return e
}

func weeklyBeta(x *exposure, factor map[string]float64) Sensitivity {
	ys, xs, keys := Align(x.weekly, factor)
	active := 0
	for _, v := range ys {
		if v != 0 {
			active++
		}
	}
	s := Sensitivity{N: len(keys), Basis: "none"}
	if active < MinWeeklyObs {
		s.Reason = fmt.Sprintf("%d active weeks; %d are needed", active, MinWeeklyObs)
		return s
	}
	reg, ok := OLS(ys, xs)
	if !ok {
		s.Reason = "the factor did not move in the overlapping weeks"
		return s
	}
	s.Beta, s.R2 = ptr(round(reg.Beta, 3)), ptr(round(reg.R2, 3))
	s.SE, s.TStat = ptr(round(reg.SE, 3)), ptr(round(reg.TStat(), 2))
	s.LowConf = math.Abs(reg.TStat()) < 2
	if x.stock {
		s.Basis = "stock"
	} else {
		s.Basis = "index"
	}
	return s
}

type policyEvent struct {
	base, end int // session indices
	deltaBP   float64
}

func (e *Engine) policyEvents(changes []PolicyChange) []policyEvent {
	var out []policyEvent
	for _, c := range changes {
		if c.DeltaBP == 0 {
			continue
		}
		i := sort.SearchStrings(e.sessions, c.Date)
		base, end := i-PolicyPreSessions, i+PolicyPostSessions
		if base < 0 || end >= len(e.sessions) {
			continue
		}
		out = append(out, policyEvent{base: base, end: end, deltaBP: c.DeltaBP})
	}
	return out
}

// policyBeta regresses each event's cumulative return on the change through
// the origin and quotes the slope per +100 bp.
func (e *Engine) policyBeta(x *exposure, events []policyEvent) Sensitivity {
	s := Sensitivity{Basis: "none"}
	var crs, ds []float64
	for _, ev := range events {
		a, ok1 := x.daily[e.sessions[ev.base]]
		b, ok2 := x.daily[e.sessions[ev.end]]
		if !ok1 || !ok2 || a <= 0 {
			continue
		}
		crs = append(crs, (b/a-1)*100)
		ds = append(ds, ev.deltaBP/100)
	}
	s.N = len(crs)
	if s.N < MinPolicyEvents {
		s.Reason = fmt.Sprintf("%d policy-rate changes with prices on both sides; %d are needed", s.N, MinPolicyEvents)
		return s
	}
	var sxy, sxx float64
	for i := range crs {
		sxy += crs[i] * ds[i]
		sxx += ds[i] * ds[i]
	}
	if sxx == 0 {
		s.Reason = "no policy-rate change"
		return s
	}
	b := sxy / sxx
	s.Beta = ptr(round(b, 3))
	if s.N > 1 {
		var sse float64
		for i := range crs {
			r := crs[i] - b*ds[i]
			sse += r * r
		}
		se := math.Sqrt(sse / float64(s.N-1) / sxx)
		s.SE = ptr(round(se, 3))
		if se > 0 {
			t := b / se
			s.TStat = ptr(round(t, 2))
			s.LowConf = math.Abs(t) < 2
		} else {
			s.LowConf = s.N < 4
		}
	}
	// A handful of events is always thin.
	if s.N < 4 {
		s.LowConf = true
	}
	if x.stock {
		s.Basis = "stock"
	} else {
		s.Basis = "index"
	}
	return s
}

// Shock is one user-defined shock.
type Shock struct {
	Factor string  `json:"factor"`
	Size   float64 `json:"size"` // per cent, or basis points for opr
	Sector string  `json:"sector,omitempty"`
}

// Label describes a shock in words.
func (s Shock) Label(sectorName string) string {
	sign := "+"
	if s.Size < 0 {
		sign = ""
	}
	switch s.Factor {
	case FactorASPI:
		return fmt.Sprintf("ASPI %s%g%%", sign, s.Size)
	case FactorUSDLKR:
		return fmt.Sprintf("USD/LKR %s%g%%", sign, s.Size)
	case FactorBrent:
		return fmt.Sprintf("Brent %s%g%%", sign, s.Size)
	case FactorOPR:
		return fmt.Sprintf("Policy rate %s%g bp", sign, s.Size)
	case FactorSector:
		n := sectorName
		if n == "" {
			n = s.Sector
		}
		return fmt.Sprintf("%s index %s%g%%", n, sign, s.Size)
	}
	return s.Factor
}

// Validate checks a shock against the engine.
func (e *Engine) Validate(s Shock) error {
	switch s.Factor {
	case FactorASPI, FactorUSDLKR, FactorBrent:
		if s.Size < -90 || s.Size > 300 {
			return fmt.Errorf("%s shock must be between -90%% and +300%%", s.Factor)
		}
	case FactorOPR:
		if s.Size < -1000 || s.Size > 1000 {
			return fmt.Errorf("policy-rate shock must be between -1000 and +1000 bp")
		}
	case FactorSector:
		if e.sectors[s.Sector] == nil {
			return fmt.Errorf("unknown sector index %q", s.Sector)
		}
		if s.Size < -90 || s.Size > 300 {
			return fmt.Errorf("sector shock must be between -90%% and +300%%")
		}
	default:
		return fmt.Errorf("unknown factor %q", s.Factor)
	}
	return nil
}

// Component is one shock's contribution to an impact.
type Component struct {
	Shock  int         `json:"shock"` // index into the scenario's shocks
	Impact *float64    `json:"impact"`
	Sens   Sensitivity `json:"sensitivity"`
	Path   string      `json:"path,omitempty"` // how the shock reaches the line
}

// Impact is the estimated move of one index or stock.
type Impact struct {
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	Sector      string      `json:"sector,omitempty"`
	MarketCap   float64     `json:"marketCap,omitempty"`
	Impact      *float64    `json:"impact"`     // per cent, sum of measured components
	Measured    int         `json:"measured"`   // components with a measured sensitivity
	Unmeasured  int         `json:"unmeasured"` // components without
	LowConf     bool        `json:"lowConfidence,omitempty"`
	SectorLevel bool        `json:"sectorLevel,omitempty"` // at least one component uses the sector fallback
	Components  []Component `json:"components"`
}

// Result is a scenario run.
type Result struct {
	Shocks  []Shock      `json:"shocks"`
	Labels  []string     `json:"labels"`
	ASPI    Impact       `json:"aspi"`
	Sectors []Impact     `json:"sectors"`
	Stocks  []Impact     `json:"stocks"`
	Factors []FactorInfo `json:"factors"`
	Basis   string       `json:"basis"`
	Notes   []string     `json:"notes,omitempty"`
}

// SectorName returns a sector index name.
func (e *Engine) SectorName(code string) string {
	if x := e.sectors[code]; x != nil {
		return x.name
	}
	return code
}

// SectorCodes lists the sector index codes, sorted by name.
func (e *Engine) SectorCodes() []string {
	out := make([]string, 0, len(e.sectors))
	for c := range e.sectors {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return e.sectors[out[i]].name < e.sectors[out[j]].name })
	return out
}

func scale(s Sensitivity, f float64) *float64 {
	if s.Beta == nil {
		return nil
	}
	return ptr(round(*s.Beta*f, 2))
}

func factorScale(sh Shock) float64 {
	if sh.Factor == FactorOPR {
		return sh.Size / 100
	}
	return sh.Size
}

// indexComponent is the move of an index (ASPI or a sector) under one shock.
func (e *Engine) indexComponent(x *exposure, sh Shock) Component {
	if sh.Factor == FactorSector {
		var s Sensitivity
		if x == e.aspi {
			s = e.cross["ASPI"][sh.Sector]
		} else {
			s = e.cross[x.code][sh.Sector]
		}
		return Component{Impact: scale(s, sh.Size), Sens: s, Path: "index beta on the shocked sector index"}
	}
	s := x.betas[sh.Factor]
	return Component{Impact: scale(s, factorScale(sh)), Sens: s, Path: "index sensitivity"}
}

// stockComponent is a stock's move under one shock, falling back to its
// sector index when its own history is thin.
func (e *Engine) stockComponent(x *exposure, sh Shock) Component {
	sec := e.sectors[x.sector]
	if sh.Factor == FactorSector {
		own := e.ownSector[x.code]
		secMove := Component{}
		if sec != nil {
			secMove = e.indexComponent(sec, sh)
		}
		if x.sector == sh.Sector {
			if own.ok() {
				return Component{Impact: scale(own, sh.Size), Sens: own, Path: "stock beta on its sector index"}
			}
			s := Sensitivity{Beta: ptr(1), Basis: "sector", N: own.N, Reason: own.Reason}
			return Component{Impact: ptr(round(sh.Size, 2)), Sens: s, Path: "moves with its sector index (sector-level)"}
		}
		if secMove.Impact == nil {
			return Component{Sens: Sensitivity{Basis: "none", Reason: "no measured link from the shocked sector"}}
		}
		if own.ok() {
			s := own
			s.LowConf = own.LowConf || secMove.Sens.LowConf
			return Component{Impact: ptr(round(*own.Beta**secMove.Impact, 2)), Sens: s,
				Path: "stock beta on its sector × its sector's beta on the shocked sector"}
		}
		s := secMove.Sens
		s.Basis = "sector"
		return Component{Impact: secMove.Impact, Sens: s, Path: "its sector's beta on the shocked sector (sector-level)"}
	}
	own := x.betas[sh.Factor]
	if own.ok() {
		return Component{Impact: scale(own, factorScale(sh)), Sens: own, Path: "stock sensitivity"}
	}
	if sec != nil {
		s := sec.betas[sh.Factor]
		if s.ok() {
			s.Basis = "sector"
			if own.Reason != "" {
				s.Reason = "own history thin (" + own.Reason + ")"
			}
			return Component{Impact: scale(s, factorScale(sh)), Sens: s, Path: "sector index sensitivity (sector-level)"}
		}
	}
	return Component{Sens: own}
}

func summarise(code, name, sector string, cap float64, comps []Component) Impact {
	im := Impact{Code: code, Name: name, Sector: sector, MarketCap: cap, Components: comps}
	sum := 0.0
	for _, c := range comps {
		if c.Impact == nil {
			im.Unmeasured++
			continue
		}
		im.Measured++
		sum += *c.Impact
		if c.Sens.LowConf {
			im.LowConf = true
		}
		if c.Sens.Basis == "sector" {
			im.SectorLevel = true
		}
	}
	if im.Measured > 0 {
		im.Impact = ptr(round(sum, 2))
	}
	return im
}

// Run applies shocks. Invalid shocks must be rejected with Validate first.
func (e *Engine) Run(shocks []Shock) Result {
	res := Result{Shocks: shocks, Factors: e.Factors, Basis: ScenarioBasis, Sectors: []Impact{}, Stocks: []Impact{}}
	for _, sh := range shocks {
		res.Labels = append(res.Labels, sh.Label(e.SectorName(sh.Sector)))
	}
	comps := func(x *exposure, stock bool) []Component {
		out := make([]Component, 0, len(shocks))
		for i, sh := range shocks {
			var c Component
			if stock {
				c = e.stockComponent(x, sh)
			} else {
				c = e.indexComponent(x, sh)
			}
			c.Shock = i
			out = append(out, c)
		}
		return out
	}
	res.ASPI = summarise("ASPI", e.aspi.name, "", 0, comps(e.aspi, false))
	for _, code := range e.SectorCodes() {
		x := e.sectors[code]
		res.Sectors = append(res.Sectors, summarise(code, x.name, "", 0, comps(x, false)))
	}
	for _, x := range e.stocks {
		res.Stocks = append(res.Stocks, summarise(x.code, x.name, x.sector, x.cap, comps(x, true)))
	}
	sort.Slice(res.Stocks, func(i, j int) bool { return res.Stocks[i].MarketCap > res.Stocks[j].MarketCap })
	for _, f := range e.Factors {
		for _, sh := range shocks {
			if sh.Factor != f.ID {
				continue
			}
			if !f.Measured {
				res.Notes = append(res.Notes, fmt.Sprintf("%s is not measured yet: %s.", f.Label, f.Reason))
				continue
			}
			if f.MaxMove != nil && *f.MaxMove > 0 && math.Abs(sh.Size) > ExtrapolationRatio**f.MaxMove {
				unit, what := "%", "weekly move"
				if f.Unit == "bp" {
					unit, what = " bp", "policy-rate change"
				}
				res.Notes = append(res.Notes, fmt.Sprintf("The %s shock (%+g%s) is %.1f× the largest %s in the sample (%g%s); "+
					"the sensitivities are linear and measured on smaller moves, so treat the size of the impact as indicative.",
					f.Label, sh.Size, unit, math.Abs(sh.Size)/(*f.MaxMove), what, *f.MaxMove, unit))
			}
		}
	}
	return res
}

// Holding is one position for the portfolio impact.
type Holding struct {
	Symbol      string  `json:"symbol"`
	MarketValue float64 `json:"marketValue"`
}

// PortfolioImpact is the estimated impact on a set of holdings.
type PortfolioImpact struct {
	MarketValue    float64          `json:"marketValue"`
	ImpactPct      *float64         `json:"impactPct"`  // over holdings with an estimate, value weighted
	ImpactLKR      *float64         `json:"impactLkr"`  // on the covered value
	CoveredPct     float64          `json:"coveredPct"` // share of market value with an estimate
	SectorLevelPct float64          `json:"sectorLevelPct"`
	Positions      []PositionImpact `json:"positions"`
}

// PositionImpact is one holding's estimate.
type PositionImpact struct {
	Symbol      string   `json:"symbol"`
	Name        string   `json:"name,omitempty"`
	MarketValue float64  `json:"marketValue"`
	Weight      float64  `json:"weight"` // per cent of portfolio value
	Impact      *float64 `json:"impact"`
	ImpactLKR   *float64 `json:"impactLkr"`
	SectorLevel bool     `json:"sectorLevel,omitempty"`
	LowConf     bool     `json:"lowConfidence,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}

// Portfolio applies a scenario result to holdings.
func Portfolio(res Result, holdings []Holding) PortfolioImpact {
	by := make(map[string]Impact, len(res.Stocks))
	for _, s := range res.Stocks {
		by[strings.ToUpper(s.Code)] = s
	}
	out := PortfolioImpact{Positions: []PositionImpact{}}
	for _, h := range holdings {
		if h.MarketValue > 0 {
			out.MarketValue += h.MarketValue
		}
	}
	var covered, lkr, sectorLevel float64
	for _, h := range holdings {
		if h.MarketValue <= 0 {
			continue
		}
		p := PositionImpact{Symbol: h.Symbol, MarketValue: round(h.MarketValue, 2)}
		if out.MarketValue > 0 {
			p.Weight = round(h.MarketValue/out.MarketValue*100, 2)
		}
		im, ok := by[strings.ToUpper(h.Symbol)]
		switch {
		case !ok:
			p.Reason = "no stored price history for this symbol"
		case im.Impact == nil:
			p.Name, p.Reason = im.Name, "no measured sensitivity for the shocks"
		default:
			p.Name, p.Impact, p.SectorLevel, p.LowConf = im.Name, im.Impact, im.SectorLevel, im.LowConf
			v := round(h.MarketValue**im.Impact/100, 2)
			p.ImpactLKR = &v
			covered += h.MarketValue
			lkr += v
			if im.SectorLevel {
				sectorLevel += h.MarketValue
			}
		}
		out.Positions = append(out.Positions, p)
	}
	sort.Slice(out.Positions, func(i, j int) bool { return out.Positions[i].MarketValue > out.Positions[j].MarketValue })
	if out.MarketValue > 0 {
		out.CoveredPct = round(covered/out.MarketValue*100, 1)
		out.SectorLevelPct = round(sectorLevel/out.MarketValue*100, 1)
	}
	if covered > 0 {
		out.ImpactLKR = ptr(round(lkr, 2))
		out.ImpactPct = ptr(round(lkr/covered*100, 2))
	}
	out.MarketValue = round(out.MarketValue, 2)
	return out
}

// Preset is a named scenario definition (the shocks are user inputs, not data).
type Preset struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Summary  string   `json:"summary"`
	Channels []string `json:"channels"`
	Shocks   []Shock  `json:"shocks"`
}

// Presets are the built-in scenarios on the Geopolitics desk. Their impacts
// come from the engine; only the shock sizes are chosen here.
var Presets = []Preset{
	{ID: "policy-rate-hike", Title: "CBSL raises the policy rate by 100 bp", Category: "Monetary policy",
		Summary:  "Tighter policy raises deposit and T-bill yields, competing with equities for savings and raising borrowing costs.",
		Channels: []string{"Treasury bill and deposit yields rise", "Credit growth slows", "Equity valuation multiples compress"},
		Shocks:   []Shock{{Factor: FactorOPR, Size: 100}}},
	{ID: "policy-rate-cut", Title: "CBSL cuts the policy rate by 100 bp", Category: "Monetary policy",
		Summary:  "Easier policy lowers fixed-income yields and funding costs; historically money rotates from deposits into equities.",
		Channels: []string{"AWPR and Treasury yields fall", "Private credit growth picks up", "Equity multiples expand"},
		Shocks:   []Shock{{Factor: FactorOPR, Size: -100}}},
	{ID: "lkr-depreciation", Title: "Rupee depreciates 10% against the US dollar", Category: "FX and external",
		Summary:  "A weaker rupee lifts the rupee value of export earnings and raises the cost of imported inputs, fuel and foreign debt service.",
		Channels: []string{"USD export revenue translates higher", "Imported input and fuel costs rise", "Foreign-currency debt service rises"},
		Shocks:   []Shock{{Factor: FactorUSDLKR, Size: 10}}},
	{ID: "oil-spike", Title: "Brent crude rises 30%", Category: "Energy and maritime",
		Summary:  "Higher oil raises the import bill, electricity and freight costs and inflation, with knock-on pressure on the rupee and rates.",
		Channels: []string{"Fuel import bill pressures reserves", "Power and freight costs lift CPI", "Margins of energy-intensive firms squeezed"},
		Shocks:   []Shock{{Factor: FactorBrent, Size: 30}}},
	{ID: "market-drawdown", Title: "ASPI falls 15%", Category: "Market",
		Summary:  "A broad sell-off; the estimate shows how far each sector and stock has typically moved with the market.",
		Channels: []string{"Risk appetite falls", "Foreign and margin selling", "High-beta stocks fall furthest"},
		Shocks:   []Shock{{Factor: FactorASPI, Size: -15}}},
	{ID: "stagflation", Title: "Oil +30%, rupee −5%, policy rate +50 bp", Category: "Combined",
		Summary:  "An external price shock that weakens the rupee and forces a policy response.",
		Channels: []string{"Imported inflation", "Currency pressure", "Tighter policy"},
		Shocks:   []Shock{{Factor: FactorBrent, Size: 30}, {Factor: FactorUSDLKR, Size: 5}, {Factor: FactorOPR, Size: 50}}},
}

// PresetByID finds a preset.
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// ParseShock parses "factor:size" or "sector:CODE:size".
func ParseShock(raw string) (Shock, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	var sh Shock
	var num string
	switch {
	case len(parts) == 2:
		sh.Factor, num = strings.ToLower(parts[0]), parts[1]
		switch sh.Factor {
		case FactorASPI, FactorUSDLKR, FactorBrent, FactorOPR:
		default:
			return sh, fmt.Errorf("shock %q: unknown factor %q (aspi, usdlkr, brent, opr or sector:CODE)", raw, parts[0])
		}
	case len(parts) == 3 && strings.EqualFold(parts[0], FactorSector):
		sh.Factor, sh.Sector, num = FactorSector, strings.ToUpper(parts[1]), parts[2]
	default:
		return sh, fmt.Errorf("shock %q: use factor:size or sector:CODE:size", raw)
	}
	var v float64
	if _, err := fmt.Sscanf(strings.TrimSpace(num), "%g", &v); err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return sh, fmt.Errorf("shock %q: size is not a number", raw)
	}
	sh.Size = v
	return sh, nil
}
