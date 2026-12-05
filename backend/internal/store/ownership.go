package store

import (
	"context"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// ownershipReloadEvery bounds how stale the in-memory ownership index may get when the filings
// sync or the ownership backfill (a separate process) writes new tables.
const ownershipReloadEvery = 15 * time.Minute

// publicHoldingMaxAge is how old a public-holding disclosure may be and still define the float.
const publicHoldingMaxAge = 400 * 24 * time.Hour

// ForeignSourceNote explains the top-20 fallback for foreign holding.
const ForeignSourceNote = "No recent CSE daily report covers this security, so foreign holding falls back to the top-20 shareholder table: the sum of holders whose names look foreign. It is a lower bound and only as fresh as the latest quarterly filing. CSE's companyInfoSummery foreignHoldings and foreignPercentage fields were null for every symbol checked (JKH, COMB, HNB on 2026-12-05)."

// ownershipHub caches every stored Top-20 table and public-holding disclosure.
type ownershipHub struct {
	mu       sync.RWMutex
	loadedAt time.Time
	snaps    map[string][]holders.Snapshot // symbol -> tables, newest first
	status   map[string]map[string]string  // symbol -> asOf -> table status
	public   map[string][]db.PublicHoldingRow
	lines    map[string]*CapitalLine // symbol -> capital line
	// Daily foreign holding from CSE's Daily Market Movements report.
	foreign      map[string]foreign.Summary // symbol -> latest figure and flows
	foreignDates []string                   // report dates with stored holdings, newest first
	index        []holderIndexEntry         // one entry per holder key, for search
	loading      atomic.Bool
}

// CapitalLine is the P5 capital line of one company: float proxy and foreign holding.
type CapitalLine struct {
	Symbol          string   `json:"symbol"`
	Top20AsOf       string   `json:"top20AsOf,omitempty"`
	Top20Status     string   `json:"top20Status,omitempty"`
	MarketCapLKR    float64  `json:"marketCapLkr,omitempty"`
	FloatPct        *float64 `json:"floatPct"`
	FloatSource     string   `json:"floatSource,omitempty"` // filing | top20_estimate
	FloatAsOf       string   `json:"floatAsOf,omitempty"`
	FloatRule       string   `json:"floatRule,omitempty"`
	FloatValueLKR   *float64 `json:"floatValueLkr"`
	FloatExcluded   []string `json:"floatExcluded,omitempty"` // holders treated as non-public (estimate only)
	PublicHolders   *int     `json:"publicHolders,omitempty"`
	PublicLine      string   `json:"publicLine,omitempty"`
	PublicSourcePDF string   `json:"publicSourcePdf,omitempty"`
	ForeignPct      *float64 `json:"foreignPct"`
	ForeignValueLKR *float64 `json:"foreignValueLkr"`
	ForeignAsOf     string   `json:"foreignAsOf,omitempty"`
	ForeignRule     string   `json:"foreignRule"`
	ForeignHolders  []string `json:"foreignHolders,omitempty"`
	ForeignNote     string   `json:"foreignNote"`
	// ForeignSource is "cse_daily" (CSE daily report: foreign shares over
	// listed shares) or "top20_estimate" (lower bound from the top-20 table).
	ForeignSource       string        `json:"foreignSource,omitempty"`
	ForeignShares       *int64        `json:"foreignShares,omitempty"`
	ForeignListedShares int64         `json:"foreignListedShares,omitempty"`
	ForeignQuality      string        `json:"foreignQuality,omitempty"`
	ForeignNet1D        *foreign.Flow `json:"foreignNet1d,omitempty"`
	ForeignNet5D        *foreign.Flow `json:"foreignNet5d,omitempty"`
	ForeignNet20D       *foreign.Flow `json:"foreignNet20d,omitempty"`
	// Top20ForeignPct keeps the top-20 estimate beside a daily figure.
	Top20ForeignPct  *float64 `json:"top20ForeignPct,omitempty"`
	Top20ForeignAsOf string   `json:"top20ForeignAsOf,omitempty"`
	Reason           string   `json:"reason,omitempty"` // why values are null
}

// holderIndexEntry is one resolved holder across the market.
type holderIndexEntry struct {
	Key       string
	Display   string
	Type      string
	Category  string
	Foreign   bool
	Rule      string
	Names     map[string]bool // printed spellings
	Positions []holderPosition
}

type holderPosition struct {
	Symbol string
	AsOf   string
	Rank   int
	Shares int64
	Pct    float64
	Latest bool // the company's newest table
	Status string
	Source string
}

func toHolderSnapshot(rows []db.ShareholderSnapshotRow) holders.Snapshot {
	s := holders.Snapshot{}
	for _, r := range rows {
		s.AsOf = r.AsOfDate.Format("2006-01-02")
		if s.SourcePDF == "" {
			s.SourcePDF = r.SourcePDFURL
		}
		s.Rows = append(s.Rows, holders.SnapshotRow{Rank: r.Rank, Name: r.HolderName, Key: r.HolderKey,
			Display: r.HolderDisplay, Type: r.HolderType, Shares: r.Shares, Pct: r.PctHolding, Status: r.Status})
	}
	return s
}

// derivedLine reports rights and warrant lines. Their filings repeat the ordinary top-20 table,
// so indexing them would count the same stake once per line.
func derivedLine(sym string) bool {
	switch cse.ParseShareClass(sym).Code {
	case "R", "W":
		return true
	}
	return false
}

// groupSnapshots splits rows (ordered by symbol, date desc, rank) into per-symbol tables. Rights
// and warrant lines are skipped (see derivedLine).
func groupSnapshots(rows []db.ShareholderSnapshotRow) (map[string][]holders.Snapshot, map[string]map[string]string) {
	out := map[string][]holders.Snapshot{}
	status := map[string]map[string]string{}
	i := 0
	for i < len(rows) {
		j := i
		for j < len(rows) && rows[j].Symbol == rows[i].Symbol && rows[j].AsOfDate.Equal(rows[i].AsOfDate) {
			j++
		}
		sym := strings.ToUpper(rows[i].Symbol)
		if derivedLine(sym) {
			i = j
			continue
		}
		snap := toHolderSnapshot(rows[i:j])
		out[sym] = append(out[sym], snap)
		if status[sym] == nil {
			status[sym] = map[string]string{}
		}
		st := "ok"
		for _, r := range rows[i:j] {
			if r.Status != "ok" {
				st = r.Status
			}
		}
		status[sym][snap.AsOf] = st
		i = j
	}
	for sym := range out {
		sort.SliceStable(out[sym], func(a, b int) bool { return out[sym][a].AsOf > out[sym][b].AsOf })
	}
	return out, status
}

// currentSnapshot picks the table that defines current ownership: the newest verified table, or
// the newest table when none is verified (the rule SaveShareholderSnapshot uses).
func currentSnapshot(snaps []holders.Snapshot, status map[string]string) (holders.Snapshot, string, bool) {
	for _, s := range snaps {
		if status[s.AsOf] == "ok" {
			return s, "ok", true
		}
	}
	if len(snaps) > 0 {
		return snaps[0], status[snaps[0].AsOf], true
	}
	return holders.Snapshot{}, "", false
}

// RefreshOwnership reloads the ownership index from PostgreSQL.
func (s *MarketStore) RefreshOwnership(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}
	rows, err := s.repo.ListAllShareholderSnapshots(ctx)
	if err != nil {
		return err
	}
	pub, err := s.repo.ListPublicHoldings(ctx, "")
	if err != nil {
		return err
	}
	snaps, status := groupSnapshots(rows)
	public := map[string][]db.PublicHoldingRow{}
	for _, p := range pub {
		sym := strings.ToUpper(p.Symbol)
		public[sym] = append(public[sym], p)
	}
	shares := s.sharesInIssue()
	stocks := s.rawStocks()
	now := time.Now()

	lines := map[string]*CapitalLine{}
	for sym, ss := range snaps {
		lines[sym] = buildCapitalLine(sym, ss, status[sym], public[sym], int64(issuedShares(shares, stocks, sym)), now)
	}
	// Companies with a public-holding disclosure but no stored top-20 table.
	for sym, ps := range public {
		if lines[sym] == nil {
			lines[sym] = buildCapitalLine(sym, nil, nil, ps, int64(issuedShares(shares, stocks, sym)), now)
		}
	}
	index := buildHolderIndex(snaps, status)
	daily, dates, err := s.loadForeignDaily(ctx, now)
	if err != nil {
		log.Printf("ownership: daily foreign holding: %v", err)
	}
	applyDailyForeign(lines, daily, now)

	s.own.mu.Lock()
	s.own.snaps, s.own.status, s.own.public, s.own.lines, s.own.index = snaps, status, public, lines, index
	s.own.foreign, s.own.foreignDates = daily, dates
	s.own.loadedAt = time.Now()
	s.own.mu.Unlock()
	return nil
}

// ensureOwnership loads the index in the background when it is missing or stale. It never blocks.
func (s *MarketStore) ensureOwnership() {
	if s.repo == nil {
		return
	}
	s.own.mu.RLock()
	fresh := !s.own.loadedAt.IsZero() && time.Since(s.own.loadedAt) < ownershipReloadEvery
	s.own.mu.RUnlock()
	if fresh || !s.own.loading.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.own.loading.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := s.RefreshOwnership(ctx); err != nil {
			log.Printf("ownership: reload: %v", err)
		}
	}()
}

// ownershipLoaded blocks until the index has been loaded once (for request handlers).
func (s *MarketStore) ownershipLoaded(ctx context.Context) error {
	s.own.mu.RLock()
	loaded := !s.own.loadedAt.IsZero()
	s.own.mu.RUnlock()
	if loaded {
		s.ensureOwnership()
		return nil
	}
	return s.RefreshOwnership(ctx)
}

func buildCapitalLine(sym string, snaps []holders.Snapshot, status map[string]string, public []db.PublicHoldingRow, sharesInIssue int64, now time.Time) *CapitalLine {
	cl := &CapitalLine{Symbol: sym, ForeignRule: holders.ForeignRule, ForeignNote: ForeignSourceNote}
	cur, st, ok := currentSnapshot(snaps, status)
	if ok {
		cl.Top20AsOf, cl.Top20Status = cur.AsOf, st
	}
	// Float: the filing's public holding when recent, else the top-20 estimate.
	if len(public) > 0 && now.Sub(public[0].AsOfDate) <= publicHoldingMaxAge {
		p := public[0]
		v := round2(p.PublicPct)
		cl.FloatPct, cl.FloatSource, cl.FloatAsOf = &v, holders.FloatSourceFiling, p.AsOfDate.Format("2006-01-02")
		cl.FloatRule = "Percentage of shares held by the public, as printed in the interim filing (CSE listing rule 7.13)."
		cl.PublicHolders, cl.PublicLine, cl.PublicSourcePDF = p.PublicHolders, p.SourceLine, p.SourcePDFURL
	} else if ok {
		v, excl := holders.FloatFromTop20(cur, sharesInIssue)
		cl.FloatPct, cl.FloatSource, cl.FloatAsOf, cl.FloatRule, cl.FloatExcluded = &v, holders.FloatSourceTop20, cur.AsOf, holders.FloatTop20Rule, excl
	}
	if ok {
		v, names := holders.ForeignFromTop20(cur, sharesInIssue)
		cl.ForeignPct, cl.ForeignAsOf, cl.ForeignHolders = &v, cur.AsOf, names
		cl.ForeignSource = ForeignSourceTop20
	}
	if !ok && cl.FloatPct == nil {
		cl.Reason = "no top-20 shareholder table or public-holding disclosure stored for this company"
	} else if !ok {
		cl.Reason = "no top-20 shareholder table stored: foreign holding unavailable"
	}
	return cl
}

func buildHolderIndex(snaps map[string][]holders.Snapshot, status map[string]map[string]string) []holderIndexEntry {
	byKey := map[string]*holderIndexEntry{}
	for sym, ss := range snaps {
		cur, _, _ := currentSnapshot(ss, status[sym])
		for _, s := range ss {
			for _, r := range s.Rows {
				key := r.Key
				if key == "" {
					key = holders.Key(r.Name)
				}
				e := byKey[key]
				display := r.Display
				if display == "" {
					display = r.Name
				}
				if e == nil {
					cl := holders.Classify(holders.FromStored(display, key, r.Type))
					e = &holderIndexEntry{Key: key, Display: display, Type: r.Type, Category: cl.Category, Foreign: cl.Foreign,
						Rule: cl.Rule, Names: map[string]bool{}}
					byKey[key] = e
				}
				e.Names[r.Name] = true
				e.Positions = append(e.Positions, holderPosition{Symbol: sym, AsOf: s.AsOf, Rank: r.Rank, Shares: r.Shares,
					Pct: r.Pct, Latest: s.AsOf == cur.AsOf, Status: status[sym][s.AsOf], Source: s.SourcePDF})
			}
		}
	}
	out := make([]holderIndexEntry, 0, len(byKey))
	for _, e := range byKey {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// applyOwnership sets the capital-line fields on quotes. Values stay nil (n/a) until the index has
// loaded or when no table is stored.
func (s *MarketStore) applyOwnership(out []cse.StockQuote) {
	s.ensureOwnership()
	s.own.mu.RLock()
	defer s.own.mu.RUnlock()
	if len(s.own.lines) == 0 {
		return
	}
	for i := range out {
		q := &out[i]
		cl := s.own.lines[strings.ToUpper(q.Symbol)]
		if cl == nil {
			continue
		}
		if cl.ForeignSource == ForeignSourceDaily {
			applyDailyToQuote(q, cl)
		}
		if !filings.OrdinaryClass(q.ShareClass, q.Symbol) {
			continue // the table describes the voting ordinary line
		}
		q.OwnershipAsOf = cl.Top20AsOf
		if cl.FloatPct != nil {
			v := *cl.FloatPct
			q.FloatPct, q.FloatSource = &v, cl.FloatSource
			if q.MarketCap > 0 {
				fv := math.Round(q.MarketCap * v / 100)
				q.FloatValueLKR = &fv
			}
			if q.OwnershipAsOf == "" {
				q.OwnershipAsOf = cl.FloatAsOf
			}
		}
		if cl.ForeignPct != nil && cl.ForeignSource != ForeignSourceDaily {
			v := *cl.ForeignPct
			q.ForeignPct, q.ForeignSource, q.ForeignAsOf = &v, cl.ForeignSource, cl.ForeignAsOf
			if q.MarketCap > 0 {
				fv := math.Round(q.MarketCap * v / 100)
				q.ForeignValueLKR = &fv
			}
		}
	}
}

// ForeignPoint is the estimated foreign holding of one company at one table date.
type ForeignPoint struct {
	AsOf         string   `json:"asOf"`
	Pct          float64  `json:"pct"`
	Shares       int64    `json:"shares"`
	Close        *float64 `json:"close"`        // close on or before the table date
	ValueLKR     *float64 `json:"valueLkr"`     // shares x close
	ChangeShares *int64   `json:"changeShares"` // vs the previous table
	EstFlowLKR   *float64 `json:"estFlowLkr"`   // change x close at this date (estimate)
	Holders      int      `json:"holders"`      // foreign-classified rows
	TableStatus  string   `json:"tableStatus"`  // ok | needs_review
	SourcePDF    string   `json:"sourcePdf,omitempty"`
}

// PublicHoldingPoint is one public-holding disclosure.
type PublicHoldingPoint struct {
	AsOf            string   `json:"asOf"`
	Pct             float64  `json:"pct"`
	Holders         *int     `json:"holders,omitempty"`
	FloatAdjMcapLKR *float64 `json:"floatAdjMcapLkr,omitempty"`
	SourcePDF       string   `json:"sourcePdf,omitempty"`
}

// StockOwnershipPayload powers the profile Shareholders tab.
type StockOwnershipPayload struct {
	Symbol           string                 `json:"symbol"`
	Matrix           holders.Matrix         `json:"matrix"`
	PeriodStatus     []string               `json:"periodStatus"` // per matrix period
	Latest           *holders.Concentration `json:"latest,omitempty"`
	Capital          CapitalLine            `json:"capital"`
	ForeignTrend     []ForeignPoint         `json:"foreignTrend"`
	ForeignTrendNote string                 `json:"foreignTrendNote"`
	PublicHoldings   []PublicHoldingPoint   `json:"publicHoldings"`
	Categories       []map[string]string    `json:"categories"`
	Dealings         []DirectorDealingView  `json:"dealings"`
	SharesInIssue    int64                  `json:"sharesInIssue,omitempty"`
	UpdatedAt        string                 `json:"updatedAt"`
}

// StockOwnership builds the ownership view of one company.
func (s *MarketStore) StockOwnership(ctx context.Context, symbol string) (*StockOwnershipPayload, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	out := &StockOwnershipPayload{Symbol: sym, ForeignTrend: []ForeignPoint{}, PublicHoldings: []PublicHoldingPoint{},
		Dealings: []DirectorDealingView{}, PeriodStatus: []string{}, UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		ForeignTrendNote: "Foreign-classified top-20 holders per table, valued at the close on the table date. Flow is the change in shares times that close: an estimate, not reported trading."}
	for _, c := range holders.Categories {
		out.Categories = append(out.Categories, map[string]string{"category": c, "label": holders.CategoryLabel(c)})
	}
	out.Matrix = holders.Matrix{Periods: []string{}, Sources: []string{}, Holders: []holders.MatrixHolder{}, Concentration: []holders.Concentration{}}
	if s.repo == nil {
		out.Capital = CapitalLine{Symbol: sym, ForeignRule: holders.ForeignRule, ForeignNote: ForeignSourceNote, Reason: "database not configured"}
		return out, nil
	}
	if err := s.ownershipLoaded(ctx); err != nil {
		return nil, err
	}
	sharesIssued := int64(issuedShares(s.sharesInIssue(), s.rawStocks(), sym))
	out.SharesInIssue = sharesIssued

	s.own.mu.RLock()
	snaps := s.own.snaps[sym]
	status := s.own.status[sym]
	public := s.own.public[sym]
	cl := s.own.lines[sym]
	s.own.mu.RUnlock()

	if len(snaps) > 0 {
		out.Matrix = holders.BuildMatrix(snaps, sharesIssued)
		for _, p := range out.Matrix.Periods {
			out.PeriodStatus = append(out.PeriodStatus, status[p])
		}
		if cur, _, ok := currentSnapshot(snaps, status); ok {
			c := holders.Concentrate(cur, sharesIssued)
			out.Latest = &c
		}
	}
	if cl != nil {
		out.Capital = *cl
	} else {
		out.Capital = CapitalLine{Symbol: sym, ForeignRule: holders.ForeignRule, ForeignNote: ForeignSourceNote,
			Reason: "no top-20 shareholder table or public-holding disclosure stored for this company"}
	}
	if q, ok := s.FindStock(sym); ok && q.MarketCap > 0 {
		out.Capital.MarketCapLKR = q.MarketCap
		if out.Capital.FloatPct != nil {
			v := math.Round(q.MarketCap * *out.Capital.FloatPct / 100)
			out.Capital.FloatValueLKR = &v
		}
		if out.Capital.ForeignPct != nil && out.Capital.ForeignSource != ForeignSourceDaily {
			v := math.Round(q.MarketCap * *out.Capital.ForeignPct / 100)
			out.Capital.ForeignValueLKR = &v
		}
	}
	if q, ok := s.FindStock(sym); ok && out.Capital.ForeignSource == ForeignSourceDaily && out.Capital.ForeignShares != nil && q.Price > 0 {
		v := math.Round(float64(*out.Capital.ForeignShares) * q.Price)
		out.Capital.ForeignValueLKR = &v
	}
	for _, p := range public {
		out.PublicHoldings = append(out.PublicHoldings, PublicHoldingPoint{AsOf: p.AsOfDate.Format("2006-01-02"), Pct: p.PublicPct,
			Holders: p.PublicHolders, FloatAdjMcapLKR: p.FloatAdjMcapLKR, SourcePDF: p.SourcePDFURL})
	}

	// Foreign trend, oldest first.
	if len(snaps) > 0 {
		oldest := snaps[len(snaps)-1].AsOf
		from, _ := time.Parse("2006-01-02", oldest)
		bars, _ := s.repo.GetCandlesSince(ctx, sym, from.AddDate(0, 0, -10).Format("2006-01-02"))
		var prev *int64
		for i := len(snaps) - 1; i >= 0; i-- {
			sn := snaps[i]
			pct, _ := holders.ForeignFromTop20(sn, sharesIssued)
			var sh int64
			n := 0
			for _, r := range sn.Rows {
				disp := r.Display
				if disp == "" {
					disp = r.Name
				}
				if ok, _ := holders.ForeignSignal(holders.FromStored(disp, r.Key, r.Type)); ok {
					sh += r.Shares
					n++
				}
			}
			fp := ForeignPoint{AsOf: sn.AsOf, Pct: pct, Shares: sh, Holders: n, TableStatus: status[sn.AsOf], SourcePDF: sn.SourcePDF}
			if c := closeOnOrBefore(bars, sn.AsOf); c > 0 {
				fp.Close = &c
				v := math.Round(float64(sh) * c)
				fp.ValueLKR = &v
			}
			if prev != nil {
				d := sh - *prev
				fp.ChangeShares = &d
				if fp.Close != nil {
					f := math.Round(float64(d) * *fp.Close)
					fp.EstFlowLKR = &f
				}
			}
			cp := sh
			prev = &cp
			out.ForeignTrend = append(out.ForeignTrend, fp)
		}
	}

	if d, err := s.DirectorDealings(ctx, DealingQuery{Symbol: sym, Limit: 100}); err == nil {
		out.Dealings = d
	}
	return out, nil
}

func closeOnOrBefore(bars []cse.ChartPoint, d string) float64 {
	c := 0.0
	for _, b := range bars {
		if b.Date <= d && b.Price > 0 {
			c = b.Price
		}
	}
	return c
}

// HolderSearchResult is one holder found by the market-wide search.
type HolderSearchResult struct {
	Key           string                `json:"key"`
	Name          string                `json:"name"`
	Spellings     []string              `json:"spellings,omitempty"`
	Category      string                `json:"category"`
	CategoryLabel string                `json:"categoryLabel"`
	Foreign       bool                  `json:"foreign"`
	Rule          string                `json:"rule"`
	Score         float64               `json:"score"`
	CompanyCount  int                   `json:"companyCount"` // companies whose current table lists the holder
	EstValueLKR   float64               `json:"estValueLkr"`  // current tables x latest price
	Holdings      []HolderSearchHolding `json:"holdings"`
}

// HolderSearchHolding is one current position of a found holder.
type HolderSearchHolding struct {
	Symbol   string  `json:"symbol"`
	Company  string  `json:"company,omitempty"`
	AsOf     string  `json:"asOf"`
	Rank     int     `json:"rank"`
	Shares   int64   `json:"shares"`
	Pct      float64 `json:"pct"`
	ValueLKR float64 `json:"valueLkr"`
}

// SearchHolders finds holders across every stored top-20 table with fuzzy name matching.
func (s *MarketStore) SearchHolders(ctx context.Context, query string, limit int) ([]HolderSearchResult, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if s.repo == nil {
		return []HolderSearchResult{}, 0, nil
	}
	if err := s.ownershipLoaded(ctx); err != nil {
		return nil, 0, err
	}
	q := strings.TrimSpace(query)
	stockMap := map[string]cse.StockQuote{}
	for _, st := range s.rawStocks() {
		stockMap[strings.ToUpper(st.Symbol)] = st
	}

	s.own.mu.RLock()
	companies := len(s.own.snaps)
	type hit struct {
		e     *holderIndexEntry
		score float64
	}
	var hits []hit
	for i := range s.own.index {
		e := &s.own.index[i]
		if q == "" {
			hits = append(hits, hit{e, 0})
			continue
		}
		best := holders.MatchScore(q, e.Key, e.Display)
		if best < 1 {
			for n := range e.Names {
				if sc := holders.MatchScore(q, e.Key, n); sc > best {
					best = sc
				}
			}
		}
		if best >= 0.6 {
			hits = append(hits, hit{e, best})
		}
	}
	results := make([]HolderSearchResult, 0, len(hits))
	for _, h := range hits {
		results = append(results, holderResult(h.e, h.score, stockMap))
	}
	s.own.mu.RUnlock()

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].EstValueLKR > results[j].EstValueLKR
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results, companies, nil
}

func holderResult(e *holderIndexEntry, score float64, stockMap map[string]cse.StockQuote) HolderSearchResult {
	r := HolderSearchResult{Key: e.Key, Name: e.Display, Category: e.Category, CategoryLabel: holders.CategoryLabel(e.Category),
		Foreign: e.Foreign, Rule: e.Rule, Score: score, Holdings: []HolderSearchHolding{}}
	for n := range e.Names {
		if n != e.Display {
			r.Spellings = append(r.Spellings, n)
		}
	}
	sort.Strings(r.Spellings)
	if len(r.Spellings) > 5 {
		r.Spellings = r.Spellings[:5]
	}
	bySym := map[string]int{}
	for _, p := range e.Positions {
		if !p.Latest {
			continue
		}
		q := stockMap[p.Symbol]
		v := math.Round(float64(p.Shares) * quotePrice(q))
		r.EstValueLKR += v
		// Two accounts of the same holder in one table are added up.
		if i, ok := bySym[p.Symbol]; ok {
			h := &r.Holdings[i]
			h.Shares += p.Shares
			h.Pct = math.Round((h.Pct+p.Pct)*100) / 100
			h.ValueLKR += v
			if p.Rank < h.Rank {
				h.Rank = p.Rank
			}
			continue
		}
		bySym[p.Symbol] = len(r.Holdings)
		r.Holdings = append(r.Holdings, HolderSearchHolding{Symbol: p.Symbol, Company: q.Name, AsOf: p.AsOf, Rank: p.Rank,
			Shares: p.Shares, Pct: p.Pct, ValueLKR: v})
	}
	sort.Slice(r.Holdings, func(i, j int) bool { return r.Holdings[i].ValueLKR > r.Holdings[j].ValueLKR })
	r.CompanyCount = len(r.Holdings)
	return r
}

func quotePrice(q cse.StockQuote) float64 {
	if q.Price > 0 {
		return q.Price
	}
	return q.PrevClose
}
