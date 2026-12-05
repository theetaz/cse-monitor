package holders

import (
	"strings"
)

// Normalise exposes the name normalisation used for keys (lower case, abbreviations expanded,
// honorifics and punctuation removed, initials merged).
func Normalise(s string) string { return normalise(cleanDisplay(s)) }

// MatchScore rates how well a search query matches a holder, from 0 (no match) to 1 (same key).
// It tolerates word order, missing words in the holder name ("captain" finds "S E Captain"),
// abbreviations ("intl" = "international"), joined or split words ("melsta corp" = "Melstacorp")
// and small typos (one edit in five letters). key is the holder's resolved key; display is its
// printed name.
func MatchScore(query, key, display string) float64 {
	if Key(query) == key && key != "" {
		return 1
	}
	// Score the query both with abbreviations expanded ("intl" -> "international") and as typed
	// ("corp" stays "corp", so "melsta corp" can match "melstacorp").
	a := matchScore(strings.Fields(keyOf(query)), key, display)
	b := matchScore(strings.Fields(plainWords(query)), key, display)
	if b > a {
		return b
	}
	return a
}

// plainWords lower-cases and strips punctuation and honorifics without expanding abbreviations.
func plainWords(s string) string {
	s = strings.ToLower(cleanDisplay(s))
	for {
		t := honorificRe.ReplaceAllString(s, "")
		if t == s {
			break
		}
		s = t
	}
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), " ")
}

func matchScore(q []string, key, display string) float64 {
	if len(q) == 0 {
		return 0
	}
	cand := key
	if display != "" {
		cand = key + " " + keyOf(display)
	}
	words := uniqueFields(cand)
	if len(words) == 0 {
		return 0
	}
	joinedQ := strings.Join(q, "")
	joinedC := strings.ReplaceAll(key, " ", "")
	if len(joinedQ) >= 4 && joinedQ == joinedC {
		return 0.97
	}

	total := 0.0
	for _, qw := range q {
		best := 0.0
		for _, cw := range words {
			if s := wordScore(qw, cw); s > best {
				best = s
			}
		}
		// Joined words: "melsta corp" vs "melstacorp", "hwic asia" typed as "hwicasia".
		if best < 1 && len(qw) >= 3 && strings.Contains(joinedC, qw) {
			best = 0.85
		}
		total += best
	}
	score := total / float64(len(q))
	if score < 0.6 {
		// A query that is the run of initials and name ("se captain") may also be typed joined.
		if len(joinedQ) >= 5 && strings.Contains(joinedC, joinedQ) {
			return 0.8
		}
		return 0
	}
	// Prefer holders whose names are about as long as the query.
	cover := float64(len(q)) / float64(len(strings.Fields(key)))
	if cover > 1 {
		cover = 1
	}
	return round2(score * (0.85 + 0.15*cover))
}

func uniqueFields(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.Fields(s) {
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// wordScore compares one query word with one name word.
func wordScore(q, w string) float64 {
	switch {
	case q == w:
		return 1
	case len(q) >= 3 && strings.HasPrefix(w, q):
		return 0.9
	case len(q) <= 2:
		// Initials: "se" matches "se" only (handled above) or a word starting with them.
		if strings.HasPrefix(w, q) {
			return 0.7
		}
		return 0
	}
	d := levenshtein(q, w)
	n := len(q)
	if len(w) > n {
		n = len(w)
	}
	allowed := n / 5
	if allowed < 1 {
		allowed = 1
	}
	if d <= allowed {
		return 1 - float64(d)/float64(n)
	}
	return 0
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
