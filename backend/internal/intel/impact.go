package intel

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// BuildGeopoliticsPayload combines live geopolitical/policy news with the
// shock scenarios of the measured scenario engine (built by the store from
// stored prices and factor histories), enriched with live prices.
func BuildGeopoliticsPayload(events []GeoEvent, scenarios []ShockScenario, stocks []cse.StockQuote, sectors []cse.SectorQuote) *GeopoliticsPayload {
	stockMap := make(map[string]cse.StockQuote, len(stocks))
	for _, s := range stocks {
		stockMap[strings.ToUpper(s.Symbol)] = s
		stockMap[strings.ToUpper(s.ShortSymbol)] = s
	}
	sectorMap := make(map[string]cse.SectorQuote, len(sectors))
	for _, sec := range sectors {
		sectorMap[strings.ToLower(sec.Name)] = sec
	}

	if scenarios == nil {
		scenarios = []ShockScenario{}
	}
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
