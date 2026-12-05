package econcal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Default source locations.
const (
	CBSLBase       = "https://www.cbsl.gov.lk"
	CBSLARCPath    = "/en/advance-release-calendar-%d"
	CBSLMPPath     = "/en/monetary-policy-%d"
	DCSCalendarURL = "https://www.statistics.gov.lk/qlink/ADRCalender"
	PDMOBase       = "https://www.treasury.gov.lk"
	PDMOPagePath   = "/web/t-bills-and-t-bonds-primary-auction-calender"
)

const userAgent = "Mozilla/5.0 (compatible; CSEMonitor/1.0)"

// Fetcher downloads the published schedules.
type Fetcher struct {
	HTTP     *http.Client
	CBSLBase string
	DCSURL   string
	PDMOBase string
	// PDFText extracts text from a PDF (pdftotext -layout by default).
	PDFText func(ctx context.Context, data []byte) (string, error)
}

// NewFetcher returns a fetcher for the public sites.
func NewFetcher() *Fetcher {
	return &Fetcher{
		HTTP:     &http.Client{Timeout: 45 * time.Second},
		CBSLBase: CBSLBase, DCSURL: DCSCalendarURL, PDMOBase: PDMOBase,
		PDFText: PDFToText,
	}
}

// PDFToText runs pdftotext -layout over the first five pages.
func PDFToText(ctx context.Context, data []byte) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found on PATH (install poppler / poppler-utils)")
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-f", "1", "-l", "5", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

func (f *Fetcher) get(ctx context.Context, u string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/pdf;q=0.9,*/*;q=0.8")
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotPublished
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", u, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, max))
}

// ErrNotPublished marks a schedule page that does not exist (yet).
var ErrNotPublished = errors.New("schedule not published")

// SourceResult is one source's fetch outcome.
type SourceResult struct {
	Source    string    `json:"source"`
	URLs      []string  `json:"urls"`
	Events    []Event   `json:"-"`
	Slots     []MPCSlot `json:"-"`
	Rules     *DCSRules `json:"-"`
	Count     int       `json:"count"`
	Err       string    `json:"error,omitempty"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// OK reports whether the source can replace its stored events.
func (r SourceResult) OK() bool { return r.Err == "" }

// FetchCBSL reads the advance release calendars and monetary policy pages of
// the given years (a year that is not published yet is skipped).
func (f *Fetcher) FetchCBSL(ctx context.Context, years []int) (arc, mp SourceResult) {
	arc = SourceResult{Source: SourceCBSLARC, FetchedAt: time.Now()}
	mp = SourceResult{Source: SourceCBSLMP, FetchedAt: time.Now()}
	var arcErrs, mpErrs []string
	for _, y := range years {
		u := f.CBSLBase + fmt.Sprintf(CBSLARCPath, y)
		if raw, err := f.get(ctx, u, 8<<20); err == nil {
			ev, perr := ParseCBSLAdvanceCalendar(string(raw), u)
			if perr != nil {
				arcErrs = append(arcErrs, perr.Error())
			} else {
				arc.Events = append(arc.Events, ev...)
				arc.URLs = append(arc.URLs, u)
			}
		} else if !errors.Is(err, ErrNotPublished) {
			arcErrs = append(arcErrs, err.Error())
		}
		u = f.CBSLBase + fmt.Sprintf(CBSLMPPath, y)
		if raw, err := f.get(ctx, u, 8<<20); err == nil {
			ev, slots, perr := ParseCBSLMonetaryPolicy(string(raw), u)
			if perr != nil {
				mpErrs = append(mpErrs, perr.Error())
			} else {
				mp.Events = append(mp.Events, ev...)
				mp.Slots = append(mp.Slots, slots...)
				mp.URLs = append(mp.URLs, u)
			}
		} else if !errors.Is(err, ErrNotPublished) {
			mpErrs = append(mpErrs, err.Error())
		}
	}
	if len(arc.URLs) == 0 && len(arcErrs) == 0 {
		arcErrs = append(arcErrs, "no advance release calendar published for "+fmt.Sprint(years))
	}
	if len(mp.URLs) == 0 && len(mpErrs) == 0 {
		mpErrs = append(mpErrs, "no monetary policy page published for "+fmt.Sprint(years))
	}
	// A partial success still replaces the source: the years that failed keep
	// nothing rather than stale dates only when every year failed.
	if len(arc.URLs) == 0 {
		arc.Err = strings.Join(arcErrs, "; ")
	}
	if len(mp.URLs) == 0 {
		mp.Err = strings.Join(mpErrs, "; ")
	}
	arc.Count, mp.Count = len(arc.Events), len(mp.Events)
	return arc, mp
}

// FetchDCS reads the DCS Advance Release Calendar.
func (f *Fetcher) FetchDCS(ctx context.Context) SourceResult {
	r := SourceResult{Source: SourceDCS, URLs: []string{f.DCSURL}, FetchedAt: time.Now()}
	raw, err := f.get(ctx, f.DCSURL, 8<<20)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	ev, rules, err := ParseDCSCalendar(string(raw), f.DCSURL)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	r.Events, r.Rules, r.Count = ev, &rules, len(ev)
	return r
}

// FetchPDMO reads the newest tentative issuance calendar PDF.
func (f *Fetcher) FetchPDMO(ctx context.Context) SourceResult {
	pageURL := f.PDMOBase + PDMOPagePath
	r := SourceResult{Source: SourcePDMO, URLs: []string{pageURL}, FetchedAt: time.Now()}
	raw, err := f.get(ctx, pageURL, 4<<20)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	links := ParsePDMOPage(string(raw), f.PDMOBase)
	if len(links) == 0 {
		r.Err = "pdmo: no issuance calendar linked from " + pageURL
		return r
	}
	link := links[0]
	r.URLs = append(r.URLs, link.URL)
	data, err := f.get(ctx, link.URL, 10<<20)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	if f.PDFText == nil {
		r.Err = "pdmo: no PDF text extractor"
		return r
	}
	txt, err := f.PDFText(ctx, data)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	ev, err := ParsePDMOCalendar(txt, link.URL)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	r.Events, r.Count = ev, len(ev)
	return r
}
