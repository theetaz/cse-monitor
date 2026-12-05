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
	"time"
)

const (
	defaultBaseURL = "https://www.cse.lk/api/"
	cdnBaseURL     = "https://cdn.cse.lk/"
)

var colomboLoc = mustLoadColombo()

func mustLoadColombo() *time.Location {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		return time.FixedZone("IST", 5*3600+30*60)
	}
	return loc
}

// Client talks to the public Colombo Stock Exchange JSON endpoints.
type Client struct {
	baseURL    string
	cdnURL     string // report file base; empty means https://cdn.cse.lk/cmt/
	httpClient *http.Client
}

// NewClient creates a CSE API client with sensible timeouts.
func NewClient() *Client {
	return &Client{
		baseURL: defaultBaseURL,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+endpoint, body)
	if err != nil {
		return fmt.Errorf("create request %s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("post %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("post %s: http %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode %s: %w", endpoint, err)
	}
	return nil
}

// MarketStatus fetches whether CSE is open or closed.
func (c *Client) MarketStatus(ctx context.Context) (string, bool, error) {
	var raw struct {
		Status string `json:"status"`
	}
	if err := c.postForm(ctx, "marketStatus", nil, &raw); err != nil {
		return "", false, err
	}
	isOpen := strings.Contains(strings.ToLower(raw.Status), "open")
	return raw.Status, isOpen, nil
}

// MarketSummary fetches total turnover, volume, and trades.
func (c *Client) MarketSummary(ctx context.Context) (turnover float64, shareVol int64, trades int64, tradeDate int64, err error) {
	var raw struct {
		TradeVolume float64 `json:"tradeVolume"`
		ShareVolume int64   `json:"shareVolume"`
		Trades      int64   `json:"trades"`
		TradeDate   int64   `json:"tradeDate"`
	}
	if err = c.postForm(ctx, "marketSummery", nil, &raw); err != nil {
		return 0, 0, 0, 0, err
	}
	return raw.TradeVolume, raw.ShareVolume, raw.Trades, raw.TradeDate, nil
}

// ASPIData fetches the All Share Price Index quote.
func (c *Client) ASPIData(ctx context.Context) (IndexQuote, error) {
	return c.fetchIndex(ctx, "aspiData")
}

// SNPData fetches the S&P Sri Lanka 20 Index quote.
func (c *Client) SNPData(ctx context.Context) (IndexQuote, error) {
	return c.fetchIndex(ctx, "snpData")
}

func (c *Client) fetchIndex(ctx context.Context, endpoint string) (IndexQuote, error) {
	var raw struct {
		Value      float64 `json:"value"`
		HighValue  float64 `json:"highValue"`
		LowValue   float64 `json:"lowValue"`
		Change     float64 `json:"change"`
		Percentage float64 `json:"percentage"`
		Timestamp  int64   `json:"timestamp"`
	}
	if err := c.postForm(ctx, endpoint, nil, &raw); err != nil {
		return IndexQuote{}, err
	}
	return IndexQuote{
		Value:     raw.Value,
		High:      raw.HighValue,
		Low:       raw.LowValue,
		Change:    raw.Change,
		Pct:       raw.Percentage,
		Timestamp: raw.Timestamp,
	}, nil
}

// ASPIChart fetches intraday ASPI curve points.
func (c *Client) ASPIChart(ctx context.Context) ([]ChartPoint, error) {
	form := url.Values{"chartId": {"1"}, "period": {"1"}}
	var raw []struct {
		D int64    `json:"d"`
		V *float64 `json:"v"`
	}
	if err := c.postForm(ctx, "chartData", form, &raw); err != nil {
		return nil, err
	}
	pts := make([]ChartPoint, 0, len(raw))
	for _, r := range raw {
		if r.V == nil {
			continue
		}
		pts = append(pts, ChartPoint{
			Timestamp: r.D,
			Date:      msToColomboISO(r.D),
			Price:     *r.V,
		})
	}
	return pts, nil
}

// TradeSummary fetches live quotes for all traded CSE equities.
func (c *Client) TradeSummary(ctx context.Context) ([]StockQuote, MarketBreadth, error) {
	var raw struct {
		ReqTradeSummery []struct {
			ID               int64   `json:"id"`
			Name             string  `json:"name"`
			Symbol           string  `json:"symbol"`
			LogoURL          string  `json:"logoUrl"`
			PercentageChange float64 `json:"percentageChange"`
			Change           float64 `json:"change"`
			Price            float64 `json:"price"`
			PreviousClose    float64 `json:"previousClose"`
			High             float64 `json:"high"`
			Low              float64 `json:"low"`
			Open             float64 `json:"open"`
			LastTradedTime   int64   `json:"lastTradedTime"`
			Turnover         float64 `json:"turnover"`
			ShareVolume      int64   `json:"sharevolume"`
			TradeVolume      int64   `json:"tradevolume"`
			MarketCap        float64 `json:"marketCap"`
			CrossingVolume   int64   `json:"crossingVolume"`
			CrossingTradeVol int64   `json:"crossingTradeVol"`
		} `json:"reqTradeSummery"`
	}
	if err := c.postForm(ctx, "tradeSummary", nil, &raw); err != nil {
		return nil, MarketBreadth{}, err
	}

	quotes := make([]StockQuote, 0, len(raw.ReqTradeSummery))
	var breadth MarketBreadth
	for _, r := range raw.ReqTradeSummery {
		if r.Symbol == "" {
			continue
		}
		if r.Change > 0 {
			breadth.Advancers++
		} else if r.Change < 0 {
			breadth.Decliners++
		} else {
			breadth.Unchanged++
		}
		logo := ""
		if r.LogoURL != "" {
			logo = cdnBaseURL + strings.TrimPrefix(r.LogoURL, "/")
		}
		quotes = append(quotes, StockQuote{
			ID:             r.ID,
			Symbol:         r.Symbol,
			ShortSymbol:    strings.TrimSuffix(r.Symbol, ".N0000"),
			Name:           r.Name,
			Sector:         ClassifySector(r.Symbol, r.Name),
			Price:          r.Price,
			PrevClose:      r.PreviousClose,
			Open:           r.Open,
			High:           r.High,
			Low:            r.Low,
			Change:         r.Change,
			Pct:            r.PercentageChange,
			Volume:         r.ShareVolume,
			Trades:         r.TradeVolume,
			Turnover:       r.Turnover,
			MarketCap:      r.MarketCap,
			CrossingVolume: CrossingQuantity(r.CrossingVolume, r.ShareVolume),
			CrossingTrades: CrossingQuantity(r.CrossingTradeVol, r.TradeVolume),
			LastTradedTime: r.LastTradedTime,
			LogoURL:        logo,
		})
	}
	breadth.Total = len(quotes)
	return quotes, breadth, nil
}

// AllSectors fetches all GICS industry group indices.
func (c *Client) AllSectors(ctx context.Context) ([]SectorQuote, error) {
	var raw []struct {
		SectorID            int64   `json:"sectorId"`
		Symbol              string  `json:"symbol"`
		Name                string  `json:"name"`
		IndexName           string  `json:"indexName"`
		IndexValue          float64 `json:"indexValue"`
		Change              float64 `json:"change"`
		Percentage          float64 `json:"percentage"`
		SectorPreviousClose float64 `json:"sectorPreviousClose"`
		SectorTurnoverToday float64 `json:"sectorTurnoverToday"`
		SectorVolumeToday   int64   `json:"sectorVolumeToday"`
		SectorTradeToday    float64 `json:"sectorTradeToday"`
	}
	if err := c.postForm(ctx, "allSectors", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]SectorQuote, 0, len(raw))
	for _, r := range raw {
		if r.Name == "" || r.IndexValue == 0 {
			continue
		}
		out = append(out, SectorQuote{
			SectorID:  r.SectorID,
			Symbol:    r.Symbol,
			Name:      r.Name,
			IndexName: r.IndexName,
			Value:     r.IndexValue,
			Change:    r.Change,
			Pct:       r.Percentage,
			PrevClose: r.SectorPreviousClose,
			Turnover:  r.SectorTurnoverToday,
			Volume:    r.SectorVolumeToday,
			Trades:    r.SectorTradeToday,
		})
	}
	return out, nil
}

// CompanyInfo fetches companyInfoSummery and optionally enriches it with companyProfile.
func (c *Client) CompanyInfo(ctx context.Context, symbol string) (*CompanyDetail, error) {
	form := url.Values{"symbol": {symbol}}
	var raw struct {
		ReqSymbolBetaInfo *struct {
			SecurityID      int64   `json:"securityId"`
			TriASIBetaValue float64 `json:"triASIBetaValue"`
			BetaValueSPSL   float64 `json:"betaValueSPSL"`
		} `json:"reqSymbolBetaInfo"`
		ReqSymbolInfo *struct {
			ID                  int64   `json:"id"`
			Symbol              string  `json:"symbol"`
			Name                string  `json:"name"`
			IssueDate           string  `json:"issueDate"`
			QuantityIssued      int64   `json:"quantityIssued"`
			LastTradedPrice     float64 `json:"lastTradedPrice"`
			PreviousClose       float64 `json:"previousClose"`
			Change              float64 `json:"change"`
			ChangePercentage    float64 `json:"changePercentage"`
			HiTrade             float64 `json:"hiTrade"`
			LowTrade            float64 `json:"lowTrade"`
			WtdHiPrice          float64 `json:"wtdHiPrice"`
			WtdLowPrice         float64 `json:"wtdLowPrice"`
			MtdHiPrice          float64 `json:"mtdHiPrice"`
			MtdLowPrice         float64 `json:"mtdLowPrice"`
			YtdHiPrice          float64 `json:"ytdHiPrice"`
			YtdLowPrice         float64 `json:"ytdLowPrice"`
			P12HiPrice          float64 `json:"p12HiPrice"`
			P12LowPrice         float64 `json:"p12LowPrice"`
			AllHiPrice          float64 `json:"allHiPrice"`
			AllLowPrice         float64 `json:"allLowPrice"`
			TdyShareVolume      int64   `json:"tdyShareVolume"`
			TdyTurnover         float64 `json:"tdyTurnover"`
			TdyTradeVolume      int64   `json:"tdyTradeVolume"`
			MarketCap           float64 `json:"marketCap"`
			MarketCapPercentage float64 `json:"marketCapPercentage"`
			ISIN                string  `json:"isin"`
		} `json:"reqSymbolInfo"`
	}
	if err := c.postForm(ctx, "companyInfoSummery", form, &raw); err != nil {
		return nil, err
	}
	if raw.ReqSymbolInfo == nil {
		return nil, fmt.Errorf("symbol %s not found", symbol)
	}
	info := raw.ReqSymbolInfo
	detail := &CompanyDetail{
		ID:             info.ID,
		Symbol:         info.Symbol,
		Name:           info.Name,
		ISIN:           info.ISIN,
		IssueDate:      info.IssueDate,
		QuantityIssued: info.QuantityIssued,
		Price:          info.LastTradedPrice,
		PrevClose:      info.PreviousClose,
		Change:         info.Change,
		Pct:            info.ChangePercentage,
		High:           info.HiTrade,
		Low:            info.LowTrade,
		WTDHigh:        info.WtdHiPrice,
		WTDLow:         info.WtdLowPrice,
		MTDHigh:        info.MtdHiPrice,
		MTDLow:         info.MtdLowPrice,
		YTDHigh:        info.YtdHiPrice,
		YTDLow:         info.YtdLowPrice,
		P12High:        info.P12HiPrice,
		P12Low:         info.P12LowPrice,
		AllHigh:        info.AllHiPrice,
		AllLow:         info.AllLowPrice,
		TodayVolume:    info.TdyShareVolume,
		TodayTurnover:  info.TdyTurnover,
		TodayTrades:    info.TdyTradeVolume,
		MarketCap:      info.MarketCap,
		MarketCapPct:   info.MarketCapPercentage,
	}
	if raw.ReqSymbolBetaInfo != nil {
		detail.SecurityID = raw.ReqSymbolBetaInfo.SecurityID
		detail.BetaASPI = raw.ReqSymbolBetaInfo.TriASIBetaValue
		detail.BetaSL20 = raw.ReqSymbolBetaInfo.BetaValueSPSL
	}

	// Best-effort enrichment with companyProfile (business summary & directors).
	var prof struct {
		InfoCompanyDirector []struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		} `json:"infoCompanyDirector"`
		InfoCompanyBusinessSummary []struct {
			BusinessSummary string `json:"businessSummary"`
		} `json:"infoCompanyBusinessSummary"`
	}
	if err := c.postForm(ctx, "companyProfile", form, &prof); err == nil {
		if len(prof.InfoCompanyBusinessSummary) > 0 {
			detail.BusinessSummary = strings.TrimSpace(prof.InfoCompanyBusinessSummary[0].BusinessSummary)
		}
		for _, d := range prof.InfoCompanyDirector {
			full := strings.TrimSpace(strings.TrimSpace(d.FirstName) + " " + strings.TrimSpace(d.LastName))
			if full != "" {
				detail.Directors = append(detail.Directors, Director{Name: full})
			}
		}
	}

	return detail, nil
}

// PeriodCode maps UI period names to CSE companyChartDataByStock period integers.
func PeriodCode(period string) string {
	switch strings.ToUpper(period) {
	case "1D":
		return "1"
	case "1W":
		return "2"
	case "1M":
		return "3"
	case "3M":
		return "4"
	case "1Y":
		return "5"
	default:
		return "5"
	}
}

// StockChart fetches intraday ticks (1D) or daily OHLCV bars (1W..1Y) for a stockId.
func (c *Client) StockChart(ctx context.Context, stockID int64, period string) ([]ChartPoint, error) {
	form := url.Values{
		"stockId": {strconv.FormatInt(stockID, 10)},
		"period":  {PeriodCode(period)},
	}
	var raw struct {
		ChartData []struct {
			P *float64 `json:"p"`
			H *float64 `json:"h"`
			L *float64 `json:"l"`
			Q int64    `json:"q"`
			T int64    `json:"t"`
		} `json:"chartData"`
	}
	if err := c.postForm(ctx, "companyChartDataByStock", form, &raw); err != nil {
		return nil, err
	}
	pts := make([]ChartPoint, 0, len(raw.ChartData))
	for _, r := range raw.ChartData {
		if r.P == nil || r.T == 0 {
			continue
		}
		pt := ChartPoint{
			Timestamp: r.T,
			Date:      msToColomboISO(r.T),
			Price:     *r.P,
			Volume:    r.Q,
		}
		if r.H != nil {
			pt.High = *r.H
		}
		if r.L != nil {
			pt.Low = *r.L
		}
		pts = append(pts, pt)
	}
	return pts, nil
}

// ApprovedAnnouncements fetches recent market-wide corporate disclosures.
func (c *Client) ApprovedAnnouncements(ctx context.Context) ([]Announcement, error) {
	var raw struct {
		ApprovedAnnouncements []rawAnnouncement `json:"approvedAnnouncements"`
	}
	if err := c.postForm(ctx, "approvedAnnouncement", nil, &raw); err != nil {
		return nil, err
	}
	return normalizeAnnouncements(raw.ApprovedAnnouncements), nil
}

// CompanyAnnouncements fetches historical corporate announcements for a specific symbol.
func (c *Client) CompanyAnnouncements(ctx context.Context, symbol string) ([]Announcement, error) {
	form := url.Values{"symbol": {symbol}}
	var raw struct {
		ReqCompanyAnnouncement []rawAnnouncement `json:"reqCompanyAnnouncement"`
	}
	if err := c.postForm(ctx, "getAnnouncementByCompany", form, &raw); err != nil {
		return nil, err
	}
	return normalizeAnnouncements(raw.ReqCompanyAnnouncement), nil
}

// AnnouncementByID fetches expanded details for a specific announcementId.
func (c *Client) AnnouncementByID(ctx context.Context, announcementID int64) (*AnnouncementDetail, error) {
	form := url.Values{"announcementId": {strconv.FormatInt(announcementID, 10)}}
	var raw struct {
		ReqBaseAnnouncement *struct {
			ID                 int64           `json:"id"`
			DType              string          `json:"dType"`
			DateOfAnnouncement string          `json:"dateOfAnnouncement"`
			Remarks            string          `json:"remarks"`
			RecordDate         json.RawMessage `json:"recordDate"` // string, or epoch ms on dividend notices
			XD                 string          `json:"xd"`
			PaymentDate        string          `json:"paymentDate"`
			Payment            string          `json:"payment"`
			AGMDate            string          `json:"agmDate"`
			AGM                string          `json:"agm"`
		} `json:"reqBaseAnnouncement"`
	}
	if err := c.postForm(ctx, "getAnnouncementById", form, &raw); err != nil {
		return nil, err
	}
	if raw.ReqBaseAnnouncement == nil {
		return nil, fmt.Errorf("announcement %d not found", announcementID)
	}
	a := raw.ReqBaseAnnouncement
	// Dividend notices carry "payment" and "agm"; other types use the long names.
	if a.PaymentDate == "" {
		a.PaymentDate = a.Payment
	}
	if a.AGMDate == "" {
		a.AGMDate = a.AGM
	}
	return &AnnouncementDetail{
		ID:      a.ID,
		Type:    a.DType,
		Date:    a.DateOfAnnouncement,
		Remarks: a.Remarks,
		Record:  rawDateToISO(a.RecordDate),
		XDDate:  a.XD,
		PayDate: a.PaymentDate,
		AGMDate: a.AGMDate,
	}, nil
}

// FinancialAnnouncements fetches recent market-wide financial report filings.
func (c *Client) FinancialAnnouncements(ctx context.Context) ([]FinancialReport, error) {
	var raw struct {
		Items []struct {
			ID             int64  `json:"id"`
			Path           string `json:"path"`
			UploadedDate   string `json:"uploadedDate"`
			AuthorizedDate string `json:"authorizedDate"`
			FileText       string `json:"fileText"`
			Name           string `json:"name"`
			Symbol         string `json:"symbol"`
		} `json:"reqFinancialAnnouncemnets"`
	}
	if err := c.postForm(ctx, "getFinancialAnnouncement", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]FinancialReport, 0, len(raw.Items))
	for _, r := range raw.Items {
		if r.Path == "" {
			continue
		}
		dateStr := r.AuthorizedDate
		if dateStr == "" {
			dateStr = r.UploadedDate
		}
		out = append(out, FinancialReport{
			ID:           r.ID,
			Type:         "filing",
			Title:        r.FileText,
			Company:      r.Name,
			Symbol:       r.Symbol,
			UploadedDate: dateStr,
			DateISO:      parseCSEDateToISO(dateStr),
			PDFURL:       cdnBaseURL + strings.TrimPrefix(r.Path, "/"),
		})
	}
	return out, nil
}

// CompanyFinancials fetches a company's annual and quarterly PDF reports via POST /api/financials.
func (c *Client) CompanyFinancials(ctx context.Context, symbol string) ([]FinancialReport, error) {
	form := url.Values{"symbol": {symbol}}
	var raw struct {
		InfoAnnualData    []rawFinancialPDF `json:"infoAnnualData"`
		InfoQuarterlyData []rawFinancialPDF `json:"infoQuarterlyData"`
	}
	if err := c.postForm(ctx, "financials", form, &raw); err != nil {
		return nil, err
	}
	out := make([]FinancialReport, 0, len(raw.InfoAnnualData)+len(raw.InfoQuarterlyData))
	for _, q := range raw.InfoQuarterlyData {
		if q.Path == "" {
			continue
		}
		out = append(out, FinancialReport{
			ID:           q.ID,
			Type:         "quarterly",
			Title:        q.FileText,
			Symbol:       symbol,
			UploadedDate: msToColomboISO(q.UploadedDate),
			DateISO:      msToColomboISO(q.UploadedDate),
			PDFURL:       cdnBaseURL + strings.TrimPrefix(q.Path, "/"),
		})
	}
	for _, a := range raw.InfoAnnualData {
		if a.Path == "" {
			continue
		}
		out = append(out, FinancialReport{
			ID:           a.ID,
			Type:         "annual",
			Title:        a.FileText,
			Symbol:       symbol,
			UploadedDate: msToColomboISO(a.UploadedDate),
			DateISO:      msToColomboISO(a.UploadedDate),
			PDFURL:       cdnBaseURL + strings.TrimPrefix(a.Path, "/"),
		})
	}
	return out, nil
}

type rawFinancialPDF struct {
	ID           int64  `json:"id"`
	Path         string `json:"path"`
	UploadedDate int64  `json:"uploadedDate"`
	FileText     string `json:"fileText"`
}

type rawAnnouncement struct {
	ID                   int64  `json:"id"`
	CreatedDate          int64  `json:"createdDate"`
	DateOfAnnouncement   string `json:"dateOfAnnouncement"`
	AnnouncementID       int64  `json:"announcementId"`
	AnnouncementCategory string `json:"announcementCategory"`
	Company              string `json:"company"`
	Symbol               string `json:"symbol"`
	Remarks              string `json:"remarks"`
}

func normalizeAnnouncements(items []rawAnnouncement) []Announcement {
	out := make([]Announcement, 0, len(items))
	for _, a := range items {
		iso := parseCSEDateToISO(a.DateOfAnnouncement)
		if iso == "" && a.CreatedDate > 0 {
			iso = msToColomboISO(a.CreatedDate)
		}
		out = append(out, Announcement{
			ID:             a.ID,
			AnnouncementID: a.AnnouncementID,
			Date:           a.DateOfAnnouncement,
			DateISO:        iso,
			Timestamp:      a.CreatedDate,
			Category:       strings.TrimSpace(a.AnnouncementCategory),
			Company:        strings.TrimSpace(a.Company),
			Symbol:         strings.TrimSpace(a.Symbol),
			Remarks:        strings.TrimSpace(a.Remarks),
		})
	}
	return out
}

func msToColomboISO(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(colomboLoc).Format("2006-01-02")
}

func parseCSEDateToISO(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	layouts := []string{
		"02 Jan 2006",
		"2 Jan 2006",
		"02 Jan 2006 03:04:05 PM",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// rawDateToISO renders a CSE date field that may be a string or epoch
// milliseconds.
func rawDateToISO(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var ms int64
	if err := json.Unmarshal(raw, &ms); err == nil {
		return msToColomboISO(ms)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if iso := parseCSEDateToISO(s); iso != "" {
			return iso
		}
		return strings.TrimSpace(s)
	}
	return ""
}
