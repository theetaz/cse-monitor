package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/diversify"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/research"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// AI portfolio diversification (roadmap 4.5, matrix I11): the user's holdings from the trade
// ledger, official sectors, stated principal activities from CSE company profiles, USD/LKR
// sensitivities from the scenario engine and concentration, as a structured report that needs
// no model, plus an AI narrative over the same facts when a model is configured.

// DiversificationFXShock is the USD/LKR move the FX view estimates, per cent (rupee depreciation).
const DiversificationFXShock = 10.0

// MaxActivityFetches bounds the company profiles one report may request from CSE; the rest are
// read from the cache or reported as not loaded.
const MaxActivityFetches = 5

// PortfolioRef names a portfolio.
type PortfolioRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// DiversificationView is the report for one portfolio or all of the user's portfolios.
type DiversificationView struct {
	diversify.Report
	PortfolioID int64          `json:"portfolioId"` // 0: all portfolios combined
	Portfolios  []PortfolioRef `json:"portfolios"`
	Warnings    []string       `json:"warnings,omitempty"`
}

// PortfolioDiversification builds the report. portfolioID 0 combines every portfolio.
// fetchActivities allows up to MaxActivityFetches company-profile requests to CSE (through the
// shared rate limiter); tools pass false so an agent loop never calls upstream.
func (s *MarketStore) PortfolioDiversification(ctx context.Context, userID string, portfolioID int64, fetchActivities bool) (*DiversificationView, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	books, err := s.UserPortfolios(ctx, userID, int(portfolioID))
	if err != nil {
		return nil, err
	}
	if portfolioID > 0 && len(books) == 0 {
		return nil, db.ErrNotFound
	}
	v := &DiversificationView{PortfolioID: portfolioID, Portfolios: []PortfolioRef{}}
	title := "All portfolios"
	var positions []diversify.Position
	var holdings []research.Holding
	for _, b := range books {
		v.Portfolios = append(v.Portfolios, PortfolioRef{ID: b.ID, Name: b.Name})
		if portfolioID > 0 {
			title = b.Name
		}
		for _, w := range b.Warnings {
			v.Warnings = append(v.Warnings, b.Name+": "+w)
		}
		for _, h := range b.Holdings {
			if h.Shares <= 0 {
				continue
			}
			p := diversify.Position{Symbol: strings.ToUpper(h.Symbol), Name: h.Name, MarketValue: h.MarketValue}
			if h.SectorSource == cse.SectorSourceCSE && strings.TrimSpace(h.Sector) != "" {
				p.Sector, p.Official = h.Sector, true
				if g, _, ok := cse.CanonicalIndustryGroup(h.Sector); ok {
					p.Sector = g
				}
			}
			positions = append(positions, p)
			if h.MarketValue > 0 {
				holdings = append(holdings, research.Holding{Symbol: p.Symbol, MarketValue: h.MarketValue})
			}
		}
	}
	in := diversify.Input{Title: title, AsOf: tz.Today(), FXShockPct: DiversificationFXShock}

	// Rupee sensitivity from the scenario engine.
	if len(holdings) > 0 {
		sc, err := s.RunScenario(ctx, "", []research.Shock{{Factor: research.FactorUSDLKR, Size: DiversificationFXShock}}, holdings)
		if err != nil {
			in.FXReason = "scenario engine unavailable: " + err.Error()
		} else {
			for _, fi := range sc.Factors {
				if fi.ID != research.FactorUSDLKR {
					continue
				}
				if !fi.Measured {
					in.FXReason = firstNonEmpty(fi.Reason, "USD/LKR history too short to measure")
				}
				in.FXBasis = fmt.Sprintf("estimated %% move of each holding for a %+.0f%% USD/LKR move (rupee depreciation) = its "+
					"OLS beta of weekly total returns on the weekly change of the %s series (%s to %s, %d weeks) × %.0f; a stock "+
					"with too little trading uses its official sector index (sector level). Linear, past co-movement, not a forecast.",
					DiversificationFXShock, firstNonEmpty(fi.Source, "CBSL USD/LKR"), fi.From, fi.To, fi.Obs, DiversificationFXShock)
			}
			if sc.Portfolio != nil {
				by := map[string]research.PositionImpact{}
				for _, p := range sc.Portfolio.Positions {
					by[strings.ToUpper(p.Symbol)] = p
				}
				for i := range positions {
					p, ok := by[positions[i].Symbol]
					if !ok {
						continue
					}
					positions[i].FX, positions[i].FXSector, positions[i].FXLowConf, positions[i].FXReason = p.Impact, p.SectorLevel, p.LowConf, p.Reason
				}
			}
		}
	}

	// Stated principal activities (business summaries) from CSE company profiles.
	syms := make([]string, 0, len(positions))
	for _, p := range positions {
		syms = append(syms, p.Symbol)
	}
	acts := s.businessSummaries(ctx, syms, fetchActivities)
	for i := range positions {
		if a := acts[positions[i].Symbol]; a != "" {
			positions[i].Activities, positions[i].ActivitiesSource = a, "CSE company profile (stated business summary)"
		}
	}
	in.Positions = positions
	v.Report = diversify.Analyse(in)
	return v, nil
}

// DiversificationFactPack turns the report into numbered facts for the AI narrative.
func DiversificationFactPack(v *DiversificationView) *llm.FactPack {
	r := v.Report
	p := llm.NewFactPack("PORTFOLIO", r.Title)
	src, asOf := "CSE Monitor portfolio ledger", r.AsOf
	p.Add("Portfolio", "Market value", fmt.Sprintf("LKR %.2f across %d holdings", r.MarketValue, r.Concentration.Holdings), src, asOf)
	for _, h := range r.Holdings {
		sector := diversify.Unclassified
		if h.Official && h.Sector != "" {
			sector = h.Sector
		}
		p.Add("Holdings", h.Symbol, fmt.Sprintf("%.2f%% of value (LKR %.2f), sector %s", h.Weight, h.MarketValue, sector), src, asOf)
	}
	for _, b := range r.Sectors {
		p.Add("Sectors", b.Label, fmt.Sprintf("%.2f%% of value, %d holding(s): %s", b.Weight, b.Count, strings.Join(b.Symbols, ", ")),
			"Official CSE (GICS) industry groups", asOf)
	}
	c := r.Concentration
	p.Add("Concentration", "Largest holding", fmt.Sprintf("%s at %.2f%%; top 3 %.2f%%, top 5 %.2f%%", c.Largest, c.Top1, c.Top3, c.Top5), src, asOf)
	p.Add("Concentration", "Herfindahl index", fmt.Sprintf("HHI %.0f of 10,000; effective number of holdings %.2f", c.HHI, c.EffectiveN), src, asOf)
	p.Add("Concentration", "Sector concentration", fmt.Sprintf("%d official sectors; largest %s at %.2f%%; sector HHI %.0f, effective sectors %.2f",
		c.Sectors, c.LargestSector, c.TopSector, c.SectorHHI, c.EffectiveSectors), src, asOf)
	for _, a := range r.Segments.Lines {
		if a.Activities != "" {
			p.Add("Business lines", a.Symbol+" stated principal activities", a.Activities, a.Source, asOf)
		}
	}
	if r.Segments.Basis != "segments" {
		p.Gap("Business lines", "revenue by business segment is not parsed from filings; principal activities are company descriptions")
	}
	fx := r.FX
	fxSrc := "CSE Monitor scenario engine (heuristic estimate)"
	if fx.ImpactPct != nil {
		p.Add("Rupee sensitivity", fmt.Sprintf("Estimated move for USD/LKR %+.0f%%", fx.ShockPct),
			fmt.Sprintf("%+.2f%% (LKR %+.2f) on the %.1f%% of value with a measured sensitivity; %.1f%% measured on sector indices only",
				*fx.ImpactPct, *fx.ImpactLKR, fx.CoveredPct, fx.SectorPct), fxSrc, asOf)
		for _, b := range fx.Buckets {
			if b.Count > 0 {
				p.Add("Rupee sensitivity", b.Label, fmt.Sprintf("%.2f%% of value: %s", b.Weight, strings.Join(b.Symbols, ", ")), fxSrc, asOf)
			}
		}
		for _, h := range fx.Positions {
			if h.FX != nil {
				note := ""
				if h.FXSector {
					note = ", sector-level"
				}
				if h.FXLowConf {
					note += ", low confidence"
				}
				p.Add("Rupee sensitivity", h.Symbol, fmt.Sprintf("%+.2f%% for USD/LKR %+.0f%%%s", *h.FX, fx.ShockPct, note), fxSrc, asOf)
			}
		}
		if fx.Basis != "" {
			p.Add("Rupee sensitivity", "Method", fx.Basis, fxSrc, asOf)
		}
	} else {
		p.Gap("Rupee sensitivity", firstNonEmpty(fx.Reason, "not measured"))
	}
	for _, f := range r.Flags {
		p.Add("Flags", "Heuristic flag ("+f.Level+")", f.Message, "CSE Monitor diversification heuristics", asOf)
	}
	return p
}

// PortfolioDiversificationAI returns the report with an AI narrative (or the structured summary
// of its facts when no model is configured, labelled as such).
func (s *MarketStore) PortfolioDiversificationAI(ctx context.Context, userID string, portfolioID int64, cfg llm.Config) (*DiversificationView, llm.Summary, error) {
	v, err := s.PortfolioDiversification(ctx, userID, portfolioID, true)
	if err != nil {
		return nil, llm.Summary{}, err
	}
	return v, llm.Summarize(ctx, cfg, DiversificationFactPack(v), llm.KindDiversification), nil
}

// ---- stated principal activities ----

type activityEntry struct {
	text string
	at   time.Time
}

var activityCache = struct {
	sync.Mutex
	m map[string]activityEntry
}{m: map[string]activityEntry{}}

const activityTTL = 7 * 24 * time.Hour

// businessSummaries returns the CSE business summary of each symbol from the process cache or
// the stock-explorer cache, fetching at most MaxActivityFetches missing ones when fetch is set.
func (s *MarketStore) businessSummaries(ctx context.Context, syms []string, fetch bool) map[string]string {
	out := map[string]string{}
	var missing []string
	activityCache.Lock()
	for _, sym := range syms {
		if e, ok := activityCache.m[sym]; ok && time.Since(e.at) < activityTTL {
			out[sym] = e.text
		} else {
			missing = append(missing, sym)
		}
	}
	activityCache.Unlock()
	if len(missing) == 0 {
		return out
	}
	// The stock explorer caches company details it already fetched.
	s.explorerMu.RLock()
	for key, e := range s.explorerCache {
		sym, _, _ := strings.Cut(key, "|")
		if e.value != nil && e.value.Detail != nil && e.value.Detail.BusinessSummary != "" && out[sym] == "" {
			for _, m := range missing {
				if m == sym {
					out[sym] = e.value.Detail.BusinessSummary
				}
			}
		}
	}
	s.explorerMu.RUnlock()
	fetched := 0
	for _, sym := range missing {
		if out[sym] != "" {
			remember(sym, out[sym])
			continue
		}
		if !fetch || s.cseClient == nil || fetched >= MaxActivityFetches {
			continue
		}
		fetched++
		// CompanyInfo makes two requests (summary and profile).
		if err := cse.SharedLimiter().Wait(ctx); err != nil {
			break
		}
		if err := cse.SharedLimiter().Wait(ctx); err != nil {
			break
		}
		fctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		d, err := s.cseClient.CompanyInfo(fctx, sym)
		cancel()
		if err != nil || d == nil {
			continue
		}
		out[sym] = strings.TrimSpace(d.BusinessSummary)
		remember(sym, out[sym]) // an empty summary is remembered too, so it is not refetched
	}
	return out
}

func remember(sym, text string) {
	activityCache.Lock()
	activityCache.m[sym] = activityEntry{text: text, at: time.Now()}
	activityCache.Unlock()
}
