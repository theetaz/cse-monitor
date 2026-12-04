package analytics

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/prabhavalabs/cse-monitor/backend/internal/cse"
)

// ComputeTechnicals derives RSI-14, SMA-20/50, MACD, ATR-14%, multi-period returns,
// and a 90D sparkline directly from daily CSE chart points.
func ComputeTechnicals(points []cse.ChartPoint, todayTurnover float64) *cse.TechnicalSummary {
	if len(points) < 2 {
		return nil
	}

	closes := make([]float64, len(points))
	for i, p := range points {
		closes[i] = p.Price
	}
	last := closes[len(closes)-1]

	rsi := calcRSI(closes, 14)
	rsiLabel := "Neutral"
	if rsi >= 70 {
		rsiLabel = "Overbought"
	} else if rsi <= 30 {
		rsiLabel = "Oversold"
	}

	sma20 := calcSMA(closes, 20)
	sma50 := calcSMA(closes, 50)
	sma50Diff := 0.0
	if sma50 > 0 {
		sma50Diff = ((last - sma50) / sma50) * 100
	}

	macd, signal, hist := calcMACD(closes)
	macdBias := "Neutral"
	if macd > signal {
		macdBias = "Bullish"
	} else if macd < signal {
		macdBias = "Bearish"
	}

	atrPct := calcATRPct(points, 14)

	ret1W := calcReturn(closes, 5)
	ret1M := calcReturn(closes, 21)
	ret3M := calcReturn(closes, 63)
	ret1Y := calcReturn(closes, len(closes)-1)

	// Median daily turnover approximation from recent 30 bars.
	medTurn := calcMedianTurnover(points, 30)
	volRatio := 0.0
	if medTurn > 0 && todayTurnover > 0 {
		volRatio = todayTurnover / medTurn
	}

	// Build a compact 30-point sparkline representing the last ~90 trading days.
	spark := buildSparkline(closes, 90, 30)

	return &cse.TechnicalSummary{
		RSI14:          round2(rsi),
		RSILabel:       rsiLabel,
		SMA20:          round2(sma20),
		SMA50:          round2(sma50),
		SMA50DiffPct:   round2(sma50Diff),
		MACD:           round2(macd),
		MACDSignal:     round2(signal),
		MACDHist:       round2(hist),
		MACDBias:       macdBias,
		ATR14Pct:       round2(atrPct),
		Return1W:       round2(ret1W),
		Return1M:       round2(ret1M),
		Return3M:       round2(ret3M),
		Return1Y:       round2(ret1Y),
		VolumeRatio:    round2(volRatio),
		TurnoverMedian: math.Round(medTurn),
		Sparkline90D:   spark,
	}
}

// DetectAndCorrelateEvents identifies the biggest price inflection points in a chart series
// and overlays matching CSE official announcements and Sri Lankan news within a +/- 4 day window.
func DetectAndCorrelateEvents(points []cse.ChartPoint, announcements []cse.Announcement, news []cse.NewsItem) []cse.CorrelatedEvent {
	if len(points) < 3 {
		return nil
	}

	type candidate struct {
		idx     int
		movePct float64
		absMove float64
	}

	var cands []candidate
	for i := 1; i < len(points); i++ {
		prev := points[i-1].Price
		curr := points[i].Price
		if prev <= 0 || points[i].Date == "" {
			continue
		}
		pct := ((curr - prev) / prev) * 100
		if math.Abs(pct) >= 2.2 {
			cands = append(cands, candidate{idx: i, movePct: pct, absMove: math.Abs(pct)})
		}
	}

	// Sort by largest absolute move and pick up to 8 well-spaced moves.
	minSpacing := max(2, min(5, len(points)/10))
	sort.Slice(cands, func(i, j int) bool { return cands[i].absMove > cands[j].absMove })
	selectedIdx := make([]candidate, 0, 8)
	for _, c := range cands {
		tooClose := false
		for _, s := range selectedIdx {
			if absInt(c.idx-s.idx) < minSpacing {
				tooClose = true
				break
			}
		}
		if !tooClose {
			selectedIdx = append(selectedIdx, c)
		}
		if len(selectedIdx) >= 8 {
			break
		}
	}

	usedDates := make(map[string]bool)
	var events []cse.CorrelatedEvent

	for _, c := range selectedIdx {
		pt := points[c.idx]
		usedDates[pt.Date] = true
		matchedAnnc := matchAnnouncements(pt.Date, announcements, 4)
		matchedNews := matchNews(pt.Date, news, 4)

		kind := "spike"
		if c.movePct < 0 {
			kind = "drop"
		}

		headline, explanation := synthesizeMoveExplanation(pt, c.movePct, matchedAnnc, matchedNews)
		events = append(events, cse.CorrelatedEvent{
			ID:            fmt.Sprintf("move-%s", pt.Date),
			DateISO:       pt.Date,
			Timestamp:     pt.Timestamp,
			Price:         pt.Price,
			MovePct:       round2(c.movePct),
			Kind:          kind,
			Headline:      headline,
			Explanation:   explanation,
			Announcements: matchedAnnc,
			News:          matchedNews,
		})
	}

	// Also pin major corporate events (dividends / rights / results) that occurred within chart span.
	firstDate := points[0].Date
	lastDate := points[len(points)-1].Date
	dateIndex := make(map[string]cse.ChartPoint, len(points))
	for _, pt := range points {
		dateIndex[pt.Date] = pt
	}

	for _, a := range announcements {
		if a.DateISO == "" || a.DateISO < firstDate || a.DateISO > lastDate || usedDates[a.DateISO] {
			continue
		}
		catUpper := strings.ToUpper(a.Category)
		if !strings.Contains(catUpper, "DIVIDEND") && !strings.Contains(catUpper, "RIGHTS") && !strings.Contains(catUpper, "SUBDIVISION") && !strings.Contains(catUpper, "ACQUISITION") {
			continue
		}
		pt, ok := nearestChartPoint(a.DateISO, points)
		if !ok {
			continue
		}
		usedDates[pt.Date] = true
		kind := "filing"
		if strings.Contains(catUpper, "DIVIDEND") {
			kind = "dividend"
		}
		events = append(events, cse.CorrelatedEvent{
			ID:            fmt.Sprintf("annc-%d", a.ID),
			DateISO:       pt.Date,
			Timestamp:     pt.Timestamp,
			Price:         pt.Price,
			MovePct:       0,
			Kind:          kind,
			Headline:      a.Category,
			Explanation:   fmt.Sprintf("Official CSE disclosure filed on %s (%s).", a.Date, a.Category),
			Announcements: []cse.Announcement{a},
		})
		if len(events) >= 12 {
			break
		}
	}

	// Sort chronologically.
	sort.Slice(events, func(i, j int) bool { return events[i].DateISO < events[j].DateISO })
	return events
}

func synthesizeMoveExplanation(pt cse.ChartPoint, movePct float64, annc []cse.Announcement, news []cse.NewsItem) (string, string) {
	dir := "rallied"
	if movePct < 0 {
		dir = "pulled back"
	}
	headline := fmt.Sprintf("Price %s %+.2f%% to LKR %.2f", dir, movePct, pt.Price)

	var parts []string
	if len(annc) > 0 {
		cats := make([]string, 0, min(2, len(annc)))
		for i := 0; i < len(annc) && i < 2; i++ {
			cats = append(cats, fmt.Sprintf("%s (%s)", annc[i].Category, annc[i].Date))
		}
		parts = append(parts, "Matched CSE disclosures near this window: "+strings.Join(cats, "; ")+".")
	}
	if len(news) > 0 {
		headline = news[0].Title
		parts = append(parts, fmt.Sprintf("Related press coverage (%s): \"%s\".", news[0].Source, news[0].Title))
	}
	if len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("Notable %+.2f%% session swing with no company-specific CSE disclosure or news article within ±4 days — likely driven by broader ASPI/sector flow or block liquidity.", movePct))
	}
	return headline, strings.Join(parts, " ")
}

func matchAnnouncements(targetISO string, items []cse.Announcement, windowDays int) []cse.Announcement {
	t0, err := time.Parse("2006-01-02", targetISO)
	if err != nil {
		return nil
	}
	var out []cse.Announcement
	for _, a := range items {
		t1, err := time.Parse("2006-01-02", a.DateISO)
		if err != nil {
			continue
		}
		diff := int(math.Abs(t1.Sub(t0).Hours() / 24))
		if diff <= windowDays {
			out = append(out, a)
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func matchNews(targetISO string, items []cse.NewsItem, windowDays int) []cse.NewsItem {
	t0, err := time.Parse("2006-01-02", targetISO)
	if err != nil {
		return nil
	}
	var out []cse.NewsItem
	for _, n := range items {
		t1, err := time.Parse("2006-01-02", n.DateISO)
		if err != nil {
			continue
		}
		diff := int(math.Abs(t1.Sub(t0).Hours() / 24))
		if diff <= windowDays {
			out = append(out, n)
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func nearestChartPoint(dateISO string, points []cse.ChartPoint) (cse.ChartPoint, bool) {
	t0, err := time.Parse("2006-01-02", dateISO)
	if err != nil {
		return cse.ChartPoint{}, false
	}
	bestIdx := -1
	bestDiff := 9999.0
	for i, pt := range points {
		t1, err := time.Parse("2006-01-02", pt.Date)
		if err != nil {
			continue
		}
		diff := math.Abs(t1.Sub(t0).Hours() / 24)
		if diff < bestDiff {
			bestDiff = diff
			bestIdx = i
		}
	}
	if bestIdx == -1 || bestDiff > 5 {
		return cse.ChartPoint{}, false
	}
	return points[bestIdx], true
}

func calcSMA(values []float64, period int) float64 {
	if len(values) == 0 {
		return 0
	}
	if len(values) < period {
		period = len(values)
	}
	sum := 0.0
	for i := len(values) - period; i < len(values); i++ {
		sum += values[i]
	}
	return sum / float64(period)
}

func calcEMA(values []float64, period int) []float64 {
	if len(values) == 0 {
		return nil
	}
	out := make([]float64, len(values))
	k := 2.0 / float64(period+1)
	out[0] = values[0]
	for i := 1; i < len(values); i++ {
		out[i] = values[i]*k + out[i-1]*(1-k)
	}
	return out
}

func calcRSI(closes []float64, period int) float64 {
	if len(closes) <= period {
		return 50
	}
	var gains, losses float64
	for i := 1; i <= period; i++ {
		d := closes[i] - closes[i-1]
		if d > 0 {
			gains += d
		} else {
			losses -= d
		}
	}
	avgGain := gains / float64(period)
	avgLoss := losses / float64(period)
	for i := period + 1; i < len(closes); i++ {
		d := closes[i] - closes[i-1]
		g, l := 0.0, 0.0
		if d > 0 {
			g = d
		} else {
			l = -d
		}
		avgGain = (avgGain*float64(period-1) + g) / float64(period)
		avgLoss = (avgLoss*float64(period-1) + l) / float64(period)
	}
	if avgLoss == 0 {
		return 100
	}
	rs := avgGain / avgLoss
	return 100 - (100 / (1 + rs))
}

func calcMACD(closes []float64) (macd, signal, hist float64) {
	if len(closes) < 26 {
		return 0, 0, 0
	}
	ema12 := calcEMA(closes, 12)
	ema26 := calcEMA(closes, 26)
	macdSeries := make([]float64, len(closes))
	for i := range closes {
		macdSeries[i] = ema12[i] - ema26[i]
	}
	sigSeries := calcEMA(macdSeries, 9)
	last := len(closes) - 1
	return macdSeries[last], sigSeries[last], macdSeries[last] - sigSeries[last]
}

func calcATRPct(points []cse.ChartPoint, period int) float64 {
	if len(points) < 2 {
		return 0
	}
	start := max(1, len(points)-period)
	sumTR := 0.0
	count := 0
	for i := start; i < len(points); i++ {
		hi := points[i].High
		lo := points[i].Low
		if hi == 0 {
			hi = points[i].Price
		}
		if lo == 0 {
			lo = points[i].Price
		}
		prev := points[i-1].Price
		tr := math.Max(hi-lo, math.Max(math.Abs(hi-prev), math.Abs(lo-prev)))
		sumTR += tr
		count++
	}
	last := points[len(points)-1].Price
	if count == 0 || last <= 0 {
		return 0
	}
	return ((sumTR / float64(count)) / last) * 100
}

func calcReturn(closes []float64, lookback int) float64 {
	if len(closes) < 2 {
		return 0
	}
	idx := len(closes) - 1 - lookback
	if idx < 0 {
		idx = 0
	}
	base := closes[idx]
	if base <= 0 {
		return 0
	}
	return ((closes[len(closes)-1] - base) / base) * 100
}

func calcMedianTurnover(points []cse.ChartPoint, lookback int) float64 {
	start := max(0, len(points)-lookback)
	vals := make([]float64, 0, len(points)-start)
	for i := start; i < len(points); i++ {
		if points[i].Volume > 0 && points[i].Price > 0 {
			vals = append(vals, float64(points[i].Volume)*points[i].Price)
		}
	}
	if len(vals) == 0 {
		return 0
	}
	sort.Float64s(vals)
	mid := len(vals) / 2
	if len(vals)%2 == 0 {
		return (vals[mid-1] + vals[mid]) / 2
	}
	return vals[mid]
}

func buildSparkline(closes []float64, window int, maxPts int) []float64 {
	start := max(0, len(closes)-window)
	slice := closes[start:]
	if len(slice) <= maxPts {
		out := make([]float64, len(slice))
		copy(out, slice)
		return out
	}
	out := make([]float64, 0, maxPts)
	step := float64(len(slice)) / float64(maxPts)
	for i := 0; i < maxPts-1; i++ {
		out = append(out, round2(slice[int(float64(i)*step)]))
	}
	out = append(out, round2(slice[len(slice)-1]))
	return out
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
