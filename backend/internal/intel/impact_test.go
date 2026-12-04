package intel

import (
	"testing"

	"github.com/prabhavalabs/cse-monitor/backend/internal/cse"
)

func TestBuildGeopoliticsPayloadEnrichesLivePrices(t *testing.T) {
	events := []GeoEvent{
		{Title: "Sri Lanka IMF tranche approved boosting investor confidence", Theme: "IMF & Sovereign", Tone: "Constructive", ToneScore: 0.5},
		{Title: "Oil shock raises freight costs in Indian Ocean", Theme: "Energy & Maritime", Tone: "Risk-Off", ToneScore: -0.5},
	}
	stocks := []cse.StockQuote{
		{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "JOHN KEELLS HOLDINGS PLC", Price: 18.6, Pct: 1.09},
		{Symbol: "COMB.N0000", ShortSymbol: "COMB", Name: "COMMERCIAL BANK", Price: 211.0, Pct: 0.48},
	}
	sectors := []cse.SectorQuote{
		{Name: "Banks", Pct: -0.17},
		{Name: "Capital Goods", Pct: 0.78},
	}

	payload := BuildGeopoliticsPayload(events, stocks, sectors)
	if len(payload.Scenarios) < 4 {
		t.Fatalf("expected at least 4 scenarios, got %d", len(payload.Scenarios))
	}
	if payload.RiskIndex < 15 || payload.RiskIndex > 90 {
		t.Fatalf("risk index out of range: %d", payload.RiskIndex)
	}

	foundJKH := false
	for _, sc := range payload.Scenarios {
		for _, st := range sc.Stocks {
			if st.Symbol == "JKH.N0000" && st.Price == 18.6 {
				foundJKH = true
			}
		}
	}
	if !foundJKH {
		t.Fatal("expected JKH.N0000 live price to be hydrated into shock scenarios")
	}
}
