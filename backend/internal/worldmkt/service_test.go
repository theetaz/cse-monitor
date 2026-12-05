package worldmkt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// memRepo is an in-memory Repo.
type memRepo struct {
	obs   map[string]map[string]db.MacroObservation
	trade map[int][]db.TradeFlow
}

func newMemRepo() *memRepo {
	return &memRepo{obs: map[string]map[string]db.MacroObservation{}, trade: map[int][]db.TradeFlow{}}
}

func (m *memRepo) UpsertMacroObservations(_ context.Context, list []db.MacroObservation) error {
	for _, o := range list {
		if m.obs[o.SeriesID] == nil {
			m.obs[o.SeriesID] = map[string]db.MacroObservation{}
		}
		m.obs[o.SeriesID][o.ObsDate] = o
	}
	return nil
}

func (m *memRepo) MacroSeries(_ context.Context, id string, limit int) ([]db.MacroObservation, error) {
	var out []db.MacroObservation
	for _, o := range m.obs[id] {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ObsDate > out[j].ObsDate })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memRepo) MacroSeriesByPrefix(ctx context.Context, prefix string, per int) (map[string][]db.MacroObservation, error) {
	out := map[string][]db.MacroObservation{}
	for id := range m.obs {
		if strings.HasPrefix(id, prefix) {
			out[id], _ = m.MacroSeries(ctx, id, per)
		}
	}
	return out, nil
}

func (m *memRepo) ReplaceTradeFlows(_ context.Context, year int, flow, kind string, rows []db.TradeFlow) error {
	keep := m.trade[year][:0:0]
	for _, t := range m.trade[year] {
		if t.Flow != flow || t.Kind != kind {
			keep = append(keep, t)
		}
	}
	for _, t := range rows {
		t.FetchedAt = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
		keep = append(keep, t)
	}
	m.trade[year] = keep
	return nil
}

func (m *memRepo) TradeYears(context.Context) ([]int, error) {
	var ys []int
	for y := range m.trade {
		ys = append(ys, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ys)))
	return ys, nil
}

func (m *memRepo) ListTradeFlows(_ context.Context, year int) ([]db.TradeFlow, error) {
	out := append([]db.TradeFlow(nil), m.trade[year]...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ValueUSD > out[j].ValueUSD })
	return out, nil
}

func testServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/tt", func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || len(r.FormValue("chk_cur[]")) == 0 {
			http.Error(w, "bad form", 400)
			return
		}
		_, _ = w.Write(readFixture(t, "cbsl_tt_results.html"))
	})
	mux.HandleFunc("/fred", func(w http.ResponseWriter, r *http.Request) {
		calls++
		id := r.URL.Query().Get("id")
		switch id {
		case "DEXINUS":
			_, _ = w.Write([]byte("observation_date,DEXINUS\n2026-12-03,88.0\n2026-12-04,88.5\n"))
		case "SPASTT01INM661N":
			_, _ = w.Write([]byte("observation_date,X\n2026-09-01,270\n2026-10-01,267.4428\n"))
		default:
			_, _ = w.Write([]byte("observation_date," + id + "\n2026-12-03,100\n2026-12-04,.\n2026-12-05,105\n"))
		}
	})
	mux.HandleFunc("/wei", func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`<a href="/sites/default/files/cbslweb_documents/statistics/wei/WEI_20261204_e.pdf">x</a>`))
	})
	mux.HandleFunc("/sites/", func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte("%PDF-1.4 stub"))
	})
	mux.HandleFunc("/comtrade", func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if q.Get("period") != "2024" && q.Get("period") != "2025" && q.Get("period") != "2023" {
			http.Error(w, "unexpected period", 400)
			return
		}
		if q.Get("period") == "2025" {
			_, _ = w.Write([]byte(`{"count":0,"data":[]}`))
			return
		}
		if q.Get("cmdCode") == "AG2" {
			_, _ = w.Write(readFixture(t, "comtrade_products_x_2024.json"))
			return
		}
		_, _ = w.Write(readFixture(t, "comtrade_partners_x_2024.json"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

func testService(t *testing.T, srv *httptest.Server, repo Repo) *Service {
	t.Helper()
	t.Setenv("WORLDMKT_MIN_REQUEST_INTERVAL_MS", "0")
	now := func() time.Time { return time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC) }
	c := NewClient().WithURLs(URLs{CBSLTT: srv.URL + "/tt", FREDCSV: srv.URL + "/fred", WEIPage: srv.URL + "/wei",
		ComtradePreview: srv.URL + "/comtrade"}).WithClock(now)
	c.PDFText = func(context.Context, []byte) (string, error) {
		return string(readFixture(t, "wei_20261204_highlights.txt")), nil
	}
	return NewService(repo, c).WithClock(now)
}

func TestSyncFXAndBoard(t *testing.T) {
	srv, calls := testServer(t)
	repo := newMemRepo()
	svc := testService(t, srv, repo)
	if err := svc.SyncFX(context.Background()); err != nil {
		t.Fatal(err)
	}
	if *calls != 1+len(FREDSpecs) {
		t.Fatalf("requests = %d, want %d", *calls, 1+len(FREDSpecs))
	}
	// INR/LKR from the TT USD mid: 2026-12-03 mid (328.5395+337.4844)/2 = 333.012,
	// / 88 = 3.7842; 2026-12-04 mid 332.9789 / 88.5 = 3.7625.
	inr, _ := repo.MacroSeries(context.Background(), SeriesINRLKR, 5)
	if len(inr) != 2 || inr[0].Value != 3.7625 || inr[1].Value != 3.7842 {
		t.Fatalf("inr cross = %+v", inr)
	}
	india, _ := repo.MacroSeries(context.Background(), "wm.idx.india_oecd", 5)
	if len(india) != 2 || india[0].ObsDate != "2026-10-31" {
		t.Fatalf("monthly FRED dates must move to the month end: %+v", india)
	}

	b, err := svc.Board(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var usd, sp BoardItem
	for _, g := range b.Groups {
		for _, it := range g.Items {
			switch it.ID {
			case TTSeriesID("USD"):
				usd = it
			case "wm.idx.sp500":
				sp = it
			}
		}
	}
	if usd.Value == nil || *usd.Value != 332.9789 || usd.Extra["buy"] != 328.5068 || usd.Extra["sell"] != 337.451 || usd.AsOf != "2026-12-04" {
		t.Fatalf("usd item = %+v", usd)
	}
	// 100 -> 105 (the "." holiday row is skipped): +5, +5%.
	if sp.Value == nil || *sp.Value != 105 || *sp.Change != 5 || *sp.ChangePct != 5 || sp.Stale {
		t.Fatalf("sp500 item = %+v", sp)
	}
	if len(b.Gaps) == 0 {
		t.Fatal("gaps must be reported")
	}
}

func TestSyncWEIHighlightsAndFoodView(t *testing.T) {
	srv, _ := testServer(t)
	repo := newMemRepo()
	svc := testService(t, srv, repo)
	if err := svc.SyncWEIHighlights(context.Background()); err != nil {
		t.Fatal(err)
	}
	v, err := svc.FoodTourism(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Tourism.Latest == nil || v.Tourism.Latest.Value != 220539 {
		t.Fatalf("latest = %+v", v.Tourism.Latest)
	}
	// (220539 - 168625) / 168625 = 30.79 %; (220539 - 212906) / 212906 = 3.59 %.
	if v.Tourism.MoMPct == nil || *v.Tourism.MoMPct != 30.79 || v.Tourism.YoYPct == nil || *v.Tourism.YoYPct != 3.59 {
		t.Fatalf("mom=%v yoy=%v", v.Tourism.MoMPct, v.Tourism.YoYPct)
	}
	if v.Tourism.YTD != nil {
		t.Fatal("year to date must be withheld when months are missing")
	}
	if len(v.FoodInflation.Food) != 1 || v.FoodInflation.Food[0].Value != 11.4 {
		t.Fatalf("food inflation = %+v", v.FoodInflation.Food)
	}
	if v.Retail.Reason == "" || len(v.Retail.Items) != 0 {
		t.Fatal("empty retail prices must carry a reason")
	}
}

func TestFoodViewRetailChanges(t *testing.T) {
	repo := newMemRepo()
	id := FoodSeriesID("Rice (white)")
	_ = repo.UpsertMacroObservations(context.Background(), []db.MacroObservation{
		{SeriesID: id, ObsDate: "2024-09-15", Value: 200, Label: "Rice (white) | cereals and tubers", Unit: "lkr_per_kg"},
		{SeriesID: id, ObsDate: "2025-08-15", Value: 240, Label: "Rice (white) | cereals and tubers", Unit: "lkr_per_kg"},
		{SeriesID: id, ObsDate: "2025-09-15", Value: 250, Label: "Rice (white) | cereals and tubers", Unit: "lkr_per_kg"},
	})
	svc := NewService(repo, NewClient()).WithClock(func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) })
	v, err := svc.FoodTourism(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Retail.Items) != 1 {
		t.Fatalf("items = %+v", v.Retail.Items)
	}
	it := v.Retail.Items[0]
	// MoM (250-240)/240 = 4.17 %; YoY (250-200)/200 = 25 %.
	if it.Commodity != "Rice (white)" || it.Category != "cereals and tubers" || *it.MoMPct != 4.17 || *it.YoYPct != 25 {
		t.Fatalf("item = %+v mom=%v yoy=%v", it, *it.MoMPct, *it.YoYPct)
	}
	if !v.Retail.Stale || v.Retail.AsOf != "2025-09-15" {
		t.Fatalf("a 14-month-old price must be flagged stale: %+v", v.Retail)
	}
}

func TestSyncTradeAndView(t *testing.T) {
	srv, calls := testServer(t)
	repo := newMemRepo()
	svc := testService(t, srv, repo)
	if err := svc.SyncTrade(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Probe 2025 (empty), 2024 partners X (reused), then 3 more for 2024 and 4 for 2023.
	if *calls != 1+1+3+4 {
		t.Fatalf("requests = %d", *calls)
	}
	universe := []ListedCompany{{Symbol: "TPL.N0000", Name: "Talawakelle Tea Estates", Sector: "Food, Beverage & Tobacco", MarketCap: 5e9}}
	v, err := svc.Trade(context.Background(), universe, 5)
	if err != nil {
		t.Fatal(err)
	}
	if v.Year != 2024 || v.PrevYear != 2023 {
		t.Fatalf("years = %d/%d", v.Year, v.PrevYear)
	}
	if v.Exports.TotalUSD == nil || *v.Exports.TotalUSD != 12109626421.072 {
		t.Fatalf("total = %v", v.Exports.TotalUSD)
	}
	if len(v.Exports.Partners) != 5 || v.Exports.Partners[0].ISO3 != "USA" {
		t.Fatalf("partners = %+v", v.Exports.Partners)
	}
	// 2882245427.467 / 12109626421.072 = 23.80 %.
	if v.Exports.Partners[0].SharePct != 23.8 {
		t.Fatalf("share = %v", v.Exports.Partners[0].SharePct)
	}
	var tea *TradeEntry
	for i := range v.Exports.Products {
		if v.Exports.Products[i].Code == "09" {
			tea = &v.Exports.Products[i]
		}
	}
	if tea == nil || tea.Exposure == nil || tea.Exposure.Companies[0].Symbol != "TPL.N0000" {
		t.Fatalf("tea exposure = %+v", tea)
	}
	if v.Exports.Partners[0].YoYPct == nil || *v.Exports.Partners[0].YoYPct != 0 {
		t.Fatal("same fixture for both years: yoy must be 0")
	}
}

func TestServiceWithoutRepo(t *testing.T) {
	svc := NewService(nil, NewClient())
	if err := svc.SyncFX(context.Background()); err == nil {
		t.Fatal("want error without a repository")
	}
}

func TestClientRetriesRateLimit(t *testing.T) {
	t.Setenv("WORLDMKT_MIN_REQUEST_INTERVAL_MS", "0")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits == 1 {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write(readFixture(t, "comtrade_products_x_2024.json"))
	}))
	defer srv.Close()
	c := NewClient().WithURLs(URLs{ComtradePreview: srv.URL})
	rows, err := c.FetchComtrade(context.Background(), 2024, FlowExport, KindProduct)
	if err != nil || len(rows) == 0 || hits != 2 {
		t.Fatalf("rows=%d hits=%d err=%v", len(rows), hits, err)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer srv2.Close()
	if _, err := NewClient().WithURLs(URLs{ComtradePreview: srv2.URL}).FetchComtrade(context.Background(), 2024, FlowExport, KindProduct); err == nil {
		t.Fatal("404 must fail without retry")
	}
}
