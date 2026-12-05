package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/newsintel"
)

// Optional AI sentiment labels per story (N3). When the server has an LLM key (LLM_API_KEY) and
// NEWS_AI_LABELS is not "false", a few recent multi-source or company stories are labelled per
// news sync and shown beside the heuristic score, marked AI with the model name. The heuristic
// score is always kept; AI labels never replace it in trends, signals or the risk index.

func newsAILabelsPerSync() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("NEWS_AI_LABELS_PER_SYNC"))); err == nil && v >= 0 && v <= 50 {
		return v
	}
	return 4
}

func newsAILabelsEnabled() bool {
	v, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("NEWS_AI_LABELS")))
	return err != nil || v
}

func (s *MarketStore) labelStoriesWithAI(ctx context.Context) {
	if s.repo == nil || !newsAILabelsEnabled() || newsAILabelsPerSync() == 0 {
		return
	}
	cfg := llm.ResolveConfig(llm.Config{})
	if !cfg.Enabled() {
		return
	}
	set := s.loadStories(ctx, 30)
	var cands []newsintel.Story
	cutoff := time.Now().Add(-48 * time.Hour)
	for _, st := range set.stories {
		if st.LastSeen.Before(cutoff) {
			continue
		}
		if st.Independent >= 2 || len(st.Tickers) > 0 || st.Theme != "" {
			cands = append(cands, st)
		}
	}
	if len(cands) == 0 {
		return
	}
	keys := make([]string, len(cands))
	for i, st := range cands {
		keys[i] = st.Key
	}
	have, err := s.repo.StoryLabels(ctx, keys)
	if err != nil {
		return
	}
	done := 0
	for _, st := range cands {
		if done >= newsAILabelsPerSync() || ctx.Err() != nil {
			return
		}
		if l, ok := have[st.Key]; ok && l.ItemCount >= len(st.Items) {
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		label, err := aiLabelStory(lctx, cfg, st)
		cancel()
		done++
		if err != nil {
			log.Printf("news ai label: %v", err)
			continue
		}
		if err := s.repo.UpsertStoryLabel(ctx, label); err != nil {
			log.Printf("news ai label: store: %v", err)
		}
	}
}

const aiLabelInstruction = "You label news stories for investors in the Colombo Stock Exchange (Sri Lanka). " +
	"Read the headlines (several outlets reporting one story) and judge the likely read-through for Sri Lankan " +
	"listed equities, or for the named companies when there are any. Reply with JSON only: " +
	`{"label":"positive"|"neutral"|"negative","score":<number from -1 to 1>,"rationale":"<at most 25 words>"}. ` +
	"Use neutral when the effect is unclear. Do not give advice."

func aiLabelStory(ctx context.Context, cfg llm.Config, st newsintel.Story) (db.StoryLabel, error) {
	var b strings.Builder
	for i, it := range st.Items {
		if i == 6 {
			break
		}
		fmt.Fprintf(&b, "- %s (%s)\n", newsintel.StripPublisherSuffix(it.Title), it.Source)
	}
	if st.Lead.Summary != "" {
		fmt.Fprintf(&b, "Summary: %s\n", st.Lead.Summary)
	}
	if len(st.Tickers) > 0 {
		fmt.Fprintf(&b, "Companies named: %s\n", strings.Join(st.Tickers, ", "))
	}
	reply, err := llm.Complete(ctx, cfg, []llm.Message{
		{Role: "system", Content: aiLabelInstruction},
		{Role: "user", Content: b.String()},
	})
	if err != nil {
		return db.StoryLabel{}, err
	}
	l, err := parseAILabel(reply)
	if err != nil {
		return db.StoryLabel{}, err
	}
	l.ClusterKey, l.Model, l.ItemCount = st.Key, cfg.Model, len(st.Items)
	return l, nil
}

// parseAILabel reads the model's JSON reply, tolerating code fences and surrounding text.
func parseAILabel(reply string) (db.StoryLabel, error) {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end <= start {
		return db.StoryLabel{}, fmt.Errorf("no JSON object in the reply")
	}
	var raw struct {
		Label     string  `json:"label"`
		Score     float64 `json:"score"`
		Rationale string  `json:"rationale"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &raw); err != nil {
		return db.StoryLabel{}, fmt.Errorf("bad JSON: %w", err)
	}
	label := strings.ToLower(strings.TrimSpace(raw.Label))
	switch label {
	case "positive", "neutral", "negative":
	default:
		return db.StoryLabel{}, fmt.Errorf("unknown label %q", raw.Label)
	}
	score := math.Max(-1, math.Min(1, raw.Score))
	// keep the score consistent with the label
	if (label == "positive" && score < 0) || (label == "negative" && score > 0) {
		score = -score
	}
	return db.StoryLabel{Label: label, Score: math.Round(score*100) / 100, Rationale: truncateRunes(raw.Rationale, 240)}, nil
}
