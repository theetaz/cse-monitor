package cse

import (
	"regexp"
	"strings"
)

// IndustryGroups are the 20 GICS industry groups for which CSE publishes an
// S&P/CSE industry group index, spelled exactly as the allSectors endpoint
// spells them. Every official sector label in the security master is one of
// these after ResolveIndustryGroup.
var IndustryGroups = []string{
	"Automobiles & Components", "Banks", "Capital Goods", "Commercial & Professional Services",
	"Consumer Durables & Apparel", "Consumer Services", "Diversified Financials", "Energy",
	"Food & Staples Retailing", "Food, Beverage & Tobacco", "Health Care Equipment & Services",
	"Household & Personal Products", "Insurance", "Materials", "Real Estate Management&Development",
	"Retailing", "Software & Services", "Telecommunication Services", "Transportation", "Utilities",
}

// Sector mapping kinds recorded on securities (Security.SectorMapping).
const (
	// SectorMappingExact: the CSE label is an industry group name (ignoring
	// case, punctuation and "&" versus "and").
	SectorMappingExact = "exact"
	// SectorMappingAlias: the CSE label is a GICS sub-industry, a GICS code
	// variant or a pre-2019 CSE sector that belongs to exactly one group.
	SectorMappingAlias = "alias"
	// SectorMappingLegacy: the CSE label is a pre-2019 CSE sector spanning
	// several groups ("Banks Finance & Insurance", "Trading", "Services"...),
	// narrowed to one of its candidate groups by a reviewed per-company
	// entry or a non-default company-name match.
	SectorMappingLegacy = "legacy"
)

// sectorAliasGroups maps normalised labels that identify exactly one group.
var sectorAliasGroups = map[string]string{
	// GICS sub-industries and spelling variants seen on company profiles.
	"diversified financial":                          "Diversified Financials",
	"diversified financial services":                 "Diversified Financials",
	"consumer finance":                               "Diversified Financials",
	"investment banking and brokerage":               "Diversified Financials",
	"closed end fund":                                "Diversified Financials",
	"investment trusts":                              "Diversified Financials",
	"property and casualty insurance":                "Insurance",
	"multi line insurance":                           "Insurance",
	"life and health insurance":                      "Insurance",
	"application software":                           "Software & Services",
	"information technology":                         "Software & Services",
	"real estate":                                    "Real Estate Management&Development",
	"real estate development":                        "Real Estate Management&Development",
	"real estate management and development":         "Real Estate Management&Development",
	"land and property":                              "Real Estate Management&Development",
	"independent power producers and energy traders": "Utilities",
	"power and energy":                               "Utilities",
	"telecommunication":                              "Telecommunication Services",
	"telecommunications":                             "Telecommunication Services",
	"health care":                                    "Health Care Equipment & Services",
	// Pre-2019 CSE sectors that map to one group.
	"beverage food and tobacco": "Food, Beverage & Tobacco",
	"plantations":               "Food, Beverage & Tobacco",
	"oil palms":                 "Food, Beverage & Tobacco",
	"hotels and travels":        "Consumer Services",
	"footwear and textiles":     "Consumer Durables & Apparel",
}

// legacySectorCandidates lists, for labels that span several groups, the
// groups a company carrying that label can belong to.
var legacySectorCandidates = map[string][]string{
	"banks finance and insurance":   {"Banks", "Diversified Financials", "Insurance"},
	"banks finance insurance":       {"Banks", "Diversified Financials", "Insurance"},
	"trading":                       {"Retailing", "Food & Staples Retailing", "Capital Goods"},
	"services":                      {"Commercial & Professional Services", "Transportation", "Consumer Services", "Software & Services"},
	"industrials":                   {"Capital Goods", "Commercial & Professional Services", "Transportation"},
	"motors":                        {"Automobiles & Components", "Retailing"},
	"chemicals and pharmaceuticals": {"Materials", "Health Care Equipment & Services"},
	"construction and engineering":  {"Capital Goods"},
	"diversified holdings":          {"Capital Goods"},
	"manufacturing":                 {"Materials", "Capital Goods", "Consumer Durables & Apparel", "Food, Beverage & Tobacco", "Household & Personal Products"},
	"stores supplies":               {"Retailing", "Capital Goods"},
	"unclassified":                  IndustryGroups,
}

// legacyGroupByCompany resolves legacy labels for companies whose name does
// not identify the group. Each entry was reviewed against the company's
// business as described in its CSE company profile and annual report.
var legacyGroupByCompany = map[string]string{
	"ABNS": "Retailing",      // Abans PLC: consumer electronics and appliance retail and distribution
	"MSL":  "Transportation", // Mercantile Shipping Company PLC: ship owning and operating
}

var (
	sectorCodeRe   = regexp.MustCompile(`\(\s*\d+\s*\)|^\s*\d+\s*`)
	sectorPunctRe  = regexp.MustCompile(`[^a-z0-9 ]+`)
	sectorSpacesRe = regexp.MustCompile(`\s+`)
	groupByKey     = func() map[string]string {
		m := map[string]string{}
		for _, g := range IndustryGroups {
			m[SectorKey(g)] = g
		}
		return m
	}()
)

// SectorKey normalises a sector label for comparison: lower case, GICS codes
// ("45103010 - ", "(1510)") removed, "&" spelled "and", punctuation dropped.
// "Food, Beverage & Tobacco" and "FOOD BEVERAGE & TOBACCO" share a key.
func SectorKey(s string) string {
	s = strings.ToLower(s)
	s = sectorCodeRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ReplaceAll(s, "healthcare", "health care")
	s = sectorPunctRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(sectorSpacesRe.ReplaceAllString(s, " "))
}

// CanonicalIndustryGroup maps a label to its industry group when the label
// alone identifies one (an exact group name or a single-group alias).
func CanonicalIndustryGroup(label string) (group, mapping string, ok bool) {
	k := SectorKey(label)
	if k == "" {
		return "", "", false
	}
	if g, ok := groupByKey[k]; ok {
		return g, SectorMappingExact, true
	}
	if g, ok := sectorAliasGroups[k]; ok {
		return g, SectorMappingAlias, true
	}
	return "", "", false
}

// IsIndustryGroup reports whether label is exactly one of IndustryGroups.
func IsIndustryGroup(label string) bool {
	for _, g := range IndustryGroups {
		if g == label {
			return true
		}
	}
	return false
}

// ResolveIndustryGroup maps a company-profile sector label to an official
// industry group. Labels that span several groups are narrowed with
// legacyGroupByCompany, then with a non-default match of the symbol map or
// company-name keywords, and only when the result is one of the label's
// candidate groups. ok is false when the label cannot be placed in one group.
func ResolveIndustryGroup(label, symbol, companyName string) (group, mapping string, ok bool) {
	if g, m, ok := CanonicalIndustryGroup(label); ok {
		return g, m, true
	}
	cands, isLegacy := legacySectorCandidates[SectorKey(label)]
	if !isLegacy {
		return "", "", false
	}
	inCands := func(g string) bool {
		for _, c := range cands {
			if c == g {
				return true
			}
		}
		return false
	}
	if g, ok := legacyGroupByCompany[CompanyCode(symbol)]; ok && inCands(g) {
		return g, SectorMappingLegacy, true
	}
	if guess, ok := classifySector(symbol, companyName); ok {
		if g, _, ok := CanonicalIndustryGroup(guess); ok && inCands(g) {
			return g, SectorMappingLegacy, true
		}
	}
	return "", "", false
}
