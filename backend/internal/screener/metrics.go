package screener

// Direction says which way a metric is "better" for Smart Sort ranking. It is a
// heuristic convention (cheaper multiples, higher yield and returns), not advice.
type Direction string

const (
	HigherBetter Direction = "higher"
	LowerBetter  Direction = "lower"
	Neutral      Direction = "neutral" // not offered in Smart Sort
)

// Metric describes one numeric screener column.
type Metric struct {
	Key      string    `json:"key"`
	Label    string    `json:"label"`
	Unit     string    `json:"unit,omitempty"` // "%", "x", "LKR", ""
	Group    string    `json:"group"`          // market | technical | fundamental | dividend | liquidity | ownership
	Better   Direction `json:"better"`
	Help     string    `json:"help,omitempty"`
	get      func(*Row) *float64
	positive bool // Smart Sort ignores values <= 0 (multiples)
}

// Value returns the metric for a row (nil when unavailable).
func (m Metric) Value(r *Row) *float64 { return m.get(r) }

func f(v float64) *float64 { return &v }

func i2f(v int64) *float64 { x := float64(v); return &x }

func pos(v float64) *float64 {
	if v <= 0 {
		return nil
	}
	return &v
}

// Metrics is the catalog of numeric columns usable in range filters, sorting and Smart Sort.
var Metrics = []Metric{
	{Key: "price", Label: "Price", Unit: "LKR", Group: "market", Better: Neutral, get: func(r *Row) *float64 { return pos(r.Price) }},
	{Key: "pct", Label: "Change today", Unit: "%", Group: "market", Better: HigherBetter, get: func(r *Row) *float64 { return f(r.Pct) }},
	{Key: "marketCap", Label: "Market cap", Unit: "LKR", Group: "market", Better: HigherBetter, get: func(r *Row) *float64 { return pos(r.MarketCap) }},
	{Key: "turnover", Label: "Turnover today", Unit: "LKR", Group: "liquidity", Better: HigherBetter, get: func(r *Row) *float64 { return f(r.Turnover) }},
	{Key: "volume", Label: "Volume today", Group: "liquidity", Better: HigherBetter, get: func(r *Row) *float64 { return i2f(r.Volume) }},
	{Key: "trades", Label: "Trades today", Group: "liquidity", Better: HigherBetter, get: func(r *Row) *float64 { return i2f(r.Trades) }},
	{Key: "crossingValue", Label: "Crossing value today", Unit: "LKR", Group: "liquidity", Better: Neutral,
		get: func(r *Row) *float64 {
			if r.CrossingVolume <= 0 {
				return nil
			}
			return f(r.CrossingValue)
		}},
	{Key: "turnoverMedian20", Label: "Median turnover (20D)", Unit: "LKR", Group: "liquidity", Better: HigherBetter,
		Help: "Median of close × volume over the previous 20 stored sessions.", get: func(r *Row) *float64 { return r.TurnoverMedian20 }},
	{Key: "turnoverSurge", Label: "Turnover vs 20D median", Unit: "x", Group: "liquidity", Better: HigherBetter,
		Help: "Today's turnover ÷ median turnover of the previous 20 sessions.", get: func(r *Row) *float64 { return r.TurnoverSurge }},
	{Key: "volumeZ", Label: "Volume z-score", Group: "liquidity", Better: Neutral,
		Help: "Last stored session's volume against the previous 20 sessions, in standard deviations.", get: func(r *Row) *float64 { return r.VolumeZ }},
	{Key: "vwap", Label: "VWAP (today)", Unit: "LKR", Group: "liquidity", Better: Neutral,
		Help: "Today's turnover ÷ volume.", get: func(r *Row) *float64 { return r.VWAP }},
	{Key: "vwap20GapPct", Label: "Price vs 20D VWAP", Unit: "%", Group: "technical", Better: Neutral, get: func(r *Row) *float64 { return r.VWAP20GapPct }},

	{Key: "rsi14", Label: "RSI-14", Group: "technical", Better: Neutral, get: func(r *Row) *float64 { return r.RSI14 }},
	{Key: "return1W", Label: "1W return", Unit: "%", Group: "technical", Better: HigherBetter, get: func(r *Row) *float64 { return r.Return1W }},
	{Key: "return1M", Label: "1M return", Unit: "%", Group: "technical", Better: HigherBetter, get: func(r *Row) *float64 { return r.Return1M }},
	{Key: "return3M", Label: "3M return", Unit: "%", Group: "technical", Better: HigherBetter, get: func(r *Row) *float64 { return r.Return3M }},
	{Key: "return6M", Label: "6M return", Unit: "%", Group: "technical", Better: HigherBetter, get: func(r *Row) *float64 { return r.Return6M }},
	{Key: "return1Y", Label: "1Y return", Unit: "%", Group: "technical", Better: HigherBetter, get: func(r *Row) *float64 { return r.Return1Y }},
	{Key: "sma50GapPct", Label: "Price vs SMA-50", Unit: "%", Group: "technical", Better: Neutral, get: func(r *Row) *float64 { return r.SMA50GapPct }},
	{Key: "sma200GapPct", Label: "Price vs SMA-200", Unit: "%", Group: "technical", Better: Neutral, get: func(r *Row) *float64 { return r.SMA200GapPct }},
	{Key: "atr14Pct", Label: "ATR-14 % of price", Unit: "%", Group: "technical", Better: LowerBetter, get: func(r *Row) *float64 { return r.ATR14Pct }},
	{Key: "beta1y", Label: "Beta vs ASPI (1Y)", Group: "technical", Better: LowerBetter, get: func(r *Row) *float64 { return r.Beta1Y }},
	{Key: "macdHist", Label: "MACD histogram", Group: "technical", Better: HigherBetter, get: func(r *Row) *float64 { return r.MACDHist }},
	{Key: "bollingerPctB", Label: "Bollinger %B", Unit: "%", Group: "technical", Better: Neutral,
		Help: "0 = lower band, 100 = upper band (20 sessions, 2σ).", get: func(r *Row) *float64 { return r.BollingerPctB }},
	{Key: "pos52w", Label: "52-week position", Unit: "%", Group: "technical", Better: Neutral,
		Help: "0 = at the 52-week low, 100 = at the high.", get: func(r *Row) *float64 { return r.Pos52W }},

	{Key: "epsTtm", Label: "EPS (TTM)", Unit: "LKR", Group: "fundamental", Better: HigherBetter, get: func(r *Row) *float64 { return r.EPSTTM }},
	{Key: "epsYoyPct", Label: "EPS YoY", Unit: "%", Group: "fundamental", Better: HigherBetter, get: func(r *Row) *float64 { return r.EPSYoY }},
	{Key: "navps", Label: "NAV per share", Unit: "LKR", Group: "fundamental", Better: HigherBetter, get: func(r *Row) *float64 { return r.NAVPS }},
	{Key: "navYoyPct", Label: "NAV YoY", Unit: "%", Group: "fundamental", Better: HigherBetter, get: func(r *Row) *float64 { return r.NAVYoY }},
	{Key: "pe", Label: "P/E (TTM)", Unit: "x", Group: "fundamental", Better: LowerBetter, positive: true, get: func(r *Row) *float64 { return r.PE }},
	{Key: "pb", Label: "P/B", Unit: "x", Group: "fundamental", Better: LowerBetter, positive: true, get: func(r *Row) *float64 { return r.PB }},
	{Key: "roe", Label: "ROE", Unit: "%", Group: "fundamental", Better: HigherBetter, get: func(r *Row) *float64 { return r.ROE }},
	{Key: "peVsSector", Label: "P/E vs sector median", Unit: "%", Group: "fundamental", Better: LowerBetter,
		Help: "Premium (+) or discount (−) to the official-sector median P/E.", get: func(r *Row) *float64 { return verdictRel(r.PEVerdict) }},
	{Key: "pbVsSector", Label: "P/B vs sector median", Unit: "%", Group: "fundamental", Better: LowerBetter,
		Help: "Premium (+) or discount (−) to the official-sector median P/B.", get: func(r *Row) *float64 { return verdictRel(r.PBVerdict) }},

	{Key: "dividendYield", Label: "Dividend yield (TTM)", Unit: "%", Group: "dividend", Better: HigherBetter, get: func(r *Row) *float64 { return r.DividendYield }},
	{Key: "dpsTtm", Label: "DPS (TTM)", Unit: "LKR", Group: "dividend", Better: HigherBetter, get: func(r *Row) *float64 { return r.DPSTTM }},

	{Key: "foreignPct", Label: "Foreign holding", Unit: "%", Group: "ownership", Better: HigherBetter,
		Help: "CSE daily report (foreign shares over listed shares) when recent, else a lower-bound estimate from the top-20 table.",
		get:  func(r *Row) *float64 { return r.ForeignPct }},
	{Key: "netForeign1dLkr", Label: "Net foreign flow 1D", Unit: "LKR", Group: "ownership", Better: HigherBetter,
		Help: "Change in foreign shares on the latest CSE daily report, valued at the close.", get: func(r *Row) *float64 { return r.NetForeign1DLKR }},
	{Key: "netForeign5dLkr", Label: "Net foreign flow 5D", Unit: "LKR", Group: "ownership", Better: HigherBetter,
		Help: "Change in foreign shares over the latest 5 CSE daily reports, valued at each day's close.", get: func(r *Row) *float64 { return r.NetForeign5DLKR }},
	{Key: "netForeign20dLkr", Label: "Net foreign flow 20D", Unit: "LKR", Group: "ownership", Better: HigherBetter,
		Help: "Change in foreign shares over the latest 20 CSE daily reports, valued at each day's close.", get: func(r *Row) *float64 { return r.NetForeign20DLKR }},
	{Key: "netForeign20dPct", Label: "Net foreign flow 20D (% of shares)", Unit: "%", Group: "ownership", Better: HigherBetter,
		Help: "Net foreign shares over the latest 20 CSE daily reports as a percentage of listed shares.", get: func(r *Row) *float64 { return r.NetForeign20DPct }},
	{Key: "floatPct", Label: "Free float (proxy)", Unit: "%", Group: "ownership", Better: HigherBetter, get: func(r *Row) *float64 { return r.FloatPct }},
}

var metricIndex = func() map[string]int {
	m := make(map[string]int, len(Metrics))
	for i, x := range Metrics {
		m[x.Key] = i
	}
	return m
}()

// MetricByKey looks up a metric in the catalog.
func MetricByKey(key string) (Metric, bool) {
	i, ok := metricIndex[key]
	if !ok {
		return Metric{}, false
	}
	return Metrics[i], true
}

func verdictRel(v *Verdict) *float64 {
	if v == nil {
		return nil
	}
	return f(v.RelPct)
}
