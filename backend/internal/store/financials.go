package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
)

// Financials and valuation views for the stock profile (roadmap items 2.2 and 2.3). Everything is
// derived on request from stored filing facts, the live quote, CSE dividend announcements and the
// CBSL yield curve; nothing here calls an upstream.

// ErrNoDatabase is returned when the financial views are asked for without PostgreSQL.
var ErrNoDatabase = errors.New("financial statements need the database (DATABASE_URL); none is connected")

// FinancialsView is the payload of GET /api/v1/stocks/{symbol}/financials.
type FinancialsView struct {
	Symbol      string                 `json:"symbol"`
	CompanyName string                 `json:"companyName,omitempty"`
	Sector      string                 `json:"sector,omitempty"`
	Statements  *filings.Financials    `json:"statements"`
	RatioSet    string                 `json:"ratioSet"` // corporate | bank | insurer
	RatioBasis  string                 `json:"ratioBasis"`
	Ratios      []filings.RatioGroup   `json:"ratios"`
	Market      MarketInputsView       `json:"market"`
	DuPont      []filings.DuPontRow    `json:"dupont"`
	DuPontBasis string                 `json:"dupontBasis"`
	Dividends   filings.DividendView   `json:"dividends"`
	ComputedAt  time.Time              `json:"computedAt"`
	Notes       []string               `json:"notes,omitempty"`
	fin         *filings.Financials    `json:"-"`
	dividendYrs []filings.DividendYear `json:"-"`
}

// MarketInputsView documents the market data behind the valuation ratios.
type MarketInputsView struct {
	Price          *float64 `json:"price"`
	PriceAsOf      string   `json:"priceAsOf,omitempty"`
	SharesInIssue  *float64 `json:"sharesInIssue"`
	SharesBasis    string   `json:"sharesBasis,omitempty"`
	MarketCap      *float64 `json:"marketCap"`
	MarketCapBasis string   `json:"marketCapBasis,omitempty"`
	DPSTTM         *float64 `json:"dpsTtm"`
	DPSBasis       string   `json:"dpsBasis,omitempty"`
	OrdinaryLine   bool     `json:"ordinaryLine"`
}

// ValuationView is the payload of GET /api/v1/stocks/{symbol}/valuation.
type ValuationView struct {
	Symbol     string                     `json:"symbol"`
	Price      *float64                   `json:"price"`
	Market     MarketInputsView           `json:"market"`
	RiskFree   filings.RiskFree           `json:"riskFree"`
	Snapshot   *filings.ValuationSnapshot `json:"snapshot"`
	Graham     filings.GrahamView         `json:"graham"`
	DCF        filings.DCFView            `json:"dcf"`
	Safety     filings.SafetyView         `json:"safety"`
	Disclaimer string                     `json:"disclaimer"`
	ComputedAt time.Time                  `json:"computedAt"`
	Notes      []string                   `json:"notes,omitempty"`
}

// ValuationDisclaimer heads every valuation payload.
const ValuationDisclaimer = "Model outputs computed mechanically from parsed filings and editable assumptions. " +
	"They are heuristics for research, not price targets, signals or investment advice."

// FinancialsFor builds the financials view for one symbol.
func (s *MarketStore) FinancialsFor(ctx context.Context, symbol string) (*FinancialsView, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, errors.New("symbol is required")
	}
	docs, err := s.repo.ListFilingDocuments(ctx, sym)
	if err != nil {
		return nil, fmt.Errorf("list filings: %w", err)
	}
	facts, err := s.repo.ListFilingFacts(ctx, sym)
	if err != nil {
		return nil, fmt.Errorf("list filing facts: %w", err)
	}
	now := time.Now()
	stocks := s.rawStocks()
	secShares := s.sharesInIssue()
	shares := issuedShares(secShares, stocks, sym)
	f := filings.BuildFinancials(sym, docs, facts, shares, now)

	v := &FinancialsView{Symbol: sym, Statements: f, ComputedAt: now.UTC(), fin: f}
	q, haveQuote := s.FindStock(sym)
	if haveQuote {
		v.CompanyName = q.Name
	}
	v.Sector = s.officialSector(sym, q)
	mi, miv := s.marketInputs(sym, q, haveQuote, shares, secShares)
	v.Market = miv
	v.RatioSet, v.RatioBasis = filings.ChooseRatioSet(v.Sector, f.Layout)
	v.Ratios = f.Ratios(mi, v.RatioSet)
	v.DuPont = f.DuPont()
	v.DuPontBasis = filings.DuPontFormula

	v.Dividends = s.dividendView(ctx, sym, f, shares, now)
	v.dividendYrs = v.Dividends.Years
	if len(docs) == 0 {
		v.Notes = append(v.Notes, "no filings parsed for this symbol yet")
	}
	return v, nil
}

// ValuationFor builds the valuation view (sector snapshot, Graham, DCF and safety metrics).
func (s *MarketStore) ValuationFor(ctx context.Context, symbol string) (*ValuationView, error) {
	fv, err := s.FinancialsFor(ctx, symbol)
	if err != nil {
		return nil, err
	}
	f := fv.fin
	now := time.Now()
	vv := &ValuationView{Symbol: fv.Symbol, Market: fv.Market, Price: fv.Market.Price,
		Disclaimer: ValuationDisclaimer, ComputedAt: now.UTC()}
	vv.RiskFree = s.riskFree()
	price := 0.0
	if fv.Market.Price != nil {
		price = *fv.Market.Price
	}
	shares := 0.0
	if fv.Market.SharesInIssue != nil {
		shares = *fv.Market.SharesInIssue
	}
	if !fv.Market.OrdinaryLine {
		// Per-share models describe the ordinary shares; a rights or warrant price is not comparable.
		price = 0
		vv.Notes = append(vv.Notes, "per-share models are compared only with ordinary (voting or non-voting) share prices")
	}
	vv.Graham = f.Graham(price, vv.RiskFree)
	vv.DCF = f.DCF(price, shares, vv.RiskFree, fv.RatioSet)
	var coe *float64
	if vv.RiskFree.Pct != nil {
		c := *vv.RiskFree.Pct + filings.DefaultEquityRiskPremium
		coe = &c
	}
	vv.Safety = f.Safety(fv.dividendYrs, coe)
	if fv.Market.OrdinaryLine {
		snap, err := s.sectorSnapshot(ctx, fv)
		if err != nil {
			vv.Notes = append(vv.Notes, "sector snapshot unavailable: "+err.Error())
		} else {
			vv.Snapshot = snap
		}
	}
	return vv, nil
}

// officialSector returns the official CSE sector from the security master, else the quote's.
func (s *MarketStore) officialSector(sym string, q cse.StockQuote) string {
	if sec, ok := s.ref.Security(sym); ok && sec.Sector != "" {
		return sec.Sector
	}
	return q.Sector
}

// marketInputs collects price, issued shares, market cap and TTM DPS for the valuation ratios.
func (s *MarketStore) marketInputs(sym string, q cse.StockQuote, haveQuote bool, shares float64, secShares map[string]float64) (filings.MarketInputs, MarketInputsView) {
	mi := filings.MarketInputs{ShareLine: filings.OrdinaryClass(q.ShareClass, sym)}
	v := MarketInputsView{OrdinaryLine: mi.ShareLine}
	if haveQuote && q.Price > 0 {
		p := q.Price
		mi.Price, v.Price = p, &p
		if q.LastTradedTime > 0 {
			v.PriceAsOf = time.UnixMilli(q.LastTradedTime).UTC().Format(time.RFC3339)
		}
	}
	if shares > 0 {
		n := shares
		mi.Shares, v.SharesInIssue = n, &n
		if secShares[filings.IssuerPrefix(sym)] > 0 {
			v.SharesBasis = "ordinary shares in issue across voting and non-voting lines, CSE security master"
		} else {
			v.SharesBasis = "estimated as market cap ÷ price over the issuer's traded ordinary lines"
		}
	}
	if mi.Price > 0 && mi.Shares > 0 {
		mc := mi.Price * mi.Shares
		mi.MarketCap, v.MarketCap = mc, &mc
		v.MarketCapBasis = "this line's price × all ordinary shares in issue"
	} else if haveQuote && q.MarketCap > 0 {
		mc := q.MarketCap
		mi.MarketCap, v.MarketCap = mc, &mc
		v.MarketCapBasis = "CSE market capitalisation of this line"
	}
	if dm, ok := s.ref.DividendMetrics(sym); ok {
		d := dm.DPSTTM
		mi.DPSTTM, v.DPSTTM = &d, &d
		v.DPSBasis = dm.Basis
		if dm.Partial {
			v.DPSBasis += " (some events lack a per-share amount; may be understated)"
		}
	}
	return mi, v
}

// dividendView loads dividend events, splits and prices for the dividend history.
func (s *MarketStore) dividendView(ctx context.Context, sym string, f *filings.Financials, shares float64, now time.Time) filings.DividendView {
	in := filings.DividendInputs{Symbol: sym, Shares: int64(shares), FYEMonth: time.Month(f.FYEMonth), Now: now,
		AnnualEPS: map[string]float64{}}
	for _, y := range f.Annual {
		if e, ok := y.Values[filings.MEPS]; ok {
			in.AnnualEPS[y.Label] = e
		}
	}
	if in.FYEMonth == 0 {
		in.FYEMonth = fyeFromSecurity(s.ref.Security(sym))
	}
	var notes []string
	if s.ref != nil {
		ev, err := s.ref.DividendHistory(ctx, sym)
		if err != nil {
			notes = append(notes, "dividend history unavailable: "+err.Error())
		}
		in.Events = ev
	} else {
		notes = append(notes, "reference data not loaded; no dividend history")
	}
	if splits, err := s.repo.ListShareSplits(ctx); err == nil {
		in.Splits = splits[cse.CompanyCode(sym)]
	}
	if pts, err := s.repo.GetCandlesSince(ctx, sym, now.AddDate(-10, 0, 0).Format("2006-01-02")); err == nil {
		in.Prices = pts
	}
	v := filings.BuildDividendView(in)
	v.Notes = append(v.Notes, notes...)
	return v
}

// fyeFromSecurity reads the financial year end month from the security master ("31-Mar", "March").
func fyeFromSecurity(sec cse.Security, ok bool) time.Month {
	if !ok || sec.FinYearEnd == "" {
		return 0
	}
	s := strings.ToLower(sec.FinYearEnd)
	for m := time.January; m <= time.December; m++ {
		if strings.Contains(s, strings.ToLower(m.String()[:3])) {
			return m
		}
	}
	return 0
}

// riskFree picks the CBSL rate: the T-bond closest to five years, else the 12-month bill.
func (s *MarketStore) riskFree() filings.RiskFree {
	y := s.Yields()
	if !y.Available {
		reason := y.Reason
		if reason == "" {
			reason = "CBSL yield curve not loaded"
		}
		return filings.RiskFree{Basis: reason}
	}
	best := -1
	for i, p := range y.Curve {
		if p.Instrument != "T-Bond" || p.YieldPct <= 0 {
			continue
		}
		if best < 0 || math.Abs(float64(p.Days-1825)) < math.Abs(float64(y.Curve[best].Days-1825)) {
			best = i
		}
	}
	if best >= 0 && math.Abs(float64(y.Curve[best].Days-1825)) <= 365 {
		p := y.Curve[best]
		v := p.YieldPct
		return filings.RiskFree{Pct: &v, Label: p.Tenor + " (" + p.Series + ")", AsOf: y.AsOf,
			Basis: "secondary-market mid yield of the Treasury bond closest to five years, " + y.Source}
	}
	if y.RiskFree364DPct != nil {
		v := *y.RiskFree364DPct
		return filings.RiskFree{Pct: &v, Label: "12M T-Bill", AsOf: y.AsOf, Basis: y.RiskFreeBasis}
	}
	return filings.RiskFree{Basis: "no Treasury yield in the CBSL curve"}
}

// Sector peer points are cached per sector: building them reads every peer's filings.
const sectorPeerTTL = 30 * time.Minute

type sectorPeers struct {
	at      time.Time
	members int
	points  map[string]filings.PeerPoint
}

var peerCache = struct {
	sync.Mutex
	bySector map[string]*sectorPeers
}{bySector: map[string]*sectorPeers{}}

// sectorMembers lists one ordinary line per issuer in the sector (the voting line when traded).
func (s *MarketStore) sectorMembers(key string) []cse.StockQuote {
	byIssuer := map[string]cse.StockQuote{}
	for _, q := range s.rawStocks() {
		if !filings.OrdinaryClass(q.ShareClass, q.Symbol) {
			continue
		}
		if filings.SectorKey(s.officialSector(q.Symbol, q)) != key {
			continue
		}
		code := cse.CompanyCode(q.Symbol)
		if prev, ok := byIssuer[code]; ok && (prev.ShareClass == "N" || q.ShareClass != "N") {
			continue
		}
		byIssuer[code] = q
	}
	out := make([]cse.StockQuote, 0, len(byIssuer))
	for _, q := range byIssuer {
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out
}

func findRatio(groups []filings.RatioGroup, key string) *filings.Ratio {
	for _, g := range groups {
		for i := range g.Ratios {
			if g.Ratios[i].Key == key {
				return &g.Ratios[i]
			}
		}
	}
	return nil
}

// peerPoint reads the snapshot multiples out of the ratio library.
func peerPoint(sym string, groups []filings.RatioGroup) filings.PeerPoint {
	p := filings.PeerPoint{Symbol: sym}
	for _, g := range groups {
		for _, r := range g.Ratios {
			switch r.Key {
			case "pe":
				p.PE = r.Value
			case "pb":
				p.PB = r.Value
			case "dividendYield":
				p.DY = r.Value
			case "roe":
				p.ROE = r.Value
			case "evToEbit":
				p.EVEBIT = r.Value
			}
		}
	}
	return p
}

func (s *MarketStore) buildSectorPeers(ctx context.Context, key string) (*sectorPeers, error) {
	members := s.sectorMembers(key)
	stocks := s.rawStocks()
	secShares := s.sharesInIssue()
	now := time.Now()
	sp := &sectorPeers{at: now, members: len(members), points: map[string]filings.PeerPoint{}}
	for _, q := range members {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		facts, err := s.repo.ListFilingFacts(ctx, q.Symbol)
		if err != nil {
			return nil, err
		}
		if len(facts) == 0 {
			continue
		}
		docs, err := s.repo.ListFilingDocuments(ctx, q.Symbol)
		if err != nil {
			return nil, err
		}
		shares := issuedShares(secShares, stocks, q.Symbol)
		f := filings.BuildFinancials(q.Symbol, docs, facts, shares, now)
		mi, _ := s.marketInputs(q.Symbol, q, true, shares, secShares)
		set, _ := filings.ChooseRatioSet(s.officialSector(q.Symbol, q), f.Layout)
		sp.points[q.Symbol] = peerPoint(q.Symbol, f.Ratios(mi, set))
	}
	return sp, nil
}

// sectorSnapshot compares the stock with its official-sector medians.
func (s *MarketStore) sectorSnapshot(ctx context.Context, fv *FinancialsView) (*filings.ValuationSnapshot, error) {
	key := filings.SectorKey(fv.Sector)
	if key == "" {
		return nil, errors.New("no official sector for this symbol")
	}
	peerCache.Lock()
	sp := peerCache.bySector[key]
	if sp == nil || time.Since(sp.at) > sectorPeerTTL {
		built, err := s.buildSectorPeers(ctx, key)
		if err != nil {
			peerCache.Unlock()
			return nil, err
		}
		peerCache.bySector[key] = built
		sp = built
	}
	self := peerPoint(fv.Symbol, fv.Ratios)
	peers := make([]filings.PeerPoint, 0, len(sp.points)+1)
	selfIssuer := cse.CompanyCode(fv.Symbol)
	for sym, p := range sp.points {
		if cse.CompanyCode(sym) == selfIssuer {
			continue // replaced by the freshly computed point below
		}
		peers = append(peers, p)
	}
	members := sp.members
	at := sp.at
	peerCache.Unlock()
	peers = append(peers, self)
	snap := filings.BuildSnapshot(self, peers, fv.Sector, members)
	// Where this stock has no value, say why (from its own ratio) rather than only how many
	// peers had one.
	ratioKey := map[string]string{"pe": "pe", "pb": "pb", "dy": "dividendYield", "roe": "roe", "evEbit": "evToEbit"}
	for i, m := range snap.Metrics {
		if m.Value != nil {
			continue
		}
		if r := findRatio(fv.Ratios, ratioKey[m.Key]); r != nil && r.Reason != "" {
			if m.Median == nil && m.Reason != "" {
				snap.Metrics[i].Reason = r.Reason + "; " + m.Reason
			} else {
				snap.Metrics[i].Reason = r.Reason
			}
		}
	}
	snap.Basis += fmt.Sprintf("; peer values computed %s (refreshed every %d minutes)", at.UTC().Format(time.RFC3339), int(sectorPeerTTL.Minutes()))
	return &snap, nil
}
