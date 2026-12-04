package analytics

import (
	"fmt"
	"math"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// BacktestRequest configures a strategy run on historical CSE bars.
type BacktestRequest struct {
	Symbol         string  `json:"symbol"`
	Strategy       string  `json:"strategy"`       // "sma_crossover" | "rsi_mean_reversion" | "buy_and_hold"
	InitialCapital float64 `json:"initialCapital"` // LKR
	FeePct         float64 `json:"feePct"`         // default 1.12 (CSE statutory brokerage+SEC+CDS)
	FastPeriod     int     `json:"fastPeriod"`
	SlowPeriod     int     `json:"slowPeriod"`
	// Days is the lookback in calendar days (default 365); bars are daily.
	Days int `json:"days,omitempty"`
}

// BacktestPoint tracks strategy vs buy-and-hold equity over time.
type BacktestPoint struct {
	Date      string  `json:"date"`
	Price     float64 `json:"price"`
	Equity    float64 `json:"equity"`
	Benchmark float64 `json:"benchmark"`
}

// BacktestTrade records a simulated buy or sell execution.
type BacktestTrade struct {
	Date   string  `json:"date"`
	Side   string  `json:"side"` // "BUY" | "SELL"
	Price  float64 `json:"price"`
	Shares float64 `json:"shares"`
	Value  float64 `json:"value"`
	Reason string  `json:"reason"`
	PnLPct float64 `json:"pnlPct,omitempty"`
}

// BacktestResult summarizes backtest performance and full curve.
type BacktestResult struct {
	Symbol             string          `json:"symbol"`
	Strategy           string          `json:"strategy"`
	BarsTested         int             `json:"barsTested"`
	InitialCapital     float64         `json:"initialCapital"`
	FinalEquity        float64         `json:"finalEquity"`
	TotalReturnPct     float64         `json:"totalReturnPct"`
	BenchmarkReturnPct float64         `json:"benchmarkReturnPct"`
	MaxDrawdownPct     float64         `json:"maxDrawdownPct"`
	WinRatePct         float64         `json:"winRatePct"`
	TradeCount         int             `json:"tradeCount"`
	FeePct             float64         `json:"feePct"`
	EquityCurve        []BacktestPoint `json:"equityCurve"`
	Trades             []BacktestTrade `json:"trades"`
	// DataSource, FromDate and ToDate describe the daily bars tested.
	DataSource string `json:"dataSource,omitempty"`
	FromDate   string `json:"fromDate,omitempty"`
	ToDate     string `json:"toDate,omitempty"`
}

// RunBacktest simulates a trading strategy on chronological CSE daily chart points.
func RunBacktest(points []cse.ChartPoint, req BacktestRequest) (*BacktestResult, error) {
	if len(points) < 20 {
		return nil, fmt.Errorf("need at least 20 daily bars for backtesting, got %d", len(points))
	}
	if req.InitialCapital <= 0 {
		req.InitialCapital = 1_000_000
	}
	if req.FeePct < 0 {
		req.FeePct = 0
	}
	if req.Strategy == "" {
		req.Strategy = "sma_crossover"
	}
	if req.FastPeriod <= 1 {
		req.FastPeriod = 10
	}
	if req.SlowPeriod <= req.FastPeriod {
		req.SlowPeriod = 30
	}

	feeRate := req.FeePct / 100.0
	closes := make([]float64, len(points))
	for i, p := range points {
		closes[i] = p.Price
	}

	cash := req.InitialCapital
	shares := 0.0
	entryPrice := 0.0
	peakEquity := req.InitialCapital
	maxDD := 0.0
	wins := 0
	closedTrades := 0

	firstPrice := points[0].Price
	if firstPrice <= 0 {
		firstPrice = 1
	}

	curve := make([]BacktestPoint, 0, len(points))
	var trades []BacktestTrade

	buy := func(i int, reason string) {
		if shares > 0 || cash <= 0 || points[i].Price <= 0 {
			return
		}
		netCash := cash * (1 - feeRate)
		shares = netCash / points[i].Price
		entryPrice = points[i].Price
		val := cash
		cash = 0
		trades = append(trades, BacktestTrade{
			Date:   points[i].Date,
			Side:   "BUY",
			Price:  round2(points[i].Price),
			Shares: math.Round(shares),
			Value:  math.Round(val),
			Reason: reason,
		})
	}

	sell := func(i int, reason string) {
		if shares <= 0 || points[i].Price <= 0 {
			return
		}
		gross := shares * points[i].Price
		cash = gross * (1 - feeRate)
		pnlPct := ((points[i].Price - entryPrice) / entryPrice) * 100
		if pnlPct > 0 {
			wins++
		}
		closedTrades++
		trades = append(trades, BacktestTrade{
			Date:   points[i].Date,
			Side:   "SELL",
			Price:  round2(points[i].Price),
			Shares: math.Round(shares),
			Value:  math.Round(cash),
			Reason: reason,
			PnLPct: round2(pnlPct),
		})
		shares = 0
		entryPrice = 0
	}

	for i := range points {
		price := points[i].Price
		switch req.Strategy {
		case "buy_and_hold":
			if i == 0 {
				buy(i, "Initial Buy & Hold entry")
			}
		case "rsi_mean_reversion":
			if i >= 15 {
				rsi := calcRSI(closes[:i+1], 14)
				if rsi <= 33 && shares == 0 {
					buy(i, fmt.Sprintf("RSI-14 oversold (%.1f)", rsi))
				} else if rsi >= 67 && shares > 0 {
					sell(i, fmt.Sprintf("RSI-14 overbought (%.1f)", rsi))
				}
			}
		default: // sma_crossover
			if i >= req.SlowPeriod {
				fast := calcSMA(closes[:i+1], req.FastPeriod)
				slow := calcSMA(closes[:i+1], req.SlowPeriod)
				if fast > slow && shares == 0 {
					buy(i, fmt.Sprintf("SMA-%d crossed above SMA-%d", req.FastPeriod, req.SlowPeriod))
				} else if fast < slow && shares > 0 {
					sell(i, fmt.Sprintf("SMA-%d crossed below SMA-%d", req.FastPeriod, req.SlowPeriod))
				}
			}
		}

		equity := cash + shares*price
		if equity > peakEquity {
			peakEquity = equity
		}
		dd := 0.0
		if peakEquity > 0 {
			dd = ((peakEquity - equity) / peakEquity) * 100
		}
		if dd > maxDD {
			maxDD = dd
		}

		bench := req.InitialCapital * (price / firstPrice)
		curve = append(curve, BacktestPoint{
			Date:      points[i].Date,
			Price:     round2(price),
			Equity:    math.Round(equity),
			Benchmark: math.Round(bench),
		})
	}

	finalEquity := cash + shares*points[len(points)-1].Price
	totalRet := ((finalEquity - req.InitialCapital) / req.InitialCapital) * 100
	benchRet := ((points[len(points)-1].Price - firstPrice) / firstPrice) * 100
	winRate := 0.0
	if closedTrades > 0 {
		winRate = (float64(wins) / float64(closedTrades)) * 100
	} else if finalEquity > req.InitialCapital && len(trades) > 0 {
		winRate = 100
	}

	return &BacktestResult{
		Symbol:             req.Symbol,
		Strategy:           req.Strategy,
		BarsTested:         len(points),
		InitialCapital:     req.InitialCapital,
		FinalEquity:        math.Round(finalEquity),
		TotalReturnPct:     round2(totalRet),
		BenchmarkReturnPct: round2(benchRet),
		MaxDrawdownPct:     round2(maxDD),
		WinRatePct:         round2(winRate),
		TradeCount:         len(trades),
		FeePct:             req.FeePct,
		EquityCurve:        curve,
		Trades:             trades,
	}, nil
}
