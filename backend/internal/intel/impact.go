package intel

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/prabhavalabs/cse-monitor/backend/internal/cse"
)

// BuildGeopoliticsPayload combines live geopolitical/policy news with Sri Lanka's
// Shock -> Macro Channel -> CSE Sector -> Stock transmission graph, enriched with live prices.
func BuildGeopoliticsPayload(events []GeoEvent, stocks []cse.StockQuote, sectors []cse.SectorQuote) *GeopoliticsPayload {
	stockMap := make(map[string]cse.StockQuote, len(stocks))
	for _, s := range stocks {
		stockMap[strings.ToUpper(s.Symbol)] = s
		stockMap[strings.ToUpper(s.ShortSymbol)] = s
	}
	sectorMap := make(map[string]cse.SectorQuote, len(sectors))
	for _, sec := range sectors {
		sectorMap[strings.ToLower(sec.Name)] = sec
	}

	scenarios := baseSriLankaScenarios()
	for i := range scenarios {
		for j := range scenarios[i].Sectors {
			if live, ok := sectorMap[strings.ToLower(scenarios[i].Sectors[j].Name)]; ok {
				scenarios[i].Sectors[j].LivePct = live.Pct
			}
		}
		for j := range scenarios[i].Stocks {
			sym := strings.ToUpper(scenarios[i].Stocks[j].Symbol)
			if live, ok := stockMap[sym]; ok {
				scenarios[i].Stocks[j].Price = live.Price
				scenarios[i].Stocks[j].Pct = live.Pct
				if scenarios[i].Stocks[j].Name == "" {
					scenarios[i].Stocks[j].Name = live.Name
				}
			}
		}
	}

	// Derive a transparent 0-100 Risk Pulse from live news tone balance.
	riskOffCount := 0
	constructiveCount := 0
	themeCounts := make(map[string]int)
	for _, ev := range events {
		themeCounts[ev.Theme]++
		if ev.Tone == "Risk-Off" {
			riskOffCount++
		} else if ev.Tone == "Constructive" {
			constructiveCount++
		}
	}

	riskIdx := 45
	if len(events) > 0 {
		ratio := float64(riskOffCount-constructiveCount) / float64(len(events))
		riskIdx = int(math.Max(15, math.Min(90, math.Round(48+ratio*40))))
	}
	riskLabel := "Moderate / Watch"
	if riskIdx >= 65 {
		riskLabel = "Elevated Risk-Off"
	} else if riskIdx <= 35 {
		riskLabel = "Constructive / Calm"
	}

	activeTheme := "IMF & Sovereign"
	maxThemeCount := 0
	for t, c := range themeCounts {
		if c > maxThemeCount {
			maxThemeCount = c
			activeTheme = t
		}
	}

	summary := fmt.Sprintf(
		"Tracking %d recent Sri Lanka policy, IMF, trade, and geopolitical signals (%d risk-off, %d constructive). Dominant market theme: %s.",
		len(events), riskOffCount, constructiveCount, activeTheme,
	)

	return &GeopoliticsPayload{
		CapturedAt:      time.Now().UTC(),
		RiskIndex:       riskIdx,
		RiskLabel:       riskLabel,
		ActiveTheme:     activeTheme,
		HeadlineSummary: summary,
		Events:          events,
		Scenarios:       scenarios,
	}
}

func baseSriLankaScenarios() []ShockScenario {
	return []ShockScenario{
		{
			ID:       "political-imf",
			Title:    "Political Uncertainty / Budget & IMF Policy Shift",
			Category: "Political & Sovereign",
			Severity: "high",
			Summary:  "Parliamentary policy shifts, tax revisions, or IMF EFF review delays raise sovereign risk premiums and slow foreign inflows, putting pressure on financials and domestic cyclicals.",
			MacroChannels: []string{
				"T-Bill & Sovereign Bond Yields Spike",
				"Foreign Equity Outflows & LKR Volatility",
				"Corporate Tax / VAT Margin Sensitivity",
			},
			Sectors: []ImpactSector{
				{Name: "Banks", Direction: "negative", Mechanism: "Sovereign bond repricing & slower credit demand"},
				{Name: "Diversified Financials", Direction: "negative", Mechanism: "Higher funding cost & risk aversion"},
				{Name: "Capital Goods", Direction: "mixed", Mechanism: "Domestic projects pause; export/port arms hedge"},
				{Name: "Consumer Durables & Apparel", Direction: "positive", Mechanism: "USD export revenues insulate against local shocks"},
			},
			Stocks: []ImpactStock{
				{Symbol: "COMB.N0000", Short: "COMB", Name: "Commercial Bank of Ceylon", Direction: "negative", Reason: "Largest private bank; bellwether for foreign & sovereign sentiment"},
				{Symbol: "HNB.N0000", Short: "HNB", Name: "Hatton National Bank", Direction: "negative", Reason: "High sovereign & domestic corporate credit sensitivity"},
				{Symbol: "SAMP.N0000", Short: "SAMP", Name: "Sampath Bank", Direction: "negative", Reason: "Domestic retail/SME exposure tracks macro confidence"},
				{Symbol: "JKH.N0000", Short: "JKH", Name: "John Keells Holdings", Direction: "mixed", Reason: "Foreign institutional proxy, cushioned by USD port & leisure earnings"},
				{Symbol: "TJL.N0000", Short: "TJL", Name: "Teejay Lanka", Direction: "positive", Reason: "USD-denominated regional fabric exporter"},
			},
		},
		{
			ID:       "cbsl-rate-cut",
			Title:    "CBSL Interest Rate Cut / Easing Liquidity",
			Category: "Monetary Policy",
			Severity: "high",
			Summary:  "Lower CBSL policy rates reduce fixed-deposit competition and borrowing costs, historically catalyzing capital rotation out of T-Bills into CSE dividend & growth equities.",
			MacroChannels: []string{
				"AWPLR & Treasury Yields Decline",
				"Private Sector Credit Growth Accelerates",
				"Equity Valuation Multiples (P/E) Expand",
			},
			Sectors: []ImpactSector{
				{Name: "Banks", Direction: "positive", Mechanism: "Loan book expansion & treasury bond capital gains"},
				{Name: "Diversified Financials", Direction: "positive", Mechanism: "Cheaper wholesale funding widens leasing spreads"},
				{Name: "Capital Goods", Direction: "positive", Mechanism: "Lower financing costs revive infrastructure & capex"},
				{Name: "Materials", Direction: "positive", Mechanism: "Construction & industrial restocking picks up"},
			},
			Stocks: []ImpactStock{
				{Symbol: "COMB.N0000", Short: "COMB", Name: "Commercial Bank of Ceylon", Direction: "positive", Reason: "Primary beneficiary of private credit recovery"},
				{Symbol: "LOLC.N0000", Short: "LOLC", Name: "LOLC Holdings", Direction: "positive", Reason: "Lower financing costs boost leveraged financial portfolio"},
				{Symbol: "AEL.N0000", Short: "AEL", Name: "Access Engineering", Direction: "positive", Reason: "Construction & infrastructure demand accelerates"},
				{Symbol: "ACL.N0000", Short: "ACL", Name: "ACL Cables", Direction: "positive", Reason: "Housing & power infrastructure demand rebounds"},
				{Symbol: "RCL.N0000", Short: "RCL", Name: "Royal Ceramics Lanka", Direction: "positive", Reason: "Cheaper mortgages drive building materials sales"},
			},
		},
		{
			ID:       "lkr-depreciation",
			Title:    "Sri Lankan Rupee (LKR) Depreciation",
			Category: "FX & External",
			Severity: "high",
			Summary:  "A weaker LKR against the USD boosts rupee-translated profits for Sri Lankan exporters and port operators while squeezing import-reliant retail, energy, and telecom margins.",
			MacroChannels: []string{
				"USD Export Revenues Translate Higher in LKR",
				"Imported Raw Material & Fuel Costs Rise",
				"Foreign Debt Servicing Costs Increase",
			},
			Sectors: []ImpactSector{
				{Name: "Consumer Durables & Apparel", Direction: "positive", Mechanism: "USD apparel/textile export tailwind"},
				{Name: "Transportation", Direction: "positive", Mechanism: "USD freight & Colombo port transshipment fees"},
				{Name: "Retailing", Direction: "negative", Mechanism: "Higher landed cost of imported consumer goods"},
				{Name: "Telecommunication Services", Direction: "negative", Mechanism: "USD equipment capex & vendor bills"},
			},
			Stocks: []ImpactStock{
				{Symbol: "HAYL.N0000", Short: "HAYL", Name: "Hayleys PLC", Direction: "positive", Reason: "Diversified export powerhouse (purification, hand protection, plantations)"},
				{Symbol: "TJL.N0000", Short: "TJL", Name: "Teejay Lanka", Direction: "positive", Reason: "USD billing with regional manufacturing footprint"},
				{Symbol: "JKH.N0000", Short: "JKH", Name: "John Keells Holdings", Direction: "positive", Reason: "Colombo Port (SAGT/WCT) & tourism earn hard USD"},
				{Symbol: "DIAL.N0000", Short: "DIAL", Name: "Dialog Axiata", Direction: "negative", Reason: "USD-linked network capex vs LKR subscriber ARPU"},
			},
		},
		{
			ID:       "oil-maritime-shock",
			Title:    "Middle East Oil Spike / Indian Ocean Shipping Disruption",
			Category: "Geopolitics & Maritime",
			Severity: "high",
			Summary:  "Strait of Hormuz or Red Sea escalation pushes Brent crude and container freight higher — creating inflation headwinds for Sri Lanka while rerouting maritime volume through Colombo Port.",
			MacroChannels: []string{
				"Higher Crude Import Bill Pressures FX Reserves",
				"Electricity & Freight Costs Lift CPI Inflation",
				"Colombo Transshipment Hub Congestion / Volume Shift",
			},
			Sectors: []ImpactSector{
				{Name: "Energy", Direction: "mixed", Mechanism: "Inventory gains vs regulated pump margin & volume squeeze"},
				{Name: "Transportation", Direction: "positive", Mechanism: "Elevated regional freight rates & port handling fees"},
				{Name: "Food, Beverage & Tobacco", Direction: "negative", Mechanism: "Higher distribution & packaging energy costs"},
				{Name: "Utilities", Direction: "negative", Mechanism: "Thermal generation fuel cost strain"},
			},
			Stocks: []ImpactStock{
				{Symbol: "LIOC.N0000", Short: "LIOC", Name: "Lanka IOC", Direction: "mixed", Reason: "Direct fuel/bunkering margin and inventory sensitivity"},
				{Symbol: "JKH.N0000", Short: "JKH", Name: "John Keells Holdings", Direction: "positive", Reason: "West Container Terminal & bunkering operations at Colombo Port"},
				{Symbol: "HAYL.N0000", Short: "HAYL", Name: "Hayleys PLC", Direction: "positive", Reason: "Advantis logistics & maritime agency segment"},
				{Symbol: "MELS.N0000", Short: "MELS", Name: "Melstacorp", Direction: "negative", Reason: "Energy-sensitive consumer & logistics cost base"},
			},
		},
		{
			ID:       "tourism-boom",
			Title:    "Tourism Arrivals & Leisure Spend Acceleration",
			Category: "Services & FX Inflows",
			Severity: "medium",
			Summary:  "Rising foreign tourist arrivals and higher daily spend inject direct USD liquidity into Sri Lanka, lifting hotel occupancy, integrated resorts, aviation, and beverage volumes.",
			MacroChannels: []string{
				"Service-Sector USD Inflows Strengthen LKR",
				"Hotel RevPAR & Resort Occupancy Rise",
				"Domestic F&B & Retail Demand Spillover",
			},
			Sectors: []ImpactSector{
				{Name: "Consumer Services", Direction: "positive", Mechanism: "Direct hotel, resort & leisure revenue upside"},
				{Name: "Food, Beverage & Tobacco", Direction: "positive", Mechanism: "Higher hospitality beverage & dining volumes"},
				{Name: "Capital Goods", Direction: "positive", Mechanism: "Conglomerates with integrated resorts & city hotels"},
			},
			Stocks: []ImpactStock{
				{Symbol: "JKH.N0000", Short: "JKH", Name: "John Keells Holdings", Direction: "positive", Reason: "Cinnamon Hotels & City of Dreams Sri Lanka flagship"},
				{Symbol: "MELS.N0000", Short: "MELS", Name: "Melstacorp", Direction: "positive", Reason: "Beverages (DCSL) & Aitken Spence hospitality exposure"},
				{Symbol: "HUNA.N0000", Short: "HUNA", Name: "Hunas Holdings", Direction: "positive", Reason: "Boutique leisure & hospitality upside"},
			},
		},
	}
}
