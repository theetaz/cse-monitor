package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// registerPortfolioRoutes mounts the named-portfolio, watchlist, notes and
// compare APIs (roadmap items 2.8 and 2.9).
func (s *Server) registerPortfolioRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/portfolios", s.handleListPortfolios)
	m.HandleFunc("POST /api/v1/portfolios", s.handleCreatePortfolio)
	m.HandleFunc("POST /api/v1/portfolios/{id}", s.handleUpdatePortfolio)
	m.HandleFunc("DELETE /api/v1/portfolios/{id}", s.handleDeletePortfolioBook)
	m.HandleFunc("GET /api/v1/portfolios/{id}/summary", s.handlePortfolioSummary)
	m.HandleFunc("POST /api/v1/portfolios/{id}/trades", s.handleAddPortfolioTrade)
	m.HandleFunc("DELETE /api/v1/portfolios/{id}/trades/{tid}", s.handleDeletePortfolioTrade)
	m.HandleFunc("POST /api/v1/portfolios/{id}/move", s.handleMovePortfolioSymbol)
	m.HandleFunc("POST /api/v1/portfolios/{id}/actions", s.handleAddPortfolioAction)
	m.HandleFunc("POST /api/v1/portfolios/{id}/actions/{aid}", s.handleUpdatePortfolioAction)
	m.HandleFunc("DELETE /api/v1/portfolios/{id}/actions/{aid}", s.handleDeletePortfolioAction)
	m.HandleFunc("POST /api/v1/portfolios/{id}/import/preview", s.handleImportPreview)
	m.HandleFunc("POST /api/v1/portfolios/{id}/import/apply", s.handleImportApply)
	m.HandleFunc("GET /api/v1/portfolio/import-template", s.handleImportTemplate)
	m.HandleFunc("GET /api/v1/portfolios/{id}/history", s.handlePortfolioBookHistory)
	m.HandleFunc("GET /api/v1/portfolios/{id}/analytics", s.handlePortfolioAnalytics)
	m.HandleFunc("GET /api/v1/portfolios/{id}/statement", s.handlePortfolioStatement)
	m.HandleFunc("GET /api/v1/portfolios/{id}/events", s.handlePortfolioEvents)
	s.registerWatchlistNoteRoutes()
}

func writeRepoErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, db.ErrConflict):
		writeError(w, http.StatusConflict, strings.TrimPrefix(err.Error(), db.ErrConflict.Error()+": "))
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

// userRepo returns the repository and session user, writing the error
// response when either is missing.
func (s *Server) userRepo(w http.ResponseWriter, r *http.Request) (*db.Repo, string, bool) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required for portfolios")
		return nil, "", false
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "a session is required; call POST /api/v1/auth/guest or sign in", "code": "session_required"})
		return nil, "", false
	}
	return repo, uid, true
}

func cleanName(raw string) (string, bool) {
	n := strings.Join(strings.Fields(raw), " ")
	return n, n != "" && len([]rune(n)) <= 60
}

// ---- portfolios ----

type portfolioView struct {
	db.Portfolio
	EffectiveWHT float64 `json:"effectiveWhtPct"`
}

func viewPortfolio(p db.Portfolio) portfolioView {
	return portfolioView{Portfolio: p, EffectiveWHT: p.EffectiveWHT()}
}

func (s *Server) handleListPortfolios(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"portfolios": []any{}, "personal": false,
			"defaultWhtPct": portfolio.DefaultWHTPct, "whtSource": portfolio.DefaultWHTSource})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ps, err := repo.ListPortfolios(ctx, uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	type row struct {
		portfolioView
		Totals portfolio.Totals `json:"totals"`
	}
	out := make([]row, 0, len(ps))
	for _, p := range ps {
		bk, err := s.loadBook(ctx, repo, uid, p, false)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		out = append(out, row{portfolioView: viewPortfolio(p), Totals: bk.summary(s).Totals})
	}
	writeJSON(w, http.StatusOK, map[string]any{"portfolios": out, "personal": true,
		"defaultWhtPct": portfolio.DefaultWHTPct, "whtSource": portfolio.DefaultWHTSource})
}

func (s *Server) handleCreatePortfolio(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	name, ok := cleanName(body.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "name must be 1 to 60 characters")
		return
	}
	p, err := repo.CreatePortfolio(r.Context(), uid, name)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, viewPortfolio(p))
}

func (s *Server) handleUpdatePortfolio(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid portfolio id")
		return
	}
	var body struct {
		Name        *string         `json:"name"`
		MakeDefault bool            `json:"makeDefault"`
		WHTPct      json.RawMessage `json:"whtPct"` // number, or null to reset
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u := db.PortfolioUpdate{MakeDefault: body.MakeDefault}
	if body.Name != nil {
		n, ok := cleanName(*body.Name)
		if !ok {
			writeError(w, http.StatusBadRequest, "name must be 1 to 60 characters")
			return
		}
		u.Name = &n
	}
	if len(body.WHTPct) > 0 {
		u.SetWHT = true
		if string(body.WHTPct) != "null" {
			var v float64
			if err := json.Unmarshal(body.WHTPct, &v); err != nil || v < 0 || v > 100 {
				writeError(w, http.StatusBadRequest, "whtPct must be between 0 and 100, or null for the default")
				return
			}
			u.WHTPct = &v
		}
	}
	p, err := repo.UpdatePortfolio(r.Context(), uid, id, u)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, viewPortfolio(p))
}

func (s *Server) handleDeletePortfolioBook(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid portfolio id")
		return
	}
	if err := repo.DeletePortfolio(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// ---- book loading and corporate-action sync ----

type book struct {
	p       db.Portfolio
	trades  []portfolio.Trade
	actions []portfolio.Action
	applied []portfolio.Action // applied automatically during this load
	today   string
	res     portfolio.Result
	quotes  func(string) portfolio.Quote
}

// summary values the book at live prices, falling back to the latest
// stored daily close (labelled with its date) for symbols the live feed
// does not carry.
func (b *book) summary(s *Server) portfolio.Summary {
	return portfolio.Valuate(b.res, b.quotes)
}

func (s *Server) quoteSource(ctx context.Context, repo *db.Repo, res portfolio.Result) func(string) portfolio.Quote {
	var missing []string
	for sym, p := range res.Positions {
		if p.Shares > 0 && !s.quoteFor(sym).OK {
			missing = append(missing, sym)
		}
	}
	last := map[string]db.LastClose{}
	if len(missing) > 0 && repo != nil {
		if lc, err := repo.LatestCloses(ctx, missing); err == nil {
			last = lc
		}
	}
	return func(sym string) portfolio.Quote {
		q := s.quoteFor(sym)
		if !q.OK {
			if c, ok := last[sym]; ok && c.Close > 0 {
				q.OK, q.Price, q.Change, q.Source = true, c.Close, 0, "close "+c.Date
			}
		}
		return q
	}
}

// quoteFor returns the live quote of a symbol. Name and official sector
// come from the security master when the live feed does not carry them.
func (s *Server) quoteFor(sym string) portfolio.Quote {
	var out portfolio.Quote
	if q, ok := s.store.StockBySymbol(sym); ok {
		out = portfolio.Quote{OK: q.Price > 0, Price: q.Price, Change: q.Change, Name: q.Name, Sector: q.Sector, SectorSource: q.SectorSource}
	}
	if ref := s.store.RefData(); ref != nil && (out.Sector == "" || out.Name == "" || out.SectorSource != cse.SectorSourceCSE) {
		if sec, ok := ref.Security(sym); ok {
			if out.Name == "" {
				out.Name = sec.CompanyName
			}
			if sec.Sector != "" && (out.Sector == "" || sec.SectorSource == cse.SectorSourceCSE) {
				out.Sector, out.SectorSource = sec.Sector, sec.SectorSource
			}
		}
	}
	return out
}

// loadBook reads a portfolio's ledger and, when sync is set, applies any
// corporate actions from the stored dividend history and share
// sub-divisions that the holdings are entitled to and that were not applied
// (or reversed) before.
func (s *Server) loadBook(ctx context.Context, repo *db.Repo, uid string, p db.Portfolio, sync bool) (*book, error) {
	b := &book{p: p, today: tz.Today()}
	var err error
	if b.trades, err = repo.ListPortfolioTrades(ctx, uid, p.ID); err != nil {
		return nil, err
	}
	if b.actions, err = repo.ListPortfolioActions(ctx, uid, p.ID); err != nil {
		return nil, err
	}
	if sync && len(b.trades) > 0 {
		cands, err := s.corporateActionCandidates(ctx, repo, b.trades, b.today)
		if err != nil {
			return nil, err
		}
		if fresh := portfolio.NewEntitledActions(b.trades, b.actions, cands); len(fresh) > 0 {
			ins, err := repo.InsertPortfolioActions(ctx, uid, p.ID, fresh)
			if err != nil {
				return nil, err
			}
			b.applied = ins
			if b.actions, err = repo.ListPortfolioActions(ctx, uid, p.ID); err != nil {
				return nil, err
			}
		}
	}
	b.res = portfolio.Replay(b.trades, b.actions, b.today, p.EffectiveWHT())
	b.quotes = s.quoteSource(ctx, repo, b.res)
	return b, nil
}

func tradedSymbols(trades []portfolio.Trade) []string {
	set := map[string]bool{}
	for _, t := range trades {
		set[strings.ToUpper(t.Symbol)] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (s *Server) corporateActionCandidates(ctx context.Context, repo *db.Repo, trades []portfolio.Trade, today string) ([]portfolio.Action, error) {
	splits, err := repo.ListShareSplits(ctx)
	if err != nil {
		return nil, err
	}
	events := map[string][]cse.DividendEvent{}
	var out []portfolio.Action
	for _, sym := range tradedSymbols(trades) {
		code := portfolio.CompanyCode(sym)
		evs, ok := events[code]
		if !ok {
			if evs, err = repo.ListDividendHistory(ctx, code); err != nil {
				return nil, err
			}
			events[code] = evs
		}
		out = append(out, portfolio.DividendActions(sym, evs, today)...)
		if sp := splits[code]; len(sp) > 0 {
			from := sp[0].AnnouncedOn
			for _, x := range sp {
				if x.AnnouncedOn < from {
					from = x.AnnouncedOn
				}
			}
			var bars []portfolio.Bar
			if from != "" {
				pts, err := repo.GetCandlesSince(ctx, sym, from)
				if err != nil {
					return nil, err
				}
				for _, p := range pts {
					bars = append(bars, portfolio.Bar{Date: p.Date, Close: p.Price})
				}
			}
			out = append(out, portfolio.SplitActions(sym, sp, today, bars)...)
		}
	}
	return out, nil
}

// bookFromRequest resolves {id} to a loaded book of the session user.
func (s *Server) bookFromRequest(w http.ResponseWriter, r *http.Request, sync bool) (*db.Repo, string, *book, bool) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return nil, "", nil, false
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid portfolio id")
		return nil, "", nil, false
	}
	p, err := repo.GetPortfolio(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return nil, "", nil, false
	}
	bk, err := s.loadBook(r.Context(), repo, uid, p, sync)
	if err != nil {
		writeRepoErr(w, err)
		return nil, "", nil, false
	}
	return repo, uid, bk, true
}

func (s *Server) handlePortfolioSummary(w http.ResponseWriter, r *http.Request) {
	_, _, bk, ok := s.bookFromRequest(w, r, true)
	if !ok {
		return
	}
	entries := append([]portfolio.Entry(nil), bk.res.Entries...)
	// Newest first for display.
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	sum := bk.summary(s)
	writeJSON(w, http.StatusOK, map[string]any{
		"portfolio":      viewPortfolio(bk.p),
		"asOf":           bk.today,
		"marketOpen":     s.store.IsMarketOpen(),
		"holdings":       sum.Holdings,
		"closed":         sum.Closed,
		"totals":         sum.Totals,
		"ledger":         entries,
		"actions":        bk.actions,
		"appliedNow":     len(bk.applied),
		"warnings":       nonNil(bk.res.Warnings),
		"defaultWhtPct":  portfolio.DefaultWHTPct,
		"whtSource":      portfolio.DefaultWHTSource,
		"feeRatePct":     portfolio.FeeRate * 100,
		"priceBasis":     "Last traded price from the CSE feed, or the latest stored daily close (dated) when the feed has none; positions with neither are valued at cost and flagged.",
		"costBasis":      "Average cost, fees included in purchases.",
		"ledgerCount":    len(bk.trades),
		"corporateBasis": "Cash and scrip dividends and share sub-divisions are applied from CSE announcements in the dividend history; bonus issues and rights are recorded by hand.",
	})
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// ---- trades ----

type tradeBody struct {
	Date   string   `json:"date"`
	Symbol string   `json:"symbol"`
	Side   string   `json:"side"`
	Shares float64  `json:"shares"`
	Price  float64  `json:"price"`
	Fees   *float64 `json:"fees"`
	Note   string   `json:"note"`
}

// validTrade checks a manually entered trade. Fees default to the 1.12%
// estimate only when omitted (null), so a zero-fee trade can be recorded.
func validTrade(b tradeBody, today string) (portfolio.Trade, error) {
	t := portfolio.Trade{
		Symbol: portfolio.NormalizeSymbol(b.Symbol),
		Side:   portfolio.NormalizeSide(b.Side),
		Shares: b.Shares, Price: b.Price, Note: strings.TrimSpace(b.Note), Source: "manual",
	}
	if t.Symbol == "" {
		return t, errors.New("a valid CSE symbol is required")
	}
	if t.Side == "" {
		return t, errors.New("side must be BUY or SELL")
	}
	if t.Shares <= 0 || t.Shares != math.Trunc(t.Shares) {
		return t, errors.New("shares must be a positive whole number")
	}
	if t.Price <= 0 {
		return t, errors.New("price must be positive")
	}
	d := strings.TrimSpace(b.Date)
	if d == "" {
		d = today
	}
	iso, ok := portfolio.ParseDate(d, "dmy", today)
	if !ok {
		return t, errors.New("date must be a valid date (YYYY-MM-DD) not in the future")
	}
	t.Date = iso
	if b.Fees != nil {
		if *b.Fees < 0 {
			return t, errors.New("fees cannot be negative")
		}
		t.Fees = portfolio.Round2(*b.Fees)
	} else {
		t.Fees = portfolio.Round2(t.Shares * t.Price * portfolio.FeeRate)
		t.Note = strings.TrimSpace(t.Note + " (fees estimated at 1.12%)")
	}
	if len(t.Note) > 500 {
		t.Note = t.Note[:500]
	}
	return t, nil
}

func (s *Server) handleAddPortfolioTrade(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid portfolio id")
		return
	}
	var body tradeBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	t, err := validTrade(body, tz.Today())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := repo.AddPortfolioTrade(r.Context(), uid, id, t)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeletePortfolioTrade(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok1 := pathID(r, "id")
	tid, ok2 := pathID(r, "tid")
	if !ok1 || !ok2 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := repo.DeletePortfolioTrade(r.Context(), uid, id, tid); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": tid})
}

func (s *Server) handleMovePortfolioSymbol(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid portfolio id")
		return
	}
	var body struct {
		Symbol string `json:"symbol"`
		To     int64  `json:"toPortfolioId"`
	}
	if err := decodeJSON(r, &body); err != nil || body.To <= 0 || portfolio.NormalizeSymbol(body.Symbol) == "" {
		writeError(w, http.StatusBadRequest, "symbol and toPortfolioId are required")
		return
	}
	n, err := repo.MoveSymbol(r.Context(), uid, id, body.To, portfolio.NormalizeSymbol(body.Symbol))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"moved": n})
}

// ---- corporate actions ----

func (s *Server) handleAddPortfolioAction(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid portfolio id")
		return
	}
	var body struct {
		Symbol  string   `json:"symbol"`
		Kind    string   `json:"kind"`
		ExDate  string   `json:"exDate"`
		PayDate string   `json:"payDate"`
		DPS     *float64 `json:"dps"`
		// Ratio terms: "newShares for every heldShares" (bonus, rights,
		// scrip) or "resultingShares per heldShares" (split).
		New    *float64 `json:"newShares"`
		Held   *float64 `json:"heldShares"`
		Price  *float64 `json:"price"`
		Shares *float64 `json:"shares"`
		WHTPct *float64 `json:"whtPct"`
		Note   string   `json:"note"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	a, err := manualAction(body.Symbol, body.Kind, body.ExDate, body.PayDate, body.DPS, body.New, body.Held, body.Price, body.Shares, body.WHTPct, body.Note, tz.Today())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ins, err := repo.InsertPortfolioActions(r.Context(), uid, id, []portfolio.Action{a})
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	if len(ins) == 0 {
		writeError(w, http.StatusNotFound, "portfolio not found")
		return
	}
	writeJSON(w, http.StatusCreated, ins[0])
}

func positive(p *float64) bool { return p != nil && *p > 0 && !math.IsInf(*p, 0) }

// manualAction validates a hand-recorded corporate action and converts the
// announced ratio ("1 new for every 10 held") into stored terms.
func manualAction(sym, kind, ex, pay string, dps, newSh, held, price, shares, wht *float64, note, today string) (portfolio.Action, error) {
	a := portfolio.Action{Symbol: portfolio.NormalizeSymbol(sym), Kind: kind, Status: portfolio.StatusApplied, Note: strings.TrimSpace(note)}
	if a.Symbol == "" {
		return a, errors.New("a valid CSE symbol is required")
	}
	exISO, ok := portfolio.ParseDate(ex, "dmy", "")
	if !ok {
		return a, errors.New("exDate must be a valid date")
	}
	a.ExDate = exISO
	if pay != "" {
		p, ok := portfolio.ParseDate(pay, "dmy", "")
		if !ok || p < exISO {
			return a, errors.New("payDate must be a valid date on or after the ex date")
		}
		a.PayDate = p
	}
	if wht != nil && (*wht < 0 || *wht > 100) {
		return a, errors.New("whtPct must be between 0 and 100")
	}
	a.WHTPct = wht
	switch kind {
	case portfolio.KindCashDividend:
		if !positive(dps) {
			return a, errors.New("dps (dividend per share) is required")
		}
		a.DPS = dps
	case portfolio.KindScripDividend:
		if !positive(newSh) || !positive(held) || !positive(price) {
			return a, errors.New("scrip needs newShares, heldShares and the issue price")
		}
		r := *held / *newSh
		a.RatioHeld, a.Price = &r, price
	case portfolio.KindSplit:
		if !positive(newSh) || !positive(held) {
			return a, errors.New("split needs resulting shares (newShares) per heldShares, for example 3 per 1")
		}
		f := *newSh / *held
		a.Factor = &f
	case portfolio.KindBonus:
		if !positive(newSh) || !positive(held) {
			return a, errors.New("bonus issue needs newShares for every heldShares")
		}
		f := 1 + *newSh / *held
		a.Factor = &f
	case portfolio.KindRights:
		if !positive(price) {
			return a, errors.New("rights need the subscription price")
		}
		a.Price = price
		switch {
		case positive(shares):
			if *shares != math.Trunc(*shares) {
				return a, errors.New("subscribed shares must be a whole number")
			}
			a.Shares = shares
		case positive(newSh) && positive(held):
			f := *newSh / *held
			a.Factor = &f
		default:
			return a, errors.New("rights need the shares subscribed, or newShares for every heldShares for the full entitlement")
		}
	default:
		return a, fmt.Errorf("kind must be one of %s, %s, %s, %s, %s", portfolio.KindCashDividend, portfolio.KindScripDividend,
			portfolio.KindSplit, portfolio.KindBonus, portfolio.KindRights)
	}
	if len(a.Note) > 500 {
		a.Note = a.Note[:500]
	}
	return a, nil
}

func (s *Server) handleUpdatePortfolioAction(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok1 := pathID(r, "id")
	aid, ok2 := pathID(r, "aid")
	if !ok1 || !ok2 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Status string          `json:"status"` // applied | reversed
		WHTPct json.RawMessage `json:"whtPct"` // number, or null for the portfolio rate
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	var a portfolio.Action
	var err error
	if body.Status != "" {
		if body.Status != portfolio.StatusApplied && body.Status != portfolio.StatusReversed {
			writeError(w, http.StatusBadRequest, "status must be applied or reversed")
			return
		}
		if a, err = repo.SetPortfolioActionStatus(r.Context(), uid, id, aid, body.Status); err != nil {
			writeRepoErr(w, err)
			return
		}
	}
	if len(body.WHTPct) > 0 {
		var wht *float64
		if string(body.WHTPct) != "null" {
			var v float64
			if err := json.Unmarshal(body.WHTPct, &v); err != nil || v < 0 || v > 100 {
				writeError(w, http.StatusBadRequest, "whtPct must be between 0 and 100, or null")
				return
			}
			wht = &v
		}
		if a, err = repo.SetPortfolioActionWHT(r.Context(), uid, id, aid, wht); err != nil {
			writeRepoErr(w, err)
			return
		}
	}
	if a.ID == 0 {
		writeError(w, http.StatusBadRequest, "nothing to change: send status and/or whtPct")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeletePortfolioAction(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok1 := pathID(r, "id")
	aid, ok2 := pathID(r, "aid")
	if !ok1 || !ok2 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := repo.DeletePortfolioAction(r.Context(), uid, id, aid); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found (automatic actions are reversed, not deleted)")
			return
		}
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": aid})
}

// ---- imports ----

const maxImportBytes = 5 << 20

type importPlan struct {
	parsed  portfolio.ParsedFile
	trades  []portfolio.TradePreview
	sync    []portfolio.SyncLine
	unknown []string
}

func (s *Server) knownSymbol(sym string) bool {
	_, ok := s.store.StockBySymbol(sym)
	return ok
}

// planImport parses an uploaded broker file and compares it with the book.
func (s *Server) planImport(ctx context.Context, repo *db.Repo, uid string, bk *book, data []byte, format string) (*importPlan, error) {
	parsed, err := portfolio.ParseBrokerFile(data, format, bk.today)
	if err != nil {
		return nil, err
	}
	plan := &importPlan{parsed: parsed}
	seen := map[string]bool{}
	check := func(sym string) {
		if !seen[sym] && len(s.store.Stocks()) > 0 && !s.knownSymbol(sym) {
			plan.unknown = append(plan.unknown, sym)
		}
		seen[sym] = true
	}
	if parsed.Kind == portfolio.KindTrades {
		refs, err := repo.ImportRefs(ctx, uid, bk.p.ID)
		if err != nil {
			return nil, err
		}
		plan.trades = portfolio.PreviewTrades(parsed.Trades, refs)
		for _, t := range parsed.Trades {
			check(t.Symbol)
		}
	} else {
		plan.sync = portfolio.SyncDiff(bk.res.Positions, parsed.Holdings)
		for _, h := range parsed.Holdings {
			check(h.Symbol)
		}
	}
	return plan, nil
}

func (p *importPlan) view() map[string]any {
	counts := map[string]int{}
	for _, t := range p.trades {
		counts[t.Status]++
	}
	for _, l := range p.sync {
		counts[l.Action]++
	}
	trades := p.trades
	if trades == nil {
		trades = []portfolio.TradePreview{}
	}
	sync := p.sync
	if sync == nil {
		sync = []portfolio.SyncLine{}
	}
	return map[string]any{
		"format":         p.parsed.Format,
		"formatLabel":    portfolio.FormatLabels[p.parsed.Format],
		"kind":           p.parsed.Kind,
		"dateOrder":      p.parsed.DateOrder,
		"trades":         trades,
		"sync":           sync,
		"skipped":        p.parsed.Skipped,
		"warnings":       p.parsed.Warnings,
		"unknownSymbols": nonNil(p.unknown),
		"counts":         counts,
	}
}

func readUpload(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	data, err := io.ReadAll(io.LimitReader(r.Body, maxImportBytes+1))
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "send the broker file as the request body")
		return nil, false
	}
	if len(data) > maxImportBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file larger than 5 MB")
		return nil, false
	}
	return data, true
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	repo, uid, bk, ok := s.bookFromRequest(w, r, false)
	if !ok {
		return
	}
	data, ok := readUpload(w, r)
	if !ok {
		return
	}
	plan, err := s.planImport(r.Context(), repo, uid, bk, data, r.URL.Query().Get("format"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan.view())
}

func (s *Server) handleImportApply(w http.ResponseWriter, r *http.Request) {
	repo, uid, bk, ok := s.bookFromRequest(w, r, false)
	if !ok {
		return
	}
	data, ok := readUpload(w, r)
	if !ok {
		return
	}
	plan, err := s.planImport(r.Context(), repo, uid, bk, data, r.URL.Query().Get("format"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res := plan.view()
	if plan.parsed.Kind == portfolio.KindTrades {
		var rows []portfolio.ImportedTrade
		for _, t := range plan.trades {
			if t.Status != "duplicate" {
				rows = append(rows, t.ImportedTrade)
			}
		}
		out, err := repo.ApplyImportedTrades(r.Context(), uid, bk.p.ID, importSource(plan.parsed.Format), rows)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		out.Duplicates += len(plan.trades) - len(rows)
		res["applied"] = out
	} else {
		date := strings.TrimSpace(r.URL.Query().Get("date"))
		if date == "" {
			date = bk.today
		}
		iso, ok := portfolio.ParseDate(date, "dmy", bk.today)
		if !ok {
			writeError(w, http.StatusBadRequest, "date must be a valid date not in the future")
			return
		}
		trades := portfolio.SyncTrades(plan.sync, iso)
		if len(bk.trades) == 0 {
			for i := range trades {
				trades[i].Source = "opening"
				trades[i].Note = "Opening position from " + portfolio.FormatLabels[plan.parsed.Format]
			}
		}
		n, err := repo.AddPortfolioTrades(r.Context(), uid, bk.p.ID, trades)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		res["applied"] = map[string]any{"adjustments": n, "date": iso}
	}
	writeJSON(w, http.StatusOK, res)
}

func importSource(format string) string {
	switch format {
	case portfolio.FormatATradBlotter, portfolio.FormatATradPortfolio:
		return "atrad"
	case portfolio.FormatJBS:
		return "jbs"
	case portfolio.FormatCSETrades:
		return "cse"
	}
	return "import"
}

func (s *Server) handleImportTemplate(w http.ResponseWriter, r *http.Request) {
	name, body := "cse-monitor-trades-template.csv", portfolio.TemplateTradesCSV
	if r.URL.Query().Get("kind") == "holdings" {
		name, body = "cse-monitor-holdings-template.csv", portfolio.TemplateHoldingsCSV
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = io.WriteString(w, body)
}

// ---- history, analytics, statement, events ----

// tradingDates returns the market calendar from a date on: ASPI's stored
// daily closes, or the union of candle dates when no index history exists.
func tradingDates(aspi []db.IndexDailyRow, closes map[string]map[string]float64) []string {
	set := map[string]bool{}
	for _, row := range aspi {
		set[row.Date] = true
	}
	if len(set) == 0 {
		for _, m := range closes {
			for d := range m {
				set[d] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

type historyData struct {
	points  []portfolio.HistoryPoint
	indices map[string][]db.IndexDailyRow
	from    string
}

func (s *Server) bookHistory(ctx context.Context, repo *db.Repo, bk *book, days int) (*historyData, error) {
	hd := &historyData{indices: map[string][]db.IndexDailyRow{}}
	if len(bk.trades) == 0 {
		hd.points = []portfolio.HistoryPoint{}
		return hd, nil
	}
	first := bk.trades[0].Date
	for _, a := range bk.actions {
		if a.ExDate < first {
			first = a.ExDate
		}
	}
	hd.from = first
	if days > 0 {
		if lim := time.Now().AddDate(0, 0, -days).Format("2006-01-02"); lim > hd.from {
			hd.from = lim
		}
	}
	// Prices are needed from the first trade so carried-forward closes are right.
	closes, err := repo.ClosesSince(ctx, tradedSymbols(bk.trades), first)
	if err != nil {
		return nil, err
	}
	for _, code := range []string{"ASPI", "SL20"} {
		rows, err := repo.GetIndexHistory(ctx, code, first)
		if err != nil {
			return nil, err
		}
		hd.indices[code] = rows
	}
	pts := portfolio.History(bk.trades, bk.actions, tradingDates(hd.indices["ASPI"], closes), closes, bk.p.EffectiveWHT())
	start := 0
	for start < len(pts) && pts[start].Date < hd.from {
		start++
	}
	hd.points = pts[start:]
	return hd, nil
}

func historyDays(r *http.Request) int {
	if n, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && n >= 30 && n <= 3700 {
		return n
	}
	return 0 // whole ledger
}

func (s *Server) handlePortfolioBookHistory(w http.ResponseWriter, r *http.Request) {
	repo, _, bk, ok := s.bookFromRequest(w, r, true)
	if !ok {
		return
	}
	hd, err := s.bookHistory(r.Context(), repo, bk, historyDays(r))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	resp := map[string]any{"portfolio": viewPortfolio(bk.p), "series": hd.points,
		"basis": "Daily close of every holding from stored CSE candles, replaying the ledger and corporate actions; a missing close carries the last known price forward."}
	if len(bk.trades) == 0 {
		resp["empty"] = true
		resp["reason"] = "No trades recorded in this portfolio yet. Value history starts at the first recorded trade; it is never back-projected from current holdings."
	}
	writeJSON(w, http.StatusOK, resp)
}

func periodsPerYear(aspi []db.IndexDailyRow) float64 {
	if len(aspi) < 2 {
		return 242
	}
	last, err := time.Parse("2006-01-02", aspi[len(aspi)-1].Date)
	if err != nil {
		return 242
	}
	cut := last.AddDate(-1, 0, 0).Format("2006-01-02")
	n := 0
	for _, row := range aspi {
		if row.Date > cut {
			n++
		}
	}
	first, _ := time.Parse("2006-01-02", aspi[0].Date)
	if last.Sub(first) < 330*24*time.Hour || n < 150 {
		return 242
	}
	return float64(n)
}

type benchPoint struct {
	Date      string   `json:"date"`
	Portfolio *float64 `json:"portfolio"` // time-weighted index, 100 at start
	ASPI      *float64 `json:"aspi"`
	SL20      *float64 `json:"sl20"`
}

func indexMap(rows []db.IndexDailyRow) (map[string]float64, []string, []float64) {
	m := map[string]float64{}
	var ds []string
	var cs []float64
	for _, r := range rows {
		m[r.Date] = r.Close
		ds = append(ds, r.Date)
		cs = append(cs, r.Close)
	}
	return m, ds, cs
}

func (s *Server) handlePortfolioAnalytics(w http.ResponseWriter, r *http.Request) {
	repo, _, bk, ok := s.bookFromRequest(w, r, true)
	if !ok {
		return
	}
	ctx := r.Context()
	sum := bk.summary(s)
	byStock, bySector := portfolio.Allocation(sum.Holdings)
	official := 0.0
	for _, h := range sum.Holdings {
		if h.SectorSource == cse.SectorSourceCSE {
			official += h.MarketValue
		}
	}
	hd, err := s.bookHistory(ctx, repo, bk, historyDays(r))
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	rf, err := repo.LatestRiskFreeRate(ctx)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	var rfPct *float64
	if rf != nil {
		v := rf.RatePct
		rfPct = &v
	}
	dates, rets := portfolio.DailyReturns(hd.points)
	ppy := periodsPerYear(hd.indices["ASPI"])
	risk := map[string]portfolio.RiskMetrics{}
	bench := []benchPoint{}
	aspiM, aspiD, aspiC := indexMap(hd.indices["ASPI"])
	sl20M, sl20D, sl20C := indexMap(hd.indices["SL20"])
	risk["ASPI"] = portfolio.ComputeRisk(dates, rets, portfolio.IndexReturns(aspiD, aspiC), ppy, rfPct)
	risk["SL20"] = portfolio.ComputeRisk(dates, rets, portfolio.IndexReturns(sl20D, sl20C), ppy, rfPct)

	// Rebased series: portfolio time-weighted index and both indices = 100
	// at the first day the portfolio held shares.
	retByDate := map[string]float64{}
	for i, d := range dates {
		retByDate[d] = rets[i]
	}
	var base0 string
	for _, p := range hd.points {
		if p.MarketValue > 0 {
			base0 = p.Date
			break
		}
	}
	if base0 != "" {
		wealth := 100.0
		a0, s0 := aspiM[base0], sl20M[base0]
		for _, p := range hd.points {
			if p.Date < base0 {
				continue
			}
			if r, ok := retByDate[p.Date]; ok {
				wealth *= 1 + r
			}
			pt := benchPoint{Date: p.Date}
			v := portfolio.Round2(wealth)
			pt.Portfolio = &v
			if c, ok := aspiM[p.Date]; ok && a0 > 0 {
				x := portfolio.Round2(c / a0 * 100)
				pt.ASPI = &x
			}
			if c, ok := sl20M[p.Date]; ok && s0 > 0 {
				x := portfolio.Round2(c / s0 * 100)
				pt.SL20 = &x
			}
			bench = append(bench, pt)
		}
	}
	// Best and worst holdings by unrealised return.
	ranked := append([]portfolio.Holding(nil), sum.Holdings...)
	sort.Slice(ranked, func(i, j int) bool { return pctOr(ranked[i].UnrealisedPct) > pctOr(ranked[j].UnrealisedPct) })
	officialPct := 0.0
	if sum.Totals.MarketValue > 0 {
		officialPct = portfolio.Round2(official / sum.Totals.MarketValue * 100)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"portfolio":         viewPortfolio(bk.p),
		"totals":            sum.Totals,
		"byStock":           byStock,
		"bySector":          bySector,
		"officialSectorPct": officialPct,
		"sectorBasis":       "GICS industry group from the CSE company profile; holdings without one use the fallback mapping and are flagged in the security master.",
		"benchmark":         bench,
		"risk":              risk,
		"riskFree":          rf,
		"periodsPerYear":    ppy,
		"ranked":            ranked,
		"riskBasis":         "Daily time-weighted returns from the value history (purchases and sales are cash flows, cash dividends are income). Volatility is annualised with the number of CSE sessions in the last year of ASPI history; Sharpe uses the CBSL risk-free rate shown.",
		"empty":             len(bk.trades) == 0,
	})
}

func pctOr(p *float64) float64 {
	if p == nil {
		return math.Inf(-1)
	}
	return *p
}

func (s *Server) handlePortfolioStatement(w http.ResponseWriter, r *http.Request) {
	_, _, bk, ok := s.bookFromRequest(w, r, true)
	if !ok {
		return
	}
	year := portfolio.TaxYearOf(bk.today)
	if raw := r.URL.Query().Get("year"); raw != "" {
		y, ok := portfolio.ParseTaxYear(raw)
		if !ok {
			writeError(w, http.StatusBadRequest, "year must be the starting year of the year of assessment, for example 2025 for 2025/26")
			return
		}
		year = y
	}
	st := portfolio.BuildStatement(bk.trades, bk.actions, year, bk.p.EffectiveWHT())
	if r.URL.Query().Get("format") == "csv" {
		name := fmt.Sprintf("activity-statement-%s-%s.csv", strings.ReplaceAll(year.Label, "/", "-"), safeFileName(bk.p.Name))
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		_, _ = w.Write(st.CSV())
		return
	}
	years := []portfolio.TaxYear{}
	if len(bk.trades) > 0 {
		firstY := portfolio.TaxYearOf(bk.trades[0].Date)
		lastY := portfolio.TaxYearOf(bk.today)
		y0, _ := strconv.Atoi(firstY.From[:4])
		y1, _ := strconv.Atoi(lastY.From[:4])
		for y := y1; y >= y0; y-- {
			years = append(years, portfolio.TaxYearStarting(y))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"portfolio": viewPortfolio(bk.p), "statement": st, "years": years})
}

func safeFileName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "portfolio"
	}
	return b.String()
}

type upcomingDividend struct {
	Symbol         string   `json:"symbol"`
	Kind           string   `json:"kind"`
	Period         string   `json:"period"`
	XDDate         string   `json:"xdDate,omitempty"`
	PaymentDate    string   `json:"paymentDate,omitempty"`
	DPS            *float64 `json:"dps,omitempty"`
	Shares         float64  `json:"shares"`
	EstimatedGross *float64 `json:"estimatedGross"`
	EstimatedNet   *float64 `json:"estimatedNet"`
	EstimatedScrip *float64 `json:"estimatedScripShares,omitempty"`
	WHTPct         float64  `json:"whtPct"`
	Status         string   `json:"status"` // declared (XD ahead) | receivable (XD passed, unpaid)
	Basis          string   `json:"basis"`
}

func (s *Server) handlePortfolioEvents(w http.ResponseWriter, r *http.Request) {
	repo, _, bk, ok := s.bookFromRequest(w, r, true)
	if !ok {
		return
	}
	ctx := r.Context()
	held := map[string]float64{}
	for sym, p := range bk.res.Positions {
		if p.Shares > 0 {
			held[sym] = p.Shares
		}
	}
	codes := map[string]bool{}
	for sym := range held {
		codes[portfolio.CompanyCode(sym)] = true
	}
	wht := bk.p.EffectiveWHT()
	upcoming := []upcomingDividend{}
	// Declared dividends with an ex date ahead: estimated from current shares.
	for sym, sh := range held {
		evs, err := repo.ListDividendHistory(ctx, portfolio.CompanyCode(sym))
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		class := portfolio.ShareClass(sym)
		for _, ev := range evs {
			if ev.XDDate == "" || ev.XDDate <= bk.today {
				continue
			}
			u := upcomingDividend{Symbol: sym, Kind: ev.Kind, Period: strings.ReplaceAll(ev.PeriodType, "_", " "), XDDate: ev.XDDate,
				PaymentDate: ev.PaymentDate, Shares: sh, WHTPct: wht, Status: "declared",
				Basis: fmt.Sprintf("Estimated from the %s shares held today; entitlement is fixed by the shares held before the XD date.", strconv.FormatFloat(sh, 'f', -1, 64))}
			if ev.WHTPct != nil {
				u.WHTPct = *ev.WHTPct
			}
			if ev.Kind == "cash" {
				dps := ev.DPSFor(class)
				if dps == nil {
					continue
				}
				u.DPS = dps
				g := portfolio.Round2(sh * *dps)
				n := portfolio.Round2(g * (1 - u.WHTPct/100))
				u.EstimatedGross, u.EstimatedNet = &g, &n
			} else {
				ratio, _ := portfolio.ScripTerms(ev, class)
				if ratio == nil || *ratio <= 0 {
					continue
				}
				u.DPS = ev.DPSFor(class)
				n := math.Floor(sh / *ratio)
				u.EstimatedScrip = &n
			}
			upcoming = append(upcoming, u)
		}
	}
	// Dividends already earned but not yet paid.
	for _, e := range bk.res.Entries {
		if e.Type == portfolio.KindCashDividend && e.Pending && e.Entitled && e.Status != portfolio.StatusReversed {
			g, n := portfolio.Round2(e.Gross), portfolio.Round2(e.Net)
			dps := e.Price
			upcoming = append(upcoming, upcomingDividend{Symbol: e.Symbol, Kind: "cash", XDDate: e.Date, PaymentDate: e.PayDate,
				DPS: &dps, Shares: e.Before, EstimatedGross: &g, EstimatedNet: &n, WHTPct: e.WHTPct, Status: "receivable",
				Basis: "Entitled at the XD date; payment pending."})
		}
	}
	sort.Slice(upcoming, func(i, j int) bool {
		di, dj := upcoming[i].PaymentDate, upcoming[j].PaymentDate
		if di == "" {
			di = upcoming[i].XDDate
		}
		if dj == "" {
			dj = upcoming[j].XDDate
		}
		return di < dj
	})
	var estNet float64
	for _, u := range upcoming {
		if u.EstimatedNet != nil {
			estNet += *u.EstimatedNet
		}
	}

	// Announcements and filings for held companies (the feed's recent window).
	annc, reports := s.store.Announcements()
	since := time.Now().AddDate(0, 0, -90).Format("2006-01-02")
	updates := []map[string]any{}
	for _, a := range annc {
		sym := strings.ToUpper(a.Symbol)
		if sym == "" || !codes[portfolio.CompanyCode(sym)] {
			continue
		}
		if a.DateISO != "" && a.DateISO < since {
			continue
		}
		updates = append(updates, map[string]any{"kind": "announcement", "date": a.DateISO, "symbol": sym, "title": a.Category,
			"detail": a.Remarks, "id": a.AnnouncementID, "company": a.Company})
	}
	for _, f := range reports {
		sym := strings.ToUpper(f.Symbol)
		if sym == "" || !codes[portfolio.CompanyCode(sym)] {
			continue
		}
		updates = append(updates, map[string]any{"kind": "filing", "date": f.DateISO, "symbol": sym, "title": f.Title,
			"url": f.PDFURL, "company": f.Company})
	}
	calendar := []cse.CalendarEvent{}
	for _, ev := range s.store.CorporateCalendar() {
		sym := strings.ToUpper(ev.Symbol)
		if sym != "" && codes[portfolio.CompanyCode(sym)] && ev.DateISO >= bk.today {
			calendar = append(calendar, ev)
		}
	}
	sort.Slice(updates, func(i, j int) bool { return fmt.Sprint(updates[i]["date"]) > fmt.Sprint(updates[j]["date"]) })
	writeJSON(w, http.StatusOK, map[string]any{
		"portfolio":          viewPortfolio(bk.p),
		"asOf":               bk.today,
		"upcomingDividends":  upcoming,
		"estimatedNetIncome": portfolio.Round2(estNet),
		"updates":            updates,
		"calendar":           calendar,
		"heldSymbols":        len(held),
		"basis":              "Dividends from the CSE announcement history; announcements and filings from the live CSE feed (recent window only).",
	})
}
