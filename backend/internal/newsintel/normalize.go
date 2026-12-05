// Package newsintel holds the transport-free news analytics used by the news store: headline
// normalisation, a lexicon-based finance sentiment model, story clustering, topic and policy-theme
// classification, feed signals (velocity spikes, triangulation), sentiment trends and the
// policy risk index. Everything here is deterministic and labelled as a heuristic.
package newsintel

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Tokens lowercases text, folds typographic quotes and splits it into word tokens. Numbers are
// kept (with a decimal point or percent sign) because amounts help tell stories apart.
func Tokens(s string) []string {
	s = strings.ToLower(html.UnescapeString(s))
	s = quoteFolder.Replace(s)
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, strings.Trim(b.String(), ".'"))
			b.Reset()
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case (r == '.' || r == ',') && b.Len() > 0 && i+1 < len(rs) && unicode.IsDigit(rs[i+1]) && isDigitEnd(b.String()):
			if r == '.' {
				b.WriteRune(r)
			}
		case r == '%' && b.Len() > 0:
			b.WriteRune(r)
			flush()
		case r == '\'' && b.Len() > 0 && i+1 < len(rs) && unicode.IsLetter(rs[i+1]):
			// "lanka's" -> "lanka"; "don't" -> "dont"
			if i+1 < len(rs) && rs[i+1] == 's' && (i+2 >= len(rs) || !unicode.IsLetter(rs[i+2])) {
				flush()
			}
		case r == '-' && b.Len() > 0 && i+1 < len(rs) && unicode.IsLetter(rs[i+1]):
			// hyphenated words are split: "going-concern" -> "going", "concern"
			flush()
		default:
			flush()
		}
	}
	flush()
	cleaned := out[:0]
	for _, t := range out {
		if t != "" && t != "s" {
			cleaned = append(cleaned, t)
		}
	}
	return cleaned
}

func isDigitEnd(s string) bool {
	if s == "" {
		return false
	}
	r := rune(s[len(s)-1])
	return unicode.IsDigit(r)
}

var quoteFolder = strings.NewReplacer("’", "'", "‘", "'", "“", "\"", "”", "\"", "–", "-", "—", "-", "`", "'")

// stopwords are dropped before similarity: function words and words that appear in most Sri
// Lankan business headlines, so they carry no signal about which story it is.
var stopwords = setOf(`a an the and or of to in on at for from by with as is are was were be been
being it its this that these those into over under after before amid about than then so up down
out off via new says said say will would can could may might should has have had do does did
not no yet but also more most less per vs while during within without against between through
sri lanka lankan lanka's slk sl colombo rs lkr mn bn mln bln million billion m b us usd
news today latest breaking report reports update updates video watch`)

func setOf(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// ContentTokens returns tokens with stopwords removed and a light suffix stem applied, used for
// story similarity.
func ContentTokens(s string) []string {
	toks := Tokens(s)
	out := make([]string, 0, len(toks))
	for _, t := range toks {
		if stopwords[t] || len([]rune(t)) < 2 {
			continue
		}
		out = append(out, Stem(t))
	}
	return out
}

// Stem strips common English inflections so "approves", "approved" and "approval" meet. It is
// deliberately crude; it only needs to be consistent.
func Stem(t string) string {
	if len(t) <= 4 || strings.ContainsAny(t, "0123456789") {
		return t
	}
	for _, suf := range []string{"ational", "ations", "ation", "ments", "ment", "ings", "ing", "ies", "ied",
		"als", "al", "ers", "er", "ed", "es", "s"} {
		if strings.HasSuffix(t, suf) && len(t)-len(suf) >= 3 {
			base := strings.TrimSuffix(t, suf)
			switch suf {
			case "ies", "ied":
				return base + "y"
			}
			return base
		}
	}
	return t
}

// googleNewsSuffix matches the " - Publisher" tail Google News appends to relayed headlines, and
// the "| Daily FT - newspaper - Magzter" style tails of aggregators.
var googleNewsSuffix = regexp.MustCompile(`\s+[-|]\s+[^-|]{2,60}$`)

// StripPublisherSuffix removes one trailing " - Publisher" or " | Publisher" segment when the
// remaining headline is still substantial.
func StripPublisherSuffix(title string) string {
	t := strings.TrimSpace(title)
	for i := 0; i < 3; i++ {
		loc := googleNewsSuffix.FindStringIndex(t)
		if loc == nil || loc[0] < 25 {
			break
		}
		t = strings.TrimSpace(t[:loc[0]])
	}
	return t
}

// Publisher normalises a source label to the independent outlet behind it, so a Google News relay
// of a Daily FT story and Daily FT's own feed count as one source when triangulating.
func Publisher(source string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	s = strings.TrimSuffix(s, " (via google news)")
	if i := strings.Index(s, " - "); i > 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "the ")
	s = strings.TrimSuffix(s, ".lk")
	s = strings.TrimSuffix(s, ".com")
	s = nonWord.ReplaceAllString(s, "")
	if alias, ok := publisherAliases[s]; ok {
		return alias
	}
	return s
}

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

var publisherAliases = map[string]string{
	"dailyft": "dailyft", "ft": "dailyft", "financialtimessl": "dailyft",
	"dailymirror": "dailymirror", "dailymirrorsrilanka": "dailymirror",
	"lankabusinessonline": "lbo", "lbo": "lbo",
	"island": "island", "islandlk": "island",
	"economynext": "economynext",
	"adaderana":   "adaderana", "adaderanabizenglish": "adaderana", "adaderanabiz": "adaderana",
	"newswire": "newswire", "newswirelk": "newswire",
	"bloomberg": "bloomberg", "bloombergcom": "bloomberg",
}

// CanonicalLink reduces a URL to host and path without "www." and a trailing slash, so the
// same article fetched through two feeds is recognised.
func CanonicalLink(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	return host + strings.TrimSuffix(u.EscapedPath(), "/")
}
