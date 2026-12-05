package newsintel

import (
	"math"
	"sort"
	"time"
)

// SignalsMethod explains the feed signals.
const SignalsMethod = "Heuristic. Velocity: for each tagged company and each topic, distinct stories first seen in the " +
	"last 24 hours are compared with the average per day over the 14 days before; a spike needs at least 3 stories, " +
	"3 times the baseline (a baseline under 0.5 a day counts as 0.5) and a Poisson z-score of 3 or more. " +
	"Triangulation: a story from the last 72 hours reported by at least 3 independent outlets (a Google News relay " +
	"of an outlet counts as that outlet). Signals describe coverage, not price direction."

// SignalOptions tunes the signal rules. Zero values take the defaults above.
type SignalOptions struct {
	Recent         time.Duration // 24h
	Baseline       time.Duration // 14 days before the recent window
	MinStories     int           // 3
	MinRatio       float64       // 3
	MinZ           float64       // 3
	MinBaseline    float64       // 0.5 stories a day
	TriWindow      time.Duration // 72h
	MinIndependent int           // 3
	// History is how far back stored stories reach. The baseline uses at most History minus the
	// recent window; under 3 days of baseline no spikes are reported. Zero means the full
	// baseline window is available.
	History time.Duration
}

func (o SignalOptions) withDefaults() SignalOptions {
	if o.Recent <= 0 {
		o.Recent = 24 * time.Hour
	}
	if o.Baseline <= 0 {
		o.Baseline = 14 * 24 * time.Hour
	}
	if o.MinStories <= 0 {
		o.MinStories = 3
	}
	if o.MinRatio <= 0 {
		o.MinRatio = 3
	}
	if o.MinZ <= 0 {
		o.MinZ = 3
	}
	if o.MinBaseline <= 0 {
		o.MinBaseline = 0.5
	}
	if o.TriWindow <= 0 {
		o.TriWindow = 72 * time.Hour
	}
	if o.MinIndependent <= 0 {
		o.MinIndependent = 3
	}
	return o
}

// VelocitySpike is a company or topic mentioned far more than its baseline.
type VelocitySpike struct {
	Kind           string       `json:"kind"` // ticker | topic
	Key            string       `json:"key"`  // symbol or topic name
	Recent         int          `json:"recent"`
	BaselinePerDay float64      `json:"baselinePerDay"`
	Ratio          float64      `json:"ratio"`
	Z              float64      `json:"z"`
	Stories        []StoryBrief `json:"stories"`
}

// Triangulated is a story confirmed by several independent outlets.
type Triangulated struct {
	StoryBrief
	Publishers []string `json:"publishers"`
	SpreadMins int      `json:"spreadMinutes"` // first to last report
}

// StoryBrief identifies a story in signal payloads.
type StoryBrief struct {
	Key         string    `json:"key"`
	Title       string    `json:"title"`
	Link        string    `json:"link"`
	FirstSeen   time.Time `json:"firstSeen"`
	Independent int       `json:"independent"`
	Label       string    `json:"label"`
	Tickers     []string  `json:"tickers"`
}

// Brief returns the story's identifying fields.
func (s Story) Brief() StoryBrief {
	return StoryBrief{Key: s.Key, Title: s.Lead.Title, Link: s.Lead.Link, FirstSeen: s.FirstSeen,
		Independent: s.Independent, Label: s.Label, Tickers: s.Tickers}
}

// Signals holds the feed signals at a point in time.
type Signals struct {
	AsOf         time.Time       `json:"asOf"`
	RecentFrom   time.Time       `json:"recentFrom"`
	Spikes       []VelocitySpike `json:"spikes"`
	Triangulated []Triangulated  `json:"triangulated"`
	Method       string          `json:"method"`
	// BaselineDays is the length of the baseline actually used; Note explains a missing one.
	BaselineDays float64 `json:"baselineDays"`
	Note         string  `json:"note,omitempty"`
}

// ComputeSignals finds velocity spikes and triangulated stories among stories, as of now.
func ComputeSignals(stories []Story, now time.Time, opt SignalOptions) Signals {
	opt = opt.withDefaults()
	out := Signals{AsOf: now.UTC(), RecentFrom: now.Add(-opt.Recent).UTC(), Spikes: []VelocitySpike{}, Triangulated: []Triangulated{}, Method: SignalsMethod}
	recentFrom := now.Add(-opt.Recent)
	baseline := opt.Baseline
	if opt.History > 0 && opt.History-opt.Recent < baseline {
		baseline = opt.History - opt.Recent
	}
	baseFrom := recentFrom.Add(-baseline)
	baseDays := baseline.Hours() / 24
	out.BaselineDays = round2(math.Max(baseDays, 0))
	spikesOK := baseDays >= 3
	if !spikesOK {
		out.Note = "velocity spikes need at least 3 days of stored stories before the last 24 hours"
	}

	type acc struct {
		recent []Story
		base   int
	}
	counts := map[[2]string]*acc{}
	bump := func(kind, key string, st Story, recent bool) {
		k := [2]string{kind, key}
		a := counts[k]
		if a == nil {
			a = &acc{}
			counts[k] = a
		}
		if recent {
			a.recent = append(a.recent, st)
		} else {
			a.base++
		}
	}
	for _, st := range stories {
		t := st.FirstSeen
		if t.After(now) || t.Before(baseFrom) {
			continue
		}
		recent := !t.Before(recentFrom)
		for _, tk := range st.Tickers {
			bump("ticker", tk, st, recent)
		}
		if st.Topic != "" && st.Topic != TopicGeneral {
			bump("topic", st.Topic, st, recent)
		}
	}
	for k, a := range counts {
		n := len(a.recent)
		if !spikesOK || n < opt.MinStories {
			continue
		}
		perDay := float64(a.base) / baseDays
		lambda := math.Max(perDay, opt.MinBaseline) * opt.Recent.Hours() / 24
		ratio := float64(n) / lambda
		z := (float64(n) - lambda) / math.Sqrt(lambda)
		if ratio < opt.MinRatio || z < opt.MinZ {
			continue
		}
		sp := VelocitySpike{Kind: k[0], Key: k[1], Recent: n, BaselinePerDay: round2(perDay),
			Ratio: round2(ratio), Z: round2(z), Stories: []StoryBrief{}}
		sort.SliceStable(a.recent, func(i, j int) bool { return a.recent[i].Independent > a.recent[j].Independent })
		for i, st := range a.recent {
			if i == 3 {
				break
			}
			sp.Stories = append(sp.Stories, st.Brief())
		}
		out.Spikes = append(out.Spikes, sp)
	}
	sort.SliceStable(out.Spikes, func(i, j int) bool {
		if out.Spikes[i].Z != out.Spikes[j].Z {
			return out.Spikes[i].Z > out.Spikes[j].Z
		}
		return out.Spikes[i].Key < out.Spikes[j].Key
	})

	triFrom := now.Add(-opt.TriWindow)
	for _, st := range stories {
		if st.Independent < opt.MinIndependent || st.LastSeen.Before(triFrom) || st.FirstSeen.After(now) {
			continue
		}
		out.Triangulated = append(out.Triangulated, Triangulated{StoryBrief: st.Brief(), Publishers: st.Publishers,
			SpreadMins: int(st.LastSeen.Sub(st.FirstSeen).Minutes())})
	}
	sort.SliceStable(out.Triangulated, func(i, j int) bool {
		a, b := out.Triangulated[i], out.Triangulated[j]
		if a.Independent != b.Independent {
			return a.Independent > b.Independent
		}
		return a.FirstSeen.After(b.FirstSeen)
	})
	return out
}

// Flags returns the signal badges for one story: "triangulated" and "spike:<ticker or topic>"
// when the story is recent and names a spiking company or topic.
func (s Signals) Flags(st Story) []string {
	var out []string
	for _, t := range s.Triangulated {
		if t.Key == st.Key {
			out = append(out, "triangulated")
			break
		}
	}
	if st.FirstSeen.Before(s.RecentFrom) {
		return out
	}
	for _, sp := range s.Spikes {
		hit := sp.Kind == "topic" && sp.Key == st.Topic
		for _, tk := range st.Tickers {
			if sp.Kind == "ticker" && sp.Key == tk {
				hit = true
			}
		}
		if hit {
			out = append(out, "spike:"+sp.Key)
		}
	}
	return out
}
