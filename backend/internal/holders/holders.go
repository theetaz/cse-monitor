// Package holders normalises shareholder names printed in CSE "Top 20 shareholders" tables so the
// same investor can be joined across companies and quarters.
//
// The rules are deterministic and conservative: two printed names share a Key only when they differ
// by spelling, punctuation, abbreviations ("Ltd"/"Limited", "Intl"/"International", "A/C"/"Account"),
// honorifics or legal suffixes, or when they are a known alias of one institution (for example the
// Employees' Provident Fund). Nominee, custodian and margin accounts keep their beneficiary in the
// key, because "HSBC Intl Nom Ltd-SSBT-Fund A" and "HSBC Intl Nom Ltd-SSBT-Fund B" are different
// investors held through the same custodian.
package holders

import (
	"regexp"
	"strings"
	"unicode"
)

// Holder is the resolved identity of a printed shareholder name.
type Holder struct {
	Key         string `json:"key"`                   // join key, stable across filings
	Display     string `json:"display"`               // cleaned display name
	Type        string `json:"type"`                  // see the Type* constants
	Parent      string `json:"parent,omitempty"`      // custodian / margin lender, if any
	Beneficiary string `json:"beneficiary,omitempty"` // beneficial holder behind a nominee or margin account
}

// Holder types.
const (
	TypePension    = "pension_fund"
	TypeNominee    = "nominee_custodian"
	TypeMargin     = "margin_account"
	TypeBank       = "bank"
	TypeInsurance  = "insurance"
	TypeFund       = "fund"
	TypeCorporate  = "corporate"
	TypeIndividual = "individual"
	TypeGovernment = "government"
)

// canonical institutions with their display names and aliases (matched on the normalised key).
var canonical = []struct {
	re      *regexp.Regexp
	key     string
	display string
	typ     string
}{
	{regexp.MustCompile(`^(?:the )?employees? provident fund(?: epf)?$|^epf$|^central bank of sri lanka (?:a ?c |account )?epf$|^employees provident fund central bank of sri lanka$`), "employees provident fund", "Employees' Provident Fund", TypePension},
	{regexp.MustCompile(`^(?:the )?employees? trust fund(?: board)?$|^etf(?: board)?$`), "employees trust fund board", "Employees' Trust Fund Board", TypePension},
	{regexp.MustCompile(`^national savings bank$`), "national savings bank", "National Savings Bank", TypeBank},
	{regexp.MustCompile(`^secretary to the treasury$`), "secretary to the treasury", "Secretary to the Treasury", TypeGovernment},
}

var (
	honorificRe = regexp.MustCompile(`(?i)^(?:mr|mrs|ms|miss|dr|prof|rev|hon|messrs|m/s|mst|master)\.?\s+`)
	innerHonRe  = regexp.MustCompile(`(?i)(\band\s+|&\s*)(?:mr|mrs|ms|miss|dr|prof)\.?\s+`)
	jointRe     = regexp.MustCompile(`(?i)\s*\((?:joint|jointly)\)\s*$`)
	deceasedRe  = regexp.MustCompile(`(?i)\s*\((?:deceased|decd)\)\s*`)
	spacesRe    = regexp.MustCompile(`\s+`)
	accountRe   = regexp.MustCompile(`\b(?:a\s*/\s*c|a/c|ac|acc|acct|account)\s*(?:no\s*\.?\s*)?0*(\d+)\b`)
	noAccountRe = regexp.MustCompile(`\bno\s*\.?\s*0*(\d+)\s+(?:a\s*/\s*c|a/c|account)\b`)
)

var wordExpansions = map[string]string{
	"intl": "international", "int'l": "international", "int": "international",
	"nom": "nominees", "noms": "nominees", "nominee": "nominees",
	"ltd": "limited", "pvt": "private", "(pvt)": "private", "(private)": "private",
	"co": "company", "corp": "corporation", "inv": "investment", "invest": "investment",
	"investments": "investment", "mgmt": "management", "mgt": "management",
	"&": "and", "bk": "bank", "natl": "national", "intern'l": "international",
	"newyork": "new york", "ny": "new york", "cb": "citibank", "assn": "association",
}

// legal suffixes dropped from keys so "X PLC", "X Limited" and "X (Pvt) Ltd" join.
var legalWords = map[string]bool{
	"limited": true, "plc": true, "private": true, "inc": true, "llc": true, "lp": true, "company": false,
	"the": true, "pte": true, "sa": false, "ag": false,
}

// Resolve normalises one printed shareholder name.
func Resolve(raw string) Holder {
	display := cleanDisplay(raw)
	h := Holder{Display: display}

	base := normalise(display)
	for _, c := range canonical {
		if c.re.MatchString(base) {
			h.Key, h.Display, h.Type = c.key, c.display, c.typ
			return h
		}
	}

	parent, beneficiary, kind := splitAccount(display)
	if parent != "" && beneficiary != "" {
		pk := keyOf(parent)
		bk := keyOf(beneficiary)
		// The beneficiary itself may be a canonical institution ("Bank of Ceylon/EPF").
		for _, c := range canonical {
			if c.re.MatchString(normalise(beneficiary)) {
				bk = c.key
			}
		}
		h.Parent = strings.TrimSpace(parent)
		h.Beneficiary = strings.TrimSpace(beneficiary)
		h.Key = pk + " / " + bk
		h.Type = kind
		return h
	}
	h.Key = keyOf(display)
	h.Type = classify(base)
	return h
}

// Key returns only the join key for a printed name.
func Key(raw string) string { return Resolve(raw).Key }

func cleanDisplay(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.NewReplacer("’", "'", "‘", "'", "`", "'", " ", " ").Replace(s)
	s = spacesRe.ReplaceAllString(s, " ")
	s = strings.Trim(s, " .,;:")
	return s
}

// normalise lower-cases, expands abbreviations and strips punctuation and honorifics.
func normalise(s string) string {
	s = strings.ToLower(s)
	s = jointRe.ReplaceAllString(s, "")
	s = deceasedRe.ReplaceAllString(s, " ")
	for {
		t := honorificRe.ReplaceAllString(s, "")
		if t == s {
			break
		}
		s = t
	}
	s = innerHonRe.ReplaceAllString(s, "$1")
	s = noAccountRe.ReplaceAllString(s, "account $1")
	s = accountRe.ReplaceAllString(s, "account $1")
	// Punctuation to spaces (keep "/" handled by splitAccount before this point).
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '&':
			return r
		case r == '\'':
			return -1
		default:
			return ' '
		}
	}, s)
	words := strings.Fields(s)
	for i, w := range words {
		if e, ok := wordExpansions[w]; ok {
			words[i] = e
		}
	}
	// Runs of single letters are initials or acronyms: "m f hashim" -> "mf hashim", "e p f" -> "epf".
	var merged []string
	prevInitial := false
	for _, w := range words {
		single := len([]rune(w)) == 1 && unicode.IsLetter([]rune(w)[0])
		if single && prevInitial {
			merged[len(merged)-1] += w
			continue
		}
		merged = append(merged, w)
		prevInitial = single
	}
	s = strings.Join(merged, " ")
	return strings.TrimSpace(spacesRe.ReplaceAllString(s, " "))
}

func keyOf(s string) string {
	n := normalise(s)
	var out []string
	for _, w := range strings.Fields(n) {
		if legalWords[w] {
			continue
		}
		out = append(out, w)
	}
	if len(out) == 0 {
		return n
	}
	return strings.Join(out, " ")
}

var (
	custodianPrefixRe = regexp.MustCompile(`(?i)^(hsbc\s+(?:intl|international)\s+(?:nominees|nom)\b(?:\s+(?:ltd|limited))?|citibank\s+new\s*york\s+s/a|cb\s+ny\s+s/a|cb\s+london\s+s/a|citibank\s+london\s+s/a|bnymsanv|bny\s*mellon|ssbt|state\s+street\s+bank|deutsche\s+bank\s+ag(?:\s+as\s+trustee\s+for)?|standard\s+chartered\s+bank(?:\s+singapore)?\s+s/a)\s*[-/:]*\s*(?:re[-\s]+)?(.+)$`)
	marginParentRe    = regexp.MustCompile(`(?i)(bank|finance|leasing|capital|investment|securities|credit|trust)\b.*\b(plc|limited|ltd)\.?$|\b(bank|finance|leasing)\s+(plc|limited|ltd)\.?$`)
)

// splitAccount separates custodian/nominee and margin-trading accounts into parent and beneficiary.
func splitAccount(display string) (parent, beneficiary, kind string) {
	if m := custodianPrefixRe.FindStringSubmatch(display); m != nil {
		return m[1], strings.Trim(m[2], " -/:"), TypeNominee
	}
	// "Seylan Bank PLC/John Silva", "Hatton National Bank PLC / Phantom Investments (Pvt) Ltd"
	if i := strings.Index(display, "/"); i > 0 {
		left := strings.TrimSpace(display[:i])
		right := strings.TrimSpace(display[i+1:])
		if right != "" && marginParentRe.MatchString(left) && !strings.HasSuffix(strings.ToLower(left), " a") {
			return left, right, TypeMargin
		}
	}
	return "", "", ""
}

func classify(n string) string {
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(" "+n+" ", " "+w+" ") {
				return true
			}
		}
		return false
	}
	switch {
	case has("provident", "pension", "superannuation", "gratuity") || strings.Contains(n, "trust fund"):
		return TypePension
	case has("nominees", "custodian", "custody"):
		return TypeNominee
	case has("insurance", "assurance", "life fund", "general fund"):
		return TypeInsurance
	case has("bank", "banking"):
		return TypeBank
	case has("fund", "unit trust", "asset management", "growth fund", "equity fund", "income fund", "investment trust", "etf"):
		return TypeFund
	case has("treasury", "government", "ministry"):
		return TypeGovernment
	case has("limited", "plc", "private", "holdings", "company", "corporation", "industries", "group", "enterprises", "trust", "lp", "inc", "llc"):
		return TypeCorporate
	}
	return TypeIndividual
}
