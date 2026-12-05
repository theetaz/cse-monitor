package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/research"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Tools added for the persona agents (roadmap 4.5): the scenario engine for the macro strategist
// and the risk manager, and the portfolio diversification report (I11).

func personaTools() []Tool {
	presetIDs := make([]string, 0, len(research.Presets))
	for _, p := range research.Presets {
		presetIDs = append(presetIDs, p.ID)
	}
	return []Tool{
		{
			Name: "cse_scenario", Title: "Scenario engine", Scope: ScopeRead, NeedsDB: true,
			Description: "Estimate how the ASPI, sector indices and stocks move for macro shocks, from sensitivities measured on " +
				"stored history (weekly OLS betas on USD/LKR, Brent, the ASPI and sector indices; event windows around CBSL " +
				"policy-rate changes). Give a preset (" + strings.Join(presetIDs, ", ") + ") or shocks such as " +
				"{factor: usdlkr, size: 10} (per cent; factors aspi, usdlkr, brent, sector with sector code) or {factor: opr, " +
				"size: 100} (basis points). With portfolioId (needs the portfolio:read scope) it also estimates the impact on the " +
				"caller's portfolio. Estimates describe past co-movement, not forecasts.",
			Input: obj(map[string]any{
				"preset":      enum("built-in scenario id", presetIDs...),
				"shocks":      map[string]any{"type": "array", "description": "shocks (instead of a preset), at most 8", "items": obj(map[string]any{"factor": enum("factor", research.FactorASPI, research.FactorUSDLKR, research.FactorBrent, research.FactorOPR, research.FactorSector), "size": num("per cent, or basis points for opr"), "sector": str("sector index code when factor is sector")}, "factor", "size")},
				"symbols":     strList("only report these stocks (default: the 8 largest estimated falls and rises)"),
				"portfolioId": integer("estimate the impact on this portfolio of the caller (0 = all portfolios)", -1, 1<<31-1),
			}),
			Run: scenarioTool,
		},
		{
			Name: "my_portfolio_diversification", Title: "My portfolio diversification", Scope: ScopePortfolio, User: true, NeedsDB: true,
			Description: "Diversification report of the caller's portfolio: value by official CSE sector, business lines from each " +
				"company's stated principal activities (revenue by segment is not parsed), sensitivity to a +10% USD/LKR move from " +
				"the scenario engine, concentration (top holdings, Herfindahl index, effective number of holdings and sectors) and " +
				"heuristic flags. Read-only; reads company profiles only from cache.",
			Input: obj(map[string]any{"portfolioId": integer("only this portfolio (default: all portfolios combined)", 0, 1<<31-1)}),
			Run:   diversificationTool,
		},
	}
}

func scenarioTool(ctx context.Context, env Env, a Args) (any, error) {
	var shocks []research.Shock
	if raw, ok := a["shocks"].([]any); ok {
		for _, it := range raw {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			sa := Args(m)
			sh := research.Shock{Factor: strings.ToLower(sa.String("factor")), Sector: strings.ToUpper(sa.String("sector"))}
			if v := sa.Float("size"); v != nil {
				sh.Size = *v
			} else {
				return nil, fmt.Errorf("shock %q needs a size", sh.Factor)
			}
			shocks = append(shocks, sh)
		}
	}
	var holdings []research.Holding
	pid := -1
	if a.Has("portfolioId") {
		pid = a.Int("portfolioId", -1, -1, 1<<31-1)
	}
	if pid >= 0 {
		if env.UserID == "" || !env.Has(ScopePortfolio) {
			return nil, fmt.Errorf("%w (portfolioId needs %q)", ErrForbidden, ScopePortfolio)
		}
		books, err := env.Store.UserPortfolios(ctx, env.UserID, pid)
		if err != nil {
			return nil, err
		}
		holdings = []research.Holding{}
		for _, b := range books {
			for _, h := range b.Holdings {
				if h.MarketValue > 0 {
					holdings = append(holdings, research.Holding{Symbol: h.Symbol, MarketValue: h.MarketValue})
				}
			}
		}
	}
	v, err := env.Store.RunScenario(ctx, a.String("preset"), shocks, holdings)
	if err != nil {
		return nil, err
	}
	return compactScenario(v, a.List("symbols")), nil
}

type scenarioLine struct {
	Code        string   `json:"code"`
	Name        string   `json:"name,omitempty"`
	Sector      string   `json:"sector,omitempty"`
	Impact      *float64 `json:"impactPct"`
	SectorLevel bool     `json:"sectorLevel,omitempty"`
	LowConf     bool     `json:"lowConfidence,omitempty"`
}

func line(im research.Impact) scenarioLine {
	return scenarioLine{Code: im.Code, Name: im.Name, Sector: im.Sector, Impact: im.Impact, SectorLevel: im.SectorLevel, LowConf: im.LowConf}
}

// compactScenario keeps what a model needs: the shocks, the ASPI and sector estimates, a few
// stocks and the portfolio impact.
func compactScenario(v store.ScenarioView, symbols []string) map[string]any {
	sectors := make([]scenarioLine, 0, len(v.Sectors))
	for _, s := range v.Sectors {
		sectors = append(sectors, line(s))
	}
	var stocks []scenarioLine
	if len(symbols) > 0 {
		want := map[string]bool{}
		for _, s := range symbols {
			u := strings.ToUpper(strings.TrimSpace(s))
			want[u] = true
			if !strings.Contains(u, ".") {
				want[u+".N0000"] = true
			}
		}
		for _, s := range v.Stocks {
			if want[strings.ToUpper(s.Code)] {
				stocks = append(stocks, line(s))
			}
		}
	} else {
		var measured []research.Impact
		for _, s := range v.Stocks {
			if s.Impact != nil {
				measured = append(measured, s)
			}
		}
		sort.Slice(measured, func(i, j int) bool { return *measured[i].Impact < *measured[j].Impact })
		for i, s := range measured {
			if i < 8 || i >= len(measured)-8 {
				stocks = append(stocks, line(s))
			}
		}
	}
	out := map[string]any{"shocks": v.Labels, "aspi": line(v.ASPI), "sectors": sectors, "stocks": stocks,
		"factors": v.Factors, "basis": research.ScenarioBasis, "notes": v.Notes}
	if v.Preset != nil {
		out["preset"] = map[string]any{"id": v.Preset.ID, "title": v.Preset.Title, "channels": v.Preset.Channels}
	}
	if v.Portfolio != nil {
		out["portfolio"] = v.Portfolio
	}
	return out
}

func diversificationTool(ctx context.Context, env Env, a Args) (any, error) {
	v, err := env.Store.PortfolioDiversification(ctx, env.UserID, int64(a.Int("portfolioId", 0, 0, 1<<31-1)), false)
	if err != nil {
		return nil, err
	}
	return v, nil
}
