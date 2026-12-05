package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/quant"
	"github.com/theetaz/cse-monitor/backend/internal/scanner"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
	"github.com/theetaz/cse-monitor/backend/internal/workflow"
)

// seedQuantHistory stores n weekday sessions ending at the latest weekday
// on or before today: three stocks on deterministic paths and an ASPI built
// from their average. It returns the session dates.
func seedQuantHistory(t *testing.T, ctx context.Context, repo *db.Repo, n int) []string {
	t.Helper()
	var dates []string
	d := tz.Now()
	for len(dates) < n {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			dates = append([]string{d.Format("2006-01-02")}, dates...)
		}
		d = d.AddDate(0, 0, -1)
	}
	type path struct {
		sym   string
		start float64
		drift float64
		amp   float64
		vol   int64
	}
	paths := []path{
		{"AAA.N0000", 100, 0.0006, 0.012, 50000},
		{"BBB.N0000", 50, 0.0002, 0.020, 200000},
		{"CCC.N0000", 20, -0.0001, 0.008, 1000},
	}
	aspi := make([]float64, n)
	for k, p := range paths {
		pts := make([]cse.ChartPoint, 0, n)
		price := p.start
		for i, ds := range dates {
			// Deterministic, non-trivial returns: two incommensurate sines.
			r := p.drift + p.amp*math.Sin(float64(i)*0.7+float64(k)) + 0.5*p.amp*math.Sin(float64(i)*1.9+float64(2*k))
			price *= math.Exp(r)
			day, _ := time.ParseInLocation("2006-01-02", ds, tz.Colombo)
			pts = append(pts, cse.ChartPoint{Timestamp: day.UnixMilli(), Date: ds, Price: math.Round(price*100) / 100,
				High: math.Round(price*101) / 100, Low: math.Round(price*99) / 100, Volume: p.vol})
			aspi[i] += r / 3
		}
		if _, err := repo.UpsertHistoricalCandles(ctx, p.sym, pts, db.CandleSourceCSEChart); err != nil {
			t.Fatal(err)
		}
	}
	closes := make([]cse.IndexDailyClose, n)
	level := 10000.0
	for i, ds := range dates {
		level *= math.Exp(aspi[i])
		closes[i] = cse.IndexDailyClose{Date: ds, Close: math.Round(level*100) / 100, Source: "test"}
	}
	if _, err := repo.UpsertIndexCloses(ctx, "ASPI", closes); err != nil {
		t.Fatal(err)
	}
	return dates
}

func TestQuantAndAutomationEndToEnd(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_quant")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	repo, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	dates := seedQuantHistory(t, ctx, repo, 300)
	last := dates[len(dates)-1]

	offline := httptest.NewServer(http.NotFoundHandler())
	defer offline.Close()
	st := store.NewMarketStore(cse.NewClientWithBaseURL(offline.URL+"/"), macro.NewClient())
	st.SetRepo(repo)
	srv := NewServer(st)
	c := &client{t: t, srv: srv}
	hdr := map[string]string{"Content-Type": "application/json"}

	call := func(method, path string, body any, want int, out any) {
		t.Helper()
		var raw string
		if body != nil {
			b, _ := json.Marshal(body)
			raw = string(b)
		}
		rec := c.do(method, path, raw, hdr)
		if rec.Code != want {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
		}
	}

	// Without a session the per-user endpoints refuse.
	var none struct {
		Baskets  []db.Basket `json:"baskets"`
		Personal bool        `json:"personal"`
	}
	call(http.MethodGet, "/api/v1/baskets", nil, http.StatusOK, &none)
	if none.Personal || len(none.Baskets) != 0 {
		t.Fatalf("baskets without a session = %+v", none)
	}
	if rec := c.do(http.MethodPost, "/api/v1/auth/guest", "", nil); rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("guest = %d %s", rec.Code, rec.Body.String())
	}

	// ---- portfolio maths ----
	var pf db.Portfolio
	call(http.MethodPost, "/api/v1/portfolios", map[string]any{"name": "Quant"}, http.StatusCreated, &pf)
	trade := func(sym string, shares, price float64) {
		call(http.MethodPost, fmt.Sprintf("/api/v1/portfolios/%d/trades", pf.ID),
			map[string]any{"date": dates[100], "symbol": sym, "side": "BUY", "shares": shares, "price": price}, http.StatusCreated, nil)
	}
	trade("AAA.N0000", 1000, 100)
	trade("BBB.N0000", 2000, 50)

	var mc quant.MCResult
	call(http.MethodPost, fmt.Sprintf("/api/v1/portfolios/%d/montecarlo", pf.ID), map[string]any{"paths": 2000, "seed": 7}, http.StatusOK, &mc)
	if mc.Paths != 2000 || mc.SampleReturns < 200 || len(mc.Percentiles) == 0 || len(mc.Tails) != 2 || mc.StartValue <= 0 {
		t.Fatalf("monte carlo = paths %d, sample %d, pct %d, tails %d, start %v", mc.Paths, mc.SampleReturns, len(mc.Percentiles), len(mc.Tails), mc.StartValue)
	}
	if mc.SampleTo != last {
		t.Fatalf("sample ends %s, want %s", mc.SampleTo, last)
	}
	var mc2 quant.MCResult
	call(http.MethodPost, fmt.Sprintf("/api/v1/portfolios/%d/montecarlo", pf.ID), map[string]any{"paths": 2000, "seed": 7}, http.StatusOK, &mc2)
	if mc2.Percentiles[2].Value != mc.Percentiles[2].Value {
		t.Fatal("same seed should reproduce the simulation")
	}

	var opt quant.OptResult
	call(http.MethodPost, fmt.Sprintf("/api/v1/portfolios/%d/optimise", pf.ID), map[string]any{
		"objective": "min_variance", "maxWeightPct": 60, "liquidityDays": 5,
		"universe": map[string]any{"scope": "symbols", "symbols": []string{"CCC.N0000"}},
	}, http.StatusOK, &opt)
	if len(opt.Target.Weights) != 3 || opt.Illustration == "" || opt.Current == nil {
		t.Fatalf("optimise = %+v", opt.Target)
	}
	for _, w := range opt.Target.Weights {
		if w.Weight > w.Cap+1e-6 || w.Weight < -1e-9 {
			t.Fatalf("weight %s = %v outside [0, %v]", w.Symbol, w.Weight, w.Cap)
		}
		if w.Symbol == "CCC.N0000" && w.CapReason != "liquidity" {
			// CCC trades about LKR 20k a day: 5 days cannot build a 60% position of LKR 200k.
			t.Fatalf("CCC cap reason = %s (cap %v)", w.CapReason, w.Cap)
		}
	}
	call(http.MethodPost, "/api/v1/quant/optimise", map[string]any{"objective": "bad",
		"universe": map[string]any{"scope": "symbols", "symbols": []string{"AAA.N0000", "BBB.N0000"}}, "capital": 1e6}, http.StatusBadRequest, nil)
	var uopt quant.OptResult
	call(http.MethodPost, "/api/v1/quant/optimise", map[string]any{"objective": "risk_parity",
		"universe": map[string]any{"scope": "symbols", "symbols": []string{"AAA.N0000", "BBB.N0000"}}, "capital": 1e6, "liquidityDays": 0}, http.StatusOK, &uopt)
	if uopt.Current != nil || len(uopt.Target.Weights) != 2 {
		t.Fatalf("universe optimise = %+v", uopt)
	}

	var stress store.StressReport
	call(http.MethodPost, fmt.Sprintf("/api/v1/portfolios/%d/stress", pf.ID), map[string]any{
		"windows": 2, "custom": map[string]any{"marketPct": -10, "stockPct": map[string]float64{"AAA.N0000": -50}}}, http.StatusOK, &stress)
	if len(stress.WorstWeeks) != 2 || len(stress.WorstMonths) != 2 || len(stress.Scenarios) == 0 || stress.Custom == nil {
		t.Fatalf("stress = weeks %d months %d scenarios %d custom %v", len(stress.WorstWeeks), len(stress.WorstMonths), len(stress.Scenarios), stress.Custom)
	}
	if stress.WorstWeeks[0].Window.IndexChangePct >= 0 {
		t.Fatalf("worst week should be a fall: %+v", stress.WorstWeeks[0].Window)
	}
	for _, h := range stress.Custom.Holdings {
		if h.Symbol == "AAA.N0000" && h.MovePct != -50 {
			t.Fatalf("stock shock not applied: %+v", h)
		}
	}
	call(http.MethodPost, fmt.Sprintf("/api/v1/portfolios/%d/stress", pf.ID), map[string]any{"custom": map[string]any{"marketPct": -150}}, http.StatusUnprocessableEntity, nil)

	var avg quant.AvgCostResult
	call(http.MethodPost, "/api/v1/quant/avg-cost", map[string]any{"lots": []map[string]float64{{"shares": 100, "price": 10}, {"shares": 100, "price": 20}}}, http.StatusOK, &avg)
	if avg.AvgPrice != 15 {
		t.Fatalf("average price = %v", avg.AvgPrice)
	}
	var dca quant.DCAResult
	call(http.MethodPost, "/api/v1/quant/dca", map[string]any{"symbol": "AAA", "amount": 10000, "frequency": "monthly", "from": dates[0]}, http.StatusOK, &dca)
	if len(dca.Buys) < 10 || dca.LastDate != last {
		t.Fatalf("dca = %d buys to %s", len(dca.Buys), dca.LastDate)
	}

	// ---- baskets ----
	var b db.Basket
	call(http.MethodPost, "/api/v1/baskets", map[string]any{"name": "Trio", "weighting": "equal", "symbols": []string{"AAA", "BBB.N0000", "CCC"}}, http.StatusOK, &b)
	if b.ID == 0 || len(b.Symbols) != 3 || b.Symbols[0] != "AAA.N0000" {
		t.Fatalf("basket = %+v", b)
	}
	call(http.MethodPost, "/api/v1/baskets", map[string]any{"name": "Bad", "weighting": "cap", "symbols": []string{"AAA"}}, http.StatusBadRequest, nil)
	var series struct {
		Series quant.BasketResult `json:"series"`
	}
	call(http.MethodGet, fmt.Sprintf("/api/v1/baskets/%d/series", b.ID), nil, http.StatusOK, &series)
	if len(series.Series.Points) < 200 || series.Series.Points[0].Value != 1000 || len(series.Series.Constituents) != 3 {
		t.Fatalf("basket series = %d points from %v", len(series.Series.Points), series.Series.Points)
	}
	var cmp struct {
		Series []struct {
			Key   string `json:"key"`
			Label string `json:"label"`
			Kind  string `json:"kind"`
		} `json:"series"`
	}
	call(http.MethodGet, fmt.Sprintf("/api/v1/charts/compare?symbols=@B%d,^ASPI&range=1Y", b.ID), nil, http.StatusOK, &cmp)
	if len(cmp.Series) != 2 || cmp.Series[0].Label != "Trio" || cmp.Series[0].Kind != "basket" {
		t.Fatalf("compare = %+v", cmp.Series)
	}

	// ---- scanner ----
	rule := scanner.Rule{Combine: "all", Conditions: []scanner.Condition{{
		Left: scanner.Operand{Type: scanner.OperandIndicator, Field: "close"}, Op: scanner.OpGT,
		Right: scanner.Operand{Type: scanner.OperandNumber, Value: 30},
	}}}
	var adhoc scanner.Result
	call(http.MethodPost, "/api/v1/scanner/run", map[string]any{"rule": rule, "universe": map[string]any{"scope": "symbols", "symbols": []string{"AAA", "BBB.N0000", "CCC.N0000"}}}, http.StatusOK, &adhoc)
	if adhoc.AsOf != last || adhoc.Evaluated != 3 || adhoc.Matched != 2 {
		t.Fatalf("ad hoc scan = %+v", adhoc)
	}
	var all scanner.Result
	call(http.MethodPost, "/api/v1/scanner/run", map[string]any{"rule": rule, "universe": map[string]any{"scope": "all"}}, http.StatusOK, &all)
	if all.Universe != 3 {
		t.Fatalf("offline 'all' universe should fall back to stored equities: %d", all.Universe)
	}
	var sr db.ScannerRule
	call(http.MethodPost, "/api/v1/scanner/rules", map[string]any{"name": "Above 30", "rule": rule, "schedule": "after_close", "alert": true,
		"universe": map[string]any{"scope": "symbols", "symbols": []string{"AAA.N0000", "BBB.N0000", "CCC.N0000"}}}, http.StatusOK, &sr)
	var outcome store.ScannerRunOutcome
	call(http.MethodPost, fmt.Sprintf("/api/v1/scanner/rules/%d/run", sr.ID), nil, http.StatusOK, &outcome)
	if outcome.Run.Matched != 2 || outcome.Run.Alerted != 0 {
		t.Fatalf("manual run = %+v", outcome.Run)
	}
	// A scheduled run alerts once on new matches and never twice a session.
	uid := ""
	if rules, err := repo.ScheduledScannerRules(ctx); err != nil || len(rules) != 1 {
		t.Fatalf("scheduled rules = %v %v", rules, err)
	} else {
		uid = rules[0].UserID
	}
	sched, err := st.RunScannerRule(ctx, uid, sr.ID, "schedule", last)
	if err != nil || sched.Run.Alerted != 1 || len(sched.Run.NewSymbols) != 2 {
		t.Fatalf("scheduled run = %+v, %v", sched, err)
	}
	if _, err := st.RunScannerRule(ctx, uid, sr.ID, "schedule", last); !errors.Is(err, db.ErrAlreadyRan) {
		t.Fatalf("second scheduled run err = %v", err)
	}
	var runs struct {
		Runs []db.ScannerRun `json:"runs"`
	}
	call(http.MethodGet, fmt.Sprintf("/api/v1/scanner/rules/%d/runs", sr.ID), nil, http.StatusOK, &runs)
	if len(runs.Runs) != 2 {
		t.Fatalf("runs = %d", len(runs.Runs))
	}
	var one db.ScannerRun
	call(http.MethodGet, fmt.Sprintf("/api/v1/scanner/runs/%d", runs.Runs[0].ID), nil, http.StatusOK, &one)
	if !strings.Contains(string(one.Result), "AAA.N0000") {
		t.Fatalf("run result = %s", one.Result)
	}
	evs, err := repo.ListAlertEvents(ctx, uid, 20, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range evs {
		if e.Source == "scanner" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no scanner notification among %d events", len(evs))
	}

	// ---- workflows ----
	wl, err := repo.CreateWatchlist(ctx, uid, "Workflow out")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	g := workflow.Graph{Version: workflow.GraphVersion, Nodes: []workflow.Node{
		{ID: "src", Kind: workflow.KindSymbols, Params: mk(workflow.SymbolsParams{Symbols: []string{"AAA.N0000", "BBB.N0000", "CCC.N0000"}})},
		{ID: "rule", Kind: workflow.KindRule, Params: mk(workflow.RuleParams{ScannerID: sr.ID})},
		{ID: "rank", Kind: workflow.KindRank, Params: mk(workflow.RankParams{By: scanner.Operand{Type: scanner.OperandIndicator, Field: "close"}, Dir: "desc"})},
		{ID: "top", Kind: workflow.KindTop, Params: mk(workflow.TopParams{N: 1})},
		{ID: "wl", Kind: workflow.KindOutWatchlist, Params: mk(workflow.WatchlistOutParams{ID: wl.ID, Mode: "replace"})},
		{ID: "rep", Kind: workflow.KindOutReport, Params: mk(workflow.ReportParams{Title: "Leader"})},
	}, Edges: []workflow.Edge{{Source: "src", Target: "rule"}, {Source: "rule", Target: "rank"}, {Source: "rank", Target: "top"}, {Source: "top", Target: "wl"}, {Source: "top", Target: "rep"}}}
	call(http.MethodPost, "/api/v1/workflows", map[string]any{"name": "Bad", "graph": workflow.Graph{Version: workflow.GraphVersion}}, http.StatusUnprocessableEntity, nil)
	var wf workflowView
	call(http.MethodPost, "/api/v1/workflows", map[string]any{"name": "Leader", "graph": g, "schedule": "after_close"}, http.StatusOK, &wf)
	if wf.ID == 0 || wf.Schedule != "after_close" || len(wf.Graph.Nodes) != 6 {
		t.Fatalf("workflow = %+v", wf)
	}
	var dry store.WorkflowRunOutcome
	call(http.MethodPost, fmt.Sprintf("/api/v1/workflows/%d/run?dryRun=1", wf.ID), nil, http.StatusOK, &dry)
	if dry.Result.Status != "ok" || !dry.Result.DryRun {
		t.Fatalf("dry run = %+v", dry.Result)
	}
	if _, items, _ := repo.GetWatchlist(ctx, uid, wl.ID); len(items) != 0 {
		t.Fatalf("dry run changed the watchlist: %v", items)
	}
	var live store.WorkflowRunOutcome
	call(http.MethodPost, fmt.Sprintf("/api/v1/workflows/%d/run", wf.ID), nil, http.StatusOK, &live)
	if live.Result.Status != "ok" || len(live.Result.Log) != 6 {
		t.Fatalf("run = %+v", live.Result)
	}
	if _, items, _ := repo.GetWatchlist(ctx, uid, wl.ID); len(items) != 1 || items[0].Symbol != "AAA.N0000" {
		t.Fatalf("watchlist after run = %v", items)
	}
	var wruns struct {
		Runs []db.WorkflowRun `json:"runs"`
	}
	call(http.MethodGet, fmt.Sprintf("/api/v1/workflows/%d/runs", wf.ID), nil, http.StatusOK, &wruns)
	if len(wruns.Runs) != 2 {
		t.Fatalf("workflow runs = %d", len(wruns.Runs))
	}
	rec := c.do(http.MethodGet, fmt.Sprintf("/api/v1/workflow-runs/%d/report.csv", live.Run.ID), "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Leader,AAA.N0000") {
		t.Fatalf("report = %d %q", rec.Code, rec.Body.String())
	}
	var list struct {
		Workflows []workflowView `json:"workflows"`
	}
	call(http.MethodGet, "/api/v1/workflows", nil, http.StatusOK, &list)
	if len(list.Workflows) != 1 || list.Workflows[0].LastStatus != "ok" {
		t.Fatalf("workflows = %+v", list.Workflows)
	}
	call(http.MethodDelete, fmt.Sprintf("/api/v1/workflows/%d", wf.ID), nil, http.StatusOK, nil)
	call(http.MethodDelete, fmt.Sprintf("/api/v1/baskets/%d", b.ID), nil, http.StatusOK, nil)
	call(http.MethodGet, fmt.Sprintf("/api/v1/baskets/%d/series", b.ID), nil, http.StatusNotFound, nil)
}
