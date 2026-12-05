package newsintel

import (
	"fmt"
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)

func story(key string, hoursAgo float64, pubs int, sentiment float64, topic string, tickers ...string) Story {
	var items []Item
	for i := 0; i < pubs; i++ {
		items = append(items, Item{Key: fmt.Sprintf("%s-%d", key, i), ClusterKey: key, Title: "Story " + key,
			Publisher: fmt.Sprintf("p%d", i), Published: t0.Add(-time.Duration(hoursAgo*float64(time.Hour)) + time.Duration(i)*time.Minute),
			Sentiment: sentiment, Label: LabelFor(sentiment), Topic: topic, Tickers: tickers})
	}
	return BuildStories(items)[0]
}

func TestBuildStories(t *testing.T) {
	items := []Item{
		{Key: "a", ClusterKey: "a", Title: "IMF approves $340m", Source: "Reuters", Published: t0.Add(-2 * time.Hour), Sentiment: 0.6, Topic: TopicFiscal},
		{Key: "b", ClusterKey: "a", Title: "IMF approves $340m - Daily FT", Source: "Daily FT (via Google News)", Published: t0.Add(-time.Hour), Sentiment: 0.2, Topic: TopicFiscal},
		{Key: "c", ClusterKey: "a", Title: "IMF approves USD 340 mn", Source: "Daily FT", Published: t0, Sentiment: -0.4, Topic: TopicFiscal},
		{Key: "d", ClusterKey: "d", Title: "Curfew declared after protest", Source: "Ada Derana", Published: t0, Sentiment: -0.6, Topic: TopicPolitics},
	}
	st := BuildStories(items)
	if len(st) != 2 {
		t.Fatalf("got %d stories", len(st))
	}
	var imf Story
	for _, s := range st {
		if s.Key == "a" {
			imf = s
		}
	}
	if imf.Lead.Key != "a" || imf.Independent != 2 {
		t.Fatalf("lead %s independent %d; want a, 2 (Daily FT relay and Daily FT are one outlet)", imf.Lead.Key, imf.Independent)
	}
	// each outlet once, first item per outlet: (0.6 + 0.2) / 2
	if imf.Sentiment != 0.4 || imf.Theme != ThemeSovereign {
		t.Fatalf("sentiment %.2f theme %q", imf.Sentiment, imf.Theme)
	}
	for _, s := range st {
		if s.Key == "d" && (len(s.Severe) != 2 || s.Theme != ThemePolitical) {
			t.Fatalf("severe terms %v theme %q", s.Severe, s.Theme)
		}
	}
}

func TestSignalsVelocityAndTriangulation(t *testing.T) {
	var stories []Story
	// JKH: 4 stories in the last day, 7 in the 14 days before (0.5 a day)
	for i := 0; i < 4; i++ {
		stories = append(stories, story(fmt.Sprintf("jkh-new-%d", i), float64(2+i), 1, 0.3, TopicCorporate, "JKH.N0000"))
	}
	for i := 0; i < 7; i++ {
		stories = append(stories, story(fmt.Sprintf("jkh-old-%d", i), float64(30+i*24), 1, 0, TopicCorporate, "JKH.N0000"))
	}
	// COMB: steady 2 a day for two weeks and 2 today: no spike
	for i := 0; i < 30; i++ {
		stories = append(stories, story(fmt.Sprintf("comb-%d", i), float64(1+i*12), 1, 0, TopicBanking, "COMB.N0000"))
	}
	// one story confirmed by 4 outlets 10 hours ago, one by 3 outlets 4 days ago (outside 72h)
	stories = append(stories, story("tri", 10, 4, 0.5, TopicFiscal))
	stories = append(stories, story("old-tri", 96, 3, 0.5, TopicFiscal))

	sig := ComputeSignals(stories, t0, SignalOptions{})
	var jkh *VelocitySpike
	for i := range sig.Spikes {
		if sig.Spikes[i].Key == "COMB.N0000" {
			t.Errorf("COMB at its usual rate flagged as a spike: %+v", sig.Spikes[i])
		}
		if sig.Spikes[i].Key == "JKH.N0000" {
			jkh = &sig.Spikes[i]
		}
	}
	if jkh == nil {
		t.Fatalf("JKH spike not found: %+v", sig.Spikes)
	}
	// baseline 7/14 = 0.5 a day; lambda 0.5; ratio 4/0.5 = 8; z = (4-0.5)/sqrt(0.5) = 4.95
	if jkh.Recent != 4 || jkh.BaselinePerDay != 0.5 || jkh.Ratio != 8 || math.Abs(jkh.Z-4.95) > 0.01 {
		t.Errorf("JKH spike %+v", *jkh)
	}
	if len(sig.Triangulated) != 1 || sig.Triangulated[0].Key != "tri" || sig.Triangulated[0].Independent != 4 {
		t.Fatalf("triangulated %+v", sig.Triangulated)
	}
	// with only two days of history the baseline is too short for spikes
	short := ComputeSignals(stories, t0, SignalOptions{History: 48 * time.Hour})
	if len(short.Spikes) != 0 || short.Note == "" {
		t.Errorf("spikes reported without a baseline: %+v", short.Spikes)
	}
	flags := sig.Flags(stories[0])
	// the corporate topic also spiked (4 today vs 0.5 a day)
	if len(flags) != 2 || flags[0] != "spike:Corporate" || flags[1] != "spike:JKH.N0000" {
		t.Errorf("flags %v", flags)
	}
}

func TestTrendBySectorAndCategory(t *testing.T) {
	stories := []Story{
		story("a", 1, 1, 0.5, TopicBanking, "COMB.N0000", "HNB.N0000"),
		story("b", 2, 1, -0.3, TopicBanking, "COMB.N0000"),
		story("c", 30, 1, 0.4, TopicCorporate, "JKH.N0000"),
	}
	sectors := map[string]string{"COMB.N0000": "Banks", "HNB.N0000": "Banks", "JKH.N0000": "Capital Goods"}
	from := t0.Add(-3 * 24 * time.Hour)
	tr := BuildTrend(stories, "sector", "day", from, t0, time.UTC, func(s string) string { return sectors[s] })
	if len(tr.Buckets) != 4 {
		t.Fatalf("buckets %v", tr.Buckets)
	}
	if len(tr.Series) != 2 || tr.Series[0].Group != "Banks" || tr.Series[0].Stories != 2 {
		t.Fatalf("series %+v", tr.Series)
	}
	// story a names two banks but counts once for the sector: (0.5 - 0.3) / 2
	if tr.Series[0].Mean != 0.1 || tr.Series[0].Points[0].Positive != 1 || tr.Series[0].Points[0].Negative != 1 {
		t.Fatalf("banks %+v", tr.Series[0])
	}
	cat := BuildTrend(stories, "category", "week", from, t0, time.UTC, nil)
	if len(cat.Series) != 2 || cat.Series[0].Group != TopicBanking {
		t.Fatalf("category trend %+v", cat.Series)
	}
}

func TestRiskIndexHandWorked(t *testing.T) {
	var stories []Story
	// 6 policy stories in the window: sentiments -0.5,-0.5,-0.5,0.5,0,0 each 1 outlet
	sents := []float64{-0.5, -0.5, -0.5, 0.5, 0, 0}
	topics := []string{TopicFiscal, TopicFiscal, TopicPolitics, TopicPolitics, TopicMonetary, TopicMonetary}
	for i, s := range sents {
		stories = append(stories, story(fmt.Sprintf("p%d", i), float64(10+i*20), 1, s, topics[i]))
	}
	// one severe story (curfew) replaces p2's title
	stories[2].Severe = []string{"curfew"}
	// baseline: 15 policy stories over the 30 days before (0.5 a day)
	for i := 0; i < 15; i++ {
		stories = append(stories, story(fmt.Sprintf("b%d", i), float64(7*24+10+i*40), 1, 0, TopicFiscal))
	}
	// a non-policy story is ignored
	stories = append(stories, story("corp", 5, 3, -0.9, TopicCorporate))

	ri := ComputeRiskIndex(stories, t0, 60*24*time.Hour)
	if ri.Index == nil {
		t.Fatalf("no index: %s", ri.Reason)
	}
	// tone: mean -1/6 = -0.1667 -> 50 + 8.33 = 58.33
	// negative share: 3/6 = 50
	// intensity: 6/7 = 0.857 a day vs 15/30 = 0.5 -> ratio 1.714 -> 50 + 30*log2(1.714) = 73.33
	// severe: 1/6 = 0.1667 / 0.4 -> 41.67
	// breadth: fiscal mean -0.5 (neg), politics 0 (not), monetary 0 (not) -> 33.33
	want := map[string]float64{"tone": 58.33, "negative_share": 50, "intensity": 73.33, "severe": 41.67, "breadth": 33.33}
	var total float64
	for _, c := range ri.Components {
		if c.Value == nil {
			t.Fatalf("component %s unavailable: %s", c.ID, c.Reason)
		}
		if math.Abs(*c.Value-want[c.ID]) > 0.02 {
			t.Errorf("%s = %.2f, want %.2f", c.ID, *c.Value, want[c.ID])
		}
		total += want[c.ID] * c.Weight
	}
	if math.Abs(*ri.Index-math.Round(total*10)/10) > 0.11 {
		t.Errorf("index %.1f, want %.1f", *ri.Index, total)
	}
	if ri.Label != "Watch (heuristic)" || ri.Stories != 6 {
		t.Errorf("label %q stories %d", ri.Label, ri.Stories)
	}

	// short history: intensity drops out and the weights rescale
	ri2 := ComputeRiskIndex(stories, t0, 5*24*time.Hour)
	if ri2.Components[2].Value != nil || ri2.Index == nil {
		t.Fatalf("intensity should be unavailable with 5 days of history")
	}
	var sumContrib float64
	for _, c := range ri2.Components {
		if c.Contribution != nil {
			sumContrib += *c.Contribution
		}
	}
	if math.Abs(sumContrib-*ri2.Index) > 0.2 {
		t.Errorf("contributions %.2f do not add to the index %.1f", sumContrib, *ri2.Index)
	}

	// too few stories: no index
	ri3 := ComputeRiskIndex(stories[:3], t0, 60*24*time.Hour)
	if ri3.Index != nil || ri3.Reason == "" {
		t.Errorf("expected no index with 3 stories: %+v", ri3)
	}
}

func TestClassifyTopic(t *testing.T) {
	cases := map[string]string{
		"CBSL raises policy rate by 50 basis points":                   TopicMonetary,
		"IMF approves $340 million for Sri Lanka":                      TopicFiscal,
		"Sri Lanka rupee closes at 332.90/333.00 to US dollar spot":    TopicFX,
		"CSE approves listing of Rs. 5 Bn debenture issue":             TopicMarkets,
		"Tea auction offerings fall to 5.1 M/Kgs":                      TopicAgri,
		"Low-pressure system to pass close to Sri Lanka's south":       TopicClimate,
		"Public sector workers hold sickout":                           TopicPolitics,
		"Tourism Task Force pushes One-Stop-Shop for investors":        TopicTourism,
		"Fuel import expenditure rises by 73.8% in October":            TopicEnergy,
		"Lankem Developments to acquire controlling stake in Kotagala": TopicCorporate,
	}
	for h, want := range cases {
		if got := ClassifyTopic(h, ""); got != want {
			t.Errorf("%q: %s, want %s", h, got, want)
		}
	}
}

func TestPublisher(t *testing.T) {
	cases := map[string]string{
		"Daily FT":                   "dailyft",
		"Daily FT (via Google News)": "dailyft",
		"Ada Derana Biz English (via Google News)": "adaderana",
		"Bloomberg.com (via Google News)":          "bloomberg",
		"The Island":                               "island",
	}
	for in, want := range cases {
		if got := Publisher(in); got != want {
			t.Errorf("Publisher(%q) = %q, want %q", in, got, want)
		}
	}
}
