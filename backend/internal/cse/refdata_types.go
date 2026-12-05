package cse

import "time"

// Sector provenance labels carried on securities and quotes.
const (
	// SectorSourceCSE marks the GICS industry group published by CSE on the
	// company profile (companyProfile → reqComSumInfo.sector).
	SectorSourceCSE = "cse_company_profile"
	// SectorSourceHeuristic marks the hand-made symbol map / name-keyword
	// fallback in sectors.go. It is not official data.
	SectorSourceHeuristic = "heuristic_fallback"
)

// Listing status values for the security master.
const (
	ListingActive    = "active"
	ListingInactive  = "inactive"   // present in allSecurityCode with active != 1
	ListingNotListed = "not_listed" // previously seen, missing from the latest allSecurityCode list
)

// Security is one row of the security master: a listed CSE security with its
// official reference data.
type Security struct {
	Symbol          string     `json:"symbol"`      // full CSE symbol, e.g. "JKH.N0000"
	CompanyCode     string     `json:"companyCode"` // symbol root, e.g. "JKH"
	StockID         int64      `json:"stockId,omitempty"`
	SecurityID      int64      `json:"securityId,omitempty"`
	CompanyName     string     `json:"companyName"`
	ShareClass      string     `json:"shareClass"` // "N", "X", "R", "P", "U", "W", "D" or ""
	ShareClassLabel string     `json:"shareClassLabel"`
	Voting          *bool      `json:"voting,omitempty"`
	Board           string     `json:"board,omitempty"`
	Sector          string     `json:"sector,omitempty"`
	SectorSource    string     `json:"sectorSource,omitempty"`
	ISIN            string     `json:"isin,omitempty"`
	SharesInIssue   *int64     `json:"sharesInIssue,omitempty"`
	ParValue        *float64   `json:"parValue,omitempty"`
	IssueDate       string     `json:"issueDate,omitempty"`
	FinYearEnd      string     `json:"finYearEnd,omitempty"`
	ListingStatus   string     `json:"listingStatus"`
	DetailsAt       *time.Time `json:"detailsUpdatedAt,omitempty"`
	LastSeenAt      time.Time  `json:"lastSeenAt"`

	// SectorLabel is the label CSE published when it differs from Sector (a
	// legacy or sub-industry label mapped to its industry group), and
	// SectorMapping how Sector was derived (SectorMappingExact, -Alias, -Legacy).
	SectorLabel   string `json:"sectorLabel,omitempty"`
	SectorMapping string `json:"sectorMapping,omitempty"`
}

// IsEquity reports whether the security is an ordinary share line
// (voting or non-voting) that can carry a dividend yield.
func (s Security) IsEquity() bool {
	return s.ShareClass == "N" || s.ShareClass == "X"
}

// DividendRecord is one parsed CSE dividend announcement. Several
// announcements can describe the same dividend (for example a scrip dividend
// "to be notified" notice followed by a "with dates" notice); see
// MergeDividendRecords.
type DividendRecord struct {
	AnnouncementID      int64    `json:"announcementId"`
	Legacy              bool     `json:"legacy,omitempty"` // pre-2019 "old" announcement, parsed from body text
	CompanyCode         string   `json:"companyCode"`
	CompanyName         string   `json:"companyName,omitempty"`
	DType               string   `json:"dType,omitempty"` // CSE detail type, e.g. "CashDividendWithDates"
	Kind                string   `json:"kind"`            // "cash" | "scrip" | "split" (KindSplit)
	PeriodType          string   `json:"periodType"`      // see PeriodType* constants
	FinancialYear       string   `json:"financialYear,omitempty"`
	FYKey               string   `json:"fyKey,omitempty"`
	VotingDPS           *float64 `json:"votingDps,omitempty"`
	NonVotingDPS        *float64 `json:"nonVotingDps,omitempty"`
	AnnouncedOn         string   `json:"announcedOn,omitempty"` // ISO date
	XDDate              string   `json:"xdDate,omitempty"`
	PaymentDate         string   `json:"paymentDate,omitempty"`
	RecordDate          string   `json:"recordDate,omitempty"`
	AGMDate             string   `json:"agmDate,omitempty"`
	WHTPct              *float64 `json:"whtPct,omitempty"`
	WHTNote             string   `json:"whtNote,omitempty"`
	ScripVotingRatio    *float64 `json:"scripVotingRatio,omitempty"`    // shares held per new voting share
	ScripNonVotingRatio *float64 `json:"scripNonVotingRatio,omitempty"` // shares held per new non-voting share
	ScripVotingPrice    *float64 `json:"scripVotingPrice,omitempty"`    // consideration per scrip voting share (LKR)
	ScripNonVotingPrice *float64 `json:"scripNonVotingPrice,omitempty"`
	Remarks             string   `json:"remarks,omitempty"`
	Method              string   `json:"method"` // "cse_detail_structured" | "cse_legacy_body"
	// Split is set on KindSplit records (a share sub-division notice kept in the same fetch log).
	Split *ShareSplit `json:"split,omitempty"`
}

// Dividend period types.
const (
	PeriodFirstInterim  = "first_interim"
	PeriodSecondInterim = "second_interim"
	PeriodThirdInterim  = "third_interim"
	PeriodFourthInterim = "fourth_interim"
	PeriodInterim       = "interim"
	PeriodFinal         = "final"
	PeriodFirstAndFinal = "first_and_final"
	PeriodSpecial       = "special"
	PeriodOther         = "other"
	PeriodUnknown       = "unknown"
)

// DividendEvent is one dividend (cash or scrip) declared by a company, merged
// from one or more CSE announcements.
type DividendEvent struct {
	CompanyCode         string   `json:"companyCode"`
	EventKey            string   `json:"eventKey"`
	Kind                string   `json:"kind"`
	PeriodType          string   `json:"periodType"`
	FinancialYear       string   `json:"financialYear,omitempty"`
	VotingDPS           *float64 `json:"votingDps,omitempty"`
	NonVotingDPS        *float64 `json:"nonVotingDps,omitempty"`
	AnnouncedOn         string   `json:"announcedOn,omitempty"`
	XDDate              string   `json:"xdDate,omitempty"`
	PaymentDate         string   `json:"paymentDate,omitempty"`
	RecordDate          string   `json:"recordDate,omitempty"`
	AGMDate             string   `json:"agmDate,omitempty"`
	WHTPct              *float64 `json:"whtPct,omitempty"`
	WHTNote             string   `json:"whtNote,omitempty"`
	ScripVotingRatio    *float64 `json:"scripVotingRatio,omitempty"`
	ScripNonVotingRatio *float64 `json:"scripNonVotingRatio,omitempty"`
	ScripVotingPrice    *float64 `json:"scripVotingPrice,omitempty"`
	ScripNonVotingPrice *float64 `json:"scripNonVotingPrice,omitempty"`
	Remarks             string   `json:"remarks,omitempty"`
	Method              string   `json:"method"`
	SourceIDs           []int64  `json:"sourceAnnouncementIds"`
}

// DPSFor returns the dividend per share applicable to a share class
// ("N" voting, "X" non-voting).
func (e DividendEvent) DPSFor(shareClass string) *float64 {
	if shareClass == "X" {
		return e.NonVotingDPS
	}
	return e.VotingDPS
}

// DividendMetrics is the trailing-twelve-month dividend summary for one
// security. Yield is derived at read time from the live price.
type DividendMetrics struct {
	Symbol      string  `json:"symbol"`
	DPSTTM      float64 `json:"dpsTtm"`
	CashDPSTTM  float64 `json:"cashDpsTtm"`
	ScripDPSTTM float64 `json:"scripDpsTtm"`
	EventsTTM   int     `json:"eventsTtm"`
	LastXDDate  string  `json:"lastXdDate,omitempty"`
	AsOf        string  `json:"asOf"` // ISO date the TTM window ends on
	Basis       string  `json:"basis"`
	// Partial is set when at least one event in the window lacked a per-share
	// amount for this share class, so the TTM figure may be understated.
	Partial bool `json:"partial,omitempty"`
}

// DividendYieldBasis describes how DividendMetrics and the derived yield are computed.
const DividendYieldBasis = "TTM DPS (cash + scrip) with XD date in the 365 days to as-of, from CSE announcement details; yield = DPS / last traded price"
