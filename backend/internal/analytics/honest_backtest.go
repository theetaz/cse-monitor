package analytics

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// DailyBar is one stored trading session of a stock.
type DailyBar struct {
	Date   string  `json:"date"`
	Open   float64 `json:"open,omitempty"` // 0 = not published
	High   float64 `json:"high,omitempty"`
	Low    float64 `json:"low,omitempty"`
	Close  float64 `json:"close"`
	Volume int64   `json:"volume"`
}

// Execution models for HonestBacktestRequest.Execution.
const (
	ExecNextClose = "next_close" // signal at close t, fill at the close of the next session
	ExecNextOpen  = "next_open"  // fill at the next session's open; its close when no open is stored
)

// HonestBacktestRequest configures a long-only daily-bar simulation with CSE
// costs and trading limits.
type HonestBacktestRequest struct {
	Symbol         string  `json:"symbol"`
	Strategy       string  `json:"strategy"` // sma_crossover | rsi_mean_reversion | buy_and_hold
	InitialCapital float64 `json:"initialCapital"`
	FastPeriod     int     `json:"fastPeriod"`
	SlowPeriod     int     `json:"slowPeriod"`
	RSIPeriod      int     `json:"rsiPeriod"`
	RSIBuy         float64 `json:"rsiBuy"`
	RSISell        float64 `json:"rsiSell"`
	Days           int     `json:"days"`
	// FeePct overrides the CSE fee schedule with a flat per-side percentage.
	FeePct *float64 `json:"feePct,omitempty"`
	// MaxADVPct caps the shares filled in one session at this percentage of the
	// average daily volume of the previous ADVWindow sessions (and never more
	// than that percentage of the session's own volume). Default 10.
	MaxADVPct float64 `json:"maxAdvPct"`
	ADVWindow int     `json:"advWindow"`
	// PriceBandPct is the daily price band around the previous close. A session
	// that closes at or beyond the upper band fills no buys; at or beyond the
	// lower band it fills no sells. 0 disables the check. Default 10.
	PriceBandPct *float64 `json:"priceBandPct,omitempty"`
	Execution    string   `json:"execution"`
}

// HonestTrade is one simulated fill (orders may fill over several sessions).
type HonestTrade struct {
	Date       string   `json:"date"`
	SignalDate string   `json:"signalDate"`
	Side       string   `json:"side"` // BUY | SELL
	Shares     int64    `json:"shares"`
	Price      float64  `json:"price"`
	PriceBasis string   `json:"priceBasis"` // close | open
	Gross      float64  `json:"gross"`
	Fees       float64  `json:"fees"`
	Partial    bool     `json:"partial"`
	Reason     string   `json:"reason"`
	PnLPct     *float64 `json:"pnlPct,omitempty"` // on the fill that closes a position, after fees
}

// HonestPoint is one session on the equity curve.
type HonestPoint struct {
	Date        string   `json:"date"`
	Close       float64  `json:"close"`
	Equity      float64  `json:"equity"`
	BuyHold     float64  `json:"buyHold"`
	ASPI        *float64 `json:"aspi"`
	DrawdownPct float64  `json:"drawdownPct"`
	Shares      int64    `json:"shares"`
}

// HonestStats summarises one equity curve.
type HonestStats struct {
	FinalEquity    float64  `json:"finalEquity"`
	TotalReturnPct float64  `json:"totalReturnPct"`
	CAGRPct        *float64 `json:"cagrPct"`
	MaxDrawdownPct float64  `json:"maxDrawdownPct"`
	VolatilityPct  *float64 `json:"volatilityPct"` // annualised, 252 sessions
	FeesLKR        float64  `json:"feesLkr"`
}

// HonestBacktestResult is the full simulation output.
type HonestBacktestResult struct {
	Symbol        string        `json:"symbol"`
	Strategy      string        `json:"strategy"`
	FromDate      string        `json:"fromDate"`
	ToDate        string        `json:"toDate"`
	Bars          int           `json:"bars"`
	Capital       float64       `json:"initialCapital"`
	StrategyStats HonestStats   `json:"strategyStats"`
	BuyHold       HonestStats   `json:"buyHoldStats"`
	ASPI          *HonestStats  `json:"aspiStats"`
	ASPIReason    string        `json:"aspiReason,omitempty"`
	ASPIFrom      string        `json:"aspiFrom,omitempty"` // date the ASPI line is rebased on
	Trades        []HonestTrade `json:"trades"`
	RoundTrips    int           `json:"roundTrips"`
	WinRatePct    *float64      `json:"winRatePct"`
	ExposurePct   float64       `json:"exposurePct"`
	// Sessions where a pending order could not fill, by cause.
	BlockedNoVolume  int                   `json:"blockedNoVolume"`
	BlockedPriceBand int                   `json:"blockedPriceBand"`
	PartialFills     int                   `json:"partialFills"`
	OpenFallbacks    int                   `json:"openFallbacks"`  // next_open fills that used the close
	UnfilledShares   int64                 `json:"unfilledShares"` // left on the final pending order
	Curve            []HonestPoint         `json:"curve"`
	Assumptions      []string              `json:"assumptions"`
	Params           HonestBacktestRequest `json:"params"`
}

func (r *HonestBacktestRequest) defaults() {
	if r.InitialCapital <= 0 {
		r.InitialCapital = 1_000_000
	}
	if r.Strategy == "" {
		r.Strategy = "sma_crossover"
	}
	if r.FastPeriod <= 1 {
		r.FastPeriod = 10
	}
	if r.SlowPeriod <= r.FastPeriod {
		r.SlowPeriod = 30
	}
	if r.RSIPeriod <= 1 {
		r.RSIPeriod = 14
	}
	if r.RSIBuy <= 0 || r.RSIBuy >= 100 {
		r.RSIBuy = 30
	}
	if r.RSISell <= r.RSIBuy || r.RSISell >= 100 {
		r.RSISell = 70
	}
	if r.MaxADVPct <= 0 || r.MaxADVPct > 100 {
		r.MaxADVPct = 10
	}
	if r.ADVWindow <= 0 || r.ADVWindow > 250 {
		r.ADVWindow = 20
	}
	if r.PriceBandPct == nil {
		v := 10.0
		r.PriceBandPct = &v
	} else if *r.PriceBandPct < 0 {
		v := 0.0
		r.PriceBandPct = &v
	}
	if r.FeePct != nil && *r.FeePct < 0 {
		v := 0.0
		r.FeePct = &v
	}
	if r.Execution != ExecNextOpen {
		r.Execution = ExecNextClose
	}
}

// signals returns the desired position (true = long) decided at each close.
func signals(bars []DailyBar, req HonestBacktestRequest) ([]bool, []string, error) {
	closes := make([]float64, len(bars))
	for i, b := range bars {
		closes[i] = b.Close
	}
	want := make([]bool, len(bars))
	why := make([]string, len(bars))
	long := false
	for i := range bars {
		switch req.Strategy {
		case "buy_and_hold":
			if !long {
				why[i] = "Buy and hold entry"
			}
			long = true
		case "rsi_mean_reversion":
			if i >= req.RSIPeriod {
				rsi := calcRSI(closes[:i+1], req.RSIPeriod)
				if !long && rsi <= req.RSIBuy {
					long, why[i] = true, fmt.Sprintf("RSI-%d %.1f ≤ %.0f", req.RSIPeriod, rsi, req.RSIBuy)
				} else if long && rsi >= req.RSISell {
					long, why[i] = false, fmt.Sprintf("RSI-%d %.1f ≥ %.0f", req.RSIPeriod, rsi, req.RSISell)
				}
			}
		case "sma_crossover":
			if i+1 >= req.SlowPeriod {
				fast := calcSMA(closes[:i+1], req.FastPeriod)
				slow := calcSMA(closes[:i+1], req.SlowPeriod)
				if !long && fast > slow {
					long, why[i] = true, fmt.Sprintf("SMA-%d above SMA-%d", req.FastPeriod, req.SlowPeriod)
				} else if long && fast < slow {
					long, why[i] = false, fmt.Sprintf("SMA-%d below SMA-%d", req.FastPeriod, req.SlowPeriod)
				}
			}
		default:
			return nil, nil, fmt.Errorf("unknown strategy %q", req.Strategy)
		}
		want[i] = long
	}
	return want, why, nil
}

// sim holds the running state of one simulated account.
type sim struct {
	req       HonestBacktestRequest
	cash      float64
	shares    int64
	costBasis float64 // incl. buy fees, of the shares held
	fees      float64
	trades    []HonestTrade
	wins      int
	trips     int
	noVol     int
	band      int
	partials  int
	fallbacks int
	exposed   int
	// pending > 0: keep buying with the available cash; < 0: shares still to sell.
	pending   int64
	pendingOn string
	reason    string
	target    bool
}

func (s *sim) feeOn(gross float64) float64 { return TradeFees(gross, s.req.FeePct) }

// affordable returns the most whole shares that cash buys at px including fees.
func (s *sim) affordable(px float64) int64 {
	if px <= 0 || s.cash <= 0 {
		return 0
	}
	rate := CSEFeePctRetail / 100
	if s.req.FeePct != nil {
		rate = *s.req.FeePct / 100
	}
	n := int64(math.Floor(s.cash / (px * (1 + rate))))
	for n > 0 && float64(n)*px+s.feeOn(float64(n)*px) > s.cash+1e-6 {
		n--
	}
	return n
}

// step executes pending orders on bar i (prev is the previous session's close).
func (s *sim) step(bars []DailyBar, i int, adv float64) {
	b := bars[i]
	if s.pending == 0 {
		return
	}
	if b.Volume <= 0 || b.Close <= 0 {
		s.noVol++
		return
	}
	px, basis := b.Close, "close"
	if s.req.Execution == ExecNextOpen {
		if b.Open > 0 {
			px, basis = b.Open, "open"
		} else {
			s.fallbacks++
		}
	}
	if band := *s.req.PriceBandPct; band > 0 && i > 0 && bars[i-1].Close > 0 {
		move := (b.Close/bars[i-1].Close - 1) * 100
		if (s.pending > 0 && move >= band-1e-9) || (s.pending < 0 && move <= -band+1e-9) {
			s.band++
			return
		}
	}
	capShares := int64(math.Floor(s.req.MaxADVPct / 100 * math.Min(adv, float64(b.Volume))))
	if adv <= 0 {
		capShares = int64(math.Floor(s.req.MaxADVPct / 100 * float64(b.Volume)))
	}
	if capShares <= 0 {
		s.noVol++
		return
	}
	if s.pending > 0 {
		want := s.affordable(px)
		if want <= 0 {
			s.pending = 0
			return
		}
		n := want
		partial := false
		if n > capShares {
			n, partial = capShares, true
		}
		gross := round2(float64(n) * px)
		fee := s.feeOn(gross)
		s.cash = round2(s.cash - gross - fee)
		s.shares += n
		s.costBasis += gross + fee
		s.fees += fee
		if partial {
			s.partials++
			s.pending = want - n
		} else {
			s.pending = 0
		}
		s.trades = append(s.trades, HonestTrade{Date: b.Date, SignalDate: s.pendingOn, Side: "BUY", Shares: n, Price: round2(px),
			PriceBasis: basis, Gross: gross, Fees: fee, Partial: partial, Reason: s.reason})
		return
	}
	n := -s.pending
	if n > s.shares {
		n = s.shares // never sell more than held: no shorting
	}
	partial := false
	if n > capShares {
		n, partial = capShares, true
	}
	gross := round2(float64(n) * px)
	fee := s.feeOn(gross)
	avgCost := s.costBasis / float64(s.shares)
	s.cash = round2(s.cash + gross - fee)
	s.costBasis -= avgCost * float64(n)
	s.shares -= n
	s.fees += fee
	t := HonestTrade{Date: b.Date, SignalDate: s.pendingOn, Side: "SELL", Shares: n, Price: round2(px), PriceBasis: basis,
		Gross: gross, Fees: fee, Partial: partial, Reason: s.reason}
	if partial {
		s.partials++
		s.pending = -(s.shares)
	} else {
		s.pending = 0
	}
	if s.shares == 0 {
		s.costBasis = 0
	}
	s.trades = append(s.trades, t)
}

// run simulates one strategy over bars.
func (s *sim) run(bars []DailyBar, want []bool, why []string) []float64 {
	equity := make([]float64, len(bars))
	advSum := 0.0
	var entryCost, exitProceeds float64
	for i := range bars {
		window := s.req.ADVWindow
		adv := 0.0
		if i > 0 {
			lo := i - window
			if lo < 0 {
				lo = 0
			}
			advSum = 0
			for j := lo; j < i; j++ {
				advSum += float64(bars[j].Volume)
			}
			adv = advSum / float64(i-lo)
		}
		before := len(s.trades)
		heldBefore := s.shares
		if i > 0 {
			s.step(bars, i, adv)
		}
		// Round-trip accounting: a position opened from flat and closed to flat.
		for _, t := range s.trades[before:] {
			if t.Side == "BUY" {
				entryCost += t.Gross + t.Fees
			} else {
				exitProceeds += t.Gross - t.Fees
			}
		}
		if heldBefore > 0 && s.shares == 0 && entryCost > 0 {
			pnl := round2((exitProceeds/entryCost - 1) * 100)
			s.trades[len(s.trades)-1].PnLPct = &pnl
			s.trips++
			if pnl > 0 {
				s.wins++
			}
			entryCost, exitProceeds = 0, 0
		}
		// The signal decided at this close becomes the order for the next session.
		if want[i] != s.target {
			s.target = want[i]
			s.pendingOn, s.reason = bars[i].Date, why[i]
			if s.target {
				s.pending = 1
			} else {
				s.pending = -s.shares
			}
		}
		if s.shares > 0 {
			s.exposed++
		}
		equity[i] = s.cash + float64(s.shares)*bars[i].Close
	}
	return equity
}

func curveStats(equity []float64, capital float64, fees float64, from, to string) HonestStats {
	st := HonestStats{FeesLKR: round2(fees)}
	if len(equity) == 0 {
		return st
	}
	final := equity[len(equity)-1]
	st.FinalEquity = math.Round(final)
	st.TotalReturnPct = round2((final/capital - 1) * 100)
	peak := equity[0]
	if capital > peak {
		peak = capital
	}
	for _, e := range equity {
		if e > peak {
			peak = e
		}
		if peak > 0 {
			if dd := (peak - e) / peak * 100; dd > st.MaxDrawdownPct {
				st.MaxDrawdownPct = dd
			}
		}
	}
	st.MaxDrawdownPct = round2(st.MaxDrawdownPct)
	if f, err1 := time.Parse("2006-01-02", from); err1 == nil {
		if t, err2 := time.Parse("2006-01-02", to); err2 == nil {
			years := t.Sub(f).Hours() / 24 / 365.25
			if years >= 0.5 && final > 0 {
				v := round2((math.Pow(final/capital, 1/years) - 1) * 100)
				st.CAGRPct = &v
			}
		}
	}
	if len(equity) >= 21 {
		var rets []float64
		for i := 1; i < len(equity); i++ {
			if equity[i-1] > 0 {
				rets = append(rets, equity[i]/equity[i-1]-1)
			}
		}
		if len(rets) >= 20 {
			m := 0.0
			for _, r := range rets {
				m += r
			}
			m /= float64(len(rets))
			v := 0.0
			for _, r := range rets {
				v += (r - m) * (r - m)
			}
			sd := math.Sqrt(v/float64(len(rets)-1)) * math.Sqrt(252) * 100
			sd = round2(sd)
			st.VolatilityPct = &sd
		}
	}
	return st
}

// RunHonestBacktest simulates a long-only strategy on chronological daily bars
// with CSE fees, a per-session liquidity cap, the daily price band and
// next-session execution, and compares it with buy and hold (same costs and
// limits) and the ASPI.
func RunHonestBacktest(bars []DailyBar, aspi []IndexClose, req HonestBacktestRequest) (*HonestBacktestResult, error) {
	req.defaults()
	if len(bars) < 20 {
		return nil, fmt.Errorf("need at least 20 stored daily bars, got %d", len(bars))
	}
	for i := 1; i < len(bars); i++ {
		if bars[i].Date <= bars[i-1].Date {
			return nil, errors.New("bars must be in ascending date order without duplicates")
		}
	}
	if req.Strategy == "sma_crossover" && len(bars) < req.SlowPeriod+2 {
		return nil, fmt.Errorf("need at least %d bars for SMA-%d", req.SlowPeriod+2, req.SlowPeriod)
	}
	want, why, err := signals(bars, req)
	if err != nil {
		return nil, err
	}
	strat := &sim{req: req, cash: req.InitialCapital}
	eq := strat.run(bars, want, why)

	bhReq := req
	bhReq.Strategy = "buy_and_hold"
	bhWant, bhWhy, _ := signals(bars, bhReq)
	bh := &sim{req: bhReq, cash: req.InitialCapital}
	bhEq := bh.run(bars, bhWant, bhWhy)

	from, to := bars[0].Date, bars[len(bars)-1].Date
	res := &HonestBacktestResult{
		Symbol: req.Symbol, Strategy: req.Strategy, FromDate: from, ToDate: to, Bars: len(bars), Capital: req.InitialCapital,
		StrategyStats: curveStats(eq, req.InitialCapital, strat.fees, from, to),
		BuyHold:       curveStats(bhEq, req.InitialCapital, bh.fees, from, to),
		Trades:        strat.trades, RoundTrips: strat.trips, BlockedNoVolume: strat.noVol, BlockedPriceBand: strat.band,
		PartialFills: strat.partials, OpenFallbacks: strat.fallbacks, Params: req,
	}
	if res.Trades == nil {
		res.Trades = []HonestTrade{}
	}
	if strat.pending > 0 {
		res.UnfilledShares = 0 // a buy that never started has no share count yet
		if strat.shares > 0 || len(strat.trades) > 0 {
			res.UnfilledShares = strat.pending
		}
	} else if strat.pending < 0 {
		res.UnfilledShares = -strat.pending
	}
	if strat.trips > 0 {
		w := round2(float64(strat.wins) / float64(strat.trips) * 100)
		res.WinRatePct = &w
	}
	res.ExposurePct = round2(float64(strat.exposed) / float64(len(bars)) * 100)

	// ASPI rebased to the capital on the first bar (the last index close on
	// or before it). When the stored index history starts a little later, it
	// is rebased on its first close instead and ASPIFrom says so.
	aspiVals := make([]*float64, len(bars))
	base := 0.0
	baseDate := ""
	j := 0
	last := 0.0
	for i, b := range bars {
		for j < len(aspi) && aspi[j].Date <= b.Date {
			if aspi[j].Close > 0 {
				last = aspi[j].Close
			}
			j++
		}
		if base == 0 && last > 0 {
			base, baseDate = last, b.Date
		}
		if base > 0 {
			v := math.Round(req.InitialCapital * last / base)
			aspiVals[i] = &v
		}
	}
	if base > 0 && daysBetween(from, baseDate) <= aspiMaxLagDays {
		var aspiEq []float64
		for _, v := range aspiVals {
			if v != nil {
				aspiEq = append(aspiEq, *v)
			}
		}
		st := curveStats(aspiEq, req.InitialCapital, 0, baseDate, to)
		res.ASPI = &st
		res.ASPIFrom = baseDate
	} else {
		for i := range aspiVals {
			aspiVals[i] = nil
		}
		res.ASPIReason = "no stored ASPI close within " + fmt.Sprint(aspiMaxLagDays) + " days of " + from
	}

	peak := req.InitialCapital
	res.Curve = make([]HonestPoint, len(bars))
	shares := int64(0)
	ti := 0
	for i, b := range bars {
		for ti < len(strat.trades) && strat.trades[ti].Date <= b.Date {
			if strat.trades[ti].Side == "BUY" {
				shares += strat.trades[ti].Shares
			} else {
				shares -= strat.trades[ti].Shares
			}
			ti++
		}
		if eq[i] > peak {
			peak = eq[i]
		}
		dd := 0.0
		if peak > 0 {
			dd = round2((eq[i] - peak) / peak * 100)
		}
		res.Curve[i] = HonestPoint{Date: b.Date, Close: round2(b.Close), Equity: math.Round(eq[i]), BuyHold: math.Round(bhEq[i]),
			ASPI: aspiVals[i], DrawdownPct: dd, Shares: shares}
	}
	res.Assumptions = honestAssumptions(req)
	return res, nil
}

// aspiMaxLagDays is how much later than the first bar the ASPI may start.
const aspiMaxLagDays = 14

func daysBetween(a, b string) int {
	ta, err1 := time.Parse("2006-01-02", a)
	tb, err2 := time.Parse("2006-01-02", b)
	if err1 != nil || err2 != nil {
		return math.MaxInt32
	}
	return int(tb.Sub(ta).Hours() / 24)
}

func honestAssumptions(req HonestBacktestRequest) []string {
	fee := "Fees: " + CSEFeeSource
	if req.FeePct != nil {
		fee = fmt.Sprintf("Fees: a flat %.4g%% of consideration per side (custom override of the CSE schedule).", *req.FeePct)
	}
	exec := "Execution: a signal computed on a session's close is filled in the next session that trades, at that session's close (CSE price history carries no opens for most days). There is no look-ahead."
	if req.Execution == ExecNextOpen {
		exec = "Execution: a signal computed on a session's close is filled at the next trading session's open where one is stored, otherwise at that session's close (counted as an open fallback)."
	}
	band := "Price band: disabled."
	if *req.PriceBandPct > 0 {
		band = fmt.Sprintf("Price band: a session that closed %.4g%% or more above the previous close is treated as locked for buyers, and %.4g%% or more below it as locked for sellers, so no fill happens that day. CSE Trading Rules (20 Feb 2025) reject orders priced beyond a configurable percentage of the last close and halt a security that crosses its trip percentage (Rule 15.2), but do not publish the percentages; %.4g%% is an assumption you can change.", *req.PriceBandPct, *req.PriceBandPct, *req.PriceBandPct)
	}
	return []string{
		"Data: stored daily closes and volumes of the stock (days with no trades are absent); no dividends or rights are reinvested, so both the strategy and buy-and-hold are price-only. The ASPI is a price index rebased to the starting capital, without costs.",
		exec,
		fee,
		fmt.Sprintf("Liquidity: at most %.4g%% of the average daily volume of the previous %d sessions, and of the session's own volume, fills per session; the rest carries over until the signal changes. Sessions with no volume fill nothing.", req.MaxADVPct, req.ADVWindow),
		band,
		"Positions: long only, whole shares (CSE trading lot of one share, Trading Rules 2.2), no shorting, no leverage, all available cash on each entry. Cash settles immediately (the CSE settles on T+3).",
		"Buy and hold uses the same costs, liquidity cap and price band, entering at the second session.",
		"This is a historical simulation, not a forecast or advice.",
	}
}
