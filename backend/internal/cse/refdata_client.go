package cse

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Reference-data endpoints used by the security master and dividend jobs.
// They are called from batch jobs only, through a Pacer (see pacer.go).

// NewClientWithBaseURL returns a client for another API root (tests, proxies).
func NewClientWithBaseURL(baseURL string) *Client {
	c := NewClient()
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	c.baseURL = baseURL
	return c
}

func (c *Client) getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+endpoint, nil)
	if err != nil {
		return fmt.Errorf("create request %s: %w", endpoint, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("get %s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("get %s: http %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode %s: %w", endpoint, err)
	}
	return nil
}

// SecurityCode is one entry of CSE's allSecurityCode list.
type SecurityCode struct {
	ID     int64  `json:"id"` // CSE stock id (as used by companyChartDataByStock)
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
	Active int    `json:"active"`
}

// AllSecurityCodes fetches every listed security (GET /api/allSecurityCode).
// One request covers the whole universe (about 330 securities).
func (c *Client) AllSecurityCodes(ctx context.Context) ([]SecurityCode, error) {
	var raw []SecurityCode
	if err := c.getJSON(ctx, "allSecurityCode", &raw); err != nil {
		return nil, err
	}
	out := raw[:0]
	for _, r := range raw {
		r.Symbol = strings.ToUpper(strings.TrimSpace(r.Symbol))
		r.Name = strings.Join(strings.Fields(r.Name), " ")
		if r.Symbol == "" {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// CompanyProfileSummary is the reqComSumInfo block of companyProfile, which
// carries the CSE-published GICS industry group and board.
type CompanyProfileSummary struct {
	SecurityID  int64  `json:"securityId"`
	Name        string `json:"name"`
	Symbol      string `json:"symbol"`
	Sector      string `json:"sector"`
	BoardType   string `json:"boardType"`
	FinYearEnd  string `json:"finYearEnd"`
	Established string `json:"established"`
	QuarterDate string `json:"quarterDate"`
	// RegisteredOffice is the registered office address; CSE sends it under
	// both keys.
	RegisteredOffice string `json:"registeredOffice"`
	RegisterOffice   string `json:"registerOffice"`
}

// Office returns the registered office address, trimmed.
func (p CompanyProfileSummary) Office() string {
	if o := strings.TrimSpace(p.RegisteredOffice); o != "" {
		return o
	}
	return strings.TrimSpace(p.RegisterOffice)
}

// FetchCompanyProfileSummary returns the company summary (sector, board) for
// a symbol. It returns ErrNotFound when CSE has no summary block.
func (c *Client) FetchCompanyProfileSummary(ctx context.Context, symbol string) (*CompanyProfileSummary, error) {
	var raw struct {
		ReqComSumInfo []CompanyProfileSummary `json:"reqComSumInfo"`
	}
	if err := c.postForm(ctx, "companyProfile", url.Values{"symbol": {symbol}}, &raw); err != nil {
		return nil, err
	}
	if len(raw.ReqComSumInfo) == 0 {
		return nil, fmt.Errorf("companyProfile %s: %w", symbol, ErrNotFound)
	}
	p := raw.ReqComSumInfo[0]
	p.Sector = strings.TrimSpace(p.Sector)
	p.BoardType = strings.TrimSpace(p.BoardType)
	return &p, nil
}

// SecurityInfo is the subset of companyInfoSummery used by the security master.
type SecurityInfo struct {
	StockID        int64    `json:"id"`
	Symbol         string   `json:"symbol"`
	Name           string   `json:"name"`
	IssueDate      string   `json:"issueDate"`
	QuantityIssued *int64   `json:"quantityIssued"`
	ParValue       *float64 `json:"parValue"`
	ISIN           string   `json:"isin"`
	SecurityID     int64    `json:"-"`
}

// FetchSecurityInfo returns shares in issue, ISIN and identifiers for one
// security (companyInfoSummery). It returns ErrNotFound for unknown symbols.
func (c *Client) FetchSecurityInfo(ctx context.Context, symbol string) (*SecurityInfo, error) {
	var raw struct {
		ReqSymbolBetaInfo *struct {
			SecurityID int64 `json:"securityId"`
		} `json:"reqSymbolBetaInfo"`
		ReqSymbolInfo *SecurityInfo `json:"reqSymbolInfo"`
	}
	if err := c.postForm(ctx, "companyInfoSummery", url.Values{"symbol": {symbol}}, &raw); err != nil {
		return nil, err
	}
	if raw.ReqSymbolInfo == nil {
		return nil, fmt.Errorf("companyInfoSummery %s: %w", symbol, ErrNotFound)
	}
	info := raw.ReqSymbolInfo
	if raw.ReqSymbolBetaInfo != nil {
		info.SecurityID = raw.ReqSymbolBetaInfo.SecurityID
	}
	return info, nil
}

// FetchCompanyAnnouncementRefs lists every announcement of a company
// (getAnnouncementByCompany) with its store type ("new" or legacy "old").
func (c *Client) FetchCompanyAnnouncementRefs(ctx context.Context, symbol string) ([]AnnouncementRef, error) {
	var raw struct {
		Items []struct {
			AnnouncementID       int64  `json:"announcementId"`
			CreatedDate          int64  `json:"createdDate"`
			DateOfAnnouncement   string `json:"dateOfAnnouncement"`
			AnnouncementCategory string `json:"announcementCategory"`
			Company              string `json:"company"`
			Type                 string `json:"type"`
		} `json:"reqCompanyAnnouncement"`
	}
	if err := c.postForm(ctx, "getAnnouncementByCompany", url.Values{"symbol": {symbol}}, &raw); err != nil {
		return nil, err
	}
	out := make([]AnnouncementRef, 0, len(raw.Items))
	for _, it := range raw.Items {
		if it.AnnouncementID <= 0 {
			continue
		}
		iso := parseCSEDateToISO(it.DateOfAnnouncement)
		if iso == "" && it.CreatedDate > 0 {
			iso = msToColomboISO(it.CreatedDate)
		}
		out = append(out, AnnouncementRef{
			AnnouncementID: it.AnnouncementID,
			Category:       strings.TrimSpace(it.AnnouncementCategory),
			Company:        strings.TrimSpace(it.Company),
			Date:           it.DateOfAnnouncement,
			DateISO:        iso,
			Legacy:         strings.EqualFold(strings.TrimSpace(it.Type), "old"),
		})
	}
	return out, nil
}

// FetchDividendDetail returns the structured detail of a "new" announcement
// (getAnnouncementById).
func (c *Client) FetchDividendDetail(ctx context.Context, announcementID int64) (*DividendDetail, error) {
	var raw struct {
		ReqBaseAnnouncement *DividendDetail `json:"reqBaseAnnouncement"`
	}
	form := url.Values{"announcementId": {strconv.FormatInt(announcementID, 10)}}
	if err := c.postForm(ctx, "getAnnouncementById", form, &raw); err != nil {
		return nil, err
	}
	if raw.ReqBaseAnnouncement == nil {
		return nil, fmt.Errorf("announcement %d: %w", announcementID, ErrNotFound)
	}
	return raw.ReqBaseAnnouncement, nil
}

// FetchLegacyAnnouncement returns a pre-2019 ("old") announcement
// (announcementById), whose details are free text.
func (c *Client) FetchLegacyAnnouncement(ctx context.Context, announcementID int64) (*LegacyAnnouncement, error) {
	var raw struct {
		InfoAnnouncement *LegacyAnnouncement `json:"infoAnnouncement"`
	}
	form := url.Values{"id": {strconv.FormatInt(announcementID, 10)}}
	if err := c.postForm(ctx, "announcementById", form, &raw); err != nil {
		return nil, err
	}
	if raw.InfoAnnouncement == nil {
		return nil, fmt.Errorf("legacy announcement %d: %w", announcementID, ErrNotFound)
	}
	return raw.InfoAnnouncement, nil
}
