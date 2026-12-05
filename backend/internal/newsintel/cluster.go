package newsintel

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ClusterMethod documents how stories are grouped.
const ClusterMethod = "Heuristic: headlines are normalised (publisher tails removed, stop words dropped, light " +
	"stemming, finance synonyms folded such as unlocks/approves/releases, amounts stripped of units) and compared " +
	"with a blend of TF-IDF cosine and weighted word overlap, plus a bonus for a shared amount. Two items join the same story when they were published within 48 hours of each " +
	"other and their similarity reaches the threshold; the same link or the same normalised headline always joins. " +
	"Sharing a tagged company adds to the similarity and naming different companies subtracts from it."

// Doc is one news item as the clusterer sees it.
type Doc struct {
	ID         string
	Title      string
	Summary    string
	Link       string // canonical link (CanonicalLink)
	Tickers    []string
	Published  time.Time
	ClusterKey string // preset keys are kept; empty keys are assigned
}

// ClusterOptions tunes the clusterer. Zero values take the defaults.
type ClusterOptions struct {
	Window    time.Duration // default 48h
	Threshold float64       // default 0.40
}

func (o ClusterOptions) withDefaults() ClusterOptions {
	if o.Window <= 0 {
		o.Window = 48 * time.Hour
	}
	if o.Threshold <= 0 {
		o.Threshold = 0.40
	}
	return o
}

// synonyms fold finance verbs and nouns that different outlets use for the same event.
var synonyms = map[string]string{
	"approv": "approve", "approve": "approve", "unlock": "approve", "releas": "approve", "release": "approve",
	"disburs": "approve", "disburse": "approve", "hand": "approve", "clear": "approve", "secur": "approve",
	"secure": "approve", "grant": "approve", "sanction": "approve", "complet": "approve",
	"tranche": "fund", "instalment": "fund", "installment": "fund", "disbursement": "fund", "fund": "fund",
	"loan": "fund", "aid": "fund", "financ": "fund", "facility": "fund", "program": "fund", "programme": "fund",
	"cbsl": "cbsl", "governor": "cbsl",
	"hike": "raise", "rais": "raise", "raise": "raise", "lift": "raise", "increas": "raise", "increase": "raise",
	"cut": "cut", "lower": "cut", "reduc": "cut", "reduce": "cut", "slash": "cut",
	"lkr": "rupee", "rupee": "rupee", "usd": "dollar", "dollar": "dollar",
	"ccpi": "inflation", "ncpi": "inflation", "inflation": "inflation",
	"bourse": "cse", "aspi": "cse", "cse": "cse",
	"climb": "rise", "ris": "rise", "rise": "rise", "jump": "rise", "surg": "rise", "surge": "rise", "rose": "rise",
	"spik": "rise", "spike": "rise", "soar": "rise", "top": "rise",
	"fall": "fall", "fell": "fall", "drop": "fall", "declin": "fall", "decline": "fall", "slip": "fall", "dip": "fall",
	"budget": "budget", "unveil": "present", "present": "present", "table": "present",
}

// SimilarityTokens are the normalised tokens used for clustering: title (publisher tail removed)
// plus the first sentence of the summary at a lower weight is not used, so that relays with
// different summaries still meet.
func SimilarityTokens(title string) []string {
	toks := ContentTokens(phraseFolder.Replace(strings.ToLower(StripPublisherSuffix(title))))
	out := make([]string, 0, len(toks))
	seen := map[string]bool{}
	for _, t := range toks {
		t = foldAmount(t)
		if s, ok := synonyms[t]; ok {
			t = s
		}
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

var phraseFolder = strings.NewReplacer("central bank", "cbsl", "policy rate", "rate", "key rate", "rate",
	"interest rate", "rate", "policy rates", "rates", "us$", "us ", "rs.", "rs ")

// foldAmount strips unit suffixes from amounts ("340m", "340mn", "2.7b" -> "340", "2.7") and
// drops pure years and single digits, which tie unrelated stories together.
func foldAmount(t string) string {
	r := []rune(t)
	if len(r) == 0 || !unicode.IsDigit(r[0]) {
		return t
	}
	end := len(r)
	for end > 0 && unicode.IsLetter(r[end-1]) {
		end--
	}
	n := string(r[:end])
	if len(n) == 1 {
		return ""
	}
	if len(n) == 4 && (strings.HasPrefix(n, "19") || strings.HasPrefix(n, "20")) {
		return ""
	}
	return n
}

// DedupeKey normalises a headline for exact-duplicate detection (same as the wire's key).
func DedupeKey(title string) string {
	return strings.Join(Tokens(title), " ")
}

// feat is a doc's weighted token set.
type feat struct {
	w    map[string]float64 // token -> idf weight
	norm float64            // L2 norm of the weights
	sum  float64            // sum of the weights
	nums map[string]bool    // distinctive amounts ("340", "9.4%")
}

func featurise(toks []string, idf map[string]float64) feat {
	f := feat{w: make(map[string]float64, len(toks)), nums: map[string]bool{}}
	for _, t := range toks {
		w := 1.0
		if idf != nil {
			if x, ok := idf[t]; ok {
				w = x
			} else {
				w = maxIDF(idf)
			}
		}
		f.w[t] = w
		f.norm += w * w
		f.sum += w
		if t != "" && t[0] >= '0' && t[0] <= '9' {
			f.nums[t] = true
		}
	}
	f.norm = math.Sqrt(f.norm)
	return f
}

// similarity blends TF-IDF cosine with the weighted overlap coefficient (shared weight over the
// smaller headline's weight), which suits short headlines where one outlet adds detail the
// other leaves out. A shared distinctive amount adds 0.2 when another word is shared too.
func similarity(a, b feat) float64 {
	if len(a.w) == 0 || len(b.w) == 0 {
		return 0
	}
	var dot, shared float64
	var sharedWords, sharedNums int
	for k, wa := range a.w {
		if wb, ok := b.w[k]; ok {
			dot += wa * wb
			shared += wa
			if a.nums[k] {
				sharedNums++
			} else {
				sharedWords++
			}
		}
	}
	cos := dot / (a.norm * b.norm)
	overlap := shared / math.Min(a.sum, b.sum)
	sim := 0.5*cos + 0.5*overlap
	if sharedWords+sharedNums < 3 && sharedNums == 0 {
		// two common words are too little to call it the same story on overlap alone
		sim = cos
	}
	if sharedNums > 0 && sharedWords > 0 {
		sim += 0.2
	}
	return math.Min(1, sim)
}

// Similarity is the clustering similarity of two docs including the ticker adjustment, for
// tests and diagnostics. idf may be nil (uniform weights).
func Similarity(a, b Doc, idf map[string]float64) float64 {
	return adjust(similarity(featurise(SimilarityTokens(a.Title), idf), featurise(SimilarityTokens(b.Title), idf)),
		a.Tickers, b.Tickers)
}

func maxIDF(idf map[string]float64) float64 {
	if x, ok := idf["\x00max"]; ok {
		return x
	}
	return 1
}

// adjust raises the similarity of items naming the same company and sharply lowers it for
// items naming only different companies (two debenture listings are two stories).
func adjust(sim float64, a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return sim
	}
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return math.Min(1, sim+0.12)
			}
		}
	}
	return sim - 0.4
}

// BuildIDF computes smoothed inverse document frequencies over a corpus of titles.
func BuildIDF(titles []string) map[string]float64 {
	df := map[string]int{}
	for _, t := range titles {
		for _, tok := range SimilarityTokens(t) {
			df[tok]++
		}
	}
	n := float64(len(titles))
	idf := make(map[string]float64, len(df)+1)
	for k, d := range df {
		idf[k] = math.Log((n+1)/(float64(d)+1)) + 1
	}
	idf["\x00max"] = math.Log(n+1) + 1
	return idf
}

// Cluster assigns a cluster key to every doc without one and returns docID -> key. Docs are
// processed oldest first; each joins the most similar earlier doc within the window when the
// similarity reaches the threshold (single linkage), otherwise it starts a cluster keyed by its
// own ID. Preset keys are never changed, so keys stay stable across runs.
func Cluster(docs []Doc, opt ClusterOptions) map[string]string {
	opt = opt.withDefaults()
	idx := make([]int, len(docs))
	for i := range docs {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		da, db := docs[idx[a]], docs[idx[b]]
		if !da.Published.Equal(db.Published) {
			return da.Published.Before(db.Published)
		}
		return da.ID < db.ID
	})
	titles := make([]string, len(docs))
	for i, d := range docs {
		titles[i] = d.Title
	}
	idf := BuildIDF(titles)

	vecs := make([]feat, len(docs))
	dedupe := make([]string, len(docs))
	for i, d := range docs {
		vecs[i] = featurise(SimilarityTokens(d.Title), idf)
		dedupe[i] = DedupeKey(StripPublisherSuffix(d.Title))
	}
	keys := make(map[string]string, len(docs))
	byLink := map[string]string{}
	byTitle := map[string]int{}    // normalised headline -> first doc index
	inverted := map[string][]int{} // token -> processed doc indices
	members := map[string][]int{}
	for _, i := range idx {
		d := docs[i]
		key := d.ClusterKey
		if key == "" {
			if d.Link != "" {
				key = byLink[d.Link]
			}
			if j, ok := byTitle[dedupe[i]]; key == "" && ok && dedupe[i] != "" &&
				absDur(d.Published.Sub(docs[j].Published)) <= opt.Window {
				key = keys[docs[j].ID]
			}
		}
		if key == "" {
			best, bestSim := -1, opt.Threshold
			seen := map[int]bool{}
			for tok := range vecs[i].w {
				for _, j := range inverted[tok] {
					if seen[j] {
						continue
					}
					seen[j] = true
					if absDur(d.Published.Sub(docs[j].Published)) > opt.Window {
						continue
					}
					s := adjust(similarity(vecs[i], vecs[j]), d.Tickers, docs[j].Tickers)
					if s < bestSim {
						continue
					}
					// guard against chaining: the item must also resemble the story as a whole
					if k := keys[docs[j].ID]; len(members[k]) > 1 &&
						avgSimilarity(vecs, docs, i, members[k], opt.Window) < avgLinkFactor*opt.Threshold {
						continue
					}
					best, bestSim = j, s
				}
			}
			if best >= 0 {
				key = keys[docs[best].ID]
			}
		}
		if key == "" {
			key = d.ID
		}
		keys[d.ID] = key
		if d.Link != "" {
			if _, ok := byLink[d.Link]; !ok {
				byLink[d.Link] = key
			}
		}
		if dedupe[i] != "" {
			byTitle[dedupe[i]] = i
		}
		for tok := range vecs[i].w {
			inverted[tok] = append(inverted[tok], i)
		}
		members[key] = append(members[key], i)
	}
	return keys
}

// avgLinkFactor: an item joins a multi-item story only when its mean similarity to the story's
// members (inside the window) is at least this share of the threshold.
const avgLinkFactor = 0.6

func avgSimilarity(vecs []feat, docs []Doc, i int, group []int, window time.Duration) float64 {
	var sum float64
	var n int
	for _, j := range group {
		if absDur(docs[i].Published.Sub(docs[j].Published)) > window {
			continue
		}
		sum += adjust(similarity(vecs[i], vecs[j]), docs[i].Tickers, docs[j].Tickers)
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
