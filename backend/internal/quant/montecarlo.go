package quant

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
)

// Monte Carlo methods.
const (
	MethodBootstrap = "bootstrap" // whole days drawn with replacement
	MethodBlock     = "block"     // blocks of consecutive days (keeps short-run autocorrelation)
	MethodNormal    = "normal"    // multivariate normal log returns with the sample mean and covariance
)

// Monte Carlo limits.
const (
	MCDefaultPaths = 5000
	MCMaxPaths     = 20000
	MCMinReturns   = 60
	MCMaxHorizon   = 3 * TradingDaysPerYear
	MCDefaultBlock = 5
)

// Position is the market value of one holding.
type Position struct {
	Symbol string  `json:"symbol"`
	Value  float64 `json:"value"` // LKR at the latest price
}

// MCRequest configures a simulation.
type MCRequest struct {
	Method      string  `json:"method"`
	Paths       int     `json:"paths"`
	HorizonDays int     `json:"horizonDays"`
	BlockLength int     `json:"blockLength"`
	Seed        uint64  `json:"seed"`
	PeriodsPerY float64 `json:"periodsPerYear"`
}

// MCPercentile is one quantile of the terminal value.
type MCPercentile struct {
	P         float64 `json:"p"`
	Value     float64 `json:"value"`
	ReturnPct float64 `json:"returnPct"`
}

// MCTail is value at risk and expected shortfall at one confidence level.
// Losses are positive numbers.
type MCTail struct {
	Confidence float64 `json:"confidence"`
	VaRPct     float64 `json:"varPct"`
	VaRLKR     float64 `json:"varLkr"`
	CVaRPct    float64 `json:"cvarPct"`
	CVaRLKR    float64 `json:"cvarLkr"`
}

// MCFanPoint is the spread of simulated values after Day sessions.
type MCFanPoint struct {
	Day int     `json:"day"`
	P5  float64 `json:"p5"`
	P25 float64 `json:"p25"`
	P50 float64 `json:"p50"`
	P75 float64 `json:"p75"`
	P95 float64 `json:"p95"`
}

// MCBin is one histogram bucket of terminal returns (per cent).
type MCBin struct {
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Count int     `json:"count"`
}

// MCResult is a simulated distribution of the portfolio's value.
type MCResult struct {
	Method         string         `json:"method"`
	Paths          int            `json:"paths"`
	HorizonDays    int            `json:"horizonDays"`
	BlockLength    int            `json:"blockLength,omitempty"`
	Seed           uint64         `json:"seed"`
	StartValue     float64        `json:"startValue"`
	SimulatedValue float64        `json:"simulatedValue"` // value of the positions with return history
	FlatValue      float64        `json:"flatValue"`      // value held flat (no usable history)
	SampleReturns  int            `json:"sampleReturns"`
	SampleFrom     string         `json:"sampleFrom,omitempty"`
	SampleTo       string         `json:"sampleTo,omitempty"`
	DailyMeanPct   float64        `json:"dailyMeanPct"`
	DailyStdPct    float64        `json:"dailyStdPct"`
	AnnualVolPct   float64        `json:"annualVolPct"`
	MeanValue      float64        `json:"meanValue"`
	MeanReturnPct  float64        `json:"meanReturnPct"`
	Percentiles    []MCPercentile `json:"percentiles"`
	ProbLossPct    float64        `json:"probLossPct"`
	ProbLoss10Pct  float64        `json:"probLoss10Pct"`
	ProbLoss20Pct  float64        `json:"probLoss20Pct"`
	ProbGain10Pct  float64        `json:"probGain10Pct"`
	Tails          []MCTail       `json:"tails"`
	Fan            []MCFanPoint   `json:"fan"`
	Histogram      []MCBin        `json:"histogram"`
	Weights        []Position     `json:"weights"`
	Coverage       []Coverage     `json:"coverage"`
	Excluded       []Exclusion    `json:"excluded"`
	Assumptions    []string       `json:"assumptions"`
	Warnings       []string       `json:"warnings,omitempty"`
}

// ErrTooFewReturns is returned when the stored history is too short to simulate.
var ErrTooFewReturns = errors.New("too few stored daily returns")

// NormalizeMC fills defaults and clamps limits.
func NormalizeMC(req MCRequest) MCRequest {
	switch req.Method {
	case MethodBootstrap, MethodBlock, MethodNormal:
	default:
		req.Method = MethodBootstrap
	}
	if req.PeriodsPerY <= 0 {
		req.PeriodsPerY = TradingDaysPerYear
	}
	if req.Paths <= 0 {
		req.Paths = MCDefaultPaths
	}
	if req.Paths > MCMaxPaths {
		req.Paths = MCMaxPaths
	}
	if req.Paths < 100 {
		req.Paths = 100
	}
	if req.HorizonDays <= 0 {
		req.HorizonDays = int(math.Round(req.PeriodsPerY))
	}
	if req.HorizonDays > MCMaxHorizon {
		req.HorizonDays = MCMaxHorizon
	}
	if req.BlockLength <= 0 {
		req.BlockLength = MCDefaultBlock
	}
	if req.BlockLength > 60 {
		req.BlockLength = 60
	}
	if req.Seed == 0 {
		req.Seed = 20261205
	}
	return req
}

// SimulatePortfolio simulates the buy-and-hold value of positions over
// HorizonDays sessions. Each path draws whole days of joint returns (so the
// stocks keep their historical co-movement) by the chosen method. Positions
// whose symbol is not in m are held at their current value and reported as
// flat.
func SimulatePortfolio(m ReturnMatrix, positions []Position, req MCRequest) (*MCResult, error) {
	req = NormalizeMC(req)
	res := &MCResult{Method: req.Method, Paths: req.Paths, HorizonDays: req.HorizonDays, Seed: req.Seed,
		Coverage: m.Coverage, Excluded: append([]Exclusion{}, m.Excluded...), Weights: []Position{},
		SampleReturns: m.Observations(), SampleFrom: m.From, SampleTo: m.To}
	if req.Method == MethodBlock {
		res.BlockLength = req.BlockLength
	}
	idx := map[string]int{}
	for i, s := range m.Symbols {
		idx[s] = i
	}
	vals := make([]float64, len(m.Symbols))
	for _, p := range positions {
		if p.Value <= 0 {
			continue
		}
		res.StartValue += p.Value
		if i, ok := idx[p.Symbol]; ok {
			vals[i] += p.Value
			res.SimulatedValue += p.Value
		} else {
			res.FlatValue += p.Value
		}
	}
	res.StartValue, res.SimulatedValue, res.FlatValue = r2(res.StartValue), r2(res.SimulatedValue), r2(res.FlatValue)
	if res.StartValue <= 0 {
		return nil, errors.New("the portfolio has no holdings with a current value")
	}
	if res.SimulatedValue <= 0 {
		return nil, fmt.Errorf("%w: none of the holdings has enough stored history", ErrTooFewReturns)
	}
	if m.Observations() < MCMinReturns {
		return nil, fmt.Errorf("%w: %d daily returns from %s to %s (need %d)", ErrTooFewReturns, m.Observations(), m.From, m.To, MCMinReturns)
	}
	for i, s := range m.Symbols {
		if vals[i] > 0 {
			res.Weights = append(res.Weights, Position{Symbol: s, Value: r4(vals[i] / res.StartValue)})
		}
	}
	// Daily returns of the current mix (for the summary statistics).
	port := make([]float64, len(m.R))
	for t, row := range m.R {
		s := 0.0
		for i, v := range vals {
			s += v * row[i]
		}
		port[t] = s / res.StartValue
	}
	res.DailyMeanPct = r4(mean(port) * 100)
	res.DailyStdPct = r4(sampleStd(port) * 100)
	res.AnnualVolPct = r2(sampleStd(port) * math.Sqrt(req.PeriodsPerY) * 100)

	rng := rand.New(rand.NewPCG(req.Seed, req.Seed^0x9e3779b97f4a7c15))
	n := len(m.Symbols)
	T := len(m.R)
	H := req.HorizonDays
	checkEvery := max(1, H/24)
	var checkpoints []int
	for d := checkEvery; d < H; d += checkEvery {
		checkpoints = append(checkpoints, d)
	}
	checkpoints = append(checkpoints, H)
	fan := make([][]float64, len(checkpoints))
	for i := range fan {
		fan[i] = make([]float64, req.Paths)
	}

	// Parametric inputs: log returns, mean and Cholesky factor of the covariance.
	var muLog []float64
	var chol [][]float64
	if req.Method == MethodNormal {
		logR := make([][]float64, T)
		muLog = make([]float64, n)
		for t, row := range m.R {
			logR[t] = make([]float64, n)
			for i, r := range row {
				logR[t][i] = math.Log1p(math.Max(r, -0.999))
				muLog[i] += logR[t][i]
			}
		}
		for i := range muLog {
			muLog[i] /= float64(T)
		}
		chol = cholesky(covariance(logR, n))
	}

	terminal := make([]float64, req.Paths)
	cur := make([]float64, n)
	z := make([]float64, n)
	for p := 0; p < req.Paths; p++ {
		copy(cur, vals)
		ci := 0
		day := 0
		step := func(row []float64) {
			for i := range cur {
				cur[i] *= 1 + row[i]
				if cur[i] < 0 {
					cur[i] = 0
				}
			}
			day++
			if ci < len(checkpoints) && day == checkpoints[ci] {
				s := res.FlatValue
				for _, v := range cur {
					s += v
				}
				fan[ci][p] = s
				ci++
			}
		}
		switch req.Method {
		case MethodBootstrap:
			for day < H {
				step(m.R[rng.IntN(T)])
			}
		case MethodBlock:
			for day < H {
				start := rng.IntN(T)
				for k := 0; k < req.BlockLength && day < H; k++ {
					step(m.R[(start+k)%T])
				}
			}
		case MethodNormal:
			row := make([]float64, n)
			for day < H {
				for i := range z {
					z[i] = rng.NormFloat64()
				}
				for i := 0; i < n; i++ {
					s := muLog[i]
					for k := 0; k <= i; k++ {
						s += chol[i][k] * z[k]
					}
					row[i] = math.Expm1(s)
				}
				step(row)
			}
		}
		total := res.FlatValue
		for _, v := range cur {
			total += v
		}
		terminal[p] = total
	}

	sorted := sortedCopy(terminal)
	res.MeanValue = r2(mean(terminal))
	res.MeanReturnPct = r2((res.MeanValue/res.StartValue - 1) * 100)
	for _, pc := range []float64{1, 5, 10, 25, 50, 75, 90, 95, 99} {
		v := percentile(sorted, pc)
		res.Percentiles = append(res.Percentiles, MCPercentile{P: pc, Value: r2(v), ReturnPct: r2((v/res.StartValue - 1) * 100)})
	}
	var loss, loss10, loss20, gain10 int
	for _, v := range terminal {
		ret := v/res.StartValue - 1
		if ret < 0 {
			loss++
		}
		if ret <= -0.10 {
			loss10++
		}
		if ret <= -0.20 {
			loss20++
		}
		if ret >= 0.10 {
			gain10++
		}
	}
	P := float64(req.Paths)
	res.ProbLossPct = r2(float64(loss) / P * 100)
	res.ProbLoss10Pct = r2(float64(loss10) / P * 100)
	res.ProbLoss20Pct = r2(float64(loss20) / P * 100)
	res.ProbGain10Pct = r2(float64(gain10) / P * 100)
	for _, conf := range []float64{95, 99} {
		cut := percentile(sorted, 100-conf)
		varPct := -(cut/res.StartValue - 1) * 100
		var tail []float64
		for _, v := range sorted {
			if v <= cut {
				tail = append(tail, v)
			}
		}
		cvarPct := varPct
		if len(tail) > 0 {
			cvarPct = -(mean(tail)/res.StartValue - 1) * 100
		}
		res.Tails = append(res.Tails, MCTail{Confidence: conf, VaRPct: r2(varPct), VaRLKR: r2(varPct / 100 * res.StartValue),
			CVaRPct: r2(cvarPct), CVaRLKR: r2(cvarPct / 100 * res.StartValue)})
	}
	for k, d := range checkpoints {
		s := sortedCopy(fan[k])
		res.Fan = append(res.Fan, MCFanPoint{Day: d, P5: r2(percentile(s, 5)), P25: r2(percentile(s, 25)), P50: r2(percentile(s, 50)),
			P75: r2(percentile(s, 75)), P95: r2(percentile(s, 95))})
	}
	res.Fan = append([]MCFanPoint{{Day: 0, P5: res.StartValue, P25: res.StartValue, P50: res.StartValue, P75: res.StartValue, P95: res.StartValue}}, res.Fan...)
	res.Histogram = histogram(sorted, res.StartValue, 30)
	res.Assumptions = mcAssumptions(req, res)
	minTraded := 100.0
	for _, c := range m.Coverage {
		if c.TradedPct < minTraded {
			minTraded = c.TradedPct
		}
		if c.TradedPct < 50 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s traded on %.0f%% of sessions in the sample; untraded days count as zero return, which understates its risk.", c.Symbol, c.TradedPct))
		}
	}
	if float64(m.Observations()) < req.PeriodsPerY {
		res.Warnings = append(res.Warnings, fmt.Sprintf("The sample has %d daily returns, less than one year: a single regime dominates the draws.", m.Observations()))
	}
	if res.FlatValue > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("LKR %.0f of the portfolio (%.1f%%) has no usable return history and is held flat.", res.FlatValue, res.FlatValue/res.StartValue*100))
	}
	return res, nil
}

func histogram(sorted []float64, start float64, bins int) []MCBin {
	if len(sorted) == 0 || start <= 0 {
		return []MCBin{}
	}
	lo := (sorted[0]/start - 1) * 100
	hi := (sorted[len(sorted)-1]/start - 1) * 100
	if hi-lo < 1e-9 {
		return []MCBin{{From: r2(lo), To: r2(hi), Count: len(sorted)}}
	}
	width := (hi - lo) / float64(bins)
	out := make([]MCBin, bins)
	for i := range out {
		out[i] = MCBin{From: r2(lo + float64(i)*width), To: r2(lo + float64(i+1)*width)}
	}
	for _, v := range sorted {
		k := int(((v/start-1)*100 - lo) / width)
		if k >= bins {
			k = bins - 1
		}
		if k < 0 {
			k = 0
		}
		out[k].Count++
	}
	return out
}

func mcAssumptions(req MCRequest, res *MCResult) []string {
	out := []string{
		fmt.Sprintf("Sample: %d daily returns of the current holdings from %s to %s, from stored CSE closes adjusted for share splits with a known effective date.", res.SampleReturns, res.SampleFrom, res.SampleTo),
		fmt.Sprintf("Horizon: %d sessions (about %.1f years at %.0f sessions a year); %d simulated paths, seed %d (the same inputs give the same result).", req.HorizonDays, float64(req.HorizonDays)/req.PeriodsPerY, req.PeriodsPerY, req.Paths, req.Seed),
		"Buy and hold: today's share counts are kept for the whole horizon; no trades, fees, new money or reinvested dividends. Dividends are not in the stored closes, so total return is understated for dividend payers.",
	}
	switch req.Method {
	case MethodBootstrap:
		out = append(out, "Bootstrap: each simulated session is one historical session drawn at random with replacement, with every holding's return from that same day, so co-movement and fat tails in the sample are kept but day-to-day dependence is not.")
	case MethodBlock:
		out = append(out, fmt.Sprintf("Block bootstrap: runs of %d consecutive historical sessions are drawn at random, keeping short-run momentum and the slow price adjustment of thinly traded stocks.", req.BlockLength))
	case MethodNormal:
		out = append(out, "Parametric: daily log returns are drawn from a multivariate normal with the sample mean and covariance. The normal distribution has thin tails, so it understates the chance of large losses compared with the bootstrap.")
	}
	out = append(out, "The future need not resemble the sample. This is an illustration of historical variability, not a forecast or advice.")
	return out
}
