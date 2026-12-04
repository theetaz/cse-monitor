package cse

import (
	"context"
	"math"
	"strconv"
	"strings"
)

// Crossings (negotiated block trades) on the CSE.
//
// The tradeSummary endpoint reports two pairs of counters per security:
//
//	sharevolume / tradevolume           on-board (order book) volume and trades
//	crossingVolume / crossingTradeVol   total volume and trades INCLUDING crossings
//
// The "crossing" fields are therefore not the crossing volume itself: for
// a security with no crossings they equal the on-board figures. Verified on
// 2026-12-04 against the detailedTrades endpoint, whose per-price quantities
// sum to crossingVolume (287 of 288 securities), and whose extra value is
// exactly the crossing quantity times the negotiated price (PKME 179,396
// shares at 182.00, SAMP 136,000 shares at 148.00).

// CrossingQuantity returns the crossing-only component of an upstream
// "including crossings" counter. Negative differences (upstream glitches)
// clamp to zero.
func CrossingQuantity(totalInclCrossings, onBoard int64) int64 {
	if d := totalInclCrossings - onBoard; d > 0 {
		return d
	}
	return 0
}

// DetailedTrade is one price level of a security's trading day from the CSE
// detailedTrades endpoint (quantities include crossings).
type DetailedTrade struct {
	Symbol string  `json:"symbol"`
	Price  float64 `json:"price"`
	Qty    int64   `json:"qty"`
	Trades int64   `json:"trades"`
}

// DetailedTrades fetches the per-price trade breakdown for every traded security.
func (c *Client) DetailedTrades(ctx context.Context) ([]DetailedTrade, error) {
	var raw struct {
		ReqDetailTrades []DetailedTrade `json:"reqDetailTrades"`
	}
	if err := c.postForm(ctx, "detailedTrades", nil, &raw); err != nil {
		return nil, err
	}
	return raw.ReqDetailTrades, nil
}

// ApplyCrossingValues fills CrossingValue/CrossingValueSource on quotes that
// have crossings. When detail is available the value is the gross traded
// value from detailedTrades minus on-board turnover, which isolates the
// crossing value exactly; otherwise it falls back to quantity times last
// price, flagged as an estimate.
func ApplyCrossingValues(quotes []StockQuote, detail []DetailedTrade) {
	gross := make(map[string]float64, len(detail))
	for _, d := range detail {
		gross[strings.ToUpper(d.Symbol)] += d.Price * float64(d.Qty)
	}
	for i := range quotes {
		q := &quotes[i]
		if q.CrossingVolume <= 0 {
			q.CrossingValue = 0
			q.CrossingValueSource = ""
			continue
		}
		if g, ok := gross[strings.ToUpper(q.Symbol)]; ok {
			v := g - q.Turnover
			// Accept only when the implied crossing price is plausible
			// (within 50% of the last traded price).
			implied := v / float64(q.CrossingVolume)
			if v > 0 && q.Price > 0 && math.Abs(implied-q.Price)/q.Price <= 0.5 {
				q.CrossingValue = math.Round(v*100) / 100
				q.CrossingValueSource = "detailedTrades"
				continue
			}
		}
		q.CrossingValue = math.Round(float64(q.CrossingVolume)*q.Price*100) / 100
		q.CrossingValueSource = "lastPriceEstimate"
	}
}

// CrossingSignature summarises the crossing state of a snapshot so callers can
// fetch detailedTrades only when a new crossing appears.
func CrossingSignature(quotes []StockQuote) string {
	var b strings.Builder
	for _, q := range quotes {
		if q.CrossingVolume > 0 {
			b.WriteString(q.Symbol)
			b.WriteByte(':')
			b.WriteString(strconv.FormatInt(q.CrossingVolume, 10))
			b.WriteByte(';')
		}
	}
	return b.String()
}
