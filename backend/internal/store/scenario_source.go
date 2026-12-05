package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/quant"
	"github.com/theetaz/cse-monitor/backend/internal/research"
)

// EngineScenarioSource offers the research scenario engine's presets as
// portfolio stress scenarios. Each preset is run through the measured
// engine: stocks with a measured sensitivity move by the engine's estimate,
// and every other holding moves by its own ASPI beta times the engine's
// estimated ASPI move. When the engine cannot be built, or none of the
// presets has a measured factor, the built-in templates are returned.
type EngineScenarioSource struct {
	engine   func(context.Context) (*research.Engine, error)
	presets  []research.Preset
	fallback quant.ScenarioSource
}

// NewEngineScenarioSource builds the source on the store's measured engine.
func NewEngineScenarioSource(s *MarketStore) *EngineScenarioSource {
	return &EngineScenarioSource{engine: s.scenarioEngine, presets: research.Presets, fallback: quant.BuiltinScenarios{}}
}

// Scenarios implements quant.ScenarioSource.
func (src *EngineScenarioSource) Scenarios(ctx context.Context) ([]quant.Scenario, error) {
	if src.engine == nil {
		return src.fallback.Scenarios(ctx)
	}
	e, err := src.engine(ctx)
	if err != nil || e == nil {
		return src.fallback.Scenarios(ctx)
	}
	out := engineStressScenarios(e, src.presets)
	if len(out) == 0 {
		return src.fallback.Scenarios(ctx)
	}
	return out, nil
}

// engineStressScenarios converts the presets the engine can measure. A
// preset is skipped when none of its shocks reaches ASPI through a measured
// sensitivity, since there is then nothing to apply to holdings without an
// estimate of their own.
func engineStressScenarios(e *research.Engine, presets []research.Preset) []quant.Scenario {
	out := make([]quant.Scenario, 0, len(presets))
	for _, p := range presets {
		res := e.Run(p.Shocks)
		if res.ASPI.Impact == nil {
			continue
		}
		sc := quant.Scenario{
			ID:           "engine:" + p.ID,
			Name:         p.Title,
			Source:       "research scenario engine (measured sensitivities)",
			Hypothetical: true,
			Shock:        quant.Shock{MarketPct: *res.ASPI.Impact},
			Estimates:    map[string]quant.StockEstimate{},
		}
		desc := []string{p.Summary, fmt.Sprintf("Shocks: %s; estimated ASPI move %+.2f%%.", strings.Join(res.Labels, ", "), *res.ASPI.Impact)}
		desc = append(desc, res.Notes...)
		desc = append(desc, "Stocks without a measured sensitivity move by their ASPI beta times that estimate.")
		sc.Description = strings.Join(desc, " ")
		n := len(p.Shocks)
		for _, x := range res.Stocks {
			if x.Impact == nil {
				continue
			}
			var q []string
			if x.Measured < n {
				q = append(q, fmt.Sprintf("%d of %d shocks measured", x.Measured, n))
			}
			if x.SectorLevel {
				q = append(q, "sector-level")
			}
			if x.LowConf {
				q = append(q, "low confidence")
			}
			basis := fmt.Sprintf("scenario engine estimate %+.2f%%", *x.Impact)
			if len(q) > 0 {
				basis += " (" + strings.Join(q, ", ") + ")"
			}
			sc.Estimates[strings.ToUpper(x.Code)] = quant.StockEstimate{MovePct: *x.Impact, Basis: basis}
		}
		out = append(out, sc)
	}
	return out
}
