package newsintel

import (
	"math"
	"sort"
	"strings"
)

// SentimentMethod names the local model so every score can be labelled with how it was made.
const SentimentMethod = "heuristic:lexicon-v1"

// SentimentMethodNote explains the heuristic in one paragraph for the UI.
const SentimentMethodNote = "Heuristic, not a forecast: a finance word list with Sri Lanka terms (IMF tranche, rupee, " +
	"CBSL rate moves, power cuts, fuel queues). Words that are bad when they rise (inflation, costs, deficit, NPLs) " +
	"flip the direction words next to them, negations (not, fails to, no) reverse the next few words, and " +
	"intensifiers (sharply, record) or softeners (slightly) scale them. The headline counts twice as much as the summary."

// Sentiment is the score of one text.
type Sentiment struct {
	Score  float64  `json:"score"` // -1 .. +1
	Label  string   `json:"label"` // positive | neutral | negative
	Method string   `json:"method"`
	Hits   []LexHit `json:"hits,omitempty"`
}

// LexHit is one lexicon term that moved the score, after negation and modifiers.
type LexHit struct {
	Term   string  `json:"term"`
	Weight float64 `json:"weight"`
}

// Label thresholds on the normalised score.
const (
	PositiveThreshold = 0.2
	NegativeThreshold = -0.2
)

// LabelFor maps a score to its label.
func LabelFor(score float64) string {
	switch {
	case score >= PositiveThreshold:
		return "positive"
	case score <= NegativeThreshold:
		return "negative"
	}
	return "neutral"
}

// lexicon maps stems and phrases to a polarity weight. Phrases (space separated) are matched on
// raw tokens before single words and consume them. Weights roughly follow: 1 mild, 2 clear,
// 3 severe.
var phraseLexicon = map[string]float64{
	// Sri Lanka policy and macro
	"imf tranche": 1.5, "imf disbursement": 1.5, "eff review": 0.5, "staff level agreement": 2, "staff-level agreement": 2,
	"debt restructuring": 0, "sovereign default": -3, "debt default": -3, "rating upgrade": 2, "rating downgrade": -2.5,
	"investment grade": 1.5, "rate cut": 1.5, "rate cuts": 1.5, "cuts rates": 1.5, "cuts policy rate": 1.5, "rate hike": -1.5,
	"rate rise": -1.5, "rate increase": -1.5, "raises policy rate": -1.5, "lifts key rate": -1.5, "tax cut": 1.5, "tax hike": -1.5,
	"tax relief": 1.5, "power cut": -2, "power cuts": -2, "load shedding": -2, "fuel queue": -2, "fuel queues": -2,
	"fuel shortage": -2.5, "gas shortage": -2.5, "state of emergency": -2.5, "curfew": -2.5, "watch list": -1.5,
	"going concern": -2, "foreign buying": 1.5, "foreign selling": -1.5, "net foreign inflow": 1.5, "net foreign outflow": -1.5,
	"record high": 1.5, "all time high": 1.5, "record low": -1.5, "new high": 1, "new low": -1, "profit warning": -2.5,
	"profit taking": -0.5, "price cap": -0.5, "bad loans": -1.5, "non performing": -1.5, "cost of living": -1,
	"rupee appreciates": 1, "rupee strengthens": 1, "rupee depreciates": -1.5, "rupee weakens": -1.5, "rupee falls": -1.5,
	"missed target": -1.5, "reserve target": 0, "on track": 1, "back on track": 1.5, "rights issue": 0, "approves listing": 0, "approved listing": 0, "approval for listing": 0, "share buyback": 1,
	"interim dividend": 1, "final dividend": 1, "special dividend": 1.5, "dividend cut": -1.5, "first time": 0,
	"ends lower": -1, "closes lower": -1, "ends higher": 1, "closes higher": 1, "negative note": -1.5, "positive note": 1.5,
	"mixed note": 0, "in the red": -1.5, "in the green": 1.5,
}

var wordLexicon = map[string]float64{
	// gains, growth, approvals
	"profit": 1.5, "profitable": 1.5, "gain": 1.5, "growth": 1.5, "grow": 1, "surge": 2, "soar": 2, "rally": 2,
	"jump": 1.5, "climb": 1, "rise": 1, "rose": 1, "increase": 1, "higher": 0.8, "boost": 1.5, "upgrade": 2,
	"upgrad": 2, "beat": 1.5, "rebound": 1.5, "recover": 1.5, "recovery": 1.5, "improve": 1.5, "strengthen": 1.2,
	"strong": 1.2, "stronger": 1.2, "robust": 1.5, "resilient": 1, "stable": 0.8, "stability": 0.8, "steady": 0.5,
	"expand": 1.2, "expansion": 1.2, "inflow": 1.5, "surplus": 1.5, "approve": 1, "approv": 1, "secure": 1, "unlock": 1,
	"disburse": 1, "disbursement": 1, "invest": 0.8, "investment": 0.8, "investor": 0.3, "win": 1.2, "won": 1.2, "award": 0.8,
	"honour": 0.8, "honours": 0.8, "record": 0.8, "outperform": 1.5, "bullish": 2, "optimism": 1.5, "optimistic": 1.5,
	"confidence": 1, "appreciate": 1, "appreciat": 1, "ease": 1, "eas": 1, "easing": 1, "relief": 1.2, "reform": 0.8,
	"dividend": 0.8, "positive": 1, "success": 1.5, "successful": 1.5, "milestone": 1, "launch": 0.5, "partnership": 0.5,
	"acquire": 0.3, "turnaround": 1.5, "upbeat": 1.5, "momentum": 0.8, "accelerate": 0.5, "benefit": 1, "opportunity": 0.8,
	// losses, falls, stress
	"loss": -2, "lose": -1.5, "losing": -1.5, "lost": -1.5, "decline": -1.5, "declin": -1.5, "fall": -1.5, "fell": -1.5,
	"drop": -1.5, "dip": -1, "slip": -1, "shed": -1.2, "slump": -2, "plunge": -2.5, "tumble": -2, "crash": -3, "sink": -2,
	"lower": -0.8, "weak": -1.5, "weaker": -1.5, "weaken": -1.5, "crisis": -2.5, "default": -2.5, "downgrade": -2,
	"downgrad": -2, "warn": -1.5, "warning": -1.5, "impairment": -2, "strike": -1.5, "protest": -1.5, "sickout": -1.5,
	"shortage": -2, "deficit": -1, "delay": -1, "miss": -1.5, "missed": -1.5, "outflow": -1.5, "pullout": -1.5,
	"fraud": -2.5, "scam": -2, "fake": -1.5, "prohibited": -1.5, "illegal": -1.5, "austerity": -1.5, "depreciate": -1.5,
	"depreciat": -1.5, "hike": -1.2, "tighten": -1, "concern": -1, "risk": -1, "uncertainty": -1.5, "volatile": -1,
	"volatility": -1, "pressure": -1, "shock": -1.5, "turmoil": -2, "unrest": -2, "conflict": -2, "war": -2.5,
	"sanction": -2, "flood": -2, "cyclone": -2, "drought": -1.5, "landslide": -2, "disaster": -2.5, "derail": -1.5,
	"bankrupt": -3, "bankruptcy": -3, "insolvency": -3, "insolvent": -3, "liquidation": -2.5, "suspend": -1.5, "postpone": -1, "scrap": -1, "reject": -1.2,
	"suspension": -1.5, "penalty": -1.5, "fine": -0.5, "investigation": -1.5, "probe": -1.5, "arrest": -1.5, "corruption": -2,
	"poverty": -1.5, "inequality": -1, "struggle": -1.5, "fail": -1.5, "failure": -2, "negative": -1, "bearish": -2,
	"pessimism": -1.5, "subdued": -1, "sluggish": -1.5, "stall": -1.5, "slowdown": -1.5, "slow": -1, "squander": -1.5,
	"fray": -1.5, "frays": -1.5, "worsen": -2, "worsening": -2, "deepen": -1, "deepening": -1, "cut": -1, "cuts": -1,
	"pull": -1.2, "pulls": -1.2, "withdraw": -1.2, "releas": 0.5, "layoff": -2, "redundancy": -1.5, "close": 0, "closure": -1.5, "halt": -1.5, "spike": -1, "inflation": -0.5,
}

// upIsBad lists stems whose rise is bad news: a direction word next to one of these has its
// sign flipped ("inflation rises" is negative, "inflation eases" positive).
var upIsBad = setOf(`inflation ccpi ncpi cost costs price prices fuel deficit debt npl npls loss losses unemployment
poverty import imports expenditure spending borrowing yield yields rate rates tax taxes tariff tariffs arrears
default defaults impairment impairments outflow outflows`)

// upIsGood lists subjects whose rise is good news; the nearest subject wins, so "tax revenue
// rises" stays positive although "tax" alone is up-is-bad.
var upIsGood = setOf(`revenue revenues profit profits earnings reserves export exports remittance remittances arrivals
turnover growth income sales inflow inflows gdp output index aspi sl20 shares stocks investment investments
collection collections disbursement dividend dividends recovery demand margin margins`)

// direction words: their stems and whether they mean "up".
var directionUp = setOf(`rise rises rose rising risen increase increases increased increasing jump jumps jumped surge
surges surged soar soars soared climb climbs climbed hike hikes hiked spike spikes spiked higher up raise raises raised
lift lifts lifted tops widen widens widened`)

var directionDown = setOf(`fall falls fell falling drop drops dropped decline declines declined declining ease eases
eased easing cut cuts lower lowered dip dips dipped slip slips slipped narrow narrows narrowed shrink shrinks shrank
reduce reduces reduced`)

var negators = setOf(`not no never without fails failed fail unable lack lacks lacking neither nor cannot cant dont
doesnt didnt wont isnt arent wasnt hasnt havent`)

// blockers carry their own (negative) weight and also reverse the good news that follows:
// "delays fuel price relief", "scraps tax cut".
var blockers = setOf(`delay delays delayed postpone postpones postponed scrap scraps scrapped halt halts halted
block blocks blocked reject rejects rejected withdraw withdraws withdrawn`)

var intensifiers = map[string]float64{
	"sharply": 1.5, "sharp": 1.5, "steep": 1.5, "steeply": 1.5, "significantly": 1.4, "significant": 1.3, "massive": 1.5,
	"biggest": 1.4, "highest": 1.3, "lowest": 1.3, "major": 1.2, "heavy": 1.3, "heavily": 1.3, "strongly": 1.3,
	"severe": 1.5, "severely": 1.5, "further": 1.2, "double": 1.3, "doubles": 1.3, "triple": 1.4,
	"slightly": 0.5, "slight": 0.5, "marginally": 0.5, "marginal": 0.5, "modest": 0.6, "modestly": 0.6, "mild": 0.6,
	"mildly": 0.6, "somewhat": 0.6, "partly": 0.6, "flat": 0.3,
}

// contrast words: the clause before is down-weighted and the clause after kept ("but"), or the
// clause after is down-weighted ("despite", "amid").
var contrastAfter = setOf(`but however yet although though`)
var contrastConcede = setOf(`despite amid notwithstanding`)

// ScoreText scores a headline and an optional summary. The headline weighs twice the summary.
func ScoreText(headline, summary string) Sentiment {
	hs, hh := scoreSpan(headline)
	ss, sh := scoreSpan(summary)
	raw := hs + 0.5*ss
	for i := range sh {
		sh[i].Weight *= 0.5
	}
	hits := append(hh, sh...)
	score := normalise(raw)
	sort.SliceStable(hits, func(i, j int) bool { return math.Abs(hits[i].Weight) > math.Abs(hits[j].Weight) })
	if len(hits) > 8 {
		hits = hits[:8]
	}
	for i := range hits {
		hits[i].Weight = round2(hits[i].Weight)
	}
	return Sentiment{Score: score, Label: LabelFor(score), Method: SentimentMethod, Hits: hits}
}

// normalise squashes a raw sum into -1..1 the way VADER does (x / sqrt(x^2 + alpha)).
func normalise(raw float64) float64 {
	if raw == 0 {
		return 0
	}
	return round2(raw / math.Sqrt(raw*raw+6))
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

type tok struct {
	raw  string
	stem string
}

func scoreSpan(text string) (float64, []LexHit) {
	if strings.TrimSpace(text) == "" {
		return 0, nil
	}
	raw := Tokens(text)
	toks := make([]tok, len(raw))
	for i, t := range raw {
		toks[i] = tok{raw: t, stem: Stem(t)}
	}
	var sum float64
	var hits []LexHit
	negateUntil := -1
	clauseWeight := 1.0
	var clauseHits []int // indices into hits for the current clause, for "but" down-weighting
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if contrastAfter[t.raw] {
			// down-weight what came before in this clause
			for _, hi := range clauseHits {
				sum -= hits[hi].Weight * 0.5
				hits[hi].Weight *= 0.5
			}
			clauseHits = nil
			clauseWeight = 1.0
			continue
		}
		if contrastConcede[t.raw] {
			clauseWeight = 0.5
			continue
		}
		if negators[t.raw] || t.raw == "fails" || t.raw == "failed" {
			negateUntil = i + 3
			continue
		}
		// phrases of up to four tokens, longest first
		matched := false
		for n := 4; n >= 2; n-- {
			if i+n > len(toks) {
				continue
			}
			parts := make([]string, n)
			for k := 0; k < n; k++ {
				parts[k] = toks[i+k].raw
			}
			p := strings.Join(parts, " ")
			if w, ok := phraseLexicon[p]; ok {
				if w != 0 {
					w = modify(toks, i, w, negateUntil) * clauseWeight
					sum += w
					hits = append(hits, LexHit{Term: p, Weight: w})
					clauseHits = append(clauseHits, len(hits)-1)
				}
				i += n - 1
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		w, ok := wordWeight(t)
		if !ok {
			continue
		}
		// direction words take their sign from the subject beside them: up is bad for inflation
		// or costs, good for revenue or reserves.
		if isUp, isDir := direction(t.raw); isDir {
			subj, good, found := nearbySubject(toks, i)
			if found {
				base := 1.2
				if !good {
					base = -1.5
					if !isUp {
						base = -1.2
					}
				}
				if !isUp {
					base = -base
				}
				w = modify(toks, i, base, negateUntil) * clauseWeight
				sum += w
				hits = append(hits, LexHit{Term: subj + " " + t.raw, Weight: w})
				clauseHits = append(clauseHits, len(hits)-1)
				continue
			}
			if w == 0 {
				w = 0.8
				if !isUp {
					w = -0.8
				}
			}
		}
		if w == 0 {
			continue
		}
		w = modify(toks, i, w, negateUntil) * clauseWeight
		sum += w
		hits = append(hits, LexHit{Term: t.raw, Weight: w})
		clauseHits = append(clauseHits, len(hits)-1)
		if blockers[t.raw] {
			negateUntil = i + 4
		}
	}
	return sum, hits
}

func wordWeight(t tok) (float64, bool) {
	if w, ok := wordLexicon[t.raw]; ok {
		return w, true
	}
	if w, ok := wordLexicon[t.stem]; ok {
		return w, true
	}
	if _, isDir := direction(t.raw); isDir {
		return 0, true
	}
	return 0, false
}

func direction(raw string) (up bool, ok bool) {
	if directionUp[raw] {
		return true, true
	}
	if directionDown[raw] {
		return false, true
	}
	return false, false
}

// nearbySubject returns the subject nearest to i (three tokens before, then two after) whose
// direction matters, and whether its rise is good news.
func nearbySubject(toks []tok, i int) (subject string, good bool, found bool) {
	check := func(j int) (string, bool, bool) {
		if upIsGood[toks[j].raw] {
			return toks[j].raw, true, true
		}
		if upIsBad[toks[j].raw] || upIsBad[toks[j].stem] {
			return toks[j].raw, false, true
		}
		return "", false, false
	}
	for j := i - 1; j >= 0 && j >= i-3; j-- {
		if s, g, ok := check(j); ok {
			return s, g, true
		}
	}
	for j := i + 1; j < len(toks) && j <= i+2; j++ {
		if s, g, ok := check(j); ok {
			return s, g, true
		}
	}
	return "", false, false
}

// modify applies negation and the nearest intensifier in the two tokens before i.
func modify(toks []tok, i int, w float64, negateUntil int) float64 {
	for j := i - 1; j >= 0 && j >= i-2; j-- {
		if m, ok := intensifiers[toks[j].raw]; ok {
			w *= m
			break
		}
	}
	if i+1 < len(toks) {
		if m, ok := intensifiers[toks[i+1].raw]; ok {
			w *= m
		}
	}
	if i <= negateUntil {
		w *= -0.7
	}
	return w
}
