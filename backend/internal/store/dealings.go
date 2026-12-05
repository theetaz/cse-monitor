package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// DirectorDealingView is one dealing line as served to the UI.
type DirectorDealingView struct {
	db.DirectorDealingRow
	ShortSymbol   string `json:"shortSymbol,omitempty"`
	TradeDate     string `json:"tradeDate,omitempty"`
	AnnouncedDate string `json:"announcedDate,omitempty"`
}

// DealingQuery filters the dealings feed.
type DealingQuery struct {
	Symbol string
	Side   string // buy | sell | other | ""
	Days   int    // look-back on the announcement date; 0 = all
	Limit  int
}

// DirectorDealings lists stored dealing lines, newest first.
func (s *MarketStore) DirectorDealings(ctx context.Context, q DealingQuery) ([]DirectorDealingView, error) {
	if s.repo == nil {
		return []DirectorDealingView{}, nil
	}
	f := db.DealingFilter{Symbol: q.Symbol, Side: q.Side, Limit: q.Limit}
	if q.Days > 0 {
		f.Since = time.Now().AddDate(0, 0, -q.Days)
	}
	rows, err := s.repo.ListDirectorDealings(ctx, f)
	if err != nil {
		return nil, err
	}
	out := make([]DirectorDealingView, 0, len(rows))
	for _, r := range rows {
		v := DirectorDealingView{DirectorDealingRow: r}
		if r.Symbol != "" {
			v.ShortSymbol = strings.Split(r.Symbol, ".")[0]
		} else {
			v.ShortSymbol = r.CompanyCode
		}
		if r.TradeDate != nil {
			v.TradeDate = r.TradeDate.Format("2006-01-02")
		}
		if r.AnnouncedDate != nil {
			v.AnnouncedDate = r.AnnouncedDate.Format("2006-01-02")
		}
		out = append(out, v)
	}
	return out, nil
}

// DealingCompanySummary nets director dealings of one company over the feed window.
type DealingCompanySummary struct {
	Symbol      string  `json:"symbol"`
	ShortSymbol string  `json:"shortSymbol"`
	Company     string  `json:"company"`
	BuyLKR      float64 `json:"buyLkr"`
	SellLKR     float64 `json:"sellLkr"`
	NetLKR      float64 `json:"netLkr"`
	Buys        int     `json:"buys"`
	Sells       int     `json:"sells"`
	Directors   int     `json:"directors"`
	LastDate    string  `json:"lastDate"`
}

// DealingsSummary totals a list of dealing lines (open-market buys and sells only).
type DealingsSummary struct {
	BuyLKR    float64                 `json:"buyLkr"`
	SellLKR   float64                 `json:"sellLkr"`
	Buys      int                     `json:"buys"`
	Sells     int                     `json:"sells"`
	Others    int                     `json:"others"`
	Notices   int                     `json:"notices"`
	Companies []DealingCompanySummary `json:"companies"` // by absolute net value
}

// SummariseDealings nets dealing lines per company.
func SummariseDealings(rows []DirectorDealingView) DealingsSummary {
	var sum DealingsSummary
	notices := map[int64]bool{}
	type acc struct {
		DealingCompanySummary
		dirs map[string]bool
	}
	by := map[string]*acc{}
	for _, r := range rows {
		notices[r.AnnouncementID] = true
		key := r.Symbol
		if key == "" {
			key = r.CompanyCode
		}
		a := by[key]
		if a == nil {
			a = &acc{DealingCompanySummary: DealingCompanySummary{Symbol: r.Symbol, ShortSymbol: r.ShortSymbol, Company: r.Company}, dirs: map[string]bool{}}
			by[key] = a
		}
		a.dirs[strings.ToLower(r.Director)] = true
		d := r.AnnouncedDate
		if d == "" {
			d = r.TradeDate
		}
		if d > a.LastDate {
			a.LastDate = d
		}
		switch r.Side {
		case cse.DealingBuy:
			sum.Buys++
			sum.BuyLKR += r.ValueLKR
			a.Buys++
			a.BuyLKR += r.ValueLKR
		case cse.DealingSell:
			sum.Sells++
			sum.SellLKR += r.ValueLKR
			a.Sells++
			a.SellLKR += r.ValueLKR
		default:
			sum.Others++
		}
	}
	sum.Notices = len(notices)
	for _, a := range by {
		a.NetLKR = math.Round(a.BuyLKR - a.SellLKR)
		a.BuyLKR, a.SellLKR = math.Round(a.BuyLKR), math.Round(a.SellLKR)
		a.Directors = len(a.dirs)
		sum.Companies = append(sum.Companies, a.DealingCompanySummary)
	}
	sort.Slice(sum.Companies, func(i, j int) bool {
		ai, aj := math.Abs(sum.Companies[i].NetLKR), math.Abs(sum.Companies[j].NetLKR)
		if ai != aj {
			return ai > aj
		}
		return sum.Companies[i].Symbol < sum.Companies[j].Symbol
	})
	sum.BuyLKR, sum.SellLKR = math.Round(sum.BuyLKR), math.Round(sum.SellLKR)
	if sum.Companies == nil {
		sum.Companies = []DealingCompanySummary{}
	}
	return sum
}

// DealingNotice identifies one director dealing announcement to read.
type DealingNotice struct {
	AnnouncementID int64
	Company        string
	DateISO        string
}

// DealingSyncReport summarises a dealings sync.
type DealingSyncReport struct {
	Notices  int      `json:"notices"` // director dealing notices considered
	Skipped  int      `json:"skipped"` // already stored
	Fetched  int      `json:"fetched"` // read from CSE
	Lines    int      `json:"lines"`   // transaction lines stored
	Failed   int      `json:"failed"`
	Requests int      `json:"requests"` // upstream requests made
	Errors   []string `json:"errors,omitempty"`
	Duration string   `json:"duration"`
}

// maxDealingAttempts caps retries of a notice that keeps failing.
const maxDealingAttempts = 3

// dealingClient returns the CSE client that goes through the shared limiter.
func (s *MarketStore) dealingClient() *cse.Client {
	return s.cseClient.WithLimiter(cse.SharedLimiter())
}

// SyncDirectorDealings reads director dealing notices that are not stored yet. With no notices
// given it takes them from the market-wide announcement wire already polled by the store, so the
// scheduled job makes one request per new notice and nothing else.
func (s *MarketStore) SyncDirectorDealings(ctx context.Context, notices []DealingNotice) DealingSyncReport {
	start := time.Now()
	rep := DealingSyncReport{}
	if s.repo == nil || s.cseClient == nil {
		rep.Errors = append(rep.Errors, "database or CSE client not configured")
		return rep
	}
	if notices == nil {
		notices = s.wireDealingNotices()
	}
	client := s.dealingClient()
	for _, n := range notices {
		if ctx.Err() != nil {
			break
		}
		rep.Notices++
		status, attempts, err := s.repo.DirectorDealingNoticeState(ctx, n.AnnouncementID)
		if err != nil {
			rep.Failed++
			rep.errorf("%d: state: %v", n.AnnouncementID, err)
			continue
		}
		if status == "ok" || status == "empty" || (status == "failed" && attempts >= maxDealingAttempts) {
			rep.Skipped++
			continue
		}
		var d *cse.DirectorDealing
		rep.Requests++
		err = cse.Backoff(ctx, 3, 2*time.Second, 20*time.Second, func(ctx context.Context) error {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			var ferr error
			d, ferr = client.FetchDirectorDealing(cctx, n.AnnouncementID)
			if errors.Is(ferr, cse.ErrNotFound) {
				return nil // not retried; handled below
			}
			return ferr
		})
		announced := parseISODate(n.DateISO)
		if err != nil || d == nil {
			rep.Failed++
			reason := "not a structured director dealing notice"
			if err != nil {
				reason = err.Error()
			}
			rep.errorf("%d %s: %s", n.AnnouncementID, n.Company, reason)
			_ = s.repo.MarkDirectorDealingFailed(ctx, n.AnnouncementID, n.Company, announced, reason)
			continue
		}
		rep.Fetched++
		lines := s.dealingRows(d, n)
		if announced == nil {
			announced = parseISODate(d.AnnouncedISO)
		}
		if err := s.repo.SaveDirectorDealing(ctx, n.AnnouncementID, firstNonEmpty(d.Company, n.Company), announced, lines); err != nil {
			rep.Failed++
			rep.errorf("%d: save: %v", n.AnnouncementID, err)
			continue
		}
		rep.Lines += len(lines)
	}
	rep.Duration = time.Since(start).Round(time.Second).String()
	return rep
}

func (r *DealingSyncReport) errorf(format string, a ...any) {
	if len(r.Errors) < 40 {
		r.Errors = append(r.Errors, fmt.Sprintf(format, a...))
	}
}

// wireDealingNotices lists the director dealing notices on the polled announcement wire.
func (s *MarketStore) wireDealingNotices() []DealingNotice {
	s.mu.RLock()
	annc := append([]cse.Announcement(nil), s.announcements...)
	s.mu.RUnlock()
	var out []DealingNotice
	for _, a := range annc {
		if !cse.IsDirectorDealing(a.Category) || a.AnnouncementID <= 0 {
			continue
		}
		out = append(out, DealingNotice{AnnouncementID: a.AnnouncementID, Company: a.Company, DateISO: a.DateISO})
	}
	return out
}

// CompanyDealingNotices lists every structured ("new" store) director dealing notice of a company.
// Legacy pre-2019 notices are free text and are skipped.
func (s *MarketStore) CompanyDealingNotices(ctx context.Context, symbol string) ([]DealingNotice, error) {
	refs, err := s.dealingClient().FetchCompanyAnnouncementRefs(ctx, symbol)
	if err != nil {
		return nil, err
	}
	var out []DealingNotice
	for _, r := range refs {
		if r.Legacy || !cse.IsDirectorDealing(r.Category) {
			continue
		}
		out = append(out, DealingNotice{AnnouncementID: r.AnnouncementID, Company: r.Company, DateISO: r.DateISO})
	}
	return out, nil
}

// dealingRows converts a notice into stored lines, resolving the listed symbol.
func (s *MarketStore) dealingRows(d *cse.DirectorDealing, n DealingNotice) []db.DirectorDealingRow {
	sym := s.resolveDealingSymbol(d.Symbol, firstNonEmpty(d.Company, n.Company))
	announced := parseISODate(firstNonEmpty(n.DateISO, d.AnnouncedISO))
	out := make([]db.DirectorDealingRow, 0, len(d.Transactions))
	for i, t := range d.Transactions {
		line := t.LineID
		if line == 0 {
			line = int64(i + 1)
		}
		out = append(out, db.DirectorDealingRow{
			AnnouncementID: d.AnnouncementID, LineID: line, Symbol: sym, CompanyCode: d.Symbol,
			Company: firstNonEmpty(d.Company, n.Company), Director: d.Director, Nature: d.Nature, Account: d.Account,
			RelatedParty: d.RelatedParty, TransType: t.TransType, Side: t.Side, TradeDate: parseISODate(t.DateISO),
			Quantity: t.Quantity, Price: t.Price, ValueLKR: math.Round(t.Quantity * t.Price), AnnouncedDate: announced,
			DocumentURL: d.DocumentURL,
		})
	}
	return out
}

func (s *MarketStore) resolveDealingSymbol(code, company string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if s.ref != nil {
		if code != "" {
			if sec, ok := s.ref.Security(code); ok {
				return sec.Symbol
			}
		}
		if company != "" {
			if res, ok := s.ref.Resolve(company); ok && len(res.Symbols) > 0 {
				return res.Symbols[0]
			}
		}
	}
	if code == "" {
		return ""
	}
	if q, ok := s.FindStock(code + ".N0000"); ok {
		return q.Symbol
	}
	return ""
}

func parseISODate(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
