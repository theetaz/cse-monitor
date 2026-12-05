package intel

import (
	"math"
	"sort"
	"strconv"
)

// SentimentNote is shown with the gauge wherever it appears.
const SentimentNote = "Heuristic market-mood reading built from CSE price, breadth, turnover and foreign-flow data. " +
	"Each component is scored 0-100 and the gauge is their simple average. It describes recent market behaviour; " +
	"it is not a forecast, a signal or investment advice."

// Sentiment bands.
const (
	BandExtremeFear  = "Extreme fear"
	BandFear         = "Fear"
	BandNeutral      = "Neutral"
	BandGreed        = "Greed"
	BandExtremeGreed = "Extreme greed"
)

// SentimentBand names the band a 0-100 score falls in.
func SentimentBand(score float64) string {
	switch {
	case score < 25:
		return BandExtremeFear
	case score < 45:
		return BandFear
	case score <= 55:
		return BandNeutral
	case score <= 75:
		return BandGreed
	default:
		return BandExtremeGreed
	}
}

// SentimentComponent is one input of the gauge with its raw value and how it
// was scored.
type SentimentComponent struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Score      *float64 `json:"score"` // 0 (fear) to 100 (greed); nil when unavailable
	Value      *float64 `json:"value"`
	ValueLabel string   `json:"valueLabel"`
	Basis      string   `json:"basis"`
	AsOf       string   `json:"asOf,omitempty"`
	Reason     string   `json:"reason,omitempty"` // why the component is unavailable
}

// SentimentGauge is the composite reading.
type SentimentGauge struct {
	Score      *float64             `json:"score"`
	Band       string               `json:"band,omitempty"`
	AsOf       string               `json:"asOf,omitempty"`
	Components []SentimentComponent `json:"components"`
	Available  int                  `json:"componentsAvailable"`
	History    []SeriesPoint        `json:"history"`
	Heuristic  bool                 `json:"heuristic"`
	Note       string               `json:"note"`
}

// ForeignFlowDay is one session of foreign equity purchases and sales.
type ForeignFlowDay struct {
	Date      string
	Purchases float64
	Sales     float64
}

// SentimentInputs are ascending daily series.
type SentimentInputs struct {
	ASPI     []SeriesPoint    // ASPI closes
	Breadth  []BreadthDay     // from ComputeBreadth
	Turnover []SeriesPoint    // market equity turnover per session (LKR)
	Foreign  []ForeignFlowDay // CSE daily market statistics
}

// minComponents is the fewest available components for a composite score.
const minComponents = 3

// ComputeSentiment builds the gauge for the last ASPI session and a history
// of the composite over the last historyDays sessions.
func ComputeSentiment(in SentimentInputs, historyDays int) SentimentGauge {
	g := SentimentGauge{Heuristic: true, Note: SentimentNote, History: []SeriesPoint{}}
	n := len(in.ASPI)
	if n == 0 {
		g.Components = sentimentComponents(in, -1, nil)
		return g
	}
	pre := precomputeSentiment(in)
	start := n - historyDays
	if start < 0 {
		start = 0
	}
	for i := start; i < n; i++ {
		comps := sentimentComponents(in, i, pre)
		if s, k := composite(comps); s != nil && k >= minComponents {
			g.History = append(g.History, SeriesPoint{Date: in.ASPI[i].Date, Value: *s})
		}
	}
	g.Components = sentimentComponents(in, n-1, pre)
	g.AsOf = in.ASPI[n-1].Date
	s, k := composite(g.Components)
	g.Available = k
	if s != nil && k >= minComponents {
		g.Score = s
		g.Band = SentimentBand(*s)
	}
	return g
}

func composite(comps []SentimentComponent) (*float64, int) {
	sum, k := 0.0, 0
	for _, c := range comps {
		if c.Score != nil {
			sum += *c.Score
			k++
		}
	}
	if k == 0 {
		return nil, 0
	}
	v := round1(sum / float64(k))
	return &v, k
}

type sentimentPre struct {
	closes   []float64
	momentum []float64 // ASPI / SMA50 - 1, NaN before 50 closes
	vol      []float64 // 20-session realised volatility, NaN before 21 closes
	breadth  map[string]int
	turnover map[string]float64
}

func precomputeSentiment(in SentimentInputs) *sentimentPre {
	p := &sentimentPre{breadth: map[string]int{}, turnover: map[string]float64{}}
	p.closes = Values(in.ASPI)
	n := len(p.closes)
	p.momentum = make([]float64, n)
	p.vol = make([]float64, n)
	sum := 0.0
	for i := range p.closes {
		sum += p.closes[i]
		if i >= 50 {
			sum -= p.closes[i-50]
		}
		p.momentum[i] = math.NaN()
		if i >= 49 {
			p.momentum[i] = p.closes[i]/(sum/50) - 1
		}
		p.vol[i] = math.NaN()
		if v := RealisedVolPct(p.closes[:i+1], 20); v != nil {
			p.vol[i] = *v
		}
	}
	for i, b := range in.Breadth {
		p.breadth[b.Date] = i
	}
	for _, t := range in.Turnover {
		p.turnover[t.Date] = t.Value
	}
	return p
}

// window returns non-NaN values of s in (i-span, i].
func window(s []float64, i, span int) []float64 {
	var out []float64
	for j := i - span + 1; j <= i; j++ {
		if j >= 0 && !math.IsNaN(s[j]) {
			out = append(out, s[j])
		}
	}
	return out
}

func sentimentComponents(in SentimentInputs, i int, p *sentimentPre) []SentimentComponent {
	mom := SentimentComponent{ID: "momentum", Label: "Price momentum",
		ValueLabel: "ASPI vs its 50-session average (%)",
		Basis:      "Percentile of today's ASPI distance from its 50-session average within the last year: far above = greed."}
	vol := SentimentComponent{ID: "volatility", Label: "Volatility",
		ValueLabel: "ASPI 20-session realised volatility (% a.y.)",
		Basis:      "Inverted percentile of ASPI 20-session realised volatility within the last year: calm = greed, turbulent = fear."}
	br := SentimentComponent{ID: "breadth", Label: "Breadth",
		ValueLabel: "% of active stocks above their 50-session average",
		Basis:      "Share of stocks that traded in the last 20 sessions whose close is above their 50-bar average."}
	ad := SentimentComponent{ID: "advance_decline", Label: "Advance / decline",
		ValueLabel: "Advancers as % of advancers + decliners, last 10 sessions",
		Basis:      "Advancing stocks as a share of advancing plus declining stocks over the last 10 sessions."}
	upv := SentimentComponent{ID: "up_turnover", Label: "Turnover on up days",
		ValueLabel: "% of 10-session turnover traded on days ASPI rose",
		Basis:      "Share of market turnover over the last 10 sessions that traded on days the ASPI closed higher."}
	ff := SentimentComponent{ID: "foreign_flow", Label: "Foreign flow",
		ValueLabel: "Net foreign buying as % of foreign turnover, last 5 sessions",
		Basis:      "50 + 50 × (foreign purchases − foreign sales) ÷ (purchases + sales) over up to 5 sessions, from CSE daily market statistics."}
	hl := SentimentComponent{ID: "highs_lows", Label: "52-week highs vs lows",
		ValueLabel: "New highs as % of new highs + new lows, last 5 sessions",
		Basis:      "Stocks making new 52-week highs as a share of new highs plus new lows over the last 5 sessions."}
	all := func() []SentimentComponent {
		return []SentimentComponent{mom, vol, br, ad, upv, ff, hl}
	}
	if i < 0 || p == nil {
		for _, c := range []*SentimentComponent{&mom, &vol, &br, &ad, &upv, &ff, &hl} {
			c.Reason = "No ASPI history stored yet."
		}
		return all()
	}
	date := in.ASPI[i].Date

	if !math.IsNaN(p.momentum[i]) {
		v := round2(p.momentum[i] * 100)
		mom.Value, mom.AsOf = &v, date
		mom.Score = PercentileRank(window(p.momentum, i, Sessions1Y), p.momentum[i])
	}
	if mom.Score == nil {
		mom.Reason = "Needs at least 70 sessions of ASPI closes."
	}
	if !math.IsNaN(p.vol[i]) {
		v := p.vol[i]
		vol.Value, vol.AsOf = &v, date
		if r := PercentileRank(window(p.vol, i, Sessions1Y), v); r != nil {
			s := round1(100 - *r)
			vol.Score = &s
		}
	}
	if vol.Score == nil {
		vol.Reason = "Needs at least 40 sessions of ASPI closes."
	}

	// Breadth-based components use breadth days up to this date.
	bi := -1
	if j, ok := p.breadth[date]; ok {
		bi = j
	} else {
		bi = sort.Search(len(in.Breadth), func(k int) bool { return in.Breadth[k].Date > date }) - 1
	}
	if bi >= 0 {
		b := in.Breadth[bi]
		if pct := PctOf(b.AboveSMA50, b.SMA50N); pct != nil {
			br.Value, br.Score, br.AsOf = pct, pct, b.Date
		}
		adv, dec := 0, 0
		highs, lows := 0, 0
		hlKnown := false
		for k := bi; k >= 0 && k > bi-10; k-- {
			adv += in.Breadth[k].Advancers
			dec += in.Breadth[k].Decliners
			if k > bi-5 && in.Breadth[k].NewHighs != nil {
				hlKnown = true
				highs += *in.Breadth[k].NewHighs
				lows += *in.Breadth[k].NewLows
			}
		}
		if adv+dec > 0 {
			v := round1(100 * float64(adv) / float64(adv+dec))
			ad.Value, ad.Score, ad.AsOf = &v, &v, b.Date
		}
		if hlKnown && highs+lows > 0 {
			v := round1(100 * float64(highs) / float64(highs+lows))
			hl.Value, hl.Score, hl.AsOf = &v, &v, b.Date
		} else if hlKnown {
			hl.Reason = "No stock made a new 52-week high or low in the last 5 sessions."
		}
	}
	if br.Score == nil {
		br.Reason = "Breadth history has not been computed from stored candles yet."
	}
	if ad.Score == nil {
		ad.Reason = "Breadth history has not been computed from stored candles yet."
	}
	if hl.Score == nil && hl.Reason == "" {
		hl.Reason = "Needs a full year of stored candles before the session."
	}

	upT, allT := 0.0, 0.0
	counted := 0
	for k := i; k >= 1 && counted < 10; k-- {
		t, ok := p.turnover[in.ASPI[k].Date]
		if !ok || t <= 0 {
			continue
		}
		counted++
		allT += t
		if p.closes[k] > p.closes[k-1] {
			upT += t
		}
	}
	if counted >= 5 && allT > 0 {
		v := round1(100 * upT / allT)
		upv.Value, upv.Score, upv.AsOf = &v, &v, date
	} else {
		upv.Reason = "Needs turnover for at least 5 of the last 10 sessions."
	}

	fp, fs := 0.0, 0.0
	nf := 0
	last := ""
	for k := len(in.Foreign) - 1; k >= 0 && nf < 5; k-- {
		f := in.Foreign[k]
		if f.Date > date {
			continue
		}
		if last == "" {
			last = f.Date
		}
		fp += f.Purchases
		fs += f.Sales
		nf++
	}
	if nf > 0 && fp+fs > 0 {
		ratio := (fp - fs) / (fp + fs)
		v := round1(100 * ratio)
		s := round1(50 + 50*ratio)
		ff.Value, ff.Score, ff.AsOf = &v, &s, last
		if nf < 5 {
			ff.Basis += " Only " + strconv.Itoa(nf) + " session(s) stored so far."
		}
	} else {
		ff.Reason = "No CSE daily market statistics stored for this period."
	}
	return all()
}
