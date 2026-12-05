package intel

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/newsintel"
)

// MacroPoint is a single annual or dated macroeconomic observation.
type MacroPoint struct {
	Year  string  `json:"year"`
	Value float64 `json:"value"`
}

// MacroIndicator is a World Bank / CBSL time series for Sri Lanka.
type MacroIndicator struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Unit        string       `json:"unit"`
	Source      string       `json:"source"`
	LatestValue float64      `json:"latestValue"`
	LatestYear  string       `json:"latestYear"`
	PrevValue   float64      `json:"prevValue"`
	Delta       float64      `json:"delta"`
	PlainNote   string       `json:"plainNote"`
	Series      []MacroPoint `json:"series"`
}

// EconomicsPayload powers the Sri Lanka Economics desk.
type EconomicsPayload struct {
	Country    string           `json:"country"`
	CapturedAt time.Time        `json:"capturedAt"`
	USDToLKR   float64          `json:"usdToLkr"`
	FXDate     string           `json:"fxDate"`
	// FXSource names where the USD/LKR rate came from; FXOfficial is true
	// only for the rate read from cbsl.gov.lk.
	FXSource   string           `json:"fxSource,omitempty"`
	FXOfficial bool             `json:"fxOfficial"`
	Indicators []MacroIndicator `json:"indicators"`
}

// GeoEvent is a live political, macro-policy, or geopolitical headline affecting Sri Lanka.
type GeoEvent struct {
	Title     string   `json:"title"`
	Link      string   `json:"link"`
	Source    string   `json:"source"`
	DateISO   string   `json:"dateIso"`
	Theme     string   `json:"theme"`     // Political/Policy | IMF & Sovereign | FX & Trade | Energy & Maritime | Climate & Supply
	Tone      string   `json:"tone"`      // Risk-Off | Neutral | Constructive
	ToneScore float64  `json:"toneScore"` // -1.0 to +1.0
	Sectors   []string `json:"sectors"`
	// Outlets, StoryKey and ToneMethod are set when the event is a stored, clustered story.
	Outlets    int    `json:"outlets,omitempty"`
	StoryKey   string `json:"storyKey,omitempty"`
	ToneMethod string `json:"toneMethod,omitempty"`
}

// ImpactStock is a CSE equity linked to a macro/geopolitical shock, enriched with live prices.
type ImpactStock struct {
	Symbol    string  `json:"symbol"`
	Short     string  `json:"short"`
	Name      string  `json:"name"`
	Direction string  `json:"direction"` // "positive" | "negative" | "mixed"
	Reason    string  `json:"reason"`
	Price     float64 `json:"price"`
	Pct       float64 `json:"pct"`
	// Impact is the modelled return (%) from the scenario engine; nil when
	// the stock's sensitivity could not be measured.
	Impact        *float64 `json:"impact"`
	LowConfidence bool     `json:"lowConfidence,omitempty"`
}

// ImpactSector connects a shock channel to a CSE GICS sector.
type ImpactSector struct {
	Name      string  `json:"name"`
	Direction string  `json:"direction"` // "positive" | "negative" | "mixed"
	Mechanism string  `json:"mechanism"`
	LivePct   float64 `json:"livePct"`
	// Code is the sector index code; Impact the modelled return (%).
	Code          string   `json:"code,omitempty"`
	Impact        *float64 `json:"impact"`
	LowConfidence bool     `json:"lowConfidence,omitempty"`
}

// ShockScenario models how a Sri Lankan political or geopolitical event translates into CSE sectors & stocks.
type ShockScenario struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Category      string         `json:"category"`
	Severity      string         `json:"severity"` // "high" | "medium"
	Summary       string         `json:"summary"`
	MacroChannels []string       `json:"macroChannels"`
	Sectors       []ImpactSector `json:"sectors"`
	Stocks        []ImpactStock  `json:"stocks"`
	// Engine output: the shocks applied, the modelled ASPI move, notes on
	// unmeasured factors and a note when impacts are unavailable.
	Shocks     []string `json:"shocks,omitempty"`
	ASPIImpact *float64 `json:"aspiImpact"`
	Notes      []string `json:"notes,omitempty"`
	Note       string   `json:"note,omitempty"`
	Basis      string   `json:"basis,omitempty"`
}

// GeopoliticsPayload powers the Sri Lanka Geopolitics & Shock Impact Map desk.
type GeopoliticsPayload struct {
	CapturedAt      time.Time       `json:"capturedAt"`
	RiskIndex       int             `json:"riskIndex"` // 0 (calm) to 100 (elevated stress)
	RiskLabel       string          `json:"riskLabel"`
	ActiveTheme     string          `json:"activeTheme"`
	HeadlineSummary string          `json:"headlineSummary"`
	Events          []GeoEvent      `json:"events"`
	Scenarios       []ShockScenario `json:"scenarios"`
	// RiskModel is the component risk index built from stored stories (nil on the live fallback).
	RiskModel *newsintel.RiskIndex `json:"riskModel,omitempty"`
}
