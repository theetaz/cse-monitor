package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func fptr(v float64) *float64 { return &v }

func TestCleanBrokerCall(t *testing.T) {
	ok := brokerCallInput{Broker: "  Acme   Securities ", Rating: "BUY", TargetPrice: fptr(25.5), PriceAtCall: fptr(20),
		CallDate: "2026-11-30", Horizon: "12 months", SourceURL: "https://example.com/report.pdf", Note: " strong pipeline "}
	c, err := cleanBrokerCall(ok, "JKH.N0000", "2026-12-05")
	if err != nil {
		t.Fatal(err)
	}
	if c.Broker != "Acme Securities" || c.Rating != "buy" || c.Note != "strong pipeline" || c.CallDate != "2026-11-30" {
		t.Fatalf("cleaned = %+v", c)
	}
	cases := []struct {
		name string
		mut  func(*brokerCallInput)
		sym  string
	}{
		{"bad symbol", func(*brokerCallInput) {}, "JKH"},
		{"no broker", func(in *brokerCallInput) { in.Broker = " " }, "JKH.N0000"},
		{"bad rating", func(in *brokerCallInput) { in.Rating = "strong buy" }, "JKH.N0000"},
		{"negative target", func(in *brokerCallInput) { in.TargetPrice = fptr(-1) }, "JKH.N0000"},
		{"zero price at call", func(in *brokerCallInput) { in.PriceAtCall = fptr(0) }, "JKH.N0000"},
		{"future date", func(in *brokerCallInput) { in.CallDate = "2026-12-06" }, "JKH.N0000"},
		{"bad date", func(in *brokerCallInput) { in.CallDate = "30/11/2026" }, "JKH.N0000"},
		{"javascript link", func(in *brokerCallInput) { in.SourceURL = "javascript:alert(1)" }, "JKH.N0000"},
		{"long note", func(in *brokerCallInput) { in.Note = strings.Repeat("x", 2001) }, "JKH.N0000"},
	}
	for _, tc := range cases {
		in := ok
		tc.mut(&in)
		if _, err := cleanBrokerCall(in, tc.sym, "2026-12-05"); !errors.Is(err, errBrokerCall) {
			t.Errorf("%s: want validation error, got %v", tc.name, err)
		}
	}
	// Target and price at call are optional.
	in := ok
	in.TargetPrice, in.PriceAtCall, in.SourceURL = nil, nil, ""
	if _, err := cleanBrokerCall(in, "JKH.N0000", "2026-12-05"); err != nil {
		t.Fatalf("optional fields: %v", err)
	}
}

func TestViewBrokerCall(t *testing.T) {
	c := db.BrokerCall{Rating: "buy", TargetPrice: fptr(25), PriceAtCall: fptr(16)}
	v := viewBrokerCall(c, 20)
	// Upside (25-20)/20 = 25 %; since call (20-16)/16 = 25 %; target not reached.
	if *v.UpsidePct != 25 || *v.SinceCallPct != 25 || *v.TargetReached {
		t.Fatalf("view = %+v", v)
	}
	sell := viewBrokerCall(db.BrokerCall{Rating: "sell", TargetPrice: fptr(18)}, 17.5)
	// (18-17.5)/17.5 = 2.86 %; a sell target is reached once the price is at or below it.
	if *sell.UpsidePct != 2.86 || !*sell.TargetReached {
		t.Fatalf("sell view = %+v", sell)
	}
	if none := viewBrokerCall(c, 0); none.LastPrice != nil || none.UpsidePct != nil {
		t.Fatal("no price: comparisons must be null")
	}
}

func TestSVGPriceChart(t *testing.T) {
	if svgPriceChart([]float64{10}, 100, 50) != "" {
		t.Fatal("one point: no chart")
	}
	svg := string(svgPriceChart([]float64{10, 20, 15}, 100, 50))
	// x spans 6..94, y spans 6 (high) .. 44 (low): 10 -> (6, 44), 20 -> (50, 6), 15 -> (94, 25).
	if !strings.Contains(svg, `d="M6.0 44.0 L50.0 6.0 L94.0 25.0"`) || !strings.Contains(svg, "#16a34a") {
		t.Fatalf("svg = %s", svg)
	}
	if !strings.Contains(string(svgPriceChart([]float64{20, 10}, 100, 50)), "#dc2626") {
		t.Fatal("a falling year is drawn red")
	}
	if fmtNum(1234567.891, 2) != "1,234,567.89" || fmtNum(-999, 0) != "-999" {
		t.Fatal("fmtNum")
	}
}

func newPublicTestServer(t *testing.T) *Server {
	t.Helper()
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	st.ReplaceQuotesForTest([]cse.StockQuote{
		{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "JOHN KEELLS HOLDINGS PLC", Sector: "Capital Goods", Price: 20.5, Change: 0.3, Pct: 1.49, MarketCap: 3.6e11, Volume: 1200000},
		{Symbol: "XYZ.N0000", Name: "X <Y> Z PLC", Price: 0, PrevClose: 0},
	})
	return NewServer(st)
}

func TestPublicCompanyPage(t *testing.T) {
	t.Setenv("PUBLIC_PAGES", "")
	t.Setenv("PUBLIC_BASE_URL", "https://cse.example.org/")
	srv := newPublicTestServer(t)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/c/JKH.N0000", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<link rel="canonical" href="https://cse.example.org/c/JKH.N0000">`,
		`<meta property="og:title" content="JOHN KEELLS HOLDINGS PLC (JKH.N0000)">`,
		"LKR 20.50", "+1.49%", "LKR 360.00 bn", `href="/?stock=JKH.N0000"`, `"tickerSymbol":"CSE:JKH.N0000"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=600" {
		t.Fatalf("cache header = %q", rec.Header().Get("Cache-Control"))
	}

	// A short symbol redirects to the canonical page; unknown symbols are 404.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/c/jkh", nil))
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/c/JKH.N0000" {
		t.Fatalf("redirect = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/c/NOPE.N0000", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "noindex") {
		t.Fatalf("unknown = %d", rec.Code)
	}

	// Names are escaped; a stock without a price says n/a.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/c/XYZ.N0000", nil))
	if !strings.Contains(rec.Body.String(), "X &lt;Y&gt; Z PLC") || !strings.Contains(rec.Body.String(), "Price n/a") {
		t.Fatalf("escaping or n/a missing: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if !strings.Contains(rec.Body.String(), "<loc>https://cse.example.org/c/JKH.N0000</loc>") {
		t.Fatalf("sitemap = %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	if !strings.Contains(rec.Body.String(), "Sitemap: https://cse.example.org/sitemap.xml") {
		t.Fatalf("robots = %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/c/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<a href="/c/JKH.N0000">`) {
		t.Fatalf("index = %d", rec.Code)
	}
}

func TestPublicPagesDisabled(t *testing.T) {
	t.Setenv("PUBLIC_PAGES", "off")
	srv := newPublicTestServer(t)
	for _, p := range []string{"/c/JKH.N0000", "/c/", "/sitemap.xml"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	if rec.Body.String() != "User-agent: *\nDisallow: /\n" {
		t.Fatalf("robots = %q", rec.Body.String())
	}
}

func TestBrokerCallsWithoutDatabase(t *testing.T) {
	srv := newPublicTestServer(t)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/broker-calls?symbol=JKH", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"personal":false`) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/world/board", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("board without db = %d", rec.Code)
	}
}
