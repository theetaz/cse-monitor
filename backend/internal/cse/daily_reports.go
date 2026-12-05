package cse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// DailyReport is one "Daily Market Movements" report listed by cseDailyNew.
// CSE keeps only the latest few reports in the list and has no archive, so a
// report not collected while it is listed is lost.
type DailyReport struct {
	ID         int64     `json:"id"`
	FileText   string    `json:"fileText"`   // "04_12_2026 Report"
	ReportDate string    `json:"reportDate"` // trade date, YYYY-MM-DD (from FileText)
	Path       string    `json:"path"`       // upload_report_file/<file>.pdf
	URL        string    `json:"url"`        // https://cdn.cse.lk/cmt/upload_report_file/<file>.pdf
	UploadedAt time.Time `json:"uploadedAt"`
	ReportType int       `json:"reportType"`
}

// dailyReportType is the report_type of the "Daily Market Movements" report.
const dailyReportType = 9

// DefaultReportMaxBytes caps a daily report download (the PDFs are about 25 MB).
const DefaultReportMaxBytes = 80 << 20

type rawDailyReport struct {
	ID           int64  `json:"id"`
	UploadedDate int64  `json:"uploaded_date"`
	Path         string `json:"path"`
	FileText     string `json:"file_text"`
	ReportType   int    `json:"report_type"`
	Deleted      int    `json:"deleted"`
	ManualDate   int64  `json:"manual_date"`
}

var dailyReportDateRe = regexp.MustCompile(`^(\d{1,2})_(\d{1,2})_(\d{4})\b`)

// reportCDNBase is where report files live; the /cmt/ prefix is required.
func (c *Client) reportCDNBase() string {
	if c.cdnURL != "" {
		return c.cdnURL
	}
	return cdnBaseURL + "cmt/"
}

// DailyReports lists the daily market reports CSE currently offers (one POST
// to cseDailyNew), newest first. Entries without a parseable date are dropped.
func (c *Client) DailyReports(ctx context.Context) ([]DailyReport, error) {
	var raw json.RawMessage
	if err := c.postForm(ctx, "cseDailyNew", nil, &raw); err != nil {
		return nil, err
	}
	return ParseDailyReports(raw, c.reportCDNBase())
}

// ParseDailyReports decodes a cseDailyNew payload. cdnBase is the report file
// base URL ending in "/" (https://cdn.cse.lk/cmt/ in production).
func ParseDailyReports(raw []byte, cdnBase string) ([]DailyReport, error) {
	var env struct {
		Latest *rawDailyReport  `json:"reqCseDailyLatestNew"`
		List   []rawDailyReport `json:"reqCseDailyNew"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("decode cseDailyNew: %w", err)
	}
	items := env.List
	if env.Latest != nil {
		items = append([]rawDailyReport{*env.Latest}, items...)
	}
	seen := map[string]bool{}
	var out []DailyReport
	for _, r := range items {
		path := strings.TrimPrefix(strings.TrimSpace(r.Path), "/")
		if path == "" || r.Deleted != 0 || seen[path] {
			continue
		}
		if r.ReportType != 0 && r.ReportType != dailyReportType {
			continue
		}
		m := dailyReportDateRe.FindStringSubmatch(strings.TrimSpace(r.FileText))
		if m == nil {
			continue
		}
		d, err := time.Parse("2_1_2006", m[1]+"_"+m[2]+"_"+m[3])
		if err != nil {
			continue
		}
		seen[path] = true
		rep := DailyReport{ID: r.ID, FileText: strings.TrimSpace(r.FileText), ReportDate: d.Format("2006-01-02"),
			Path: path, URL: cdnBase + path, ReportType: r.ReportType}
		if r.UploadedDate > 0 {
			rep.UploadedAt = time.UnixMilli(r.UploadedDate).UTC()
		}
		out = append(out, rep)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ReportDate > out[j].ReportDate })
	return out, nil
}

// ErrReportTooLarge is returned when a report exceeds the download cap.
var ErrReportTooLarge = errors.New("report exceeds the download size cap")

// DownloadReport fetches a report PDF from the CSE CDN through the client's
// transport (and so its rate limiter), reading at most maxBytes.
func (c *Client) DownloadReport(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	if !strings.HasPrefix(url, c.reportCDNBase()) {
		return nil, fmt.Errorf("download report: %q is not a CSE report URL", url)
	}
	if maxBytes <= 0 {
		maxBytes = DefaultReportMaxBytes
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	// The API client's 15 s timeout is too short for a 25 MB file; keep the
	// limited transport and rely on ctx plus a longer overall timeout.
	hc := *c.httpClient
	hc.Timeout = 5 * time.Minute
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download report: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return nil, fmt.Errorf("download report: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("%w (%d bytes)", ErrReportTooLarge, resp.ContentLength)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download report: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return nil, ErrReportTooLarge
	}
	if !strings.HasPrefix(string(body[:min(len(body), 8)]), "%PDF") {
		return nil, fmt.Errorf("download report: response is not a PDF")
	}
	return body, nil
}
