package quant

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

// StressHolding is one current position for a stress test.
type StressHolding struct {
	Symbol string  `json:"symbol"`
	Sector string  `json:"sector,omitempty"`
	Value  float64 `json:"value"`
}

// Window is a stretch of sessions in the stored index history.
type Window struct {
	From           string  `json:"from"` // close the move is measured from
	To             string  `json:"to"`   // close the move is measured to
	Sessions       int     `json:"sessions"`
	IndexChangePct float64 `json:"indexChangePct"`
}

// WorstWindows returns up to k non-overlapping windows of length sessions
// with the largest index falls, worst first. dates and closes are the stored
// index closes, oldest first.
func WorstWindows(dates []string, closes []float64, length, k int) []Window {
	type cand struct {
		i   int
		chg float64
	}
	var cs []cand
	for i := 0; i+length < len(closes); i++ {
		if closes[i] <= 0 {
			continue
		}
		cs = append(cs, cand{i, closes[i+length]/closes[i] - 1})
	}
	sort.Slice(cs, func(a, b int) bool { return cs[a].chg < cs[b].chg })
	var out []Window
	var taken [][2]int
	for _, c := range cs {
		if len(out) >= k || c.chg >= 0 {
			break
		}
		lo, hi := c.i, c.i+length
		overlap := false
		for _, t := range taken {
			if lo < t[1] && t[0] < hi {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		taken = append(taken, [2]int{lo, hi})
		out = append(out, Window{From: dates[lo], To: dates[hi], Sessions: length, IndexChangePct: r2(c.chg * 100)})
	}
	return out
}

// Sensitivity is a stock's estimated response to its market and sector index.
type Sensitivity struct {
	Symbol      string   `json:"symbol"`
	BetaMarket  *float64 `json:"betaMarket"`
	MarketObs   int      `json:"marketObs"`
	SectorIndex string   `json:"sectorIndex,omitempty"`
	BetaSector  *float64 `json:"betaSector"`
	SectorObs   int      `json:"sectorObs"`
}

// MinBetaObservations is the fewest paired returns used for a beta.
const MinBetaObservations = 30

// Beta estimates a stock's beta to an index by least squares over the
// returns between consecutive stored bars of the stock, each paired with the
// index's return over the same span. Pairing traded-day to traded-day
// returns avoids the downward bias that zero returns on untraded days give
// thinly traded CSE stocks. It returns nil when fewer than
// MinBetaObservations pairs exist on or after from.
func Beta(bars []Bar, idxDates []string, idxCloses []float64, from string) (*float64, int) {
	idx := make(map[string]float64, len(idxDates))
	for i, d := range idxDates {
		idx[d] = idxCloses[i]
	}
	var xs, ys []float64
	var prev *Bar
	for i := range bars {
		b := bars[i]
		if b.Date < from || b.Close <= 0 {
			continue
		}
		ic, ok := idx[b.Date]
		if !ok || ic <= 0 {
			continue
		}
		if prev != nil {
			x := ic/idx[prev.Date] - 1
			y := b.Close/prev.Close - 1
			xs = append(xs, x)
			ys = append(ys, y)
		}
		bb := b
		prev = &bb
	}
	if len(xs) < MinBetaObservations {
		return nil, len(xs)
	}
	mx, my := mean(xs), mean(ys)
	var cov, vx float64
	for i := range xs {
		cov += (xs[i] - mx) * (ys[i] - my)
		vx += (xs[i] - mx) * (xs[i] - mx)
	}
	if vx <= 0 {
		return nil, len(xs)
	}
	return ptr(r2(cov / vx)), len(xs)
}

// HoldingImpact is the effect of a scenario or window on one holding.
type HoldingImpact struct {
	Symbol    string  `json:"symbol"`
	Sector    string  `json:"sector,omitempty"`
	Value     float64 `json:"value"`
	MovePct   float64 `json:"movePct"`
	ImpactLKR float64 `json:"impactLkr"`
	Basis     string  `json:"basis"`
}

// StressResult is one stress test outcome.
type StressResult struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Kind         string          `json:"kind"` // historical | shock
	Description  string          `json:"description,omitempty"`
	Source       string          `json:"source,omitempty"`
	Window       *Window         `json:"window,omitempty"`
	Shock        *Shock          `json:"shock,omitempty"`
	StartValue   float64         `json:"startValue"`
	ImpactLKR    float64         `json:"impactLkr"`
	ImpactPct    float64         `json:"impactPct"`
	ProxiedPct   float64         `json:"proxiedPct"` // share of value estimated through a beta rather than stored closes
	Holdings     []HoldingImpact `json:"holdings"`
	Hypothetical bool            `json:"hypothetical"`
}

// HistoricalStress replays a window on today's holdings: each holding moves
// by its own stored close-to-close change over the window. A holding with no
// stored close at the window start (listed or first traded later) moves by
// its market beta × the index change, or by the index change when no beta is
// available; ProxiedPct reports how much of the value that covers.
func HistoricalStress(holdings []StressHolding, bars map[string][]Bar, sens map[string]Sensitivity, w Window) StressResult {
	res := StressResult{ID: "hist:" + w.From + ":" + w.To, Kind: "historical", Window: &w, Holdings: []HoldingImpact{},
		Name: fmt.Sprintf("%s to %s (%d sessions, ASPI %+.2f%%)", w.From, w.To, w.Sessions, w.IndexChangePct)}
	proxied := 0.0
	for _, h := range holdings {
		if h.Value <= 0 {
			continue
		}
		res.StartValue += h.Value
		hi := HoldingImpact{Symbol: h.Symbol, Sector: h.Sector, Value: r2(h.Value)}
		b := bars[h.Symbol]
		c0, d0, ok0 := CloseOn(b, w.From)
		c1, _, ok1 := CloseOn(b, w.To)
		// A start close more than a month older than the window means the stock
		// did not trade around it; treat it as having no data.
		if ok0 && ok1 && c0 > 0 && daysBetween(d0, w.From) <= 31 {
			hi.MovePct = (c1/c0 - 1) * 100
			hi.Basis = "stored closes"
			if d0 != w.From {
				hi.Basis = "stored closes (last trade " + d0 + ")"
			}
		} else {
			beta := 1.0
			hi.Basis = "no stored price: ASPI change"
			if s, ok := sens[h.Symbol]; ok && s.BetaMarket != nil {
				beta = *s.BetaMarket
				hi.Basis = fmt.Sprintf("no stored price: beta %.2f × ASPI change", beta)
			}
			hi.MovePct = beta * w.IndexChangePct
			proxied += h.Value
		}
		hi.MovePct = math.Max(hi.MovePct, -100)
		hi.ImpactLKR = r2(h.Value * hi.MovePct / 100)
		hi.MovePct = r2(hi.MovePct)
		res.ImpactLKR += hi.ImpactLKR
		res.Holdings = append(res.Holdings, hi)
	}
	finishStress(&res, proxied)
	return res
}

func finishStress(res *StressResult, proxied float64) {
	res.StartValue = r2(res.StartValue)
	res.ImpactLKR = r2(res.ImpactLKR)
	if res.StartValue > 0 {
		res.ImpactPct = r2(res.ImpactLKR / res.StartValue * 100)
		res.ProxiedPct = r2(proxied / res.StartValue * 100)
	}
	sort.SliceStable(res.Holdings, func(a, b int) bool { return res.Holdings[a].ImpactLKR < res.Holdings[b].ImpactLKR })
}

// Shock is a user-defined scenario: percentage moves for the market (ASPI),
// whole sectors (official CSE sector names) and individual symbols.
type Shock struct {
	MarketPct float64            `json:"marketPct"`
	SectorPct map[string]float64 `json:"sectorPct,omitempty"`
	StockPct  map[string]float64 `json:"stockPct,omitempty"`
}

// Validate bounds a shock to plausible inputs.
func (s Shock) Validate() error {
	check := func(name string, v float64) error {
		if math.IsNaN(v) || v < -100 || v > 500 {
			return fmt.Errorf("%s shock %.4g%% is outside -100%% to +500%%", name, v)
		}
		return nil
	}
	if err := check("market", s.MarketPct); err != nil {
		return err
	}
	if len(s.SectorPct)+len(s.StockPct) > 200 {
		return fmt.Errorf("too many sector and stock shocks")
	}
	for k, v := range s.SectorPct {
		if err := check(k, v); err != nil {
			return err
		}
	}
	for k, v := range s.StockPct {
		if err := check(k, v); err != nil {
			return err
		}
	}
	return nil
}

// Scenario is a named shock. Hypothetical scenarios are inputs to explore,
// not estimates of what will happen.
type Scenario struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Source       string `json:"source"`
	Hypothetical bool   `json:"hypothetical"`
	Shock        Shock  `json:"shock"`
	// Estimates are per-stock moves a scenario source has already
	// estimated (for example the research engine's measured
	// sensitivities). They apply after an explicit stock shock and before
	// sector and market shocks. They are not serialised: an engine
	// scenario covers the whole market, and results report each holding's
	// move and basis instead.
	Estimates map[string]StockEstimate `json:"-"`
}

// StockEstimate is one stock's estimated move under a scenario.
type StockEstimate struct {
	MovePct float64
	Basis   string
}

// ScenarioSource supplies named scenarios. The research desk's scenario
// engine can implement it and be plugged in with the store's
// SetScenarioSource; until then BuiltinScenarios is used.
type ScenarioSource interface {
	Scenarios(ctx context.Context) ([]Scenario, error)
}

// BuiltinScenarios are round-number hypothetical shocks applied through each
// holding's beta. They are templates to start from, not forecasts.
type BuiltinScenarios struct{}

// Scenarios implements ScenarioSource.
func (BuiltinScenarios) Scenarios(context.Context) ([]Scenario, error) {
	mk := func(id, name, desc string, s Shock) Scenario {
		return Scenario{ID: id, Name: name, Description: desc, Source: "built-in template", Hypothetical: true, Shock: s}
	}
	return []Scenario{
		mk("mkt-10", "Market −10%", "ASPI falls 10%; each holding moves by its beta to ASPI × −10%.", Shock{MarketPct: -10}),
		mk("mkt-20", "Market −20%", "ASPI falls 20%; each holding moves by its beta to ASPI × −20%.", Shock{MarketPct: -20}),
		mk("mkt-30", "Market −30%", "A crash-sized fall of 30% in ASPI, applied through betas.", Shock{MarketPct: -30}),
		mk("banks-15", "Banks −15%, market −5%", "A banking-sector shock: the Banks industry group falls 15% (through each bank's beta to the sector index), the rest of the market 5%.",
			Shock{MarketPct: -5, SectorPct: map[string]float64{"Banks": -15}}),
		mk("mkt+10", "Market +10%", "ASPI rises 10%, applied through betas.", Shock{MarketPct: 10}),
	}, nil
}

// ApplyShock values a shock on today's holdings. A stock-level shock is used
// as given; otherwise a scenario estimate for the stock is used as given;
// otherwise a sector shock moves the stock by its beta to the
// sector index × the shock (beta 1 when it cannot be estimated); otherwise
// the market shock moves it by its beta to ASPI × the shock (beta 1 when it
// cannot be estimated).
func ApplyShock(holdings []StressHolding, sens map[string]Sensitivity, sc Scenario) StressResult {
	s := sc.Shock
	res := StressResult{ID: sc.ID, Name: sc.Name, Kind: "shock", Description: sc.Description, Source: sc.Source,
		Hypothetical: true, Shock: &s, Holdings: []HoldingImpact{}}
	sectorShock := map[string]float64{}
	for k, v := range s.SectorPct {
		sectorShock[strings.ToLower(strings.TrimSpace(k))] = v
	}
	stockShock := map[string]float64{}
	for k, v := range s.StockPct {
		stockShock[strings.ToUpper(strings.TrimSpace(k))] = v
	}
	proxied := 0.0
	for _, h := range holdings {
		if h.Value <= 0 {
			continue
		}
		res.StartValue += h.Value
		hi := HoldingImpact{Symbol: h.Symbol, Sector: h.Sector, Value: r2(h.Value)}
		sn := sens[h.Symbol]
		if v, ok := stockShock[h.Symbol]; ok {
			hi.MovePct, hi.Basis = v, "stock shock"
		} else if v, ok := stockShock[strings.SplitN(h.Symbol, ".", 2)[0]]; ok {
			hi.MovePct, hi.Basis = v, "stock shock"
		} else if est, ok := sc.Estimates[h.Symbol]; ok {
			hi.MovePct, hi.Basis = est.MovePct, est.Basis
		} else if v, ok := sectorShock[strings.ToLower(h.Sector)]; ok && h.Sector != "" {
			if sn.BetaSector != nil {
				hi.MovePct = *sn.BetaSector * v
				hi.Basis = fmt.Sprintf("sector beta %.2f to %s × %+.4g%%", *sn.BetaSector, sn.SectorIndex, v)
			} else {
				hi.MovePct = v
				hi.Basis = fmt.Sprintf("sector shock %+.4g%% (beta 1: too little paired history)", v)
				proxied += h.Value
			}
		} else if s.MarketPct != 0 {
			if sn.BetaMarket != nil {
				hi.MovePct = *sn.BetaMarket * s.MarketPct
				hi.Basis = fmt.Sprintf("ASPI beta %.2f × %+.4g%%", *sn.BetaMarket, s.MarketPct)
			} else {
				hi.MovePct = s.MarketPct
				hi.Basis = fmt.Sprintf("market shock %+.4g%% (beta 1: too little paired history)", s.MarketPct)
				proxied += h.Value
			}
		} else {
			hi.Basis = "not shocked"
		}
		hi.MovePct = math.Max(hi.MovePct, -100)
		hi.ImpactLKR = r2(h.Value * hi.MovePct / 100)
		hi.MovePct = r2(hi.MovePct)
		res.ImpactLKR += hi.ImpactLKR
		res.Holdings = append(res.Holdings, hi)
	}
	finishStress(&res, proxied)
	return res
}

func daysBetween(a, b string) int {
	ta, err1 := parseDay(a)
	tb, err2 := parseDay(b)
	if err1 != nil || err2 != nil {
		return 1 << 30
	}
	d := int(tb.Sub(ta).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}
