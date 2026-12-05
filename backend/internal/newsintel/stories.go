package newsintel

import (
	"math"
	"sort"
	"strings"
	"time"
)

// Item is one stored news item with its derived fields.
type Item struct {
	Key        string    `json:"key"`
	ClusterKey string    `json:"clusterKey"`
	FeedKind   string    `json:"feedKind"` // wire | policy | user
	FeedID     string    `json:"feedId"`
	Title      string    `json:"title"`
	Link       string    `json:"link"`
	Source     string    `json:"source"`
	Publisher  string    `json:"publisher"`
	Summary    string    `json:"summary,omitempty"`
	Category   string    `json:"category,omitempty"`
	Topic      string    `json:"topic"`
	Tickers    []string  `json:"tickers"`
	Published  time.Time `json:"published"`
	Sentiment  float64   `json:"sentiment"`
	Label      string    `json:"label"`
}

// Story is a cluster of items reporting the same event.
type Story struct {
	Key         string    `json:"key"`
	Lead        Item      `json:"lead"`
	Items       []Item    `json:"items"`
	Publishers  []string  `json:"publishers"`  // distinct independent outlets
	Independent int       `json:"independent"` // len(Publishers)
	FirstSeen   time.Time `json:"firstSeen"`
	LastSeen    time.Time `json:"lastSeen"`
	Tickers     []string  `json:"tickers"`
	Topic       string    `json:"topic"`
	Theme       string    `json:"theme,omitempty"`
	Sentiment   float64   `json:"sentiment"` // mean over outlets, each outlet once
	Label       string    `json:"label"`
	Severe      []string  `json:"severe,omitempty"` // severe-event terms in the headlines
}

// BuildStories groups items by cluster key. The lead is the earliest item (ties: the one with a
// summary, then the shortest title). Stories are returned newest first by last item.
func BuildStories(items []Item) []Story {
	by := map[string][]Item{}
	var order []string
	for _, it := range items {
		k := it.ClusterKey
		if k == "" {
			k = it.Key
		}
		if _, ok := by[k]; !ok {
			order = append(order, k)
		}
		by[k] = append(by[k], it)
	}
	out := make([]Story, 0, len(order))
	for _, k := range order {
		out = append(out, buildStory(k, by[k]))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].LastSeen.Equal(out[j].LastSeen) {
			return out[i].LastSeen.After(out[j].LastSeen)
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func buildStory(key string, members []Item) Story {
	sort.SliceStable(members, func(i, j int) bool {
		a, b := members[i], members[j]
		if !a.Published.Equal(b.Published) {
			return a.Published.Before(b.Published)
		}
		if (a.Summary != "") != (b.Summary != "") {
			return a.Summary != ""
		}
		return len(a.Title) < len(b.Title)
	})
	st := Story{Key: key, Lead: members[0], Items: members, FirstSeen: members[0].Published,
		LastSeen: members[len(members)-1].Published, Tickers: []string{}, Publishers: []string{}}
	pubScore := map[string]float64{}
	var pubOrder []string
	tick := map[string]bool{}
	topics := map[string]int{}
	severe := map[string]bool{}
	for _, it := range members {
		p := it.Publisher
		if p == "" {
			p = Publisher(it.Source)
		}
		if _, ok := pubScore[p]; !ok {
			pubOrder = append(pubOrder, p)
			pubScore[p] = it.Sentiment
		}
		for _, t := range it.Tickers {
			if !tick[t] {
				tick[t] = true
				st.Tickers = append(st.Tickers, t)
			}
		}
		if it.Topic != "" {
			topics[it.Topic]++
		}
		for _, term := range SevereTerms(it.Title) {
			severe[term] = true
		}
	}
	st.Publishers = pubOrder
	st.Independent = len(pubOrder)
	var sum float64
	for _, p := range pubOrder {
		sum += pubScore[p]
	}
	st.Sentiment = round2(sum / float64(len(pubOrder)))
	st.Label = LabelFor(st.Sentiment)
	st.Topic = st.Lead.Topic
	best := topics[st.Topic]
	for _, t := range TopicOrder {
		if topics[t] > best {
			st.Topic, best = t, topics[t]
		}
	}
	if th, ok := ThemeFor(st.Topic); ok && (st.Topic != TopicTrade || mentionsTradePolicy(members)) {
		st.Theme = th
	}
	for t := range severe {
		st.Severe = append(st.Severe, t)
	}
	sort.Strings(st.Severe)
	return st
}

var tradePolicyWords = setOf(`export exports exporter exporters import imports tariff tariffs trade gsp fta fdi
customs duty duties quota quotas`)

// mentionsTradePolicy reports whether a trade-and-industry story is about trade policy or flows
// (exports, tariffs, FDI) rather than one company's factory or launch.
func mentionsTradePolicy(members []Item) bool {
	for _, it := range members {
		for _, t := range Tokens(it.Title) {
			if tradePolicyWords[t] {
				return true
			}
		}
	}
	return false
}

// severePhrases mark events that move country risk on their own, whatever the tone.
var severePhrases = []string{"default", "sanction", "curfew", "emergency", "protest", "strike",
	"sickout", "hartal", "war", "attack", "conflict", "unrest", "downgrade", "shortage", "power cut", "load shedding",
	"crisis", "riot", "impeach", "dissolve", "no confidence", "no-confidence", "coup", "cyclone", "flood", "tsunami",
	"blockade", "fuel queue"}

// SevereTerms lists the severe-event phrases found in a headline.
func SevereTerms(title string) []string {
	joined := " " + strings.Join(Tokens(title), " ") + " "
	var out []string
	for _, p := range severePhrases {
		q := strings.Join(Tokens(p), " ")
		if strings.Contains(joined, " "+q+" ") || strings.Contains(joined, " "+q+"s ") {
			out = append(out, p)
		}
	}
	return out
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
