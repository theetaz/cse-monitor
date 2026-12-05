package keywords

import "github.com/theetaz/cse-monitor/backend/internal/alerts"

// Preset is a ready-made category: a set of phrases plus, for CSE
// announcements, the announcement categories that belong to it.
type Preset struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Phrases     []string `json:"phrases"`
	// AnnouncementCategories are alerts.Cat* values that match without a phrase.
	AnnouncementCategories []string `json:"announcementCategories,omitempty"`
	// AllFilings: every financial report filing matches.
	AllFilings bool `json:"allFilings,omitempty"`
}

// Presets lists the categories users can pick. Phrases are matched like user
// terms (see the package comment).
var Presets = []Preset{
	{Key: "rights_issue", Label: "Rights issues", Description: "Rights issues and renounceable offers.",
		Phrases: []string{"rights issue", "rights issues", "rights offer", "rights share*", "renounceable", "provisional allotment"}},
	{Key: "dividend", Label: "Dividends", Description: "Dividend declarations, scrip dividends and payouts.",
		Phrases:                []string{"dividend*", "DPS", "scrip dividend", "final dividend", "interim dividend"},
		AnnouncementCategories: []string{alerts.CatDividend}},
	{Key: "capital_action", Label: "Capital actions", Description: "Share splits, consolidations, bonus and scrip issues.",
		Phrases:                []string{"share split", "sub-division", "subdivision", "consolidation of shares", "bonus issue", "capitalisation of reserves", "scrip issue"},
		AnnouncementCategories: []string{alerts.CatRights}},
	{Key: "results", Label: "Financial results", Description: "Quarterly and annual results, profits and earnings.",
		Phrases:                []string{"interim financial*", "financial statement*", "quarterly results", "annual report", "net profit", "profit after tax", "earnings", "PAT"},
		AnnouncementCategories: []string{alerts.CatFinancials}, AllFilings: true},
	{Key: "listing", Label: "IPOs and listings", Description: "New listings, IPOs, introductions and debenture issues.",
		Phrases:                []string{"IPO", "initial public offer*", "new listing", "listing on the", "debenture issue"},
		AnnouncementCategories: []string{alerts.CatListing}},
	{Key: "director_dealing", Label: "Director dealings", Description: "Share dealings disclosed by directors.",
		Phrases:                []string{"dealings by director*", "director dealing*", "directors dealing*", "director* purchase*"},
		AnnouncementCategories: []string{alerts.CatDirectorDealing}},
	{Key: "mergers", Label: "Mergers and takeovers", Description: "Mergers, acquisitions, mandatory offers and delistings.",
		Phrases: []string{"merger*", "acquisition*", "acquire*", "takeover*", "mandatory offer", "delist*", "amalgamation"}},
	{Key: "regulatory", Label: "Regulatory notices", Description: "Watch-list transfers, suspensions, SEC and non-compliance notices.",
		Phrases:                []string{"SEC", "Securities and Exchange Commission", "watch list", "suspend*", "suspension", "non-compliance", "non compliance"},
		AnnouncementCategories: []string{alerts.CatRegulatory}},
	{Key: "agm", Label: "AGMs and EGMs", Description: "General meetings and shareholder votes.",
		Phrases:                []string{"AGM", "EGM", "annual general meeting", "extraordinary general meeting"},
		AnnouncementCategories: []string{alerts.CatAGM}},
	{Key: "cbsl", Label: "CBSL and monetary policy", Description: "Central Bank of Sri Lanka decisions and statements.",
		Phrases: []string{"CBSL", "Central Bank", "Monetary Board", "monetary policy", "policy rate*", "OPR", "overnight policy rate", "SDFR", "SLFR", "statutory reserve ratio"}},
	{Key: "rates", Label: "Interest rates and yields", Description: "Treasury bills and bonds, AWPR and market rates.",
		Phrases: []string{"interest rate*", "treasury bill*", "treasury bond*", "T-bill*", "T-bond*", "AWPR", "yield*", "auction"}},
	{Key: "imf", Label: "IMF and debt", Description: "IMF programme reviews, debt restructuring and bondholders.",
		Phrases: []string{"IMF", "International Monetary Fund", "EFF", "Extended Fund Facility", "debt restructuring", "bondholder*", "sovereign bond*", "ISB"}},
	{Key: "tax_budget", Label: "Tax and budget", Description: "Budget proposals, VAT, income tax and levies.",
		Phrases: []string{"budget", "VAT", "income tax", "tax rate*", "SSCL", "Inland Revenue", "surcharge tax", "levy"}},
	{Key: "fx", Label: "Rupee and FX", Description: "Exchange rate, rupee moves and reserves.",
		Phrases: []string{"rupee", "exchange rate", "USD/LKR", "LKR", "foreign reserve*", "official reserve*", "remittance*"}},
}

// PresetByKey looks up a preset.
func PresetByKey(key string) (Preset, bool) {
	for _, p := range Presets {
		if p.Key == key {
			return p, true
		}
	}
	return Preset{}, false
}
