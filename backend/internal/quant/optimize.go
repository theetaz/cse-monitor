package quant

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
)

// Optimisation objectives.
const (
	ObjMinVariance = "min_variance"
	ObjMaxSharpe   = "max_sharpe"
	ObjRiskParity  = "risk_parity"
)

// Optimiser limits and defaults.
const (
	OptMaxAssets       = 40
	OptMinReturns      = 60
	OptDefaultMaxW     = 0.25
	OptDefaultLiqDays  = 5
	OptTurnoverWindow  = 63 // sessions averaged for average daily turnover (about three months)
	OptFrontierPoints  = 21
	optIterations      = 4000
	optTolerance       = 1e-10
	bisectionSteps     = 100
	riskParitySweeps   = 500
	riskParityTol      = 1e-12
	minWeightReported  = 1e-6
	OptIllustrationTag = "Illustration only: weights come from one year or less of past prices and are not advice or a recommendation to trade."
)

// AssetInput is one candidate holding.
type AssetInput struct {
	Symbol       string  `json:"symbol"`
	Price        float64 `json:"price"`        // latest price used for share counts
	CurrentValue float64 `json:"currentValue"` // LKR held now (0 for a universe candidate)
	ADT          float64 `json:"adt"`          // average daily turnover, LKR
	ADTSessions  int     `json:"adtSessions"`
}

// OptRequest configures an optimisation.
type OptRequest struct {
	Objective      string  `json:"objective"`
	MaxWeight      float64 `json:"maxWeight"`     // per-stock cap as a fraction (0.25 = 25%)
	LiquidityDays  float64 `json:"liquidityDays"` // a position may not exceed this many days of average turnover; 0 disables
	Capital        float64 `json:"capital"`       // LKR the weights apply to
	RiskFreePct    *float64
	RiskFreeLabel  string
	PeriodsPerYear float64
}

// OptWeight is one asset's suggested weight and its constraint.
type OptWeight struct {
	Symbol         string   `json:"symbol"`
	Weight         float64  `json:"weight"`    // fraction of capital
	Cap            float64  `json:"cap"`       // effective upper bound
	CapReason      string   `json:"capReason"` // max_weight | liquidity
	Binding        bool     `json:"binding"`   // the weight sits on its cap
	LiquidityCap   *float64 `json:"liquidityCap,omitempty"`
	ExpReturnPct   float64  `json:"expReturnPct"` // annualised sample mean
	VolPct         float64  `json:"volPct"`       // annualised
	RiskContribPct float64  `json:"riskContribPct"`
}

// OptPortfolio is one weight vector with its statistics.
type OptPortfolio struct {
	Objective    string      `json:"objective"`
	Label        string      `json:"label"`
	ExpReturnPct float64     `json:"expReturnPct"`
	VolPct       float64     `json:"volPct"`
	Sharpe       *float64    `json:"sharpe"`
	InvestedPct  float64     `json:"investedPct"`
	CashPct      float64     `json:"cashPct"`
	Weights      []OptWeight `json:"weights"`
	Notes        []string    `json:"notes,omitempty"`
}

// FrontierPoint is one long-only efficient portfolio under the caps.
type FrontierPoint struct {
	ExpReturnPct float64  `json:"expReturnPct"`
	VolPct       float64  `json:"volPct"`
	Sharpe       *float64 `json:"sharpe"`
}

// Trade is a suggested change from the current holdings to the target.
type Trade struct {
	Symbol     string   `json:"symbol"`
	Side       string   `json:"side"` // BUY | SELL
	Shares     float64  `json:"shares"`
	Price      float64  `json:"price"`
	Value      float64  `json:"value"`
	EstFees    float64  `json:"estFees"`
	CurrentPct float64  `json:"currentPct"`
	TargetPct  float64  `json:"targetPct"`
	DaysOfADT  *float64 `json:"daysOfAdt"` // trade value ÷ average daily turnover
}

// OptResult is the payload of an optimisation.
type OptResult struct {
	Objective      string          `json:"objective"`
	Target         OptPortfolio    `json:"target"`
	Alternatives   []OptPortfolio  `json:"alternatives"`
	Current        *OptPortfolio   `json:"current,omitempty"`
	Frontier       []FrontierPoint `json:"frontier"`
	Trades         []Trade         `json:"trades"`
	Capital        float64         `json:"capital"`
	MaxWeight      float64         `json:"maxWeight"`
	LiquidityDays  float64         `json:"liquidityDays"`
	RiskFreePct    *float64        `json:"riskFreePct"`
	RiskFreeLabel  string          `json:"riskFreeLabel,omitempty"`
	Shrinkage      float64         `json:"shrinkage"`
	SampleReturns  int             `json:"sampleReturns"`
	SampleFrom     string          `json:"sampleFrom,omitempty"`
	SampleTo       string          `json:"sampleTo,omitempty"`
	PeriodsPerYear float64         `json:"periodsPerYear"`
	Coverage       []Coverage      `json:"coverage"`
	Excluded       []Exclusion     `json:"excluded"`
	Assumptions    []string        `json:"assumptions"`
	Illustration   string          `json:"illustration"`
}

type optProblem struct {
	n    int
	mu   []float64 // annualised expected returns (fractions)
	cov  [][]float64
	caps []float64
	sum  float64 // budget actually invested = min(1, Σcaps)
	ppy  float64
	rf   *float64
}

// projectCappedSimplex returns the Euclidean projection of v onto
// {w : 0 <= w_i <= u_i, Σ w_i = b}. It finds the shift τ with
// Σ clip(v_i - τ, 0, u_i) = b by bisection.
func projectCappedSimplex(v, u []float64, b float64) []float64 {
	n := len(v)
	out := make([]float64, n)
	total := 0.0
	for _, c := range u {
		total += c
	}
	if b >= total {
		copy(out, u)
		return out
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range v {
		lo = math.Min(lo, v[i]-u[i])
		hi = math.Max(hi, v[i])
	}
	f := func(tau float64) float64 {
		s := 0.0
		for i := range v {
			s += math.Min(math.Max(v[i]-tau, 0), u[i])
		}
		return s
	}
	for k := 0; k < bisectionSteps; k++ {
		mid := (lo + hi) / 2
		if f(mid) > b {
			lo = mid
		} else {
			hi = mid
		}
	}
	tau := (lo + hi) / 2
	for i := range v {
		out[i] = math.Min(math.Max(v[i]-tau, 0), u[i])
	}
	return out
}

// largestEigen estimates the largest eigenvalue of a symmetric PSD matrix.
func largestEigen(a [][]float64) float64 {
	n := len(a)
	if n == 0 {
		return 0
	}
	v := make([]float64, n)
	for i := range v {
		v[i] = 1 / math.Sqrt(float64(n))
	}
	lambda := 0.0
	for k := 0; k < 200; k++ {
		w := matVec(a, v)
		norm := math.Sqrt(dot(w, w))
		if norm == 0 {
			return 0
		}
		for i := range w {
			w[i] /= norm
		}
		next := dot(w, matVec(a, w))
		v = w
		if math.Abs(next-lambda) < 1e-14*math.Max(1, next) {
			lambda = next
			break
		}
		lambda = next
	}
	return lambda
}

// solveMeanVariance minimises w'Σw - γ μ'w over the capped simplex by
// accelerated projected gradient descent (FISTA).
func (p *optProblem) solveMeanVariance(gamma float64, start []float64) []float64 {
	L := 2 * largestEigen(p.cov)
	if L <= 0 {
		L = 1
	}
	step := 1 / L
	x := append([]float64(nil), start...)
	y := append([]float64(nil), start...)
	t := 1.0
	for k := 0; k < optIterations; k++ {
		g := matVec(p.cov, y)
		v := make([]float64, p.n)
		for i := range v {
			v[i] = y[i] - step*(2*g[i]-gamma*p.mu[i])
		}
		xn := projectCappedSimplex(v, p.caps, p.sum)
		tn := (1 + math.Sqrt(1+4*t*t)) / 2
		diff := 0.0
		for i := range y {
			y[i] = xn[i] + (t-1)/tn*(xn[i]-x[i])
			diff += (xn[i] - x[i]) * (xn[i] - x[i])
		}
		x, t = xn, tn
		if diff < optTolerance*optTolerance {
			break
		}
	}
	return x
}

// solveRiskParity finds weights whose risk contributions w_i (Σw)_i are equal
// by minimising ½ w'Σw - (1/n) Σ ln w_i with cyclical coordinate descent
// (Griveau-Billion, Richard and Roncalli, 2013), then scaling to the budget.
// When a cap binds the weights are projected onto the caps and the
// contributions are no longer equal; the caller reports it.
func (p *optProblem) solveRiskParity() ([]float64, bool) {
	n := p.n
	w := make([]float64, n)
	for i := range w {
		vol := math.Sqrt(math.Max(p.cov[i][i], 1e-18))
		w[i] = 1 / vol
	}
	c := 1 / float64(n)
	for sweep := 0; sweep < riskParitySweeps; sweep++ {
		change := 0.0
		for i := 0; i < n; i++ {
			a := p.cov[i][i]
			b := 0.0
			for j := 0; j < n; j++ {
				if j != i {
					b += p.cov[i][j] * w[j]
				}
			}
			if a <= 0 {
				continue
			}
			nw := (-b + math.Sqrt(b*b+4*a*c)) / (2 * a)
			change += (nw - w[i]) * (nw - w[i])
			w[i] = nw
		}
		if change < riskParityTol {
			break
		}
	}
	s := 0.0
	for _, x := range w {
		s += x
	}
	for i := range w {
		w[i] = w[i] / s * p.sum
	}
	capped := false
	for i := range w {
		if w[i] > p.caps[i]+1e-12 {
			capped = true
		}
	}
	if capped {
		w = projectCappedSimplex(w, p.caps, p.sum)
	}
	return w, capped
}

func (p *optProblem) stats(w []float64) (ret, vol float64, sharpe *float64) {
	ret = dot(w, p.mu)
	vol = math.Sqrt(math.Max(quadForm(w, p.cov), 0))
	if p.rf != nil && vol > 0 {
		cash := 1 - sumOf(w)
		// Uninvested cash earns the risk-free rate.
		total := ret + cash*(*p.rf)/100
		sharpe = ptr(r2((total*100 - *p.rf) / (vol * 100)))
	}
	return ret, vol, sharpe
}

func sumOf(w []float64) float64 {
	s := 0.0
	for _, x := range w {
		s += x
	}
	return s
}

func (p *optProblem) portfolio(obj, label string, w []float64, syms []string, capReason []string, liq []*float64) OptPortfolio {
	ret, vol, sharpe := p.stats(w)
	out := OptPortfolio{Objective: obj, Label: label, ExpReturnPct: r2(ret * 100), VolPct: r2(vol * 100), Sharpe: sharpe,
		InvestedPct: r2(sumOf(w) * 100), CashPct: r2((1 - sumOf(w)) * 100)}
	mw := matVec(p.cov, w)
	total := quadForm(w, p.cov)
	for i, s := range syms {
		wt := w[i]
		if wt < minWeightReported {
			wt = 0
		}
		ow := OptWeight{Symbol: s, Weight: r4(wt), Cap: r4(p.caps[i]), CapReason: capReason[i],
			Binding: wt > 0 && p.caps[i]-wt < 1e-4, LiquidityCap: liq[i],
			ExpReturnPct: r2(p.mu[i] * 100), VolPct: r2(math.Sqrt(math.Max(p.cov[i][i], 0)) * 100)}
		if total > 0 {
			ow.RiskContribPct = r2(wt * mw[i] / total * 100)
		}
		out.Weights = append(out.Weights, ow)
	}
	sort.SliceStable(out.Weights, func(a, b int) bool { return out.Weights[a].Weight > out.Weights[b].Weight })
	return out
}

// Optimize builds long-only portfolios over the assets in m. Expected
// returns are annualised sample means and the covariance is the annualised
// Ledoit-Wolf shrunk sample covariance. Each weight is capped by MaxWeight and,
// when LiquidityDays > 0, by LiquidityDays × average daily turnover ÷ Capital,
// so no position would take more than that many days of the stock's average
// turnover to build. When the caps sum to less than 100% the remainder is
// left in cash.
func Optimize(m ReturnMatrix, assets []AssetInput, req OptRequest) (*OptResult, error) {
	if req.PeriodsPerYear <= 0 {
		req.PeriodsPerYear = TradingDaysPerYear
	}
	if req.MaxWeight <= 0 || req.MaxWeight > 1 {
		req.MaxWeight = OptDefaultMaxW
	}
	if req.LiquidityDays < 0 {
		req.LiquidityDays = 0
	}
	switch req.Objective {
	case ObjMinVariance, ObjMaxSharpe, ObjRiskParity:
	default:
		req.Objective = ObjMinVariance
	}
	res := &OptResult{Objective: req.Objective, Capital: r2(req.Capital), MaxWeight: req.MaxWeight, LiquidityDays: req.LiquidityDays,
		RiskFreePct: req.RiskFreePct, RiskFreeLabel: req.RiskFreeLabel, SampleReturns: m.Observations(), SampleFrom: m.From, SampleTo: m.To,
		PeriodsPerYear: req.PeriodsPerYear, Coverage: m.Coverage, Excluded: append([]Exclusion{}, m.Excluded...),
		Frontier: []FrontierPoint{}, Trades: []Trade{}, Alternatives: []OptPortfolio{}, Illustration: OptIllustrationTag}
	if req.Capital <= 0 {
		return nil, errors.New("capital must be positive: the portfolio has no current value and no capital was given")
	}
	if len(m.Symbols) < 2 {
		return nil, fmt.Errorf("%w: at least two stocks with %d or more daily returns are needed (have %d)", ErrTooFewReturns, OptMinReturns, len(m.Symbols))
	}
	if m.Observations() < OptMinReturns {
		return nil, fmt.Errorf("%w: %d daily returns from %s to %s (need %d)", ErrTooFewReturns, m.Observations(), m.From, m.To, OptMinReturns)
	}
	byAsset := map[string]AssetInput{}
	for _, a := range assets {
		byAsset[a.Symbol] = a
	}
	n := len(m.Symbols)
	p := &optProblem{n: n, ppy: req.PeriodsPerYear, rf: req.RiskFreePct}
	p.mu = make([]float64, n)
	for _, row := range m.R {
		for i := range row {
			p.mu[i] += row[i]
		}
	}
	for i := range p.mu {
		p.mu[i] = p.mu[i] / float64(len(m.R)) * req.PeriodsPerYear
	}
	shrunk, delta := ledoitWolf(m.R, n)
	res.Shrinkage = r4(delta)
	p.cov = make([][]float64, n)
	for i := range shrunk {
		p.cov[i] = make([]float64, n)
		for j := range shrunk[i] {
			p.cov[i][j] = shrunk[i][j] * req.PeriodsPerYear
		}
	}
	p.caps = make([]float64, n)
	capReason := make([]string, n)
	liq := make([]*float64, n)
	for i, s := range m.Symbols {
		p.caps[i] = req.MaxWeight
		capReason[i] = "max_weight"
		if req.LiquidityDays > 0 {
			a := byAsset[s]
			lc := req.LiquidityDays * a.ADT / req.Capital
			liq[i] = ptr(r4(lc))
			if lc < p.caps[i] {
				p.caps[i] = lc
				capReason[i] = "liquidity"
			}
		}
	}
	p.sum = math.Min(1, sumOf(p.caps))
	if p.sum <= 0 {
		return nil, errors.New("every stock's cap is zero: none traded in the turnover window, so the liquidity limit allows no position")
	}

	equal := make([]float64, n)
	for i := range equal {
		equal[i] = p.sum / float64(n)
	}
	equal = projectCappedSimplex(equal, p.caps, p.sum)
	minVar := p.solveMeanVariance(0, equal)

	// Frontier: sweep the return weight γ from 0 upwards; the last points
	// approach the highest-return portfolio the caps allow.
	retMin, _, _ := p.stats(minVar)
	maxRet := greedyMaxReturn(p)
	retMax := dot(maxRet, p.mu)
	type pt struct {
		w        []float64
		ret, vol float64
	}
	var pts []pt
	pts = append(pts, pt{minVar, retMin, math.Sqrt(quadForm(minVar, p.cov))})
	if retMax > retMin+1e-9 {
		scale := largestEigen(p.cov) / math.Max(maxAbs(p.mu), 1e-9)
		prev := minVar
		for k := 1; k < OptFrontierPoints; k++ {
			gamma := scale * math.Pow(10, -2+4*float64(k)/float64(OptFrontierPoints-1))
			w := p.solveMeanVariance(gamma, prev)
			r := dot(w, p.mu)
			pts = append(pts, pt{w, r, math.Sqrt(quadForm(w, p.cov))})
			prev = w
		}
		pts = append(pts, pt{maxRet, retMax, math.Sqrt(quadForm(maxRet, p.cov))})
	}
	sort.Slice(pts, func(a, b int) bool { return pts[a].ret < pts[b].ret })
	lastRet := math.Inf(-1)
	for _, q := range pts {
		if q.ret-lastRet < 1e-6 {
			continue
		}
		lastRet = q.ret
		_, _, sh := p.stats(q.w)
		res.Frontier = append(res.Frontier, FrontierPoint{ExpReturnPct: r2(q.ret * 100), VolPct: r2(q.vol * 100), Sharpe: sh})
	}

	var maxSharpe []float64
	var sharpeNote string
	if req.RiskFreePct == nil {
		sharpeNote = "No stored CBSL risk-free rate, so the maximum-Sharpe portfolio is not computed."
	} else {
		best := math.Inf(-1)
		bestIdx := -1
		for i, q := range pts {
			_, _, sh := p.stats(q.w)
			if sh != nil && *sh > best {
				best, bestIdx = *sh, i
			}
		}
		if bestIdx >= 0 {
			maxSharpe = refineSharpe(p, pts[bestIdx].w)
			if best <= 0 {
				sharpeNote = "No portfolio on the frontier beat the risk-free rate in the sample; the maximum-Sharpe weights are the least bad, not attractive."
			}
		}
	}
	rp, rpCapped := p.solveRiskParity()

	build := map[string]OptPortfolio{}
	build[ObjMinVariance] = p.portfolio(ObjMinVariance, "Minimum variance", minVar, m.Symbols, capReason, liq)
	if maxSharpe != nil {
		mp := p.portfolio(ObjMaxSharpe, "Maximum Sharpe", maxSharpe, m.Symbols, capReason, liq)
		if sharpeNote != "" {
			mp.Notes = append(mp.Notes, sharpeNote)
		}
		build[ObjMaxSharpe] = mp
	}
	rpP := p.portfolio(ObjRiskParity, "Risk parity", rp, m.Symbols, capReason, liq)
	if rpCapped {
		rpP.Notes = append(rpP.Notes, "A per-stock or liquidity cap binds, so risk contributions are not exactly equal.")
	}
	build[ObjRiskParity] = rpP
	target, ok := build[req.Objective]
	if !ok {
		return nil, errors.New(sharpeNote)
	}
	if p.sum < 1-1e-9 {
		target.Notes = append(target.Notes, fmt.Sprintf("The caps allow only %.1f%% of capital to be invested; the rest is shown as cash.", p.sum*100))
	}
	res.Target = target
	for _, k := range []string{ObjMinVariance, ObjMaxSharpe, ObjRiskParity} {
		if k == req.Objective {
			continue
		}
		if alt, ok := build[k]; ok {
			res.Alternatives = append(res.Alternatives, alt)
		} else if k == ObjMaxSharpe && sharpeNote != "" {
			res.Assumptions = append(res.Assumptions, sharpeNote)
		}
	}

	// Current holdings as a point on the same chart, and trades to the target.
	cur := make([]float64, n)
	curTotal := 0.0
	for i, s := range m.Symbols {
		cur[i] = byAsset[s].CurrentValue / req.Capital
		curTotal += byAsset[s].CurrentValue
	}
	if curTotal > 0 {
		cp := p.portfolio("current", "Current holdings", cur, m.Symbols, capReason, liq)
		res.Current = &cp
	}
	tw := map[string]float64{}
	for _, w := range target.Weights {
		tw[w.Symbol] = w.Weight
	}
	for _, s := range m.Symbols {
		a := byAsset[s]
		if a.Price <= 0 {
			continue
		}
		targetVal := tw[s] * req.Capital
		diff := targetVal - a.CurrentValue
		shares := math.Floor(math.Abs(diff) / a.Price)
		if shares < 1 {
			continue
		}
		side := "BUY"
		if diff < 0 {
			side = "SELL"
		}
		val := shares * a.Price
		tr := Trade{Symbol: s, Side: side, Shares: shares, Price: a.Price, Value: r2(val), EstFees: cseFeeEstimate(val),
			CurrentPct: r2(a.CurrentValue / req.Capital * 100), TargetPct: r2(tw[s] * 100)}
		if a.ADT > 0 {
			tr.DaysOfADT = ptr(r2(val / a.ADT))
		}
		res.Trades = append(res.Trades, tr)
	}
	sort.SliceStable(res.Trades, func(a, b int) bool { return res.Trades[a].Value > res.Trades[b].Value })
	res.Assumptions = append(res.Assumptions, optAssumptions(req, res)...)
	return res, nil
}

// greedyMaxReturn fills the highest-return assets up to their caps.
func greedyMaxReturn(p *optProblem) []float64 {
	idx := make([]int, p.n)
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return p.mu[idx[a]] > p.mu[idx[b]] })
	w := make([]float64, p.n)
	left := p.sum
	for _, i := range idx {
		take := math.Min(left, p.caps[i])
		w[i] = take
		left -= take
		if left <= 1e-12 {
			break
		}
	}
	return w
}

// refineSharpe improves a frontier point by projected gradient ascent on the
// Sharpe ratio.
func refineSharpe(p *optProblem, w0 []float64) []float64 {
	w := append([]float64(nil), w0...)
	rf := *p.rf / 100
	sharpe := func(w []float64) float64 {
		v := math.Sqrt(math.Max(quadForm(w, p.cov), 1e-18))
		return (dot(w, p.mu) + (1-sumOf(w))*rf - rf) / v
	}
	best := sharpe(w)
	step := 0.05
	for k := 0; k < 400 && step > 1e-6; k++ {
		v := math.Sqrt(math.Max(quadForm(w, p.cov), 1e-18))
		ex := dot(w, p.mu) - sumOf(w)*rf
		sw := matVec(p.cov, w)
		g := make([]float64, p.n)
		for i := range g {
			g[i] = (p.mu[i]-rf)/v - ex*sw[i]/(v*v*v)
		}
		cand := make([]float64, p.n)
		for i := range cand {
			cand[i] = w[i] + step*g[i]
		}
		cand = projectCappedSimplex(cand, p.caps, p.sum)
		if s := sharpe(cand); s > best+1e-12 {
			w, best = cand, s
			step *= 1.2
		} else {
			step /= 2
		}
	}
	return w
}

func maxAbs(xs []float64) float64 {
	m := 0.0
	for _, x := range xs {
		m = math.Max(m, math.Abs(x))
	}
	return m
}

// cseFeeEstimate is the CSE fee schedule's cost of one side of a trade.
func cseFeeEstimate(v float64) float64 { return analytics.CSEFees(v).Total }

func optAssumptions(req OptRequest, res *OptResult) []string {
	out := []string{
		fmt.Sprintf("Sample: %d daily returns from %s to %s of stored CSE closes adjusted for share splits; untraded sessions carry the last close forward (zero return).", res.SampleReturns, res.SampleFrom, res.SampleTo),
		"Expected returns are the sample's average daily return × sessions per year. One year of history says little about future returns, so maximum-Sharpe weights are especially unstable; minimum variance and risk parity rely only on the covariance.",
		fmt.Sprintf("Covariance: sample covariance shrunk toward a constant-variance diagonal (Ledoit-Wolf intensity %.2f), annualised with %.0f sessions.", res.Shrinkage, res.PeriodsPerYear),
		fmt.Sprintf("Long only, at most %.0f%% in one stock.", req.MaxWeight*100),
	}
	if req.LiquidityDays > 0 {
		out = append(out, fmt.Sprintf("Liquidity: no position may exceed %.4g days of the stock's average daily turnover over the last %d sessions (untraded sessions count as zero), measured against capital of LKR %.0f. It assumes you could take the whole day's turnover; at a realistic 20%% participation, building a position takes five times as long.", req.LiquidityDays, OptTurnoverWindow, req.Capital))
	}
	if req.RiskFreePct != nil {
		out = append(out, fmt.Sprintf("Sharpe ratio uses the risk-free rate %.2f%% (%s); cash left over earns that rate.", *req.RiskFreePct, req.RiskFreeLabel))
	}
	out = append(out, "Suggested trades are whole shares at the latest price with the CSE retail fee schedule (1.12% a side up to LKR 100 Mn); they ignore tax, the bid-ask spread and market impact.")
	return out
}
