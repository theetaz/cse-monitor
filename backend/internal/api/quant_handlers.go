package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
	"github.com/theetaz/cse-monitor/backend/internal/quant"
	"github.com/theetaz/cse-monitor/backend/internal/scanner"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/workflow"
)

// registerQuantRoutes mounts the quant lab (Monte Carlo, optimiser, stress
// tests, custom baskets, DCA and average cost), the end-of-day scanner and
// server-side workflows (roadmap 4.2 and 4.3).
func (s *Server) registerQuantRoutes() {
	m := s.mux
	m.HandleFunc("POST /api/v1/portfolios/{id}/montecarlo", s.handlePortfolioMonteCarlo)
	m.HandleFunc("POST /api/v1/portfolios/{id}/optimise", s.handlePortfolioOptimise)
	m.HandleFunc("POST /api/v1/portfolios/{id}/stress", s.handlePortfolioStress)
	m.HandleFunc("POST /api/v1/quant/optimise", s.handleUniverseOptimise)
	m.HandleFunc("GET /api/v1/quant/scenarios", s.handleStressScenarios)
	m.HandleFunc("POST /api/v1/quant/avg-cost", s.handleAverageCost)
	m.HandleFunc("POST /api/v1/quant/dca", s.handleDCA)

	m.HandleFunc("GET /api/v1/baskets", s.handleListBaskets)
	m.HandleFunc("POST /api/v1/baskets", s.handleSaveBasket)
	m.HandleFunc("POST /api/v1/baskets/preview", s.handlePreviewBasket)
	m.HandleFunc("POST /api/v1/baskets/{id}", s.handleSaveBasket)
	m.HandleFunc("DELETE /api/v1/baskets/{id}", s.handleDeleteBasket)
	m.HandleFunc("GET /api/v1/baskets/{id}/series", s.handleBasketSeries)

	m.HandleFunc("GET /api/v1/scanner/catalog", s.handleScannerCatalog)
	m.HandleFunc("POST /api/v1/scanner/run", s.handleAdhocScan)
	m.HandleFunc("GET /api/v1/scanner/rules", s.handleListScannerRules)
	m.HandleFunc("POST /api/v1/scanner/rules", s.handleSaveScannerRule)
	m.HandleFunc("POST /api/v1/scanner/rules/{id}", s.handleSaveScannerRule)
	m.HandleFunc("DELETE /api/v1/scanner/rules/{id}", s.handleDeleteScannerRule)
	m.HandleFunc("POST /api/v1/scanner/rules/{id}/run", s.handleRunScannerRule)
	m.HandleFunc("GET /api/v1/scanner/rules/{id}/runs", s.handleScannerRuns)
	m.HandleFunc("GET /api/v1/scanner/runs/{id}", s.handleScannerRun)

	m.HandleFunc("GET /api/v1/workflows/catalog", s.handleWorkflowCatalog)
	m.HandleFunc("GET /api/v1/workflows", s.handleListWorkflowDefs)
	m.HandleFunc("POST /api/v1/workflows", s.handleSaveWorkflowDef)
	m.HandleFunc("POST /api/v1/workflows/{id}", s.handleSaveWorkflowDef)
	m.HandleFunc("DELETE /api/v1/workflows/{id}", s.handleDeleteWorkflowDef)
	m.HandleFunc("POST /api/v1/workflows/{id}/run", s.handleRunWorkflow)
	m.HandleFunc("GET /api/v1/workflows/{id}/runs", s.handleWorkflowRuns)
	m.HandleFunc("GET /api/v1/workflow-runs/{id}", s.handleWorkflowRun)
	m.HandleFunc("GET /api/v1/workflow-runs/{id}/report.csv", s.handleWorkflowRunReport)
}

const quantTimeout = 45 * time.Second

// writeQuantErr maps store errors: bad input → 422, missing → 404.
func writeQuantErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrBadQuantInput):
		writeError(w, http.StatusUnprocessableEntity, strings.TrimPrefix(err.Error(), store.ErrBadQuantInput.Error()+": "))
	case errors.Is(err, store.ErrNoDatabase):
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required")
	case errors.Is(err, db.ErrAlreadyRan):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "the calculation took too long; try fewer stocks or paths")
	default:
		writeRepoErr(w, err)
	}
}

// resolveUniverse maps short tickers ("JKH") in an explicit symbol list to
// full CSE symbols before the universe is resolved.
func (s *Server) resolveUniverse(ctx context.Context, uid string, u store.ScanUniverse) ([]string, error) {
	for i, sym := range u.Symbols {
		u.Symbols[i] = s.resolveSymbol(sym)
	}
	return s.store.ResolveUniverse(ctx, uid, u)
}

// ---- portfolio maths ----

// bookPositions values a portfolio's open positions at live (or latest
// stored) prices.
func (s *Server) bookPositions(w http.ResponseWriter, r *http.Request) (*db.Repo, string, []quant.Position, []quant.StressHolding, bool) {
	repo, uid, bk, ok := s.bookFromRequest(w, r, false)
	if !ok {
		return nil, "", nil, nil, false
	}
	sum := bk.summary(s)
	var pos []quant.Position
	var hold []quant.StressHolding
	for _, h := range sum.Holdings {
		if h.Shares <= 1e-9 || h.MarketValue <= 0 {
			continue
		}
		pos = append(pos, quant.Position{Symbol: h.Symbol, Value: h.MarketValue})
		hold = append(hold, quant.StressHolding{Symbol: h.Symbol, Sector: h.Sector, Value: h.MarketValue})
	}
	return repo, uid, pos, hold, true
}

func (s *Server) handlePortfolioMonteCarlo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		quant.MCRequest
		LookbackDays int `json:"lookbackDays"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	_, _, pos, _, ok := s.bookPositions(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	res, err := s.store.PortfolioMonteCarlo(ctx, pos, body.LookbackDays, body.MCRequest)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type optimiseBody struct {
	Objective       string              `json:"objective"`
	MaxWeightPct    float64             `json:"maxWeightPct"`
	LiquidityDays   *float64            `json:"liquidityDays"`
	Capital         float64             `json:"capital"`
	RiskFreePct     *float64            `json:"riskFreePct"`
	LookbackDays    int                 `json:"lookbackDays"`
	Universe        *store.ScanUniverse `json:"universe,omitempty"`
	IncludeHoldings *bool               `json:"includeHoldings,omitempty"`
}

func (b optimiseBody) validate() error {
	switch b.Objective {
	case "", quant.ObjMinVariance, quant.ObjMaxSharpe, quant.ObjRiskParity:
	default:
		return errors.New("objective must be min_variance, max_sharpe or risk_parity")
	}
	if b.MaxWeightPct < 0 || b.MaxWeightPct > 100 {
		return errors.New("maxWeightPct must be between 0 and 100")
	}
	if b.LiquidityDays != nil && (*b.LiquidityDays < 0 || *b.LiquidityDays > 250) {
		return errors.New("liquidityDays must be between 0 and 250")
	}
	if b.Capital < 0 {
		return errors.New("capital cannot be negative")
	}
	return nil
}

func (b optimiseBody) request() quant.OptRequest {
	req := quant.OptRequest{Objective: b.Objective, MaxWeight: b.MaxWeightPct / 100, Capital: b.Capital, RiskFreePct: b.RiskFreePct}
	if b.RiskFreePct != nil {
		req.RiskFreeLabel = "user input"
	}
	req.LiquidityDays = 5
	if b.LiquidityDays != nil {
		req.LiquidityDays = *b.LiquidityDays
	}
	return req
}

func (s *Server) handlePortfolioOptimise(w http.ResponseWriter, r *http.Request) {
	var body optimiseBody
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	if err := body.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_, uid, pos, _, ok := s.bookPositions(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	in := store.OptimiseInput{Holdings: pos, LookbackDays: body.LookbackDays, Request: body.request()}
	if body.Universe != nil {
		syms, err := s.resolveUniverse(ctx, uid, *body.Universe)
		if err != nil {
			writeQuantErr(w, err)
			return
		}
		in.Universe = syms
	}
	res, err := s.store.Optimise(ctx, in)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUniverseOptimise(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body optimiseBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.Universe == nil {
		writeError(w, http.StatusBadRequest, "universe is required")
		return
	}
	if err := body.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	syms, err := s.resolveUniverse(ctx, uid, *body.Universe)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	res, err := s.store.Optimise(ctx, store.OptimiseInput{Universe: syms, LookbackDays: body.LookbackDays, Request: body.request()})
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePortfolioStress(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Windows     int          `json:"windows"`
		ScenarioIDs []string     `json:"scenarioIds"`
		Custom      *quant.Shock `json:"custom"`
		CustomName  string       `json:"customName"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
	}
	_, _, _, hold, ok := s.bookPositions(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	rep, err := s.store.StressTest(ctx, store.StressRequest{Holdings: hold, Windows: body.Windows, ScenarioIDs: body.ScenarioIDs, Custom: body.Custom, CustomName: body.CustomName})
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleStressScenarios(w http.ResponseWriter, r *http.Request) {
	scs, err := s.store.StressScenarios(r.Context())
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenarios": scs})
}

func (s *Server) handleAverageCost(w http.ResponseWriter, r *http.Request) {
	var body quant.AvgCostRequest
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	res, err := quant.AverageCost(body)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDCA(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	var body quant.DCARequest
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	body.Symbol = s.resolveSymbol(body.Symbol)
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	res, err := s.store.SimulateDCA(ctx, body)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- baskets ----

func (s *Server) cleanBasket(b *db.Basket) error {
	name, ok := cleanName(b.Name)
	if !ok {
		return errors.New("name must be 1 to 60 characters")
	}
	b.Name = name
	spec := quant.NormalizeBasketSpec(quant.BasketSpec{Weighting: b.Weighting, Rebalance: b.Rebalance, BaseDate: b.BaseDate})
	if b.Weighting != "" && spec.Weighting != b.Weighting {
		return errors.New("weighting must be equal, mcap or float")
	}
	if b.Rebalance != "" && spec.Rebalance != b.Rebalance {
		return errors.New("rebalance must be none, monthly or quarterly")
	}
	if b.BaseDate != "" {
		if _, err := time.Parse("2006-01-02", b.BaseDate); err != nil {
			return errors.New("baseDate must be YYYY-MM-DD")
		}
	}
	b.Weighting, b.Rebalance = spec.Weighting, spec.Rebalance
	seen := map[string]bool{}
	var syms []string
	for _, sym := range b.Symbols {
		sym = s.resolveSymbol(sym)
		if sym != "" && !seen[sym] {
			seen[sym] = true
			syms = append(syms, sym)
		}
	}
	if len(syms) == 0 {
		return errors.New("add at least one symbol")
	}
	if len(syms) > store.MaxBasketSymbols {
		return fmt.Errorf("at most %d symbols", store.MaxBasketSymbols)
	}
	b.Symbols = syms
	return nil
}

func (s *Server) handleListBaskets(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"baskets": []any{}, "personal": false})
		return
	}
	list, err := repo.ListBaskets(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"baskets": list, "personal": true})
}

func (s *Server) handleSaveBasket(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var b db.Basket
	if err := decodeJSON(r, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	b.ID = 0
	if r.PathValue("id") != "" {
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid basket id")
			return
		}
		b.ID = id
	}
	if err := s.cleanBasket(&b); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := repo.SaveBasket(r.Context(), uid, b)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteBasket(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid basket id")
		return
	}
	if err := repo.DeleteBasket(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleBasketSeries(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid basket id")
		return
	}
	b, err := repo.GetBasket(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	res, err := s.store.BasketSeries(ctx, b)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"basket": b, "series": res})
}

func (s *Server) handlePreviewBasket(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	var b db.Basket
	if err := decodeJSON(r, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(b.Name) == "" {
		b.Name = "Preview"
	}
	if err := s.cleanBasket(&b); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	res, err := s.store.BasketSeries(ctx, b)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"basket": b, "series": res})
}

// basketCompareInput loads a saved basket ("@B<id>") as a compare series.
func (s *Server) basketCompareInput(r *http.Request, key string) prices.CompareInput {
	in := prices.CompareInput{Key: key, Label: key, Kind: "basket"}
	id, err := strconv.ParseInt(strings.TrimPrefix(key, "@B"), 10, 64)
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if err != nil || id <= 0 || repo == nil || uid == "" {
		return in
	}
	b, err := repo.GetBasket(r.Context(), uid, id)
	if err != nil {
		return in
	}
	in.Label = b.Name
	res, err := s.store.BasketSeries(r.Context(), b)
	if err != nil {
		return in
	}
	for _, p := range res.Points {
		in.Bars = append(in.Bars, ta.Bar{Time: p.Date, Close: p.Value, High: p.Value, Low: p.Value})
	}
	return in
}

// ---- scanner ----

type presetRef struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

func presetRefs() []presetRef {
	out := make([]presetRef, 0, len(screener.Presets))
	for _, p := range screener.Presets {
		out = append(out, presetRef{p.ID, p.Label, p.Group, p.Description})
	}
	return out
}

func (s *Server) handleScannerCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"fields":  scanner.Fields,
		"metrics": screener.Metrics,
		"ops": []map[string]string{
			{"op": scanner.OpGT, "label": ">"}, {"op": scanner.OpGTE, "label": "≥"},
			{"op": scanner.OpLT, "label": "<"}, {"op": scanner.OpLTE, "label": "≤"},
			{"op": scanner.OpCrossesAbove, "label": "crosses above"}, {"op": scanner.OpCrossesBelow, "label": "crosses below"},
		},
		"presets": presetRefs(),
		"limits":  map[string]int{"conditions": scanner.MaxConditions, "within": scanner.MaxWithin, "period": scanner.MaxPeriod, "symbols": store.MaxScanSymbols},
	})
}

func (s *Server) handleAdhocScan(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Rule     scanner.Rule       `json:"rule"`
		Universe store.ScanUniverse `json:"universe"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	syms, err := s.resolveUniverse(ctx, uid, body.Universe)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	res, err := s.store.Scan(ctx, body.Rule, syms)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListScannerRules(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"rules": []any{}, "personal": false})
		return
	}
	list, err := repo.ListScannerRules(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": list, "personal": true})
}

func (s *Server) handleSaveScannerRule(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Name     string             `json:"name"`
		Rule     scanner.Rule       `json:"rule"`
		Universe store.ScanUniverse `json:"universe"`
		Schedule string             `json:"schedule"`
		Alert    bool               `json:"alert"`
		Push     *bool              `json:"push"`
		Channels []string           `json:"channels"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	sr := db.ScannerRule{Alert: body.Alert, Push: true, Channels: body.Channels}
	if body.Push != nil {
		sr.Push = *body.Push
	}
	if r.PathValue("id") != "" {
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid rule id")
			return
		}
		sr.ID = id
	}
	name, ok := cleanName(body.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "name must be 1 to 60 characters")
		return
	}
	sr.Name = name
	if err := scanner.Normalize(&body.Rule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	for i, sym := range body.Universe.Symbols {
		body.Universe.Symbols[i] = s.resolveSymbol(sym)
	}
	if err := store.NormalizeUniverse(&body.Universe); err != nil {
		writeQuantErr(w, err)
		return
	}
	switch body.Schedule {
	case "", "manual":
		sr.Schedule = "manual"
	case "after_close":
		sr.Schedule = "after_close"
	default:
		writeError(w, http.StatusBadRequest, "schedule must be manual or after_close")
		return
	}
	if sr.Channels == nil {
		sr.Channels = []string{}
	}
	sr.Rule, _ = json.Marshal(body.Rule)
	sr.Universe, _ = json.Marshal(body.Universe)
	saved, err := repo.SaveScannerRule(r.Context(), uid, sr)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteScannerRule(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid rule id")
		return
	}
	if err := repo.DeleteScannerRule(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleRunScannerRule(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid rule id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	out, err := s.store.RunScannerRule(ctx, uid, id, "manual", "")
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleScannerRuns(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid rule id")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	runs, err := repo.ListScannerRuns(r.Context(), uid, id, limit, false)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleScannerRun(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	run, err := repo.GetScannerRun(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// ---- workflows ----

func (s *Server) handleWorkflowCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"nodes":   workflow.Catalog,
		"presets": presetRefs(),
		"limits":  map[string]int{"nodes": workflow.MaxNodes, "edges": workflow.MaxEdges},
	})
}

// workflowView is a saved workflow with its graph upgraded and validated.
type workflowView struct {
	db.WorkflowDef
	Graph   workflow.Graph `json:"graph"`
	Invalid string         `json:"invalid,omitempty"`
}

func viewWorkflow(wf db.WorkflowDef) workflowView {
	v := workflowView{WorkflowDef: wf}
	g, err := store.ParseWorkflowGraph(wf.Graph)
	if err != nil {
		v.Invalid = strings.TrimPrefix(err.Error(), store.ErrBadQuantInput.Error()+": ")
		_ = json.Unmarshal(wf.Graph, &g)
	}
	if g.Nodes == nil {
		g.Nodes = []workflow.Node{}
	}
	if g.Edges == nil {
		g.Edges = []workflow.Edge{}
	}
	v.Graph = g
	v.WorkflowDef.Graph = nil
	return v
}

func (s *Server) handleListWorkflowDefs(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"workflows": []any{}, "personal": false})
		return
	}
	list, err := repo.ListWorkflowDefs(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	out := make([]workflowView, 0, len(list))
	for _, wf := range list {
		out = append(out, viewWorkflow(wf))
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflows": out, "personal": true})
}

func (s *Server) handleSaveWorkflowDef(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		ID          int64           `json:"id"`
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Graph       json.RawMessage `json:"graph"`
		Schedule    string          `json:"schedule"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	wf := db.WorkflowDef{ID: body.ID}
	if r.PathValue("id") != "" {
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid workflow id")
			return
		}
		wf.ID = id
	}
	name, ok := cleanName(body.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "name must be 1 to 60 characters")
		return
	}
	wf.Name = name
	wf.Description = strings.TrimSpace(body.Description)
	if len([]rune(wf.Description)) > 500 {
		writeError(w, http.StatusBadRequest, "description is limited to 500 characters")
		return
	}
	switch body.Schedule {
	case "", "manual":
		wf.Schedule = "manual"
	case "after_close":
		wf.Schedule = "after_close"
	default:
		writeError(w, http.StatusBadRequest, "schedule must be manual or after_close")
		return
	}
	if len(body.Graph) == 0 {
		writeError(w, http.StatusBadRequest, "graph is required")
		return
	}
	g, err := store.ParseWorkflowGraph(body.Graph)
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	wf.Graph, _ = json.Marshal(g)
	saved, err := repo.SaveWorkflowDef(r.Context(), uid, wf)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, viewWorkflow(saved))
}

func (s *Server) handleDeleteWorkflowDef(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid workflow id")
		return
	}
	if err := repo.DeleteWorkflowDef(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleRunWorkflow(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid workflow id")
		return
	}
	trigger := "manual"
	if r.URL.Query().Get("dryRun") == "1" || r.URL.Query().Get("dryRun") == "true" {
		trigger = "test"
	}
	ctx, cancel := context.WithTimeout(r.Context(), quantTimeout)
	defer cancel()
	out, err := s.store.RunWorkflow(ctx, uid, id, trigger, "")
	if err != nil {
		writeQuantErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid workflow id")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	runs, err := repo.ListWorkflowRuns(r.Context(), uid, id, limit)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleWorkflowRun(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	run, err := repo.GetWorkflowRun(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// handleWorkflowRunReport exports a run's report outputs as CSV.
func (s *Server) handleWorkflowRunReport(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	run, err := repo.GetWorkflowRun(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var outs []workflow.Output
	_ = json.Unmarshal(run.Outputs, &outs)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="workflow-run-%d.csv"`, run.ID))
	cw := csv.NewWriter(w)
	// One row per item; value columns are the union of labels in order seen.
	var labels []string
	seen := map[string]bool{}
	for _, o := range outs {
		for _, it := range o.Items {
			for _, v := range it.Values {
				if !seen[v.Label] {
					seen[v.Label] = true
					labels = append(labels, v.Label)
				}
			}
		}
	}
	_ = cw.Write(append([]string{"output", "symbol"}, labels...))
	for _, o := range outs {
		title := o.Title
		if title == "" {
			title = o.Label
		}
		for _, it := range o.Items {
			row := []string{title, it.Symbol}
			vals := map[string]string{}
			for _, v := range it.Values {
				if v.Value != nil {
					vals[v.Label] = strconv.FormatFloat(*v.Value, 'f', -1, 64)
				}
			}
			for _, l := range labels {
				row = append(row, vals[l])
			}
			_ = cw.Write(row)
		}
	}
	cw.Flush()
}
