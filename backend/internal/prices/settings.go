package prices

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// Chart styles.
var chartStyles = map[string]bool{"candles": true, "bars": true, "line": true, "area": true}

// EventKinds lists every chart event kind, for settings validation.
var EventKinds = []string{EventDividendXD, EventDividendPay, EventScripXD, EventSplit, EventRights, EventBonus, EventFiling, EventAGM, EventEGM}

// ChartSettings is a user's saved chart setup.
type ChartSettings struct {
	Indicators []string `json:"indicators"` // canonical spec keys, e.g. "bb:20,2"
	Style      string   `json:"style"`
	Interval   string   `json:"interval"`
	Range      string   `json:"range"`
	ShowVolume bool     `json:"showVolume"`
	ShowEvents bool     `json:"showEvents"`
	EventKinds []string `json:"eventKinds"`
	Compare    []string `json:"compare"` // comparison symbols / ^INDEX codes
}

// DefaultChartSettings is used until a user saves their own.
func DefaultChartSettings() ChartSettings {
	return ChartSettings{
		Indicators: []string{"sma:20", "sma:50"},
		Style:      "candles",
		Interval:   IntervalDaily,
		Range:      "1Y",
		ShowVolume: true,
		ShowEvents: true,
		EventKinds: append([]string(nil), EventKinds...),
		Compare:    []string{},
	}
}

var compareKey = regexp.MustCompile(`^\^?[A-Z0-9&.\-]{1,24}$`)

// NormalizeSettings validates a settings document and canonicalises the
// indicator specs.
func NormalizeSettings(in ChartSettings) (ChartSettings, error) {
	out := DefaultChartSettings()
	specs, err := ParseIndicatorList(strings.Join(in.Indicators, ";"))
	if err != nil {
		return out, err
	}
	out.Indicators = make([]string, 0, len(specs))
	for _, s := range specs {
		out.Indicators = append(out.Indicators, s.Key())
	}
	if in.Style != "" {
		if !chartStyles[in.Style] {
			return out, fmt.Errorf("style must be candles, bars, line or area")
		}
		out.Style = in.Style
	}
	if in.Interval != "" {
		if out.Interval, err = NormalizeInterval(in.Interval); err != nil {
			return out, err
		}
	}
	if in.Range != "" {
		if out.Range, err = NormalizeChartRange(in.Range); err != nil {
			return out, err
		}
	}
	out.ShowVolume, out.ShowEvents = in.ShowVolume, in.ShowEvents
	if in.EventKinds != nil {
		known := map[string]bool{}
		for _, k := range EventKinds {
			known[k] = true
		}
		out.EventKinds = []string{}
		for _, k := range in.EventKinds {
			if !known[k] {
				return out, fmt.Errorf("unknown event kind %q", k)
			}
			out.EventKinds = append(out.EventKinds, k)
		}
	}
	if len(in.Compare) > MaxCompareSeries-1 {
		return out, fmt.Errorf("at most %d comparison series", MaxCompareSeries-1)
	}
	for _, c := range in.Compare {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !compareKey.MatchString(c) {
			return out, fmt.Errorf("bad comparison symbol %q", c)
		}
		out.Compare = append(out.Compare, c)
	}
	return out, nil
}

// Drawing kinds and their anchor counts.
var drawingAnchors = map[string]int{"hline": 1, "text": 1, "trend": 2, "rect": 2}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// MaxDrawingText caps a text note.
const MaxDrawingText = 280

// ValidateDrawing checks a drawing's kind, anchors, text and colour.
func ValidateDrawing(kind string, points []db.DrawingPoint, text, color string) error {
	want, ok := drawingAnchors[kind]
	if !ok {
		return fmt.Errorf("kind must be hline, trend, rect or text")
	}
	if len(points) != want {
		return fmt.Errorf("%s needs %d anchor point(s)", kind, want)
	}
	for _, p := range points {
		if _, err := time.Parse("2006-01-02", p.T); err != nil {
			return fmt.Errorf("anchor date must be YYYY-MM-DD")
		}
		if !(p.P > 0) || p.P > 1e9 {
			return fmt.Errorf("anchor price must be positive")
		}
	}
	if kind == "text" && strings.TrimSpace(text) == "" {
		return fmt.Errorf("a text note needs text")
	}
	if len([]rune(text)) > MaxDrawingText {
		return fmt.Errorf("text is limited to %d characters", MaxDrawingText)
	}
	if color != "" && !hexColor.MatchString(color) {
		return fmt.Errorf("color must be #rrggbb")
	}
	return nil
}
