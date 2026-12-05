package cse

import "testing"

func TestIndustryGroupsMatchSectorIndexNames(t *testing.T) {
	if len(IndustryGroups) != 20 {
		t.Fatalf("want 20 official industry groups, got %d", len(IndustryGroups))
	}
	for _, g := range IndustryGroups {
		got, m, ok := CanonicalIndustryGroup(g)
		if !ok || got != g || m != SectorMappingExact {
			t.Errorf("CanonicalIndustryGroup(%q) = %q %q %v", g, got, m, ok)
		}
	}
}

// Every company-profile label found in the live security master (December
// 2026), with the group it must map to. "" means it cannot be placed in one
// group from the label alone (legacy labels are tested with a company below).
func TestCanonicalIndustryGroupLiveLabels(t *testing.T) {
	cases := map[string]string{
		"Diversified Financials":                       "Diversified Financials",
		"Food Beverage & Tobacco":                      "Food, Beverage & Tobacco",
		"FOOD BEVERAGE & TOBACCO":                      "Food, Beverage & Tobacco",
		"Food, Beverage & Tobacco":                     "Food, Beverage & Tobacco",
		"Real Estate Management & Development":         "Real Estate Management&Development",
		"Real Estate (6010)":                           "Real Estate Management&Development",
		"Real Estate Development":                      "Real Estate Management&Development",
		"FOOD & STAPLES RETAILING":                     "Food & Staples Retailing",
		"HealthCare Equipment & Services":              "Health Care Equipment & Services",
		"Capital Goods.":                               "Capital Goods",
		"45103010 - Application Software":              "Software & Services",
		"Materials (1510)":                             "Materials",
		"Diversified Financial":                        "Diversified Financials",
		"Diversified Financial Services":               "Diversified Financials",
		"Consumer Finance":                             "Diversified Financials",
		"Investment Banking & Brokerage":               "Diversified Financials",
		"Closed End Fund":                              "Diversified Financials",
		"Multi-line Insurance":                         "Insurance",
		"- Property & Casualty Insurance":              "Insurance",
		"Independent Power Producers & Energy Traders": "Utilities",
		"Power and Energy":                             "Utilities",
		"Transportation":                               "Transportation",
		"Household & Personal Products":                "Household & Personal Products",
		"Banks Finance & Insurance":                    "",
		"Banks Finance and Insurance":                  "",
		"Trading":                                      "",
		"Services":                                     "",
		"Industrials":                                  "",
		"Unclassified":                                 "",
		"":                                             "",
	}
	for label, want := range cases {
		got, _, ok := CanonicalIndustryGroup(label)
		if got != want || ok != (want != "") {
			t.Errorf("CanonicalIndustryGroup(%q) = %q, %v; want %q", label, got, ok, want)
		}
	}
}

func TestResolveIndustryGroupLegacyLabels(t *testing.T) {
	cases := []struct {
		label, symbol, name string
		want, mapping       string
	}{
		{"Banks Finance & Insurance", "HNBF.N0000", "HNB FINANCE PLC", "Diversified Financials", SectorMappingLegacy},
		{"Banks Finance & Insurance", "BOC.D0000", "BANK OF CEYLON", "Banks", SectorMappingLegacy},
		{"Banks Finance and Insurance", "SLFL", "SIYAPATHA FINANCE PLC", "Diversified Financials", SectorMappingLegacy},
		{"Unclassified", "FFL.D0000", "FINTREX FINANCE PLC", "Diversified Financials", SectorMappingLegacy},
		{"Services", "MSL.N0000", "MERCANTILE SHIPPING COMPANY PLC", "Transportation", SectorMappingLegacy},
		{"Trading", "ABNS.D0000", "ABANS PLC", "Retailing", SectorMappingLegacy},
		// The name points outside the label's candidate groups: not placed.
		{"Trading", "TESS.N0000", "TESS AGRO PLC", "", ""},
		// No keyword or reviewed entry: not placed (no default bucket).
		{"Industrials", "CWL.N0000", "CHRISSWORLD PLC", "", ""},
		// Non-legacy labels resolve without the company.
		{"FOOD BEVERAGE & TOBACCO", "X.N0000", "ANY", "Food, Beverage & Tobacco", SectorMappingExact},
		{"Consumer Finance", "SDF.N0000", "SARVODAYA DEVELOPMENT FINANCE PLC", "Diversified Financials", SectorMappingAlias},
		{"Something Else", "X.N0000", "X BANK PLC", "", ""},
	}
	for _, c := range cases {
		got, m, ok := ResolveIndustryGroup(c.label, c.symbol, c.name)
		if got != c.want || m != c.mapping || ok != (c.want != "") {
			t.Errorf("ResolveIndustryGroup(%q, %q) = %q %q %v; want %q %q", c.label, c.symbol, got, m, ok, c.want, c.mapping)
		}
	}
}

func TestClassifySectorUsesOfficialSpelling(t *testing.T) {
	if got := ClassifySector("ZZZ.N0000", "ACME LAND AND PROPERTY PLC"); got != "Real Estate Management&Development" {
		t.Errorf("got %q", got)
	}
	for sym, name := range map[string]string{"CTC": "CEYLON TOBACCO", "OSEA": "OVERSEAS REALTY", "ZZZ": "UNKNOWN PLC"} {
		if g := ClassifySector(sym, name); !IsIndustryGroup(g) {
			t.Errorf("ClassifySector(%q) = %q is not an official group", sym, g)
		}
	}
}

func TestSectorKey(t *testing.T) {
	if SectorKey("Food, Beverage & Tobacco") != SectorKey("FOOD BEVERAGE AND TOBACCO") {
		t.Error("keys differ")
	}
	if SectorKey("Real Estate Management&Development") != "real estate management and development" {
		t.Errorf("got %q", SectorKey("Real Estate Management&Development"))
	}
}
