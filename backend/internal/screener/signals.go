package screener

import "fmt"

// Signal is a descriptive, rule-based observation about price or activity. It
// states what happened in the data; it is not a trading signal or advice.
type Signal struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Tone   string `json:"tone"` // up | down | neutral
	// Params are the values in Label and Detail, so a client can rebuild both in
	// another language from Code. Label and Detail stay English.
	Params map[string]string `json:"params,omitempty"`
}

// Signal thresholds.
const (
	SurgeMultiple    = 3.0       // turnover ≥ 3× the 20-session median
	SurgeMinTurnover = 1_000_000 // and at least LKR 1M, so a tiny base does not trigger it
	VolumeSpikeZ     = 3.0
	RSIOverbought    = 70.0
	RSIOversold      = 30.0
	NearHighPosition = 98.0 // within 2% of the 52-week range top
	NearLowPosition  = 2.0
)

// SignalNote explains signals wherever they are shown.
const SignalNote = "Activity signals are rule-based descriptions of stored prices and today's trading " +
	"(heuristics), not buy or sell signals."

// SignalCatalog lists every signal code with its label.
var SignalCatalog = []struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Rule  string `json:"rule"`
}{
	{"turnover_surge", "Turnover surge", "turnover today ≥ 3× the median of the previous 20 sessions and ≥ LKR 1M"},
	{"volume_spike", "Volume spike", "last stored session's volume ≥ 3σ above the previous 20 sessions"},
	{"new_52w_high", "At 52-week high", "price at or above the stored 52-week high (top 2% of the range)"},
	{"new_52w_low", "At 52-week low", "price at or below the stored 52-week low (bottom 2% of the range)"},
	{"golden_cross", "Golden cross", "SMA-50 crossed above SMA-200 within the last 20 sessions"},
	{"death_cross", "Death cross", "SMA-50 crossed below SMA-200 within the last 20 sessions"},
	{"bollinger_upper", "Above upper Bollinger", "close above the upper band (20, 2σ)"},
	{"bollinger_lower", "Below lower Bollinger", "close below the lower band (20, 2σ)"},
	{"rsi_overbought", "RSI ≥ 70", "RSI-14 at or above 70"},
	{"rsi_oversold", "RSI ≤ 30", "RSI-14 at or below 30"},
	{"crossing", "Crossing today", "negotiated (crossing) trades reported today"},
}

// ComputeSignals derives the row's activity signals.
func ComputeSignals(r *Row) []Signal {
	var out []Signal
	add := func(code, label, detail, tone string, params ...string) {
		sg := Signal{Code: code, Label: label, Detail: detail, Tone: tone}
		if len(params) > 1 {
			sg.Params = map[string]string{}
			for i := 0; i+1 < len(params); i += 2 {
				sg.Params[params[i]] = params[i+1]
			}
		}
		out = append(out, sg)
	}
	if r.TurnoverSurge != nil && *r.TurnoverSurge >= SurgeMultiple && r.Turnover >= SurgeMinTurnover {
		add("turnover_surge", fmt.Sprintf("T/O %.1f×", *r.TurnoverSurge),
			fmt.Sprintf("turnover LKR %.1fM is %.1f× the 20-session median", r.Turnover/1e6, *r.TurnoverSurge), "neutral",
			"x", fmt.Sprintf("%.1f", *r.TurnoverSurge), "turnoverM", fmt.Sprintf("%.1f", r.Turnover/1e6))
	}
	if r.VolumeZ != nil && *r.VolumeZ >= VolumeSpikeZ {
		add("volume_spike", fmt.Sprintf("Vol %.1fσ", *r.VolumeZ),
			fmt.Sprintf("last stored session's volume was %.1f standard deviations above the 20-session mean", *r.VolumeZ), "neutral",
			"z", fmt.Sprintf("%.1f", *r.VolumeZ))
	}
	if r.High52W != nil && r.Low52W != nil && r.Price > 0 && *r.High52W > *r.Low52W {
		p := (r.Price - *r.Low52W) / (*r.High52W - *r.Low52W) * 100
		if p >= NearHighPosition {
			add("new_52w_high", "52W high", fmt.Sprintf("price %.2f vs 52-week high %.2f", r.Price, *r.High52W), "up",
				"price", fmt.Sprintf("%.2f", r.Price), "level", fmt.Sprintf("%.2f", *r.High52W))
		} else if p <= NearLowPosition {
			add("new_52w_low", "52W low", fmt.Sprintf("price %.2f vs 52-week low %.2f", r.Price, *r.Low52W), "down",
				"price", fmt.Sprintf("%.2f", r.Price), "level", fmt.Sprintf("%.2f", *r.Low52W))
		}
	}
	switch r.CrossState {
	case "golden_cross":
		add("golden_cross", "Golden cross", "SMA-50 crossed above SMA-200 on "+r.CrossDate, "up", "date", r.CrossDate)
	case "death_cross":
		add("death_cross", "Death cross", "SMA-50 crossed below SMA-200 on "+r.CrossDate, "down", "date", r.CrossDate)
	}
	if r.BollingerPctB != nil {
		if *r.BollingerPctB > 100 {
			add("bollinger_upper", "Above upper BB", fmt.Sprintf("%%B %.0f", *r.BollingerPctB), "up", "b", fmt.Sprintf("%.0f", *r.BollingerPctB))
		} else if *r.BollingerPctB < 0 {
			add("bollinger_lower", "Below lower BB", fmt.Sprintf("%%B %.0f", *r.BollingerPctB), "down", "b", fmt.Sprintf("%.0f", *r.BollingerPctB))
		}
	}
	if r.RSI14 != nil {
		if *r.RSI14 >= RSIOverbought {
			add("rsi_overbought", fmt.Sprintf("RSI %.0f", *r.RSI14), "RSI-14 at or above 70", "down", "v", fmt.Sprintf("%.0f", *r.RSI14))
		} else if *r.RSI14 <= RSIOversold {
			add("rsi_oversold", fmt.Sprintf("RSI %.0f", *r.RSI14), "RSI-14 at or below 30", "up", "v", fmt.Sprintf("%.0f", *r.RSI14))
		}
	}
	if r.CrossingVolume > 0 {
		add("crossing", "Crossing", fmt.Sprintf("%d shares crossed today", r.CrossingVolume), "neutral", "shares", fmt.Sprintf("%d", r.CrossingVolume))
	}
	return out
}

// HasSignal reports whether a row carries any of the given signal codes.
func HasSignal(r *Row, codes ...string) bool {
	for _, s := range r.Signals {
		for _, c := range codes {
			if s.Code == c {
				return true
			}
		}
	}
	return false
}
