package cbsl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return b
}

func TestPolicyRatesFromPages(t *testing.T) {
	opr, srr, sdfr, slfr, err := PolicyRatesFromPages(
		string(mustRead(t, "testdata/plrates.html")),
		string(mustRead(t, "testdata/policy_rates.html")),
	)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, got *float64, want float64) {
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	check("OPR", opr, 9.00)
	check("SRR", srr, 2.00)
	check("SDFR", sdfr, 8.50)
	check("SLFR", slfr, 9.50)
}

func TestHistoricalPolicyRatesXLSX(t *testing.T) {
	xl := mustRead(t, "testdata/historical_policy_interest_rates.xlsx")
	opr, err := ParseHistoricalPolicyRates(xl, "OPR")
	if err != nil {
		t.Fatal(err)
	}
	last := opr[len(opr)-1]
	if last.Date != "2026-11-20" || last.Value != 9 {
		t.Fatalf("latest OPR = %+v, want 2026-11-20 9.00", last)
	}
	if opr[0].Date != "2024-11-27" || opr[0].Value != 8 {
		t.Fatalf("first OPR = %+v", opr[0])
	}
	srr, err := ParseHistoricalPolicyRates(xl, "SRR")
	if err != nil || len(srr) < 5 {
		t.Fatalf("SRR rows %d err %v", len(srr), err)
	}
	// The workbook lists an announced SRR change effective 2026-12-09; on
	// 2026-12-05 the effective SRR is still 2.00 (as the live widget shows).
	if got := srr[len(srr)-1]; got.Date != "2026-12-09" {
		t.Fatalf("expected the announced future row last, got %+v", got)
	}
	cur := effectiveBy(srr, "2026-12-05")
	if got := cur[len(cur)-1]; got.Value != 2 {
		t.Fatalf("effective SRR on 2026-12-05 = %+v, want 2.00", got)
	}
	if _, err := ParseHistoricalPolicyRates(xl, "nope"); err == nil {
		t.Fatal("expected error for missing sheet")
	}
}

func TestBuildPolicyObservationsUsesEffectiveDates(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	hist := []RatePoint{{"2026-05-26", 8.75}, {"2026-11-20", 9}}
	obs := BuildPolicyObservations(f(9), f(2), f(8.5), f(9.5), hist, nil, "2026-12-05", "pl", "page", "hist", nil)
	by := map[string]Observation{}
	for _, o := range obs {
		by[o.SeriesID] = o
	}
	if o := by[SeriesOPR]; o.AsOf != "2026-11-20" || o.AsOfBasis != "effective date" {
		t.Errorf("OPR %+v", o)
	}
	if o := by[SeriesSDFR]; o.Value != 8.5 || o.AsOf != "2026-11-20" {
		t.Errorf("SDFR %+v", o)
	}
	if o := by[SeriesSRR]; o.AsOf != "2026-12-05" || o.AsOfBasis != "observed on CBSL website" {
		t.Errorf("SRR %+v", o)
	}
	// Workbook disagrees with the live widget: fall back to the observation date.
	obs = BuildPolicyObservations(f(9.25), nil, nil, nil, hist, nil, "2026-12-05", "pl", "page", "hist", nil)
	if obs[0].AsOf != "2026-12-05" {
		t.Errorf("stale workbook should not date the live OPR: %+v", obs[0])
	}
	// Live widget down: OPR comes from the workbook, SDFR stays linked.
	obs = BuildPolicyObservations(nil, nil, f(8.5), f(9.5), hist, nil, "2026-12-05", "pl", "page", "hist", nil)
	if obs[0].SeriesID != SeriesOPR || obs[0].Value != 9 || obs[0].SourceURL != "hist" || obs[0].AsOf != "2026-11-20" {
		t.Errorf("workbook fallback %+v", obs[0])
	}
	if obs[1].SeriesID != SeriesSDFR || obs[1].AsOf != "2026-11-20" {
		t.Errorf("linked SDFR %+v", obs[1])
	}
}

func TestParseUSDSpotResults(t *testing.T) {
	obs, err := ParseUSDSpotResults(string(mustRead(t, "testdata/usd_spot_results.html")), "src")
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 10 {
		t.Fatalf("rows = %d, want 10", len(obs))
	}
	if obs[0].AsOf != "2026-12-04" || obs[0].Value != 332.9505 {
		t.Fatalf("latest = %+v", obs[0])
	}
	if obs[len(obs)-1].AsOf != "2026-11-20" {
		t.Fatalf("oldest = %+v", obs[len(obs)-1])
	}
	if _, err := ParseUSDSpotResults("<html>0 results</html>", "src"); err == nil {
		t.Fatal("expected error for empty table")
	}
}

func TestParseWEILinks(t *testing.T) {
	links := ParseWEILinks(string(mustRead(t, "testdata/weekly_indicators_links.html")), DefaultBaseURL)
	if len(links) != 3 || links[0].Date != "2026-12-04" {
		t.Fatalf("links = %+v", links)
	}
}

func TestParseWEIText(t *testing.T) {
	rep, err := ParseWEIText(string(mustRead(t, "testdata/wei_20261204_excerpt.txt")), "2026-12-04", "u")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Observation{}
	for _, o := range rep.Indicators {
		by[o.SeriesID] = o
	}
	want := map[string]struct {
		v    float64
		asOf string
	}{
		SeriesAWPR:     {11.04, "2026-12-04"},
		SeriesAWCMR:    {9.24, "2026-12-04"},
		SeriesReserves: {7104, "2026-10-31"},
		SeriesCCPI:     {9.4, "2026-11-30"},
		SeriesCCPICore: {6.1, "2026-11-30"},
	}
	for id, w := range want {
		o, ok := by[id]
		if !ok || o.Value != w.v || o.AsOf != w.asOf {
			t.Errorf("%s = %+v, want %v @ %s", id, o, w.v, w.asOf)
		}
	}
	if rep.QuotesAsOf != "2026-12-04" {
		t.Errorf("quotes as of %q", rep.QuotesAsOf)
	}
	if len(rep.Bills) != 13 {
		t.Fatalf("bills = %d, want 13", len(rep.Bills))
	}
	var twelve *CurvePoint
	for i := range rep.Bills {
		if rep.Bills[i].Tenor == "12M" {
			twelve = &rep.Bills[i]
		}
	}
	if twelve == nil || twelve.BuyYieldPct != 10.15 || twelve.SellYieldPct != 9.98 || twelve.MidYieldPct != 10.07 || twelve.Days != 364 {
		t.Fatalf("12M bill = %+v", twelve)
	}
	if len(rep.Bonds) < 50 {
		t.Fatalf("bonds = %d, want >= 50", len(rep.Bonds))
	}
	for _, b := range rep.Bonds {
		if b.Tenor == "12%9%2027A" {
			t.Fatal("restructuring-programme bonds (section 3.7) must be excluded")
		}
	}
	first := rep.Bonds[0]
	if first.Tenor != "11.25%2026A" || first.Days != 11 || first.MaturityDate != "2026-12-15" || first.BuyYieldPct != 9.38 {
		t.Fatalf("first bond = %+v", first)
	}

	curve := BenchmarkCurve(rep)
	if len(curve) < 6 {
		t.Fatalf("benchmark curve has %d points", len(curve))
	}
	if curve[0].Label != "3M T-Bill" || curve[2].Label != "12M T-Bill" {
		t.Fatalf("curve head = %+v", curve[:3])
	}
	for _, p := range curve[3:] {
		if p.Point.Instrument != "T-Bond" {
			t.Fatalf("expected bonds after bills: %+v", p)
		}
	}
}

func TestParseWEITextRejectsGarbage(t *testing.T) {
	if _, err := ParseWEIText("nothing useful here", "2026-12-04", "u"); err == nil {
		t.Fatal("expected error")
	}
}

func TestClientAgainstFixtures(t *testing.T) {
	mux := http.NewServeMux()
	serve := func(path, file string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(mustRead(t, file))
		})
	}
	serve(PathPolicyRatesWidget, "testdata/plrates.html")
	serve(PathPolicyRatesPage, "testdata/policy_rates.html")
	serve(PathPolicyRateHistory, "testdata/historical_policy_interest_rates.xlsx")
	serve(PathUSDSpotResults, "testdata/usd_spot_results.html")
	serve(PathWeeklyIndicators, "testdata/weekly_indicators_links.html")
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient().WithBaseURL(srv.URL)
	c.limiter = nil
	c.now = func() time.Time { return time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC) }
	ctx := context.Background()

	pr, err := c.FetchPolicyRates(ctx)
	if err != nil || len(pr) != 4 {
		t.Fatalf("policy rates %+v err %v", pr, err)
	}
	if pr[0].SeriesID != SeriesOPR || pr[0].AsOf != "2026-11-20" {
		t.Fatalf("OPR %+v", pr[0])
	}
	fx, err := c.FetchUSDLKR(ctx, 15)
	if err != nil || fx[0].Value != 332.9505 {
		t.Fatalf("fx %+v err %v", fx, err)
	}
	link, err := c.LatestWEILink(ctx)
	if err != nil || link.Date != "2026-12-04" {
		t.Fatalf("wei link %+v err %v", link, err)
	}
}
