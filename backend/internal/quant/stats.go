// Package quant holds the portfolio analytics of roadmap item 4.2: Monte
// Carlo value distributions, long-only optimisation with per-stock and
// liquidity caps, stress tests, custom index baskets and dollar-cost
// averaging. It is pure: callers pass stored closes and holdings in, so the
// API, TUI and MCP server can share it. Every result carries the sample it
// was computed from and the assumptions behind it; none of it is advice.
package quant

import (
	"math"
	"sort"
)

// TradingDaysPerYear is the fallback number of CSE sessions in a year when
// the caller does not pass one measured from stored ASPI history.
const TradingDaysPerYear = 242

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// sampleStd is the n-1 standard deviation.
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

// percentile returns the p-th percentile (0..100) of sorted xs by linear
// interpolation between closest ranks.
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return math.NaN()
	}
	if n == 1 {
		return sorted[0]
	}
	pos := p / 100 * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo < 0 {
		lo = 0
	}
	if hi >= n {
		hi = n - 1
	}
	frac := pos - float64(lo)
	return sorted[lo] + (sorted[hi]-sorted[lo])*frac
}

func sortedCopy(xs []float64) []float64 {
	out := append([]float64(nil), xs...)
	sort.Float64s(out)
	return out
}

func round(v float64, places int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func r2(v float64) float64 { return round(v, 2) }
func r4(v float64) float64 { return round(v, 4) }

func ptr(v float64) *float64 { return &v }

// covariance returns the sample covariance matrix of the columns of rets
// (rets[t][i] is asset i's return on day t).
func covariance(rets [][]float64, n int) [][]float64 {
	T := len(rets)
	mu := make([]float64, n)
	for _, row := range rets {
		for i := 0; i < n; i++ {
			mu[i] += row[i]
		}
	}
	for i := range mu {
		mu[i] /= float64(T)
	}
	cov := make([][]float64, n)
	for i := range cov {
		cov[i] = make([]float64, n)
	}
	if T < 2 {
		return cov
	}
	for _, row := range rets {
		for i := 0; i < n; i++ {
			di := row[i] - mu[i]
			for j := i; j < n; j++ {
				cov[i][j] += di * (row[j] - mu[j])
			}
		}
	}
	for i := 0; i < n; i++ {
		for j := i; j < n; j++ {
			cov[i][j] /= float64(T - 1)
			cov[j][i] = cov[i][j]
		}
	}
	return cov
}

// ledoitWolf shrinks the sample covariance toward a scaled identity
// (Ledoit and Wolf, 2004, "A well-conditioned estimator for large-dimensional
// covariance matrices"). It returns the shrunk matrix and the intensity in
// [0, 1]. Sample covariances of a few dozen CSE stocks over a year are noisy
// and close to singular; shrinkage keeps the optimiser from exploiting noise.
func ledoitWolf(rets [][]float64, n int) ([][]float64, float64) {
	T := len(rets)
	S := covariance(rets, n)
	if T < 2 || n == 0 {
		return S, 0
	}
	mu := make([]float64, n)
	for _, row := range rets {
		for i := 0; i < n; i++ {
			mu[i] += row[i]
		}
	}
	for i := range mu {
		mu[i] /= float64(T)
	}
	// Use the biased (1/T) sample covariance inside the formula, as in the paper.
	Sb := make([][]float64, n)
	for i := range Sb {
		Sb[i] = make([]float64, n)
		for j := range Sb[i] {
			Sb[i][j] = S[i][j] * float64(T-1) / float64(T)
		}
	}
	m := 0.0
	for i := 0; i < n; i++ {
		m += Sb[i][i]
	}
	m /= float64(n)
	d2 := 0.0
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			v := Sb[i][j]
			if i == j {
				v -= m
			}
			d2 += v * v
		}
	}
	d2 /= float64(n)
	b2 := 0.0
	for _, row := range rets {
		s := 0.0
		for i := 0; i < n; i++ {
			xi := row[i] - mu[i]
			for j := 0; j < n; j++ {
				v := xi*(row[j]-mu[j]) - Sb[i][j]
				s += v * v
			}
		}
		b2 += s / float64(n)
	}
	b2 /= float64(T) * float64(T)
	if b2 > d2 {
		b2 = d2
	}
	delta := 0.0
	if d2 > 0 {
		delta = b2 / d2
	}
	out := make([][]float64, n)
	for i := range out {
		out[i] = make([]float64, n)
		for j := range out[i] {
			target := 0.0
			if i == j {
				target = m
			}
			// Scale back to the unbiased estimator so variances match the sample's.
			out[i][j] = (delta*target + (1-delta)*Sb[i][j]) * float64(T) / float64(T-1)
		}
	}
	return out, delta
}

// cholesky returns the lower-triangular L with A = L L^T, adding a small
// ridge when A is not numerically positive definite.
func cholesky(a [][]float64) [][]float64 {
	n := len(a)
	ridge := 0.0
	for attempt := 0; attempt < 8; attempt++ {
		L := make([][]float64, n)
		for i := range L {
			L[i] = make([]float64, n)
		}
		ok := true
		for i := 0; i < n && ok; i++ {
			for j := 0; j <= i; j++ {
				s := a[i][j]
				if i == j {
					s += ridge
				}
				for k := 0; k < j; k++ {
					s -= L[i][k] * L[j][k]
				}
				if i == j {
					if s <= 0 {
						ok = false
						break
					}
					L[i][i] = math.Sqrt(s)
				} else {
					L[i][j] = s / L[j][j]
				}
			}
		}
		if ok {
			return L
		}
		tr := 0.0
		for i := 0; i < n; i++ {
			tr += a[i][i]
		}
		if ridge == 0 {
			ridge = 1e-10 + 1e-6*tr/float64(max(n, 1))
		} else {
			ridge *= 10
		}
	}
	// Fall back to the diagonal.
	L := make([][]float64, n)
	for i := range L {
		L[i] = make([]float64, n)
		L[i][i] = math.Sqrt(math.Max(a[i][i], 0))
	}
	return L
}

func quadForm(w []float64, cov [][]float64) float64 {
	s := 0.0
	for i := range w {
		if w[i] == 0 {
			continue
		}
		for j := range w {
			s += w[i] * cov[i][j] * w[j]
		}
	}
	return s
}

func matVec(cov [][]float64, w []float64) []float64 {
	out := make([]float64, len(w))
	for i := range cov {
		s := 0.0
		for j := range w {
			s += cov[i][j] * w[j]
		}
		out[i] = s
	}
	return out
}

func dot(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
