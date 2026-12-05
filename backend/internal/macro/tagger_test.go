package macro

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func loadTestTagger(t *testing.T) *Tagger {
	t.Helper()
	raw, err := os.ReadFile("testdata/securities.json")
	if err != nil {
		t.Fatal(err)
	}
	var secs []cse.Security
	if err := json.Unmarshal(raw, &secs); err != nil {
		t.Fatal(err)
	}
	tg := NewTagger(secs)
	if tg.Len() < 250 {
		t.Fatalf("security master sample too small: %d companies", tg.Len())
	}
	return tg
}

func symbolsOf(tags []Tag) string {
	out := make([]string, len(tags))
	for i, t := range tags {
		out[i] = t.Symbol
	}
	return strings.Join(out, ",")
}

// Real headlines from the news wire on 2026-12-05 (testdata/headlines_2026-12-05.json), with the
// companies a reader would tag.
func TestTagRealHeadlines(t *testing.T) {
	tg := loadTestTagger(t)
	cases := map[string]string{
		"Seylan Bank opens 300th ‘Pahasara’ library in Piliyandala":                                    "SEYB.N0000",
		"ComBank retains No. 1 position in Business Today’s new Top Corporates ranking":                "COMB.N0000",
		"Lankem Developments to acquire controlling stake in Kotagala Plantations":                     "LDEV.N0000,KOTA.N0000",
		"Asia Asset Finance eyes up to Rs. 5bn in debenture issue":                                     "AAF.N0000",
		"SLT-MOBITEL earns recognition at SAFA Best Presented Annual Report Awards 2025":               "SLTL.N0000",
		"Sampath Bank strengthens national efforts to empower senior citizens":                         "SAMP.N0000",
		"DASL-Union Assurance light up Lotus Tower to mark World Diabetes Day":                         "UAL.N0000",
		"First Capital-Bunty Loves Chocolates champion early financial literacy":                       "CFVF.N0000",
		"JAT takes paints portfolio ‘Beyond Walls’ with Fortex Professional and Heatblock20 launch":    "JAT.N0000",
		"JXG secures double-notch upgrade to BBB+ investment grade rating from LRA":                    "JXG.N0000",
		"Sri Lanka’s SANASA Development Bank debt securities remain on CSE watch list":                 "SDB.N0000",
		"Corrected: Sri Lanka’s Sanasa Life Insurance debt securities remain on CSE watch list":        "SIC.D0000",
		"Siyapatha Finance joins hands with Ideal Motors to elevate vehicle leasing solutions":         "SLFL",
		"Sampath Bank strengthens national efforts to safeguard and empower senior citizens":           "SAMP.N0000",
		"’’Bank of Ceylon secures prestigious honours at Best Corporate Citizen Sustainability Awards": "BOC.D0000",
		// No listed company named.
		"IMF clears US$ 340mn for Sri Lanka":                                                            "",
		"CBSL warns public against AI-generated fake videos impersonating governor":                     "",
		"Indices close in green":                                                                        "",
		"Tea sale average falls 2.3% in November":                                                       "",
		"Foreign investors pull $ 175 m from CSE in 10 months, most since 2021":                         "",
		"Sri Lanka–Korea Business Council holds 31st AGM, elects Shamil Mendis as President":            "",
		"Sri Lanka Expo 2027 sees strong exhibitor participation":                                       "",
		"Port City Colombo Investor Forum held in Singapore to attract tech and IT investment":          "",
		"Sri Lanka rupee closes at 332.90/333.00 to US dollar spot, bond yields steady":                 "",
		"Browns to buy Argentina’s biggest tea producer in US$ 15mn plus Finlay deal":                   "",
		"HUTCH and OrionStellar Join Forces to Advance Enterprise Cloud Infrastructure in Sri Lanka":    "",
		"Havelock City Mall brings ‘Elves on Holidays’ to Colombo":                                      "",
		"Sri Lanka's Deposit Insurance Scheme provides coverage of up to Rs. 1.1 million per depositor": "",
	}
	for headline, want := range cases {
		if got := symbolsOf(tg.Tag(headline)); got != want {
			t.Errorf("Tag(%q) = %q, want %q", headline, got, want)
		}
	}
}

func TestTagAliasesAndLongestMatch(t *testing.T) {
	tg := loadTestTagger(t)
	cases := map[string]string{
		"John Keells posts record quarterly profit":                    "JKH.N0000",
		"John Keells Holdings reports 9M results":                      "JKH.N0000",
		"John Keells Hotels occupancy rises":                           "KHL.N0000",
		"Commercial Bank of Ceylon lifts loan book":                    "COMB.N0000",
		"Hayleys Fabric expands capacity; Hayleys group revenue grows": "MGT.N0000,HAYL.N0000",
		"Dialog Axiata and SLT-Mobitel bid for spectrum":               "DIAL.N0000,SLTL.N0000",
		"People's Leasing declares interim dividend":                   "PLC.N0000",
		"HNB Finance and HNB announce merger talks":                    "HNBF.N0000,HNB.N0000",
		"JKH, LOLC and DFCC lead turnover on the CSE":                  "JKH.N0000,LOLC.N0000,DFCC.N0000",
		"CSE: JKH.N0000 crosses LKR 2bn":                               "JKH.N0000",
		"Morison’s brings first locally manufactured drug":             "",
	}
	for headline, want := range cases {
		if got := symbolsOf(tg.Tag(headline)); got != want {
			t.Errorf("Tag(%q) = %q, want %q", headline, got, want)
		}
	}
	tags := tg.Tag("ComBank retains No. 1 position")
	if len(tags) != 1 || tags[0].Kind != "alias" || tags[0].Match != "ComBank" || tags[0].Company != "COMMERCIAL BANK OF CEYLON PLC" {
		t.Fatalf("tag detail = %+v", tags)
	}
}

func TestTagCaseRules(t *testing.T) {
	tg := loadTestTagger(t)
	// Single-word aliases need a capital; acronym aliases need capitals; common-word codes are
	// never taken as tickers.
	cases := map[string]string{
		"a constructive dialog with investors":          "",
		"Dialog launches 5G in Kandy":                   "DIAL.N0000",
		"slt outage hits users":                         "",
		"SLT outage hits users":                         "SLTL.N0000",
		"SUN rises over Colombo port":                   "",
		"LION share of the market":                      "",
		"Hayleys and Hemas lead gains":                  "HAYL.N0000,HHL.N0000",
		"HAYLEYS AND HEMAS LEAD GAINS ON THE CSE TODAY": "HAYL.N0000,HHL.N0000",
		"ADB AND IMF APPROVE NEW FUNDING FOR SRI LANKA": "",
	}
	for headline, want := range cases {
		if got := symbolsOf(tg.Tag(headline)); got != want {
			t.Errorf("Tag(%q) = %q, want %q", headline, got, want)
		}
	}
}

func TestTagWholeWireIsConservative(t *testing.T) {
	tg := loadTestTagger(t)
	raw, err := os.ReadFile("testdata/headlines_2026-12-05.json")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	if err := json.Unmarshal(raw, &titles); err != nil {
		t.Fatal(err)
	}
	tagged := 0
	for _, h := range titles {
		tags := tg.Tag(h)
		if len(tags) > 0 {
			tagged++
		}
		if len(tags) > 3 {
			t.Errorf("suspiciously many tags for %q: %v", h, symbolsOf(tags))
		}
	}
	// Most wire stories are macro news; only a minority name a listed company.
	if tagged < 10 || tagged > len(titles)/2 {
		t.Errorf("tagged %d of %d headlines", tagged, len(titles))
	}
}

func TestAliasesPointAtListedCompanies(t *testing.T) {
	tg := loadTestTagger(t)
	missing := 0
	for code := range CompanyAliases {
		if tg.SymbolFor(code) == "" {
			missing++
			t.Logf("alias code %s not in the security master sample (ignored at runtime)", code)
		}
	}
	if missing > 2 {
		t.Errorf("%d alias codes are not listed companies", missing)
	}
}
