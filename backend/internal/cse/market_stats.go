package cse

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

// DailyMarketSummaryURL is the CSE endpoint behind the "Daily Market Summary"
// statistics on cse.lk (also the source URL recorded with stored rows).
const DailyMarketSummaryURL = defaultBaseURL + "dailyMarketSummery"

// DailyMarketStats is one session of CSE's official daily market statistics:
// domestic and foreign purchases and sales, market P/E, P/B and dividend
// yield, market capitalisation and CDS holdings. Nil means CSE published no
// value. Amounts are LKR; volumes and CDS holdings are shares.
type DailyMarketStats struct {
	TradeDate           string   `json:"tradeDate"` // YYYY-MM-DD (Asia/Colombo)
	MarketTurnover      *float64 `json:"marketTurnover"`
	EquityTurnover      *float64 `json:"equityTurnover"`
	DomesticPurchases   *float64 `json:"domesticPurchases"`
	DomesticSales       *float64 `json:"domesticSales"`
	ForeignPurchases    *float64 `json:"foreignPurchases"`
	ForeignSales        *float64 `json:"foreignSales"`
	ShareVolume         *int64   `json:"shareVolume"`
	ShareVolumeDomestic *int64   `json:"shareVolumeDomestic"`
	ShareVolumeForeign  *int64   `json:"shareVolumeForeign"`
	Trades              *int64   `json:"trades"`
	TradesDomestic      *int64   `json:"tradesDomestic"`
	TradesForeign       *int64   `json:"tradesForeign"`
	ListedCompanies     *int64   `json:"listedCompanies"`
	TradedCompanies     *int64   `json:"tradedCompanies"`
	MarketCap           *float64 `json:"marketCap"`
	MarketPE            *float64 `json:"marketPe"`
	MarketPBV           *float64 `json:"marketPbv"`
	MarketDY            *float64 `json:"marketDy"`
	CDSHoldingsTotal    *float64 `json:"cdsHoldingsTotal"`
	CDSHoldingsDomestic *float64 `json:"cdsHoldingsDomestic"`
	CDSHoldingsForeign  *float64 `json:"cdsHoldingsForeign"`
	CDSValueTotal       *float64 `json:"cdsValueTotal"`
	CDSValueDomestic    *float64 `json:"cdsValueDomestic"`
	CDSValueForeign     *float64 `json:"cdsValueForeign"`
	CorporateDebtValue  *float64 `json:"corporateDebtValue"`
	GovernmentDebtValue *float64 `json:"governmentDebtValue"`
	ASPI                *float64 `json:"aspi"`
	SPSL20              *float64 `json:"spSl20"`
	TRIASPI             *float64 `json:"triAspi"`
	TRISPSL20           *float64 `json:"triSpSl20"`
}

// NetForeign returns foreign purchases minus foreign sales, or nil.
func (d DailyMarketStats) NetForeign() *float64 {
	if d.ForeignPurchases == nil || d.ForeignSales == nil {
		return nil
	}
	v := *d.ForeignPurchases - *d.ForeignSales
	return &v
}

type rawDailyMarketStats struct {
	TradeDate               int64    `json:"tradeDate"`
	MarketTurnover          *float64 `json:"marketTurnover"`
	EquityTurnover          *float64 `json:"equityTurnover"`
	EquityDomesticPurchase  *float64 `json:"equityDomesticPurchase"`
	EquityDomesticSales     *float64 `json:"equityDomesticSales"`
	EquityForeignPurchase   *float64 `json:"equityForeignPurchase"`
	EquityForeignSales      *float64 `json:"equityForeignSales"`
	VolumeOfTurnOverNumber  *float64 `json:"volumeOfTurnOverNumber"`
	VolumeOfTurnoverDomesti *float64 `json:"volumeOfTurnoverDomestic"`
	VolumeOfTurnoverForeign *float64 `json:"volumeOfTurnoverForeign"`
	TradesNo                *float64 `json:"tradesNo"`
	TradesNoDomestic        *float64 `json:"tradesNoDomestic"`
	TradesNoForeign         *float64 `json:"tradesNoForeign"`
	ListedCompanyNumber     *float64 `json:"listedCompanyNumber"`
	TradeCompanyNumber      *float64 `json:"tradeCompanyNumber"`
	MarketCap               *float64 `json:"marketCap"`
	CDSHoldingsTotal        *float64 `json:"cdsHoldingsTotal"`
	CDSHoldingsDomestic     *float64 `json:"cdsHoldingsDomestic"`
	CDSHoldingsForeign      *float64 `json:"cdsHoldingsForeign"`
	CDSMarketValueTotal     *float64 `json:"cdsMarketValueTotal"`
	CDSMarketValueDomestic  *float64 `json:"cdsMarketValueDomestic"`
	CDSMarketValueForeign   *float64 `json:"cdsMarketValueForeign"`
	CorporateDebtValue      *float64 `json:"corporateDebtValue"`
	GovernmentDebtValue     *float64 `json:"governmentDebtValue"`
	TRIASI                  *float64 `json:"triasi"`
	SPT                     *float64 `json:"spt"`
	PER                     *float64 `json:"per"`
	PBV                     *float64 `json:"pbv"`
	DY                      *float64 `json:"dy"`
	ASI                     *float64 `json:"asi"`
	SPP                     *float64 `json:"spp"`
}

// FetchDailyMarketSummary returns CSE's daily market statistics for the
// sessions the endpoint lists (the latest two), newest first. One request.
func (c *Client) FetchDailyMarketSummary(ctx context.Context) ([]DailyMarketStats, error) {
	var raw json.RawMessage
	if err := c.postForm(ctx, "dailyMarketSummery", nil, &raw); err != nil {
		return nil, err
	}
	return ParseDailyMarketSummary(raw)
}

// ParseDailyMarketSummary decodes a dailyMarketSummery response. The
// endpoint wraps each session in its own array ([[{...}],[{...}]]); a flat
// array or a single object is accepted too.
func ParseDailyMarketSummary(body []byte) ([]DailyMarketStats, error) {
	var rows []rawDailyMarketStats
	var nested [][]rawDailyMarketStats
	if err := json.Unmarshal(body, &nested); err == nil {
		for _, n := range nested {
			rows = append(rows, n...)
		}
	} else if err := json.Unmarshal(body, &rows); err != nil {
		var one rawDailyMarketStats
		if err := json.Unmarshal(body, &one); err != nil {
			return nil, fmt.Errorf("decode dailyMarketSummery: %w", err)
		}
		rows = []rawDailyMarketStats{one}
	}
	out := make([]DailyMarketStats, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		if r.TradeDate <= 0 {
			continue
		}
		d := DailyMarketStats{
			TradeDate:           msToColomboISO(r.TradeDate),
			MarketTurnover:      r.MarketTurnover,
			EquityTurnover:      r.EquityTurnover,
			DomesticPurchases:   r.EquityDomesticPurchase,
			DomesticSales:       r.EquityDomesticSales,
			ForeignPurchases:    r.EquityForeignPurchase,
			ForeignSales:        r.EquityForeignSales,
			ShareVolume:         toInt(r.VolumeOfTurnOverNumber),
			ShareVolumeDomestic: toInt(r.VolumeOfTurnoverDomesti),
			ShareVolumeForeign:  toInt(r.VolumeOfTurnoverForeign),
			Trades:              toInt(r.TradesNo),
			TradesDomestic:      toInt(r.TradesNoDomestic),
			TradesForeign:       toInt(r.TradesNoForeign),
			ListedCompanies:     toInt(r.ListedCompanyNumber),
			TradedCompanies:     toInt(r.TradeCompanyNumber),
			MarketCap:           r.MarketCap,
			MarketPE:            posOrNil(r.PER),
			MarketPBV:           posOrNil(r.PBV),
			MarketDY:            posOrNil(r.DY),
			CDSHoldingsTotal:    r.CDSHoldingsTotal,
			CDSHoldingsDomestic: r.CDSHoldingsDomestic,
			CDSHoldingsForeign:  r.CDSHoldingsForeign,
			CDSValueTotal:       r.CDSMarketValueTotal,
			CDSValueDomestic:    r.CDSMarketValueDomestic,
			CDSValueForeign:     r.CDSMarketValueForeign,
			CorporateDebtValue:  r.CorporateDebtValue,
			GovernmentDebtValue: r.GovernmentDebtValue,
			ASPI:                posOrNil(r.ASI),
			SPSL20:              posOrNil(r.SPP),
			TRIASPI:             posOrNil(r.TRIASI),
			TRISPSL20:           posOrNil(r.SPT),
		}
		if seen[d.TradeDate] {
			continue
		}
		seen[d.TradeDate] = true
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TradeDate > out[j].TradeDate })
	return out, nil
}

func toInt(v *float64) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v + 0.5)
	return &n
}

func posOrNil(v *float64) *float64 {
	if v == nil || *v <= 0 {
		return nil
	}
	return v
}
