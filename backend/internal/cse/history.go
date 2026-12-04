package cse

import (
	"context"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Index chart IDs used by POST /api/chartData. Sector indices use their
// allSectors sectorId as the chart ID.
const (
	ChartIDASPI = 1
	ChartIDSL20 = 40
)

// IndexChartPoint is one raw point of POST /api/chartData.
type IndexChartPoint struct {
	Timestamp int64   // epoch ms
	Value     float64 // index value
	PctChange float64 // percent change versus the previous official close
	HasPct    bool
}

// IndexChart fetches raw index chart points. period follows PeriodCode ("1D".."1Y");
// CSE serves at most one year of daily points and ignores fromDate/toDate.
func (c *Client) IndexChart(ctx context.Context, chartID int64, period string) ([]IndexChartPoint, error) {
	form := url.Values{"chartId": {strconv.FormatInt(chartID, 10)}, "period": {PeriodCode(period)}}
	var raw []struct {
		D  int64    `json:"d"`
		V  *float64 `json:"v"`
		PC *float64 `json:"pc"`
	}
	if err := c.postForm(ctx, "chartData", form, &raw); err != nil {
		return nil, err
	}
	out := make([]IndexChartPoint, 0, len(raw))
	for _, r := range raw {
		if r.V == nil || r.D <= 0 || *r.V <= 0 {
			continue
		}
		p := IndexChartPoint{Timestamp: r.D, Value: *r.V}
		if r.PC != nil {
			p.PctChange, p.HasPct = *r.PC, true
		}
		out = append(out, p)
	}
	return out, nil
}

// IndexDailyClose is a daily closing value reconstructed from CSE index data.
type IndexDailyClose struct {
	Date   string  `json:"date"` // YYYY-MM-DD (Asia/Colombo)
	Close  float64 `json:"close"`
	Source string  `json:"source"`
}

// Sources for stored index closes, in increasing order of trust.
const (
	IndexSourceChart        = "cse_chart"         // point value of a date-stamped series
	IndexSourceChartDerived = "cse_chart_derived" // next point's value / (1 + pc/100)
	IndexSourceEOD          = "cse_eod"           // allSectors / aspiData after the close
)

// DailyIndexCloses turns a one-year chartData series into daily closes.
//
// CSE's chart points are not uniformly closing values. Observed on 2026-12-05:
// the ASPI series carries intraday snapshots stamped 08:16 for most days, and
// sector series are stamped 14:29/14:30, before the closing auction. Their "pc"
// field, however, is the change versus the previous official close, so the
// official close of day i equals v[i+1] / (1 + pc[i+1]/100) (this reproduces the
// published previous closes exactly). Series stamped at one fixed time of day
// (S&P SL20, 09:30) instead carry the close in v while their pc is unrelated.
//
// The latest day of a derived series has no successor and is omitted; the
// after-close EOD snapshot provides it. Dates after lastCompleted (YYYY-MM-DD)
// are dropped so an in-progress session is never stored as a close.
func DailyIndexCloses(points []IndexChartPoint, lastCompleted string) []IndexDailyClose {
	if len(points) == 0 {
		return nil
	}
	pts := append([]IndexChartPoint(nil), points...)
	sort.Slice(pts, func(i, j int) bool { return pts[i].Timestamp < pts[j].Timestamp })

	// One point per Colombo date (keep the latest).
	type dayPt struct {
		date, clock string
		p           IndexChartPoint
	}
	var days []dayPt
	for _, p := range pts {
		t := time.UnixMilli(p.Timestamp).In(colomboLoc)
		dp := dayPt{date: t.Format("2006-01-02"), clock: t.Format("15:04"), p: p}
		if n := len(days); n > 0 && days[n-1].date == dp.date {
			days[n-1] = dp
			continue
		}
		days = append(days, dp)
	}

	fixedClock := true
	for _, d := range days[1:] {
		if d.clock != days[0].clock {
			fixedClock = false
			break
		}
	}
	if len(days) < 2 {
		fixedClock = true
	}

	out := make([]IndexDailyClose, 0, len(days))
	for i, d := range days {
		if lastCompleted != "" && d.date > lastCompleted {
			continue
		}
		if fixedClock {
			out = append(out, IndexDailyClose{Date: d.date, Close: round2(d.p.Value), Source: IndexSourceChart})
			continue
		}
		if i+1 >= len(days) || !days[i+1].p.HasPct || days[i+1].p.PctChange <= -100 {
			continue
		}
		closeV := days[i+1].p.Value / (1 + days[i+1].p.PctChange/100)
		if closeV <= 0 || math.IsNaN(closeV) || math.IsInf(closeV, 0) {
			continue
		}
		out = append(out, IndexDailyClose{Date: d.date, Close: round2(closeV), Source: IndexSourceChartDerived})
	}
	return out
}

// IndexEOD is an end-of-day index reading from allSectors.
type IndexEOD struct {
	Code      string  `json:"code"` // ASPI, SL20 or the sector symbol (BNK, CG, ...)
	ChartID   int64   `json:"chartId"`
	Name      string  `json:"name"`
	Kind      string  `json:"kind"` // "broad" | "sector"
	Date      string  `json:"date"` // session date (Asia/Colombo), from transactionTime
	Close     float64 `json:"close"`
	PrevClose float64 `json:"prevClose"`
	Change    float64 `json:"change"`
	Pct       float64 `json:"pct"`
	Turnover  float64 `json:"turnover"`
	Volume    int64   `json:"volume"`
	Trades    float64 `json:"trades"`
}

// IndexCode normalises allSectors symbols to the codes used in storage.
func IndexCode(sectorID int64, symbol string) string {
	switch {
	case sectorID == ChartIDASPI || strings.EqualFold(symbol, "ASI"):
		return "ASPI"
	case sectorID == ChartIDSL20 || strings.EqualFold(symbol, "S&P SL20"):
		return "SL20"
	}
	return strings.ToUpper(strings.TrimSpace(symbol))
}

// IndexSnapshot fetches allSectors including the ASPI and S&P SL20 rows (which
// AllSectors filters by name only) as end-of-day readings.
func (c *Client) IndexSnapshot(ctx context.Context) ([]IndexEOD, error) {
	var raw []rawSectorRow
	if err := c.postForm(ctx, "allSectors", nil, &raw); err != nil {
		return nil, err
	}
	return parseIndexSnapshot(raw), nil
}

type rawSectorRow struct {
	SectorID            int64   `json:"sectorId"`
	Symbol              string  `json:"symbol"`
	Name                string  `json:"name"`
	IndexValue          float64 `json:"indexValue"`
	Change              float64 `json:"change"`
	Percentage          float64 `json:"percentage"`
	SectorPreviousClose float64 `json:"sectorPreviousClose"`
	SectorTurnoverToday float64 `json:"sectorTurnoverToday"`
	SectorVolumeToday   int64   `json:"sectorVolumeToday"`
	SectorTradeToday    float64 `json:"sectorTradeToday"`
	TransactionTime     int64   `json:"transactionTime"`
}

func parseIndexSnapshot(raw []rawSectorRow) []IndexEOD {
	out := make([]IndexEOD, 0, len(raw))
	for _, r := range raw {
		if r.IndexValue <= 0 || r.SectorID <= 0 || r.TransactionTime <= 0 {
			continue
		}
		kind := "sector"
		if r.SectorID == ChartIDASPI || r.SectorID == ChartIDSL20 {
			kind = "broad"
		}
		out = append(out, IndexEOD{
			Code:      IndexCode(r.SectorID, r.Symbol),
			ChartID:   r.SectorID,
			Name:      strings.TrimSpace(r.Name),
			Kind:      kind,
			Date:      msToColomboISO(r.TransactionTime),
			Close:     r.IndexValue,
			PrevClose: r.SectorPreviousClose,
			Change:    r.Change,
			Pct:       r.Percentage,
			Turnover:  r.SectorTurnoverToday,
			Volume:    r.SectorVolumeToday,
			Trades:    r.SectorTradeToday,
		})
	}
	return out
}

// TradedOn reports whether a quote's last trade happened on the given Colombo
// date (YYYY-MM-DD). Quotes for securities that did not trade carry a stale
// price and must not be written as a candle for that date.
func TradedOn(q StockQuote, date string) bool {
	return q.LastTradedTime > 0 && q.Volume > 0 && msToColomboISO(q.LastTradedTime) == date
}

// ColomboDate formats an epoch-ms timestamp as an Asia/Colombo date.
func ColomboDate(ms int64) string { return msToColomboISO(ms) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// NewClientWithBaseURL returns a client for an alternative API base URL (tests,
// proxies). The URL must end with a slash, like "https://www.cse.lk/api/".
func NewClientWithBaseURL(base string) *Client {
	c := NewClient()
	c.baseURL = base
	return c
}
