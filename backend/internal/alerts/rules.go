// Package alerts holds the alert rule model and the pure evaluation logic:
// which rule kinds exist, how a rule is validated, whether a market snapshot
// meets it, and when a hit becomes a notification (repeat modes and
// de-duplication keys). It does no I/O; the store feeds it snapshots and
// persists what it returns.
package alerts

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Rule kinds.
const (
	KindPrice        = "price"           // price above / below a level
	KindLevel        = "level"           // break of a support (below) or resistance (above) level
	KindRoundLevel   = "round_level"     // crossing a psychological round-number level
	KindPctMove      = "pct_move"        // day change vs previous close
	KindVolumeSpike  = "volume_spike"    // turnover vs 20-session median
	KindHigh52W      = "high_52w"        // trades above the stored 52-week high
	KindLow52W       = "low_52w"         // trades below the stored 52-week low
	KindMACross      = "ma_cross"        // golden / death cross, price vs SMA-50 / SMA-200
	KindRSI          = "rsi"             // RSI(14) above / below a threshold
	KindGraham       = "graham"          // price at or near the Graham value
	KindPEBelow      = "pe_below"        // P/E at or below a threshold
	KindPBBelow      = "pb_below"        // P/B at or below a threshold
	KindPESector     = "pe_below_sector" // P/E below the sector median (× factor)
	KindPBSector     = "pb_below_sector" // P/B below the sector median (× factor)
	KindDYAbove      = "dy_above"        // dividend yield at or above a threshold
	KindAnnouncement = "announcement"    // new CSE announcement (by category)
	KindFiling       = "filing"          // new financial report (quarterly / annual)
	KindCrossing     = "crossing"        // negotiated (crossing) trade today
)

// Scopes: one stock, every stock in the user's watchlist or holdings, or the
// whole market (event kinds only).
const (
	ScopeSymbol    = "symbol"
	ScopeWatchlist = "watchlist"
	ScopePortfolio = "portfolio"
	ScopeMarket    = "market"
)

// Repeat modes.
const (
	RepeatOnce  = "once"  // fire once, then the rule switches off
	RepeatEvery = "every" // fire on every new crossing of the condition (or every new event)
	RepeatDaily = "daily" // fire at most once per trading day (per stock)
)

// Announcement categories, also used as public topic keys.
const (
	CatFinancials      = "financials"
	CatDividend        = "dividend"
	CatRights          = "rights"
	CatDirectorDealing = "director_dealing"
	CatAGM             = "agm"
	CatListing         = "listing"
	CatRegulatory      = "regulatory"
	CatOther           = "other"
	CatAny             = "any"
)

// Params carries kind-specific options that do not fit condition/threshold.
type Params struct {
	// Label names a support or resistance level ("200-day support", "March high").
	Label string `json:"label,omitempty"`
}

// Rule is one alert rule as the evaluator sees it.
type Rule struct {
	ID        int64     `json:"id"`
	UserID    string    `json:"-"`
	Kind      string    `json:"kind"`
	Scope     string    `json:"scope"`
	Symbol    string    `json:"symbol,omitempty"`
	Condition string    `json:"condition"`
	Threshold float64   `json:"threshold"`
	Params    Params    `json:"params"`
	Repeat    string    `json:"repeat"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Option is a selectable condition value.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// KindSpec describes a rule kind for validation and for the UI.
type KindSpec struct {
	Kind          string   `json:"kind"`
	Group         string   `json:"group"` // price | technical | valuation | event
	Label         string   `json:"label"`
	Description   string   `json:"description"`
	Conditions    []Option `json:"conditions,omitempty"`
	Threshold     bool     `json:"threshold"`
	ThresholdName string   `json:"thresholdLabel,omitempty"`
	Unit          string   `json:"unit,omitempty"` // LKR | % | x | ""
	Default       float64  `json:"defaultThreshold,omitempty"`
	Min           float64  `json:"min"`
	Max           float64  `json:"max,omitempty"`
	Scopes        []string `json:"scopes"`
	Repeat        string   `json:"defaultRepeat"`
	Basis         string   `json:"basis"`
	// EventDriven kinds fire on new items (announcements, filings) rather than
	// on a market condition.
	EventDriven bool `json:"eventDriven,omitempty"`
}

var (
	symbolOnly  = []string{ScopeSymbol}
	bulkScopes  = []string{ScopeSymbol, ScopeWatchlist, ScopePortfolio}
	eventScopes = []string{ScopeSymbol, ScopeWatchlist, ScopePortfolio, ScopeMarket}
	aboveBelow  = []Option{{"above", "Rises above"}, {"below", "Falls below"}}
)

// CategoryOptions lists the announcement categories in display order.
var CategoryOptions = []Option{
	{CatAny, "Any announcement"},
	{CatFinancials, "Financial statements released"},
	{CatDividend, "Dividend"},
	{CatRights, "Rights, scrip, split or capital action"},
	{CatDirectorDealing, "Director dealing"},
	{CatAGM, "AGM / EGM / meetings"},
	{CatListing, "Listing, IPO or new issue"},
	{CatRegulatory, "Regulatory (watch list, suspension, non-compliance)"},
	{CatOther, "Other disclosures"},
}

// Catalog is every rule kind, in display order.
var Catalog = []KindSpec{
	{Kind: KindPrice, Group: "price", Label: "Price level", Description: "Last traded price rises above or falls below a level.",
		Conditions: aboveBelow, Threshold: true, ThresholdName: "Price", Unit: "LKR", Min: 0.01, Scopes: symbolOnly, Repeat: RepeatOnce,
		Basis: "Last traded price from the CSE trade summary, checked every poll."},
	{Kind: KindLevel, Group: "price", Label: "Support / resistance break", Description: "Price breaks above a resistance level or below a support level you set.",
		Conditions: []Option{{"above", "Breaks resistance (above)"}, {"below", "Breaks support (below)"}}, Threshold: true, ThresholdName: "Level", Unit: "LKR",
		Min: 0.01, Scopes: symbolOnly, Repeat: RepeatEvery, Basis: "Last traded price against your level; fires on each new break."},
	{Kind: KindRoundLevel, Group: "price", Label: "Round-number level", Description: "Price crosses a psychological round number (every 10, 50, 100 …).",
		Conditions: []Option{{"either", "Either direction"}, {"up", "Crossing up"}, {"down", "Crossing down"}}, Threshold: true, ThresholdName: "Step", Unit: "LKR",
		Default: 10, Min: 0.5, Scopes: bulkScopes, Repeat: RepeatEvery, Basis: "Multiples of the step; the first poll only records the starting band."},
	{Kind: KindPctMove, Group: "technical", Label: "% move today", Description: "Day change against the previous close reaches a percentage.",
		Conditions: []Option{{"either", "Up or down"}, {"up", "Up by"}, {"down", "Down by"}}, Threshold: true, ThresholdName: "Move", Unit: "%",
		Default: 5, Min: 0.1, Max: 100, Scopes: bulkScopes, Repeat: RepeatDaily, Basis: "CSE trade summary change % vs previous close."},
	{Kind: KindVolumeSpike, Group: "technical", Label: "Volume spike", Description: "Today's turnover reaches a multiple of its 20-session median.",
		Threshold: true, ThresholdName: "Multiple", Unit: "x", Default: 3, Min: 1.1, Max: 1000, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Today's turnover ÷ median turnover (close × volume) of the previous 20 stored sessions."},
	{Kind: KindHigh52W, Group: "technical", Label: "New 52-week high", Description: "Price trades above the 52-week high.",
		Scopes: bulkScopes, Repeat: RepeatDaily, Basis: "52-week high from stored daily candles up to the last close."},
	{Kind: KindLow52W, Group: "technical", Label: "New 52-week low", Description: "Price trades below the 52-week low.",
		Scopes: bulkScopes, Repeat: RepeatDaily, Basis: "52-week low from stored daily candles up to the last close."},
	{Kind: KindMACross, Group: "technical", Label: "Moving-average cross", Description: "Golden or death cross, or price crossing its 50- or 200-day average.",
		Conditions: []Option{
			{"golden_cross", "Golden cross (SMA-50 above SMA-200)"}, {"death_cross", "Death cross (SMA-50 below SMA-200)"},
			{"price_above_sma50", "Price crosses above SMA-50"}, {"price_below_sma50", "Price crosses below SMA-50"},
			{"price_above_sma200", "Price crosses above SMA-200"}, {"price_below_sma200", "Price crosses below SMA-200"},
		}, Scopes: bulkScopes, Repeat: RepeatEvery,
		Basis: "Averages from stored daily closes (recomputed after each close); price crosses use the live price."},
	{Kind: KindRSI, Group: "technical", Label: "RSI threshold", Description: "RSI(14) moves above or below a level (70 overbought, 30 oversold).",
		Conditions: aboveBelow, Threshold: true, ThresholdName: "RSI", Default: 70, Min: 1, Max: 99, Scopes: bulkScopes, Repeat: RepeatEvery,
		Basis: "Wilder RSI(14) on stored daily closes, updated after each close."},
	{Kind: KindGraham, Group: "valuation", Label: "Near Graham value", Description: "Price falls to within a margin of the Graham value.",
		Conditions: []Option{{"number", "Graham number √(22.5 × EPS × BVPS)"}, {"intrinsic", "Graham intrinsic value (revised formula)"}},
		Threshold:  true, ThresholdName: "Within", Unit: "%", Default: 5, Min: 0, Max: 100, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Graham values from the valuation service (TTM EPS and NAV per share from parsed filings). Heuristic, not advice."},
	{Kind: KindPEBelow, Group: "valuation", Label: "P/E below", Description: "Trailing P/E falls to or below a level (loss-makers never match).",
		Threshold: true, ThresholdName: "P/E", Unit: "x", Default: 8, Min: 0.1, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Price ÷ TTM EPS from parsed filings."},
	{Kind: KindPBBelow, Group: "valuation", Label: "P/B below", Description: "Price-to-book falls to or below a level.",
		Threshold: true, ThresholdName: "P/B", Unit: "x", Default: 1, Min: 0.01, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Price ÷ NAV per share from parsed filings."},
	{Kind: KindPESector, Group: "valuation", Label: "P/E below sector median", Description: "P/E falls below its official CSE sector median (× factor).",
		Threshold: true, ThresholdName: "× median", Unit: "x", Default: 1, Min: 0.1, Max: 5, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Sector medians over one line per issuer (at least 5 issuers)."},
	{Kind: KindPBSector, Group: "valuation", Label: "P/B below sector median", Description: "P/B falls below its official CSE sector median (× factor).",
		Threshold: true, ThresholdName: "× median", Unit: "x", Default: 1, Min: 0.1, Max: 5, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Sector medians over one line per issuer (at least 5 issuers)."},
	{Kind: KindDYAbove, Group: "valuation", Label: "Dividend yield above", Description: "Trailing dividend yield rises to or above a level.",
		Threshold: true, ThresholdName: "Yield", Unit: "%", Default: 6, Min: 0.1, Max: 100, Scopes: bulkScopes, Repeat: RepeatDaily,
		Basis: "Trailing 12-month dividends per share ÷ price."},
	{Kind: KindAnnouncement, Group: "event", Label: "Announcement", Description: "A new CSE announcement, optionally of one category.",
		Conditions: CategoryOptions, Scopes: eventScopes, Repeat: RepeatEvery, EventDriven: true,
		Basis: "CSE approved-announcements feed; categories are inferred from the announcement type."},
	{Kind: KindFiling, Group: "event", Label: "Financial report filed", Description: "A new quarterly or annual report is published.",
		Conditions: []Option{{CatAny, "Any report"}, {"quarterly", "Quarterly / interim"}, {"annual", "Annual report"}},
		Scopes:     eventScopes, Repeat: RepeatEvery, EventDriven: true, Basis: "CSE financial-reports feed."},
	{Kind: KindCrossing, Group: "event", Label: "Crossing (negotiated trade)", Description: "A crossing prints today, optionally above an LKR value.",
		Threshold: true, ThresholdName: "Min value", Unit: "LKR", Default: 0, Min: 0, Scopes: eventScopes, Repeat: RepeatDaily,
		Basis: "Crossing quantity from the CSE trade summary; value from the per-price breakdown or quantity × last price."},
}

// Spec returns the catalog entry for kind.
func Spec(kind string) (KindSpec, bool) {
	for _, k := range Catalog {
		if k.Kind == kind {
			return k, true
		}
	}
	return KindSpec{}, false
}

func hasOption(opts []Option, v string) bool {
	for _, o := range opts {
		if o.Value == v {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid alert")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Normalize validates r and fills defaults (scope, condition, repeat). The
// threshold is never defaulted: zero is meaningful for some kinds. The symbol must already be resolved to a listed symbol by the caller
// when the scope is ScopeSymbol.
func Normalize(r *Rule) error {
	r.Kind = strings.TrimSpace(strings.ToLower(r.Kind))
	if r.Kind == "" {
		r.Kind = KindPrice
	}
	spec, ok := Spec(r.Kind)
	if !ok {
		return invalid("unknown kind %q", r.Kind)
	}
	r.Scope = strings.TrimSpace(strings.ToLower(r.Scope))
	if r.Scope == "" {
		r.Scope = ScopeSymbol
	}
	if !contains(spec.Scopes, r.Scope) {
		return invalid("%s alerts cannot use scope %q (allowed: %s)", spec.Label, r.Scope, strings.Join(spec.Scopes, ", "))
	}
	r.Symbol = strings.ToUpper(strings.TrimSpace(r.Symbol))
	if r.Scope == ScopeSymbol {
		if r.Symbol == "" {
			return invalid("symbol is required")
		}
	} else {
		r.Symbol = ""
	}
	r.Condition = strings.TrimSpace(strings.ToLower(r.Condition))
	if len(spec.Conditions) > 0 {
		if r.Condition == "" {
			r.Condition = spec.Conditions[0].Value
		}
		if !hasOption(spec.Conditions, r.Condition) {
			return invalid("condition %q is not valid for %s", r.Condition, spec.Label)
		}
	} else {
		r.Condition = ""
	}
	if spec.Threshold {
		if math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) {
			return invalid("threshold must be a number")
		}
		if r.Threshold < spec.Min {
			return invalid("%s must be at least %g", strings.ToLower(spec.ThresholdName), spec.Min)
		}
		if spec.Max > 0 && r.Threshold > spec.Max {
			return invalid("%s must be at most %g", strings.ToLower(spec.ThresholdName), spec.Max)
		}
	} else {
		r.Threshold = 0
	}
	r.Repeat = strings.TrimSpace(strings.ToLower(r.Repeat))
	if r.Repeat == "" {
		r.Repeat = spec.Repeat
	}
	if r.Repeat != RepeatOnce && r.Repeat != RepeatEvery && r.Repeat != RepeatDaily {
		return invalid("repeat must be once, every or daily")
	}
	if r.Scope == ScopeMarket && r.Kind == KindCrossing && r.Threshold < MinMarketCrossingValue {
		return invalid("market-wide crossing alerts need a minimum value of at least LKR %.0f", MinMarketCrossingValue)
	}
	r.Params.Label = strings.TrimSpace(r.Params.Label)
	if len(r.Params.Label) > 80 {
		r.Params.Label = r.Params.Label[:80]
	}
	r.Note = strings.TrimSpace(r.Note)
	if len(r.Note) > 300 {
		r.Note = r.Note[:300]
	}
	return nil
}

// MinMarketCrossingValue keeps market-wide crossing alerts from firing on every
// small negotiated trade.
const MinMarketCrossingValue float64 = 1_000_000

// Describe is a one-line, human-readable summary of a rule.
func Describe(r Rule) string {
	spec, _ := Spec(r.Kind)
	target := r.Symbol
	switch r.Scope {
	case ScopeWatchlist:
		target = "any watchlist stock"
	case ScopePortfolio:
		target = "any holding"
	case ScopeMarket:
		target = "any stock"
	}
	cond := ""
	for _, o := range spec.Conditions {
		if o.Value == r.Condition {
			cond = o.Label
		}
	}
	var s string
	switch r.Kind {
	case KindPrice:
		s = fmt.Sprintf("%s %s LKR %s", target, map[string]string{"above": "≥", "below": "≤"}[r.Condition], fmtNum(r.Threshold))
	case KindLevel:
		what := "resistance"
		if r.Condition == "below" {
			what = "support"
		}
		if r.Params.Label != "" {
			what += " (" + r.Params.Label + ")"
		}
		s = fmt.Sprintf("%s breaks %s at LKR %s", target, what, fmtNum(r.Threshold))
	case KindRoundLevel:
		s = fmt.Sprintf("%s crosses a multiple of LKR %s (%s)", target, fmtNum(r.Threshold), strings.ToLower(cond))
	case KindPctMove:
		dir := map[string]string{"up": "up", "down": "down", "either": "up or down"}[r.Condition]
		s = fmt.Sprintf("%s moves %s %s%% today", target, dir, fmtNum(r.Threshold))
	case KindVolumeSpike:
		s = fmt.Sprintf("%s turnover ≥ %s× its 20-session median", target, fmtNum(r.Threshold))
	case KindHigh52W:
		s = target + " makes a new 52-week high"
	case KindLow52W:
		s = target + " makes a new 52-week low"
	case KindMACross:
		s = fmt.Sprintf("%s: %s", target, cond)
	case KindRSI:
		s = fmt.Sprintf("%s RSI(14) %s %s", target, map[string]string{"above": "≥", "below": "≤"}[r.Condition], fmtNum(r.Threshold))
	case KindGraham:
		model := "Graham number"
		if r.Condition == "intrinsic" {
			model = "Graham intrinsic value"
		}
		if r.Threshold == 0 {
			s = fmt.Sprintf("%s at or below its %s", target, model)
		} else {
			s = fmt.Sprintf("%s within %s%% of its %s", target, fmtNum(r.Threshold), model)
		}
	case KindPEBelow:
		s = fmt.Sprintf("%s P/E ≤ %s", target, fmtNum(r.Threshold))
	case KindPBBelow:
		s = fmt.Sprintf("%s P/B ≤ %s", target, fmtNum(r.Threshold))
	case KindPESector, KindPBSector:
		m := "P/E"
		if r.Kind == KindPBSector {
			m = "P/B"
		}
		if r.Threshold == 1 {
			s = fmt.Sprintf("%s %s below its sector median", target, m)
		} else {
			s = fmt.Sprintf("%s %s ≤ %s× its sector median", target, m, fmtNum(r.Threshold))
		}
	case KindDYAbove:
		s = fmt.Sprintf("%s dividend yield ≥ %s%%", target, fmtNum(r.Threshold))
	case KindAnnouncement:
		if r.Condition == CatAny || r.Condition == "" {
			s = "New announcement from " + target
		} else {
			s = fmt.Sprintf("%s announcement from %s", cond, target)
		}
	case KindFiling:
		s = fmt.Sprintf("%s filed by %s", strings.TrimPrefix(cond, "Any "), target)
		if r.Condition == CatAny || r.Condition == "" {
			s = "Financial report filed by " + target
		}
	case KindCrossing:
		if r.Threshold > 0 {
			s = fmt.Sprintf("Crossing in %s worth ≥ LKR %s", target, fmtBig(r.Threshold))
		} else {
			s = "Crossing in " + target
		}
	default:
		s = spec.Label + " · " + target
	}
	return s
}

func fmtNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e9 {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func fmtBig(v float64) string {
	switch {
	case v >= 1e9:
		return fmtNum(math.Round(v/1e7)/100) + "bn"
	case v >= 1e6:
		return fmtNum(math.Round(v/1e4)/100) + "mn"
	default:
		return fmtNum(v)
	}
}
