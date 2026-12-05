package holders

import (
	"regexp"
	"strconv"
	"strings"
)

// PublicHolding is the public-shareholding disclosure that CSE listing rule 7.13 requires in every
// interim filing: the percentage of shares held by the public, the number of public shareholders
// and (on newer filings) the float-adjusted market capitalisation.
type PublicHolding struct {
	Pct             float64 `json:"pct"`
	Holders         int     `json:"holders,omitempty"`
	FloatAdjMcapLKR float64 `json:"floatAdjMcapLkr,omitempty"`
	Line            string  `json:"line"` // the printed line the percentage came from
}

var (
	publicPctRe = regexp.MustCompile(`(?i)(?:percentage|%|per\s*cent)\s+of\s+(?:the\s+)?(?:public\s+(?:share\s*)?holdings?|shares?\s+held\s+by\s+(?:the\s+)?public|public\s+share\s*holders?)|` +
		`public\s+(?:share\s*)?holding\s+(?:percentage|%|\(%\))|shares?\s+held\s+by\s+(?:the\s+)?public\s*(?:\(%\)|%)`)
	publicHoldersRe = regexp.MustCompile(`(?i)number\s+of\s+(?:the\s+)?public\s+share\s*holders|` +
		`(?:number|no\.?)\s+of\s+share\s*holders?\s+(?:represent(?:ing|ed)?|in)\s+(?:in\s+)?(?:the\s+)?public|` +
		`public\s+share\s*holders?\s+\(?(?:number|no\.?)\)?`)
	floatMcapRe = regexp.MustCompile(`(?i)float[\s-]+adjusted\s+market\s+capitali[sz]ation`)

	// Dates printed next to the figures; removed before reading numbers.
	dateRes = []*regexp.Regexp{
		regexp.MustCompile(`\d{4}-\d{2}-\d{2}`),
		regexp.MustCompile(`\d{1,2}[./-]\d{1,2}[./-]\d{2,4}`),
		regexp.MustCompile(`(?i)\d{1,2}(?:st|nd|rd|th)?\s+(?:of\s+)?(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?,?\s+\d{4}`),
		regexp.MustCompile(`(?i)(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?\s+\d{1,2}(?:st|nd|rd|th)?,?\s+\d{4}`),
		regexp.MustCompile(`(?i)\b(?:rule|section|option)\s+[\d.()a-z]+`),
		regexp.MustCompile(`\b(?:19|20)\d{2}\b`),
	}
	numberRe = regexp.MustCompile(`\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:\.\d+)?`)
)

// ParsePublicHolding finds the public-holding disclosure in a filing's text. The first disclosure
// is returned: filings with two share classes print the voting class first.
func ParsePublicHolding(text string) (PublicHolding, bool) {
	lines := strings.Split(text, "\n")
	var ph PublicHolding
	found := false
	start := 0
	for i, ln := range lines {
		loc := publicPctRe.FindStringIndex(ln)
		if loc == nil {
			continue
		}
		// Look at the rest of the line, then the next two lines (figures printed below the caption).
		for j := 0; j <= 2 && i+j < len(lines); j++ {
			seg := lines[i+j]
			if j == 0 {
				seg = seg[loc[1]:]
			} else if publicHoldersRe.MatchString(seg) || floatMcapRe.MatchString(seg) {
				break
			}
			if v, ok := firstNumber(seg); ok && v > 0 && v <= 100 {
				ph.Pct = v
				ph.Line = strings.Join(strings.Fields(ln), " ")
				found = true
				break
			}
		}
		if found {
			start = i
			break
		}
	}
	if !found {
		return PublicHolding{}, false
	}
	// The holder count and float-adjusted market cap are printed near the percentage.
	end := start + 12
	if end > len(lines) {
		end = len(lines)
	}
	from := start - 6
	if from < 0 {
		from = 0
	}
	for _, ln := range lines[from:end] {
		if ph.Holders == 0 {
			if loc := publicHoldersRe.FindStringIndex(ln); loc != nil {
				if v, ok := firstNumber(ln[loc[1]:]); ok && v >= 1 && v < 10_000_000 {
					ph.Holders = int(v)
				}
			}
		}
		if ph.FloatAdjMcapLKR == 0 && !strings.Contains(ln, "=") {
			if loc := floatMcapRe.FindStringIndex(ln); loc != nil {
				rest := ln[loc[1]:]
				if v, ok := firstNumber(rest); ok && v > 0 {
					low := strings.ToLower(rest)
					switch {
					case strings.Contains(low, "bn") || strings.Contains(low, "billion"):
						v *= 1e9
					case strings.Contains(low, "mn") || strings.Contains(low, "million"):
						v *= 1e6
					}
					if v >= 1e6 {
						ph.FloatAdjMcapLKR = v
					}
				}
			}
		}
	}
	return ph, true
}

func firstNumber(s string) (float64, bool) {
	for _, re := range dateRes {
		s = re.ReplaceAllString(s, " ")
	}
	m := numberRe.FindString(s)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
