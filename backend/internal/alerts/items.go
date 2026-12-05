package alerts

import (
	"fmt"
	"strings"
)

// Item sources.
const (
	SourceAnnouncement = "announcement"
	SourceFiling       = "filing"
)

// Item is a new announcement or financial report seen in this pass.
type Item struct {
	Source   string // announcement | filing
	ID       int64
	Symbol   string // listed symbol (may be empty when the company could not be resolved)
	Company  string
	Category string // CatFinancials, CatDividend … for announcements; quarterly | annual for filings
	Title    string // the CSE category text or the report title
	Date     string // YYYY-MM-DD
	Link     string
}

// Classify maps a CSE announcement category to an alert category.
func Classify(category string) string {
	up := strings.ToUpper(category)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(up, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("DEALINGS BY DIRECTOR", "DIRECTORS' DEALING", "DIRECTORS DEALING", "DEALING BY DIRECTOR"):
		return CatDirectorDealing
	case has("DIVIDEND"):
		return CatDividend
	case has("RIGHTS", "SCRIP", "SUB-DIVISION", "SUBDIVISION", "SPLIT", "CONSOLIDATION OF SHARES", "CAPITALISATION", "CAPITALIZATION", "BONUS"):
		return CatRights
	case has("FINANCIAL STATEMENT", "INTERIM FINANCIAL", "QUARTERLY", "ANNUAL REPORT", "FINANCIAL RESULT", "AUDITED"):
		return CatFinancials
	case has("WATCH LIST", "WATCHLIST", "SUSPENSION", "SUSPENDED", "NON-COMPLIANCE", "NON COMPLIANCE", "DELIST", "DEFAULT SEGMENT", "ERRATA"):
		return CatRegulatory
	case has("LISTING", "INITIAL PUBLIC OFFER", "IPO", "INTRODUCTION", "NEW ISSUE", "OFFER FOR SUBSCRIPTION", "DEBENTURE ISSUE"):
		return CatListing
	case has("AGM", "EGM", "ANNUAL GENERAL MEETING", "EXTRAORDINARY GENERAL MEETING", "MEETING"):
		return CatAGM
	}
	return CatOther
}

// FilingType maps a financial-report type to "quarterly" or "annual".
func FilingType(reportType, title string) string {
	t := strings.ToLower(reportType + " " + title)
	if strings.Contains(t, "annual") {
		return "annual"
	}
	return "quarterly"
}

// Issuer is the company code shared by every share line (JKH for JKH.N0000).
func Issuer(sym string) string {
	return strings.SplitN(strings.ToUpper(strings.TrimSpace(sym)), ".", 2)[0]
}

// MatchItem reports whether a new item satisfies an event rule for one of the
// given symbols (members of a watchlist or portfolio, or the rule's symbol).
// For ScopeMarket, members is ignored. It returns the matched symbol.
func MatchItem(r Rule, it Item, members []string) (string, bool) {
	switch r.Kind {
	case KindAnnouncement:
		if it.Source != SourceAnnouncement {
			return "", false
		}
		if r.Condition != "" && r.Condition != CatAny && r.Condition != it.Category {
			return "", false
		}
	case KindFiling:
		if it.Source != SourceFiling {
			return "", false
		}
		if r.Condition != "" && r.Condition != CatAny && r.Condition != it.Category {
			return "", false
		}
	default:
		return "", false
	}
	if r.Scope == ScopeMarket {
		return strings.ToUpper(it.Symbol), true
	}
	if it.Symbol == "" {
		return "", false
	}
	iss := Issuer(it.Symbol)
	for _, m := range members {
		if Issuer(m) == iss {
			return strings.ToUpper(m), true
		}
	}
	return "", false
}

// ItemKey is the occurrence key of an item firing, honouring the repeat mode.
func ItemKey(r Rule, it Item, tradeDate string) string {
	switch r.Repeat {
	case RepeatOnce:
		return "once"
	case RepeatDaily:
		return "d:" + tradeDate
	}
	prefix := "ann"
	if it.Source == SourceFiling {
		prefix = "fin"
	}
	return fmt.Sprintf("%s:%d", prefix, it.ID)
}

// ItemText builds the notification title and message for an item.
func ItemText(it Item) (title, message string) {
	who := it.Symbol
	if who == "" {
		who = it.Company
	}
	if it.Source == SourceFiling {
		kind := "Quarterly report"
		if it.Category == "annual" {
			kind = "Annual report"
		}
		title = fmt.Sprintf("%s: %s filed", who, kind)
		message = strings.TrimSpace(it.Title)
		if message == "" {
			message = kind
		}
		if it.Company != "" && it.Company != who {
			message = it.Company + " · " + message
		}
		return title, message
	}
	title = fmt.Sprintf("%s: %s", who, CategoryLabel(it.Category))
	message = strings.TrimSpace(it.Title)
	if it.Company != "" && it.Company != who {
		message = it.Company + " · " + message
	}
	return title, message
}

// CategoryLabel is the display name of a category key.
func CategoryLabel(cat string) string {
	for _, o := range CategoryOptions {
		if o.Value == cat {
			return o.Label
		}
	}
	return "Announcement"
}

// Topic is a public, market-wide event feed any visitor can follow.
type Topic struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Topics lists the public topics. Keys equal announcement categories.
var Topics = []Topic{
	{CatDividend, "Dividends", "Every dividend declaration on the CSE."},
	{CatRights, "Rights issues & capital actions", "Rights issues, scrip dividends, splits and other capital actions."},
	{CatListing, "Listings & IPOs", "New listings, initial public offers, introductions and new issues."},
	{CatFinancials, "Financial results", "Quarterly and annual financial statements as they are filed."},
	{CatDirectorDealing, "Director dealings", "Share dealings disclosed by directors."},
	{CatRegulatory, "Regulatory notices", "Watch-list transfers, trading suspensions and non-compliance notices."},
}

// IsTopic reports whether key names a public topic.
func IsTopic(key string) bool {
	for _, t := range Topics {
		if t.Key == key {
			return true
		}
	}
	return false
}

// TopicKey is the de-duplication key of a topic notification.
func TopicKey(topic string, it Item) string {
	return fmt.Sprintf("t:%s:%s:%d", topic, it.Source, it.ID)
}

// TopicMatches reports whether an item belongs to a topic. Financial results
// come from the financial-reports feed only, so a report that is also posted as
// an announcement is not notified twice.
func TopicMatches(topic string, it Item) bool {
	if topic == CatFinancials {
		return it.Source == SourceFiling
	}
	return it.Source == SourceAnnouncement && it.Category == topic
}
