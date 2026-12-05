package store

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/intel"
	"github.com/theetaz/cse-monitor/backend/internal/newsintel"
)

// Policy and geopolitics feed with risk index (MA15). The feed is rebuilt on the stored,
// clustered and scored stories: stories whose topic maps to a policy theme (fiscal and IMF,
// monetary, FX and trade, energy, climate and supply, tourism, politics) from the market wire and
// the policy searches. The risk index replaces the single linear formula with transparent,
// weighted components (newsintel.ComputeRiskIndex). The shock scenarios are unchanged.

// PolicyFeed is the stored policy feed with its risk index.
type PolicyFeed struct {
	Events []intel.GeoEvent    `json:"events"`
	Risk   newsintel.RiskIndex `json:"risk"`
}

func toneOf(label string) string {
	switch label {
	case "negative":
		return "Risk-Off"
	case "positive":
		return "Constructive"
	}
	return "Neutral"
}

// PolicyNews returns policy and geopolitics stories of the last 30 days (newest first, at most
// limit) and the risk index over the last 7 days.
func (s *MarketStore) PolicyNews(ctx context.Context, limit int) PolicyFeed {
	if limit <= 0 || limit > 100 {
		limit = 24
	}
	set := s.loadStories(ctx, 30)
	now := time.Now()
	out := PolicyFeed{Events: []intel.GeoEvent{}}
	for _, st := range set.stories {
		if st.Theme == "" {
			continue
		}
		if len(out.Events) < limit {
			src := st.Lead.Source
			if st.Independent > 1 {
				src = fmt.Sprintf("%s +%d more", src, st.Independent-1)
			}
			out.Events = append(out.Events, intel.GeoEvent{Title: newsintel.StripPublisherSuffix(st.Lead.Title),
				Link: st.Lead.Link, Source: src, DateISO: st.FirstSeen.In(colombo()).Format("2006-01-02"),
				Theme: st.Theme, Tone: toneOf(st.Label), ToneScore: st.Sentiment,
				Sectors: append([]string{}, newsintel.ThemeSectors[st.Theme]...), Outlets: st.Independent,
				StoryKey: st.Key, ToneMethod: newsintel.SentimentMethod})
		}
	}
	history := set.history
	if s.repo == nil {
		history = 0 // memory-only wire: no baseline
	}
	out.Risk = newsintel.ComputeRiskIndex(set.stories, now, history)
	return out
}

// storedGeopolitics builds the geopolitics payload from the stored policy feed and replaces the
// linear risk pulse with the component index. It returns nil when no policy stories are known
// yet, so the caller can fall back to the live search.
func (s *MarketStore) storedGeopolitics(ctx context.Context) *intel.GeopoliticsPayload {
	feed := s.PolicyNews(ctx, 24)
	if len(feed.Events) == 0 {
		return nil
	}
	p := intel.BuildGeopoliticsPayload(feed.Events, s.EngineScenarios(ctx), s.Stocks(), s.Sectors())
	r := feed.Risk
	p.RiskModel = &r
	p.RiskLabel = r.Label
	if r.Index != nil {
		p.RiskIndex = int(math.Round(*r.Index))
	} else {
		p.RiskIndex = 0
	}
	if r.ActiveTheme != "" {
		p.ActiveTheme = r.ActiveTheme
	}
	neg, pos := 0, 0
	for _, ev := range feed.Events {
		switch ev.Tone {
		case "Risk-Off":
			neg++
		case "Constructive":
			pos++
		}
	}
	idx := "no index yet (" + r.Reason + ")"
	if r.Index != nil {
		idx = fmt.Sprintf("risk index %.0f, %s", *r.Index, r.Label)
	}
	p.HeadlineSummary = fmt.Sprintf("%d policy and geopolitics stories in the last 7 days (%d shown from the last 30: %d risk-off, %d constructive); most covered theme: %s; %s.",
		r.Stories, len(feed.Events), neg, pos, orDefault(p.ActiveTheme, "none"), idx)
	return p
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
