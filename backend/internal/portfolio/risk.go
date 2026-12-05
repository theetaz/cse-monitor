package portfolio

import (
	"math"
)

// MinRiskObservations is the fewest daily returns used for volatility, beta
// and Sharpe. Below it the metrics are reported as null with a reason.
const MinRiskObservations = 20

// DailyReturns turns a value history into time-weighted daily returns:
// r_t = (MV_t - flow_t + income_t) / MV_{t-1} - 1, treating the day's net
// purchases as arriving at the close and cash dividends as income. Days that
// start with no holdings are skipped.
func DailyReturns(points []HistoryPoint) (dates []string, rets []float64) {
	for i := 1; i < len(points); i++ {
		prev := points[i-1].MarketValue
		if prev <= 0 {
			continue
		}
		p := points[i]
		r := (p.MarketValue-p.Flow+p.Income)/prev - 1
		dates = append(dates, p.Date)
		rets = append(rets, r)
	}
	return dates, rets
}

// IndexReturns returns close-to-close returns keyed by the later date.
func IndexReturns(dates []string, closes []float64) map[string]float64 {
	out := map[string]float64{}
	for i := 1; i < len(closes) && i < len(dates); i++ {
		if closes[i-1] > 0 {
			out[dates[i]] = closes[i]/closes[i-1] - 1
		}
	}
	return out
}

// RiskMetrics summarises daily returns against a benchmark.
type RiskMetrics struct {
	Observations     int      `json:"observations"`
	From             string   `json:"from,omitempty"`
	To               string   `json:"to,omitempty"`
	PeriodsPerYear   float64  `json:"periodsPerYear"`
	CumulativeReturn *float64 `json:"cumulativeReturn"` // per cent, time-weighted
	AnnualisedReturn *float64 `json:"annualisedReturn"`
	Volatility       *float64 `json:"volatility"` // annualised, per cent
	MaxDrawdown      *float64 `json:"maxDrawdown"`
	DrawdownPeak     string   `json:"drawdownPeak,omitempty"`
	DrawdownTrough   string   `json:"drawdownTrough,omitempty"`
	Beta             *float64 `json:"beta"`
	Correlation      *float64 `json:"correlation"`
	BenchmarkReturn  *float64 `json:"benchmarkReturn"` // same dates, per cent
	BenchmarkVol     *float64 `json:"benchmarkVolatility"`
	RiskFreePct      *float64 `json:"riskFreePct"`
	Sharpe           *float64 `json:"sharpe"`
	Notes            []string `json:"notes,omitempty"`
}

func p2(v float64) *float64 {
	r := math.Round(v*100) / 100
	return &r
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// sampleStd is the sample (n-1) standard deviation.
func sampleStd(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := mean(xs)
	s := 0.0
	for _, x := range xs {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(xs)-1))
}

// ComputeRisk derives risk metrics. periodsPerYear annualises daily figures
// (about 240 CSE sessions); bench maps a date to the benchmark's return on
// that date; riskFreePct is an annual rate in per cent (nil disables Sharpe).
//
//	volatility = sample stdev(r) * sqrt(periodsPerYear)
//	annualised = (1 + cumulative)^(periodsPerYear / n) - 1
//	beta       = cov(rp, rb) / var(rb) over dates present in both
//	Sharpe     = (annualised - riskFree) / volatility
//	drawdown   = largest fall of the wealth index from a running peak
func ComputeRisk(dates []string, rets []float64, bench map[string]float64, periodsPerYear float64, riskFreePct *float64) RiskMetrics {
	m := RiskMetrics{Observations: len(rets), PeriodsPerYear: periodsPerYear, RiskFreePct: riskFreePct}
	if len(rets) == 0 {
		m.Notes = append(m.Notes, "no daily returns yet: the portfolio needs holdings on at least two trading days")
		return m
	}
	m.From, m.To = dates[0], dates[len(dates)-1]

	wealth, peak := 1.0, 1.0
	peakDate := ""
	maxDD := 0.0
	for i, r := range rets {
		wealth *= 1 + r
		if wealth > peak {
			peak = wealth
			peakDate = dates[i]
		}
		if dd := wealth/peak - 1; dd < maxDD {
			maxDD = dd
			m.DrawdownPeak = peakDate
			m.DrawdownTrough = dates[i]
		}
	}
	m.CumulativeReturn = p2((wealth - 1) * 100)
	m.MaxDrawdown = p2(maxDD * 100)
	if m.DrawdownPeak == "" && maxDD < 0 {
		m.DrawdownPeak = m.From
	}

	if len(rets) < MinRiskObservations {
		m.Notes = append(m.Notes, "fewer than 20 daily returns: volatility, beta and Sharpe are not computed")
		return m
	}
	ann := math.Pow(wealth, periodsPerYear/float64(len(rets))) - 1
	m.AnnualisedReturn = p2(ann * 100)
	if float64(len(rets)) < periodsPerYear {
		m.Notes = append(m.Notes, "less than one year of returns: the annualised figure extrapolates a short period")
	}
	vol := sampleStd(rets) * math.Sqrt(periodsPerYear)
	m.Volatility = p2(vol * 100)

	var rp, rb []float64
	for i, d := range dates {
		if b, ok := bench[d]; ok {
			rp = append(rp, rets[i])
			rb = append(rb, b)
		}
	}
	if len(rb) >= MinRiskObservations {
		mp, mb := mean(rp), mean(rb)
		var cov, vb, vp float64
		for i := range rb {
			cov += (rp[i] - mp) * (rb[i] - mb)
			vb += (rb[i] - mb) * (rb[i] - mb)
			vp += (rp[i] - mp) * (rp[i] - mp)
		}
		if vb > 0 {
			m.Beta = p2(cov / vb)
			if vp > 0 {
				m.Correlation = p2(cov / math.Sqrt(vb*vp))
			}
		}
		bw := 1.0
		for _, r := range rb {
			bw *= 1 + r
		}
		m.BenchmarkReturn = p2((bw - 1) * 100)
		m.BenchmarkVol = p2(sampleStd(rb) * math.Sqrt(periodsPerYear) * 100)
	} else {
		m.Notes = append(m.Notes, "benchmark history overlaps fewer than 20 return days: beta not computed")
	}
	if riskFreePct != nil && vol > 0 {
		m.Sharpe = p2((ann*100 - *riskFreePct) / (vol * 100))
	} else if riskFreePct == nil {
		m.Notes = append(m.Notes, "no stored CBSL risk-free rate: Sharpe not computed")
	}
	return m
}
