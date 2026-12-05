package holders

import (
	"regexp"
	"strings"
)

// Ownership categories used for the holder-type split. They are coarser than the Type* constants
// and answer "who owns this company" rather than "what legal form is this account".
const (
	CatIndividual    = "individual"
	CatInstitution   = "institution" // companies, banks, insurers
	CatForeign       = "foreign"     // foreign investors, including through global custodians
	CatGovernment    = "government"  // state and state-run funds (EPF, ETF, Treasury, NSB, ...)
	CatFund          = "fund"        // local unit trusts and private pension / provident funds
	CatNomineeMargin = "nominee_margin"
)

// Categories lists the categories in display order.
var Categories = []string{CatInstitution, CatIndividual, CatGovernment, CatFund, CatForeign, CatNomineeMargin}

// CategoryLabel returns a short display label.
func CategoryLabel(c string) string {
	switch c {
	case CatIndividual:
		return "Individual"
	case CatInstitution:
		return "Institution"
	case CatForeign:
		return "Foreign"
	case CatGovernment:
		return "Government"
	case CatFund:
		return "Fund"
	case CatNomineeMargin:
		return "Nominee / margin"
	}
	return "Other"
}

// Classification is the category of a holder with the rule that produced it.
type Classification struct {
	Category string `json:"category"`
	Foreign  bool   `json:"foreign"`
	Rule     string `json:"rule"`
}

// State-run holders. Matched on the normalised name.
var stateRe = regexp.MustCompile(`^(?:employees provident fund|employees trust fund board|national savings bank|secretary to the treasury)$|` +
	`\bsri lanka insurance corporation\b|\bnational insurance trust fund\b|^bank of ceylon$|^peoples bank$|` +
	`\bgovernment of sri lanka\b|\btreasury\b|\bministry of\b|\bcentral bank of sri lanka\b`)

// Global custodians and brokers that hold CSE shares for investors abroad. A nominee account
// opened with one of these ("HSBC Intl Nominees Ltd-SSBT-...", "Citibank New York S/A ...") is
// held for a foreign beneficial owner.
var globalCustodianRe = regexp.MustCompile(`(?i)\b(?:hsbc\s+(?:intl|international)\s+(?:nom|nominees)|citibank\s+(?:new\s*york|london|n\.?a\.?)\b|` +
	`\bcb\s+(?:ny|london)\s+s/a|bnymsanv|bny\s*mellon|bank\s+of\s+new\s+york|ssbt\b|state\s+street|northern\s+trust|` +
	`standard\s+chartered\s+bank\s+singapore|pershing|morgan\s+stanley|j\.?\s*p\.?\s*morgan|goldman\s+sachs|` +
	`credit\s+suisse|\bubs\s+ag\b|raiffeisen|clearstream|euroclear|nomura|daiwa\s+securities|mizuho)`)

// Legal forms and places that are not used by Sri Lankan registered entities.
var foreignFormRe = regexp.MustCompile(`(?i)(?:\bpte\.?\s*(?:ltd|limited)\b|\bl\.?l\.?c\b|\bl\.?p\.?$|\bgmbh\b|\bs\.?a\.?r\.?l\b|\bs\.a\.?$|\bb\.v\.?$|\bn\.v\.?$|` +
	`\bsdn\.?\s*bhd\b|\bberhad\b|\bsicav\b|\boeic\b|\bk\.?k\.?$|\bkabushiki\b|\bpty\.?\s*(?:ltd|limited)\b|\bplc\s+\(uk\)|` +
	`\bmauritius\b|\bcayman\b|\bsingapore\b|\bhong\s+kong\b|\bluxembourg\b|\bireland\b|\bjapan\b|\bmalaysia\b|\bdubai\b|` +
	`\bnetherlands\b|\bthailand\b|\bbermuda\b|\bbritish\s+virgin\b|\bdelaware\b|\bnorway\b|\bswitzerland\b)`)

// Foreign institutions and fund families that appear in CSE top-20 tables.
var foreignNameRe = regexp.MustCompile(`(?i)(?:asian\s+development\s+bank|international\s+finance\s+corporation|\bhwic\b|fairfax|schroder|allan\s+gray|` +
	`templeton|franklin\s+templeton|aberdeen|norges|frontier\s+markets|emerging\s+markets|\bsuperannuation\b|hostplus|` +
	`\bnorfund\b|proparco|bnp\s+paribas|societe\s+generale|commerzbank|` +
	`\bjpmorgan\b|blackrock|vanguard|fidelity\s+(?:international|investments)|\bt\.?\s*rowe\s+price|neon\s+liberty|` +
	`amundi|baillie\s+gifford|edinburgh\s+partners|kuwait\s+investment|abu\s+dhabi|qatar|saudi)`)

// Sri Lankan custodial trustees for local unit trusts: "Deutsche Bank AG as trustee for <local fund>"
// is a local fund even though the trustee is a foreign bank.
var localTrusteeRe = regexp.MustCompile(`(?i)deutsche\s+bank\s+ag\s+(?:as\s+)?trustee|hatton\s+national\s+bank.*trustee|bank\s+of\s+ceylon.*trustee`)

// ForeignSignal reports whether a holder looks foreign, with the matching rule. It is a heuristic
// on the printed name: a foreign investor holding through a local nominee or a local legal form is
// not detected, so foreign totals built from it are lower bounds.
func ForeignSignal(h Holder) (bool, string) {
	name := h.Display
	if h.Parent != "" {
		name = h.Parent + " / " + h.Beneficiary
	}
	if localTrusteeRe.MatchString(name) {
		return false, ""
	}
	if m := globalCustodianRe.FindString(name); m != "" {
		return true, "global custodian account (" + strings.TrimSpace(m) + ")"
	}
	if m := foreignNameRe.FindString(name); m != "" {
		return true, "known foreign institution (" + strings.TrimSpace(m) + ")"
	}
	if m := foreignFormRe.FindString(name); m != "" {
		return true, "foreign legal form or domicile (" + strings.TrimSpace(m) + ")"
	}
	return false, ""
}

// Classify assigns an ownership category to a resolved holder.
func Classify(h Holder) Classification {
	if ok, why := ForeignSignal(h); ok {
		return Classification{Category: CatForeign, Foreign: true, Rule: why}
	}
	n := normalise(h.Display)
	switch {
	case localTrusteeRe.MatchString(h.Display) || (h.Parent != "" && localTrusteeRe.MatchString(h.Parent)):
		return Classification{Category: CatFund, Rule: "unit trust held through a local trustee"}
	case h.Type == TypeMargin:
		return Classification{Category: CatNomineeMargin, Rule: "margin account: " + h.Parent}
	case h.Type == TypeNominee:
		return Classification{Category: CatNomineeMargin, Rule: "nominee / custodian account"}
	case h.Type == TypeGovernment || stateRe.MatchString(n) || stateRe.MatchString(h.Key):
		return Classification{Category: CatGovernment, Rule: "state entity or state-run fund"}
	case h.Type == TypePension || h.Type == TypeFund:
		return Classification{Category: CatFund, Rule: "fund, unit trust or private pension fund"}
	case h.Type == TypeBank || h.Type == TypeInsurance || h.Type == TypeCorporate:
		return Classification{Category: CatInstitution, Rule: "company, bank or insurer (" + h.Type + ")"}
	}
	return Classification{Category: CatIndividual, Rule: "no corporate or fund marker in the name"}
}

// ClassifyName resolves and classifies a printed name.
func ClassifyName(raw string) Classification { return Classify(Resolve(raw)) }

// FromStored rebuilds a Holder from the columns stored with a snapshot row (the display name and
// the type are enough for classification; the parent is re-derived from the display name).
func FromStored(display, key, typ string) Holder {
	h := Holder{Display: display, Key: key, Type: typ}
	if p, b, kind := splitAccount(display); p != "" && b != "" {
		h.Parent, h.Beneficiary = p, b
		if typ == "" {
			h.Type = kind
		}
	}
	if h.Type == "" || h.Key == "" {
		r := Resolve(display)
		if h.Type == "" {
			h.Type = r.Type
		}
		if h.Key == "" {
			h.Key = r.Key
		}
	}
	return h
}
