package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeAPI is a minimal backend serving synthetic data in the same JSON
// shapes as internal/api. Writes require the session cookie it issued.
type fakeAPI struct {
	mu        sync.Mutex
	srv       *httptest.Server
	token     string
	watchlist []string
	posted    []string
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{token: "tok123", watchlist: []string{"JKH.N0000", "ZZZ.N0000"}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) authed(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	return err == nil && c.Value == f.token
}

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	raw := func(s string) { _, _ = io.WriteString(w, s) }
	p := r.URL.Path
	if r.Method != http.MethodGet && p != "/api/v1/auth/guest" && !f.authed(r) {
		w.WriteHeader(http.StatusUnauthorized)
		raw(`{"error":"a session is required for this action","code":"session_required"}`)
		return
	}
	switch {
	case p == "/api/v1/auth/guest":
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: f.token, Path: "/"})
		raw(`{"session":{"active":true,"kind":"guest","userId":"gst_x"},"created":true}`)
	case p == "/api/v1/market/overview":
		raw(`{"marketStatus":"Market Closed","turnover":1234567890,"aspi":{"value":21000.5,"pct":0.42},"snp":{"value":6100.1,"pct":-0.2},"breadth":{"advancers":120,"decliners":80,"total":250},"fxUsd":{"rate":298.5,"official":true}}`)
	case p == "/api/v1/market/stocks":
		write(map[string]any{"count": 3, "stocks": []map[string]any{
			{"symbol": "JKH.N0000", "name": "JOHN KEELLS HOLDINGS PLC", "sector": "Capital Goods", "sectorSource": "cse_company_profile", "price": 200.5, "change": 3, "pct": 1.52, "volume": 4000000, "turnover": 9e8, "marketCap": 3e11, "crossingVolume": 1000, "crossingValue": 200500, "crossingValueSource": "detailedTrades", "pe": 12.3, "sparkline90d": []float64{180, 190, 200}},
			{"symbol": "COMB.N0000", "name": "COMMERCIAL BANK OF CEYLON PLC", "sector": "Banks", "sectorSource": "cse_company_profile", "price": 120, "pct": -0.5, "volume": 3000000, "turnover": 5e8, "marketCap": 2e11},
			{"symbol": "ABC.N0000", "name": "ABC PLC", "sector": "Banks", "sectorSource": "heuristic_fallback", "price": 10, "pct": 0, "volume": 1000, "turnover": 1e4, "marketCap": 1e9, "crossingVolume": 50},
		}})
	case p == "/api/v1/market/sectors":
		raw(`{"count":1,"sectors":[{"sectorId":1,"symbol":"BNK","name":"Banks","indexName":"S&P SL Banks","value":1000.5,"change":5,"pct":0.5,"turnover":1e8,"volume":100000,"trades":300}]}`)
	case p == "/api/v1/screener/presets":
		raw(`{"presets":[{"id":"top_turnover","label":"Most active","group":"market","description":"Highest turnover today","sort":"turnover","dir":"desc","available":true},{"id":"cheap_pe","label":"Low P/E","group":"value","description":"Below sector median","sort":"pe","dir":"asc","available":false,"unavailable":"no parsed filings"}]}`)
	case p == "/api/v1/screener/query":
		raw(`{"result":{"total":250,"matched":2,"rows":[{"symbol":"JKH.N0000","name":"JOHN KEELLS HOLDINGS PLC","sector":"Capital Goods","sectorLabel":"Capital Goods","officialSector":true,"price":200.5,"pct":1.52,"turnover":9e8,"marketCap":3e11,"volume":4e6,"trades":900,"pe":12.3,"peVerdict":{"label":"cheap","value":12.3,"median":15,"relPct":-18,"peers":8,"sector":"Capital Goods"}},{"symbol":"COMB.N0000","name":"COMMERCIAL BANK","officialSector":false,"sector":"Banks","price":120,"pct":-0.5,"turnover":5e8,"marketCap":2e11,"volume":3e6,"trades":500}],"excluded":{"total":3,"byMetric":{}},"failed":0,"mode":"all","sort":"turnover","dir":"desc"},"verdictNote":"","signalNote":"","capturedAt":"2026-12-05T10:00:00Z"}`)
	case p == "/api/v1/watchlists" && r.Method == http.MethodGet:
		personal := f.authed(r)
		write(map[string]any{"personal": personal, "watchlists": []map[string]any{
			{"id": 7, "name": "Core", "isDefault": true, "symbols": f.watchlist, "createdAt": "2026-12-01T00:00:00Z"},
			{"id": 8, "name": "Banks", "isDefault": false, "symbols": []string{}, "createdAt": "2026-12-01T00:00:00Z"},
		}})
	case p == "/api/v1/watchlists/7/symbols" && r.Method == http.MethodPost:
		var body struct{ Symbol string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.posted = append(f.posted, body.Symbol)
		f.watchlist = append(f.watchlist, body.Symbol)
		write(map[string]string{"symbol": body.Symbol})
	case strings.HasPrefix(p, "/api/v1/watchlists/7/symbols/") && r.Method == http.MethodDelete:
		sym := strings.TrimPrefix(p, "/api/v1/watchlists/7/symbols/")
		var keep []string
		for _, s := range f.watchlist {
			if s != sym {
				keep = append(keep, s)
			}
		}
		f.watchlist = keep
		w.WriteHeader(http.StatusNoContent)
	case p == "/api/v1/portfolios":
		raw(`{"personal":true,"portfolios":[{"id":3,"name":"Main","isDefault":true,"totals":{"marketValue":100000,"cost":90000,"unrealised":10000,"unrealisedPct":11.1,"openPositions":1}}]}`)
	case p == "/api/v1/portfolios/3/summary":
		raw(`{"asOf":"2026-12-05","holdings":[{"symbol":"JKH.N0000","name":"JOHN KEELLS","shares":500,"avgCost":180,"price":200,"marketValue":100000,"unrealised":10000,"unrealisedPct":11.1,"dayChange":1500,"weight":100},{"symbol":"OLD.N0000","shares":10,"avgCost":5,"price":null,"marketValue":0,"unrealised":0,"unrealisedPct":null,"dayChange":0,"weight":null,"priceMissing":true}],"totals":{"marketValue":100000,"cost":90000,"unrealised":10000,"unrealisedPct":11.1,"realised":0,"dividends":250,"dayChange":1500,"totalReturn":10250,"totalReturnPct":11.4,"openPositions":2,"missingPrices":1},"warnings":[]}`)
	case p == "/api/v1/alerts":
		raw(`{"personal":true,"limit":200,"alerts":[{"id":1,"kind":"price","symbol":"JKH.N0000","summary":"Price rises above 210","active":true,"triggered":false,"fireCount":0,"channels":["telegram"]}]}`)
	case p == "/api/v1/notifications":
		raw(`{"unread":1,"events":[{"id":9,"source":"monitor","kind":"keyword","symbol":"","title":"Rights issue","message":"LOLC plans rights issue","createdAt":"2026-12-05T09:00:00Z","deliveries":[{"channel":"telegram","status":"delivered"}]}]}`)
	case p == "/api/v1/notifications/read":
		raw(`{"updated":1}`)
	case p == "/api/v1/wire/news":
		raw(`{"news":[{"title":"CBSL holds rates","link":"https://news.example.com/a","source":"Daily FT","date":"05 Dec","publishedAt":"2026-12-05T08:00:00Z","summary":"Policy rates unchanged."}]}`)
	case p == "/api/v1/wire/announcements":
		raw(`{"announcements":[{"id":5,"date":"05 Dec 2026","category":"Dividend","company":"JOHN KEELLS HOLDINGS PLC","symbol":"JKH.N0000","remarks":"Interim dividend of 1.00"}],"financials":[{"id":6,"type":"quarterly","title":"Interim Financial Statements","company":"COMMERCIAL BANK","symbol":"COMB.N0000","uploadedDate":"04 Dec 2026","pdfUrl":"https://cdn.example.com/x.pdf"}]}`)
	case strings.HasSuffix(p, "/candles"):
		var c []map[string]any
		for i := 0; i < 300; i++ {
			c = append(c, map[string]any{"t": i, "date": "2026-01-01", "p": 150 + float64(i%50)})
		}
		write(map[string]any{"symbol": "JKH.N0000", "count": len(c), "candles": c})
	case strings.HasSuffix(p, "/financials"):
		raw(`{"symbol":"JKH.N0000","companyName":"JOHN KEELLS HOLDINGS PLC","statements":{"revenueLabel":"Revenue","quarters":[{}],"ttm":{"periodEnd":"2026-09-30","label":"TTM Sep 2026","values":{"revenue":2.5e11,"patOwners":1.2e10,"eps":0.9},"yoy":{"revenue":8.5}},"annual":[],"coverage":{"quarters":8,"lastPeriod":"2026-09-30","documents":9}},"ratios":[{"key":"profitability","label":"Profitability","ratios":[{"key":"roe","label":"ROE","unit":"%","value":7.5,"formula":""},{"key":"roa","label":"ROA","unit":"%","value":null,"formula":"","reason":"no total assets"}]}],"market":{"sharesInIssue":1.7e9,"marketCap":3e11,"dpsTtm":null}}`)
	case strings.HasSuffix(p, "/valuation"):
		raw(`{"price":200.5,"snapshot":{"sector":"Capital Goods","members":8,"metrics":[{"key":"pe","label":"P/E","unit":"x","value":12.3,"median":15,"peers":8}]},"graham":{"grahamNumber":null,"reasons":["NAV per share not parsed"],"intrinsicValue":150,"intrinsicMarginOfSafety":-25},"dcf":{"baseLabel":"free cash flow","scenarios":[{"name":"base","valuePerShare":210,"upsidePct":4.7}]}}`)
	case strings.HasSuffix(p, "/ownership"):
		raw(`{"symbol":"JKH.N0000","capital":{"floatPct":68.2,"floatSource":"filing","publicHolders":15000,"foreignPct":null,"foreignRule":"","foreignNote":""},"latest":{"asOf":"2026-09-30","top5Pct":40,"top10Pct":50,"top20Pct":60,"holders":20,"byCategory":[],"foreignPct":10,"label":"concentrated","labelRule":""},"matrix":{"periods":[],"sources":[],"holders":[{"key":"a","name":"S E Captain","category":"individual","foreign":false,"latestRank":1,"latestPct":12.5,"inLatest":true,"cells":[null]}],"concentration":[]},"dealings":[]}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		raw(`{"error":"not found"}`)
	}
}
