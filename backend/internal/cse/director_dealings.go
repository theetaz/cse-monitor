package cse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// DirectorDealingsCategory is the announcement category CSE uses for director dealing notices.
const DirectorDealingsCategory = "DEALINGS BY DIRECTORS"

// IsDirectorDealing reports whether an announcement category is a director dealing notice.
func IsDirectorDealing(category string) bool {
	return strings.Contains(strings.ToUpper(category), "DEALINGS BY DIRECTOR")
}

// Dealing sides.
const (
	DealingBuy   = "buy"
	DealingSell  = "sell"
	DealingOther = "other" // transfers, gifts, ESOS allotments, rights, scrip: not an open-market trade
)

// DirectorDealing is one "Dealings by Directors" notice (getAnnouncementById, dType
// DealingsByDirectors). The structured fields are entered by the company on the CSE portal.
type DirectorDealing struct {
	AnnouncementID int64                 `json:"announcementId"`
	Symbol         string                `json:"symbol"` // company code as published, e.g. "JKH"
	Company        string                `json:"company"`
	Director       string                `json:"director"`
	Nature         string                `json:"nature,omitempty"` // e.g. "Executive Director"
	Account        string                `json:"account"`          // "own" | "related" | ""
	RelatedParty   string                `json:"relatedParty,omitempty"`
	AnnouncedISO   string                `json:"announcedDate,omitempty"`
	NotifiedISO    string                `json:"notifiedDate,omitempty"`
	Remarks        string                `json:"remarks,omitempty"`
	DocumentURL    string                `json:"documentUrl,omitempty"`
	Transactions   []DirectorTransaction `json:"transactions"`
}

// DirectorTransaction is one line of a dealing notice.
type DirectorTransaction struct {
	LineID    int64   `json:"lineId"`
	TransType string  `json:"transType"` // as entered, e.g. "Purchase of Shares"
	Side      string  `json:"side"`      // buy | sell | other
	DateISO   string  `json:"date,omitempty"`
	Quantity  float64 `json:"quantity"`
	Price     float64 `json:"price"`
}

var (
	dealSellRe  = regexp.MustCompile(`(?i)\b(?:dispos|sale\b|sold|sell)`)
	dealBuyRe   = regexp.MustCompile(`(?i)\b(?:purchas|acqui|bought|buy)`)
	dealOtherRe = regexp.MustCompile(`(?i)\b(?:transfer|gift|inherit|esos|esop|employee\s+share|allot|rights|scrip|bonus|subscri|pledge|release|conversion|warrant)`)
)

// DealingSide maps a transaction type to buy, sell or other. Allotments, transfers and similar
// non-market movements are "other" even when worded as an acquisition.
func DealingSide(transType string) string {
	switch {
	case dealOtherRe.MatchString(transType):
		return DealingOther
	case dealSellRe.MatchString(transType):
		return DealingSell
	case dealBuyRe.MatchString(transType):
		return DealingBuy
	}
	return DealingOther
}

type rawDirectorDealing struct {
	ReqBaseAnnouncement *struct {
		ID                     int64  `json:"id"`
		DType                  string `json:"dType"`
		DateOfAnnouncement     string `json:"dateOfAnnouncement"`
		Remarks                string `json:"remarks"`
		Symbol                 string `json:"symbol"`
		CompanyName            string `json:"companyName"`
		AccTypeRelInterest     bool   `json:"accTypeRelInterest"`
		AccTypeOwnAcc          bool   `json:"accTypeOwnAcc"`
		DirectorsName          string `json:"dircetorsName"` // sic
		RelInterestAccountName string `json:"relInterestAccountName"`
		DateOfNotification     string `json:"dateOfNotification"`
		NatureOfDir            string `json:"natureOfDir"`
		DirectorTransactions   []struct {
			DirID           int64           `json:"dirId"`
			TransType       string          `json:"transType"`
			TransactionDate string          `json:"transactionDate"`
			Quantity        json.RawMessage `json:"quantity"`
			Price           json.RawMessage `json:"price"`
		} `json:"directorTransactions"`
	} `json:"reqBaseAnnouncement"`
	ReqAnnouncementDocs []struct {
		FileURL string `json:"fileUrl"`
		BaseURL string `json:"baseUrl"`
	} `json:"reqAnnouncementDocs"`
}

// ParseDirectorDealing decodes a getAnnouncementById response. It returns ErrNotFound when the
// announcement is not a director dealing notice.
func ParseDirectorDealing(body []byte) (*DirectorDealing, error) {
	var raw rawDirectorDealing
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode director dealing: %w", err)
	}
	b := raw.ReqBaseAnnouncement
	if b == nil || !strings.EqualFold(b.DType, "DealingsByDirectors") {
		return nil, ErrNotFound
	}
	d := &DirectorDealing{
		AnnouncementID: b.ID,
		Symbol:         strings.ToUpper(strings.TrimSpace(b.Symbol)),
		Company:        strings.TrimSpace(b.CompanyName),
		Director:       strings.Join(strings.Fields(b.DirectorsName), " "),
		Nature:         strings.TrimSpace(b.NatureOfDir),
		RelatedParty:   strings.TrimSpace(b.RelInterestAccountName),
		AnnouncedISO:   parseCSEDateToISO(b.DateOfAnnouncement),
		NotifiedISO:    parseCSEDateToISO(b.DateOfNotification),
		Remarks:        strings.TrimSpace(b.Remarks),
	}
	switch {
	case b.AccTypeOwnAcc && !b.AccTypeRelInterest:
		d.Account = "own"
	case b.AccTypeRelInterest:
		d.Account = "related"
	}
	for _, doc := range raw.ReqAnnouncementDocs {
		if doc.FileURL != "" {
			base := doc.BaseURL
			if base == "" {
				base = cdnBaseURL
			}
			d.DocumentURL = strings.TrimSuffix(base, "/") + "/" + (&url.URL{Path: strings.TrimPrefix(doc.FileURL, "/")}).EscapedPath()
			break
		}
	}
	for _, t := range b.DirectorTransactions {
		tx := DirectorTransaction{
			LineID:    t.DirID,
			TransType: strings.TrimSpace(t.TransType),
			Side:      DealingSide(t.TransType),
			DateISO:   parseCSEDateToISO(t.TransactionDate),
			Quantity:  rawNumber(t.Quantity),
			Price:     rawNumber(t.Price),
		}
		d.Transactions = append(d.Transactions, tx)
	}
	return d, nil
}

// rawNumber reads a JSON number or numeric string ("1,250.50"); anything else is 0.
func rawNumber(raw json.RawMessage) float64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
		if err == nil {
			return v
		}
	}
	return 0
}

// FetchDirectorDealing fetches and decodes one director dealing notice.
func (c *Client) FetchDirectorDealing(ctx context.Context, announcementID int64) (*DirectorDealing, error) {
	var raw json.RawMessage
	form := url.Values{"announcementId": {strconv.FormatInt(announcementID, 10)}}
	if err := c.postForm(ctx, "getAnnouncementById", form, &raw); err != nil {
		return nil, err
	}
	d, err := ParseDirectorDealing(raw)
	if err != nil {
		return nil, fmt.Errorf("announcement %d: %w", announcementID, err)
	}
	if d.AnnouncementID == 0 {
		d.AnnouncementID = announcementID
	}
	return d, nil
}
