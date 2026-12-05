package screener

import (
	"regexp"
	"strings"
)

// IndustryGroups are the GICS industry groups for which CSE publishes an S&P/CSE
// industry group index (names as CSE's allSectors endpoint spells them).
var IndustryGroups = []string{
	"Automobiles & Components", "Banks", "Capital Goods", "Commercial & Professional Services",
	"Consumer Durables & Apparel", "Consumer Services", "Diversified Financials", "Energy",
	"Food & Staples Retailing", "Food, Beverage & Tobacco", "Health Care Equipment & Services",
	"Household & Personal Products", "Insurance", "Materials", "Real Estate Management&Development",
	"Retailing", "Software & Services", "Telecommunication Services", "Transportation", "Utilities",
}

// sectorAliases maps normalised GICS sub-industry or legacy labels found in
// company profiles to their industry group. Labels that span several groups
// (the pre-GICS "Banks Finance & Insurance", "Trading", "Services", or a bare
// GICS sector such as "Industrials") are deliberately absent.
var sectorAliases = map[string]string{
	"diversified financial":                          "Diversified Financials",
	"diversified financial services":                 "Diversified Financials",
	"consumer finance":                               "Diversified Financials",
	"investment banking and brokerage":               "Diversified Financials",
	"closed end fund":                                "Diversified Financials",
	"property and casualty insurance":                "Insurance",
	"multi line insurance":                           "Insurance",
	"life and health insurance":                      "Insurance",
	"application software":                           "Software & Services",
	"real estate":                                    "Real Estate Management&Development",
	"real estate development":                        "Real Estate Management&Development",
	"independent power producers and energy traders": "Utilities",
	"power and energy":                               "Utilities",
	"telecommunication":                              "Telecommunication Services",
}

var (
	sectorCode   = regexp.MustCompile(`\(\s*\d+\s*\)|^\s*\d+\s*`)
	sectorPunct  = regexp.MustCompile(`[^a-z0-9 ]+`)
	sectorSpaces = regexp.MustCompile(`\s+`)
	groupByNorm  = func() map[string]string {
		m := map[string]string{}
		for _, g := range IndustryGroups {
			m[normSector(g)] = g
		}
		return m
	}()
)

// normSector lowercases a label, drops GICS codes ("45103010 - ", "(1510)"),
// spells "&" as "and", and removes punctuation.
func normSector(s string) string {
	s = strings.ToLower(s)
	s = sectorCode.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ReplaceAll(s, "healthcare", "health care")
	s = sectorPunct.ReplaceAllString(s, " ")
	return strings.TrimSpace(sectorSpaces.ReplaceAllString(s, " "))
}

// CanonicalSector maps a company-profile sector label to its CSE industry group.
// ok is false for labels that do not identify one group.
func CanonicalSector(label string) (string, bool) {
	n := normSector(label)
	if n == "" {
		return "", false
	}
	if g, ok := groupByNorm[n]; ok {
		return g, true
	}
	if g, ok := sectorAliases[n]; ok {
		return g, true
	}
	return "", false
}
