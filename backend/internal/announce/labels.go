// Package announce labels CSE corporate announcements by event type with a heuristic
// positive / negative / neutral reading. The label comes from a fixed rule table on the
// announcement category (and, for a few types, the remarks or the dealing side); the rule that
// fired is returned with every label so the UI can show why. Labels are heuristics about how such
// events are usually read, not signals or advice.
package announce

import (
	"regexp"
	"strings"
)

// Sentiments.
const (
	Positive = "positive"
	Negative = "negative"
	Neutral  = "neutral"
)

// Label is the heuristic reading of one announcement.
type Label struct {
	EventType string `json:"eventType"` // machine key, e.g. "cash_dividend"
	Event     string `json:"event"`     // display name, e.g. "Cash dividend"
	Sentiment string `json:"sentiment"` // positive | negative | neutral
	Rule      string `json:"rule"`      // why this label was chosen
	Heuristic bool   `json:"heuristic"` // always true
}

// Rule is one row of the rule table.
type Rule struct {
	EventType string `json:"eventType"`
	Event     string `json:"event"`
	Sentiment string `json:"sentiment"` // "depends" when refined by remarks or dealing side
	Match     string `json:"match"`     // the category pattern, for display
	Reason    string `json:"reason"`

	re *regexp.Regexp
}

func r(eventType, event, sentiment, pattern, reason string) Rule {
	return Rule{EventType: eventType, Event: event, Sentiment: sentiment, Match: pattern, Reason: reason,
		re: regexp.MustCompile(`(?i)` + pattern)}
}

// rules are checked in order; the first category match wins.
var rules = []Rule{
	r("watch_list_in", "Moved to watch list", Negative, `watch\s*list.*transferred\s+in|transferred\s+to\s+(?:the\s+)?watch\s*list`, "CSE moves a company to the watch list for listing-rule breaches such as low float or losses."),
	r("watch_list_out", "Removed from watch list", Positive, `watch\s*list.*transferred\s+out|removed\s+from\s+(?:the\s+)?watch\s*list`, "Leaving the watch list means the breach was cured."),
	r("trading_halt_lifted", "Trading halt lifted", Neutral, `halt.*lifted|suspension.*lifted|resumption\s+of\s+trading`, "Trading resumes; the reason for the halt decides the reading."),
	r("trading_halt", "Trading halted", Negative, `trading\s+halt|trading\s+suspen|suspension\s+of\s+trading`, "A halt or suspension usually means pending price-sensitive news or a rule breach."),
	r("non_compliance", "Non-compliance / default", Negative, `non[-\s]?compliance|default|delist|winding\s+up|liquidat|receivership`, "Rule breaches, defaults and delisting steps hurt shareholders."),
	r("errata", "Correction / restatement", Negative, `errata|restat|correction\s+to`, "A correction to published figures lowers confidence in reporting."),
	r("director_dealing", "Director dealing", "depends", `dealings?\s+by\s+directors?`, "Director purchases read positive and disposals negative; transfers and allotments neutral."),
	r("share_buyback", "Share buyback", Positive, `buy[\s-]?back|repurchase\s+of\s+shares|share\s+repurchase`, "A buyback returns cash and signals the board sees value."),
	r("scrip_dividend", "Scrip dividend", Neutral, `scrip\s+dividend`, "Dividend paid in new shares: no cash leaves the company and the share count rises."),
	r("cash_dividend", "Cash dividend", Positive, `dividend`, "Cash returned to shareholders."),
	r("rights_issue", "Rights issue", Negative, `rights\s+issue|rights\s+offer`, "New shares at a discount dilute shareholders who do not subscribe."),
	r("bonus_split", "Bonus issue / split", Neutral, `sub[-\s]?division|split|consolidation\s+of\s+shares|bonus|capitali[sz]ation\s+of\s+reserves`, "Changes the share count without changing value."),
	r("takeover_offer", "Takeover / mandatory offer", Positive, `mandatory\s+offer|takeover|voluntary\s+offer|offer\s+for\s+shares`, "An offer is usually made at a premium to the market price."),
	r("corporate_action", "Acquisition / disposal / merger", Neutral, `acquisition|disposal|merger|amalgamation|investment\s+in`, "Direction depends on price and fit, which the label cannot judge."),
	r("rating", "Credit rating", "depends", `rating`, "Upgrades and positive outlooks read positive, downgrades and negative outlooks negative."),
	r("key_resignation", "Resignation of CEO / chair", Negative, `(?:resignation|retirement|cessation).*(?:chief\s+executive|ceo|chair|managing\s+director|chief\s+financial)`, "Departure of a key officer adds uncertainty."),
	r("board_change", "Board / management change", Neutral, `appointment|resignation|retirement|cessation|director|company\s+secretary|registrar`, "Routine governance change."),
	r("results", "Financial results", Neutral, `financial|interim|quarter|annual\s+report|net\s+asset\s+value`, "Results need the numbers; the label does not read them."),
	r("debt_issue", "Debt issue", Neutral, `debenture|bond|commercial\s+paper|borrowing`, "Debt raising; reading depends on use of funds."),
	r("meeting", "AGM / EGM / circular", Neutral, `general\s+meeting|\bagm\b|\begm\b|circular|notice\s+of\s+meeting|resolution`, "Meetings and circulars are procedural; the agenda decides the reading."),
	r("litigation", "Litigation / incident", Negative, `litigation|legal\s+action|court|lawsuit|claim\s+against|fire|flood|accident|fraud`, "Legal claims and incidents are costs or risks."),
	r("related_party", "Related-party transaction", Neutral, `related\s+party`, "Disclosure of dealings with related parties."),
	r("disclosure", "Corporate disclosure", Neutral, `disclosure|clarification|announcement|other`, "Free-form disclosure; read the document."),
}

var (
	upgradeRe   = regexp.MustCompile(`(?i)upgrad|positive\s+outlook|outlook\s+(?:revised\s+)?to\s+positive|raised`)
	downgradeRe = regexp.MustCompile(`(?i)downgrad|negative\s+outlook|outlook\s+(?:revised\s+)?to\s+negative|rating\s+watch\s+negative|lowered`)
)

// Rules returns the rule table, for display.
func Rules() []Rule {
	out := make([]Rule, len(rules))
	copy(out, rules)
	return out
}

// Classify labels one announcement. dealingSide ("buy", "sell", "other" or "") refines director
// dealings when the notice has been read; without it the remarks are used.
func Classify(category, remarks, dealingSide string) Label {
	cat := strings.TrimSpace(category)
	for _, ru := range rules {
		if !ru.re.MatchString(cat) {
			continue
		}
		l := Label{EventType: ru.EventType, Event: ru.Event, Sentiment: ru.Sentiment, Rule: ru.Reason, Heuristic: true}
		switch ru.EventType {
		case "director_dealing":
			side := strings.ToLower(dealingSide)
			if side == "" {
				low := strings.ToLower(remarks)
				switch {
				case strings.Contains(low, "purchas") || strings.Contains(low, "acqui"):
					side = "buy"
				case strings.Contains(low, "dispos") || strings.Contains(low, "sale") || strings.Contains(low, "sold"):
					side = "sell"
				}
			}
			switch side {
			case "buy":
				l.Event, l.Sentiment, l.Rule = "Director purchase", Positive, "A director bought shares with their own money (insider buying)."
			case "sell":
				l.Event, l.Sentiment, l.Rule = "Director sale", Negative, "A director sold shares (insider selling)."
			case "mixed":
				l.Event, l.Sentiment, l.Rule = "Director dealing (mixed)", Neutral, "The notice reports both purchases and sales."
			default:
				l.Sentiment = Neutral
				l.Rule = "Side not known (transfer, allotment or notice not yet read)."
			}
		case "rating":
			switch {
			case downgradeRe.MatchString(remarks):
				l.Sentiment, l.Rule = Negative, "Rating downgraded or outlook negative."
			case upgradeRe.MatchString(remarks):
				l.Sentiment, l.Rule = Positive, "Rating upgraded or outlook positive."
			default:
				l.Sentiment, l.Rule = Neutral, "Rating affirmed or change not stated in the remarks."
			}
		}
		return l
	}
	return Label{EventType: "other", Event: titleCase(cat), Sentiment: Neutral, Rule: "No rule for this category.", Heuristic: true}
}

func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	if len(words) == 0 {
		return "Announcement"
	}
	return strings.Join(words, " ")
}
