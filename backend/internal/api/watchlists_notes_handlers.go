package api

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
)

// maxNoteBytes caps a private stock note (Pal allows 200 KB of rich text;
// plain text is far smaller).
const maxNoteBytes = 100 << 10

func (s *Server) registerWatchlistNoteRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/watchlists", s.handleListWatchlists)
	m.HandleFunc("POST /api/v1/watchlists", s.handleCreateWatchlist)
	m.HandleFunc("POST /api/v1/watchlists/{id}", s.handleUpdateWatchlist)
	m.HandleFunc("DELETE /api/v1/watchlists/{id}", s.handleDeleteWatchlistList)
	m.HandleFunc("POST /api/v1/watchlists/{id}/symbols", s.handleAddWatchlistSymbol)
	m.HandleFunc("DELETE /api/v1/watchlists/{id}/symbols/{symbol}", s.handleRemoveWatchlistSymbol)
	m.HandleFunc("GET /api/v1/notes", s.handleListNotes)
	m.HandleFunc("GET /api/v1/notes/{symbol}", s.handleGetNote)
	m.HandleFunc("POST /api/v1/notes/{symbol}", s.handleSaveNote)
	m.HandleFunc("DELETE /api/v1/notes/{symbol}", s.handleDeleteNote)
	m.HandleFunc("GET /api/v1/compare", s.handleCompare)
}

// ---- watchlists ----

func (s *Server) handleListWatchlists(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"watchlists": []db.Watchlist{{Name: "Main", IsDefault: true, Symbols: db.DefaultWatchlist}}, "personal": false})
		return
	}
	lists, err := repo.ListWatchlists(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"watchlists": lists, "personal": true})
}

func (s *Server) handleCreateWatchlist(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Name    string   `json:"name"`
		Symbols []string `json:"symbols"`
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
	wl, err := repo.CreateWatchlist(r.Context(), uid, name)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	for _, raw := range body.Symbols {
		if sym := portfolio.NormalizeSymbol(raw); sym != "" {
			if err := repo.AddToWatchlist(r.Context(), uid, wl.ID, sym); err != nil {
				writeRepoErr(w, err)
				return
			}
			wl.Symbols = append(wl.Symbols, sym)
		}
	}
	writeJSON(w, http.StatusCreated, wl)
}

func (s *Server) handleUpdateWatchlist(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	var body struct {
		Name        *string `json:"name"`
		MakeDefault bool    `json:"makeDefault"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.Name != nil {
		n, ok := cleanName(*body.Name)
		if !ok {
			writeError(w, http.StatusBadRequest, "name must be 1 to 60 characters")
			return
		}
		body.Name = &n
	}
	if err := repo.UpdateWatchlist(r.Context(), uid, id, body.Name, body.MakeDefault); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": id})
}

func (s *Server) handleDeleteWatchlistList(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	if err := repo.DeleteWatchlist(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleAddWatchlistSymbol(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid watchlist id")
		return
	}
	var body struct {
		Symbol string `json:"symbol"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	sym := portfolio.NormalizeSymbol(body.Symbol)
	if sym == "" {
		writeError(w, http.StatusBadRequest, "a valid CSE symbol is required")
		return
	}
	if err := repo.AddToWatchlist(r.Context(), uid, id, sym); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"watchlistId": id, "symbol": sym})
}

func (s *Server) handleRemoveWatchlistSymbol(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	sym := portfolio.NormalizeSymbol(r.PathValue("symbol"))
	if !ok || sym == "" {
		writeError(w, http.StatusBadRequest, "invalid watchlist id or symbol")
		return
	}
	if err := repo.RemoveFromWatchlist(r.Context(), uid, id, sym); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"watchlistId": id, "removed": sym})
}

// ---- notes ----

func (s *Server) handleListNotes(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"notes": []db.StockNote{}, "personal": false})
		return
	}
	notes, err := repo.ListStockNotes(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": notes, "personal": true})
}

func (s *Server) handleGetNote(w http.ResponseWriter, r *http.Request) {
	sym := portfolio.NormalizeSymbol(r.PathValue("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "invalid symbol")
		return
	}
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "body": "", "exists": false, "personal": false})
		return
	}
	n, err := repo.GetStockNote(r.Context(), uid, sym)
	if errors.Is(err, db.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "body": "", "exists": false, "personal": true})
		return
	}
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": n.Symbol, "body": n.Body, "exists": true, "personal": true,
		"createdAt": n.CreatedAt, "updatedAt": n.UpdatedAt})
}

func (s *Server) handleSaveNote(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	sym := portfolio.NormalizeSymbol(r.PathValue("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "invalid symbol")
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(body.Body) > maxNoteBytes || !utf8.ValidString(body.Body) {
		writeError(w, http.StatusRequestEntityTooLarge, "notes are limited to 100 KB of text")
		return
	}
	n, err := repo.SaveStockNote(r.Context(), uid, sym, body.Body)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": n.Symbol, "body": n.Body, "exists": n.Body != "", "updatedAt": n.UpdatedAt})
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	sym := portfolio.NormalizeSymbol(r.PathValue("symbol"))
	if sym == "" {
		writeError(w, http.StatusBadRequest, "invalid symbol")
		return
	}
	if _, err := repo.SaveStockNote(r.Context(), uid, sym, ""); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": sym})
}

// ---- compare ----

// CompareSide is one stock in a side-by-side comparison.
type CompareSide struct {
	Symbol       string              `json:"symbol"`
	Name         string              `json:"name"`
	Sector       string              `json:"sector,omitempty"`
	SectorSource string              `json:"sectorSource,omitempty"`
	Price        *float64            `json:"price"`
	PriceSource  string              `json:"priceSource,omitempty"`
	Change       *float64            `json:"change"`
	Pct          *float64            `json:"pct"`
	MarketCap    *float64            `json:"marketCap"`
	Turnover     float64             `json:"turnover"`
	Valuation    map[string]any      `json:"valuation"`
	Fundamentals map[string]any      `json:"fundamentals"`
	Technicals   map[string]any      `json:"technicals"`
	Returns      map[string]*float64 `json:"returns"` // 1M, 3M, 6M, YTD, 1Y price change, per cent
	High52       *float64            `json:"high52w"`
	Low52        *float64            `json:"low52w"`
	Volatility   *float64            `json:"volatility1y"` // annualised, per cent
	Bars         int                 `json:"bars"`
	LastBar      string              `json:"lastBar,omitempty"`
}

// ComparePoint is one date of the rebased price series (100 = first common day).
type ComparePoint struct {
	Date string   `json:"date"`
	A    *float64 `json:"a"`
	B    *float64 `json:"b"`
}

func optF(v float64, ok bool) *float64 {
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	r := math.Round(v*100) / 100
	return &r
}

// priceReturns computes trailing price changes from daily closes (oldest
// first) at calendar offsets from the last bar: the close on or before the
// offset date is the base. Returns nil when history does not reach back.
func priceReturns(bars []cse.ChartPoint) map[string]*float64 {
	out := map[string]*float64{"1M": nil, "3M": nil, "6M": nil, "YTD": nil, "1Y": nil}
	if len(bars) < 2 {
		return out
	}
	last := bars[len(bars)-1]
	lt, err := time.Parse("2006-01-02", last.Date)
	if err != nil {
		return out
	}
	// The base is the last close on or before the cut; when history starts
	// up to 7 days after the cut (a holiday or the first stored session),
	// the first close is used instead.
	base := func(cut string) (float64, bool) {
		var px float64
		found := false
		for _, b := range bars {
			if b.Date > cut {
				break
			}
			px, found = b.Price, true
		}
		if !found {
			if ct, err := time.Parse("2006-01-02", cut); err == nil && bars[0].Date <= ct.AddDate(0, 0, 7).Format("2006-01-02") {
				px, found = bars[0].Price, true
			}
		}
		return px, found && px > 0
	}
	targets := map[string]string{
		"1M":  lt.AddDate(0, -1, 0).Format("2006-01-02"),
		"3M":  lt.AddDate(0, -3, 0).Format("2006-01-02"),
		"6M":  lt.AddDate(0, -6, 0).Format("2006-01-02"),
		"1Y":  lt.AddDate(-1, 0, 0).Format("2006-01-02"),
		"YTD": time.Date(lt.Year()-1, 12, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02"),
	}
	for k, cut := range targets {
		if p, ok := base(cut); ok {
			out[k] = optF((last.Price/p-1)*100, true)
		}
	}
	return out
}

func (s *Server) compareSide(ctx context.Context, repo *db.Repo, sym string, from string) (CompareSide, []cse.ChartPoint) {
	cs := CompareSide{Symbol: sym, Returns: map[string]*float64{}, Valuation: map[string]any{}, Fundamentals: map[string]any{}, Technicals: map[string]any{}}
	q, ok := s.store.StockBySymbol(sym)
	if ok {
		cs.Name, cs.Sector, cs.SectorSource = q.Name, q.Sector, q.SectorSource
		cs.Price = optF(q.Price, q.Price > 0)
		if q.Price > 0 {
			cs.Change, cs.Pct = optF(q.Change, true), optF(q.Pct, true)
		}
		cs.Turnover = q.Turnover
		cs.MarketCap = optF(q.MarketCap, q.MarketCap > 0)
		cs.Valuation["pe"], cs.Valuation["peBasis"] = q.PE, q.PEBasis
		cs.Valuation["pb"], cs.Valuation["pbBasis"] = q.PB, q.PBBasis
		cs.Valuation["dividendYield"], cs.Valuation["dividendYieldBasis"] = q.DividendYield, q.DividendYieldBasis
		cs.Valuation["dpsTtm"] = q.DPSTTM
		cs.Valuation["unverified"] = q.FundamentalsUnverified
		cs.Technicals["rsi14"] = q.RSI14
		cs.Technicals["sma50DiffPct"] = q.SMA50DiffPct
	}
	if cs.Name == "" || cs.Sector == "" {
		pq := s.quoteFor(sym)
		if cs.Name == "" {
			cs.Name = pq.Name
		}
		if cs.Sector == "" {
			cs.Sector, cs.SectorSource = pq.Sector, pq.SectorSource
		}
	}
	if v := s.store.Valuation(sym); v != nil {
		cs.Fundamentals["epsTtm"] = v.EPSTTM
		cs.Fundamentals["epsBasis"] = v.EPSBasis
		cs.Fundamentals["profitTtm"] = v.ProfitTTM
		cs.Fundamentals["navPerShare"] = v.NAVPS
		cs.Fundamentals["navBasis"] = v.NAVBasis
		cs.Fundamentals["roe"] = v.ROE
		cs.Fundamentals["roeBasis"] = v.ROEBasis
		cs.Fundamentals["entity"] = v.Entity
		cs.Fundamentals["unverified"] = v.Unverified
		if v.NAVAsOf != nil {
			cs.Fundamentals["navAsOf"] = v.NAVAsOf.Format("2006-01-02")
		}
		if v.EPSPeriodEnd != nil {
			cs.Fundamentals["epsPeriodEnd"] = v.EPSPeriodEnd.Format("2006-01-02")
		}
	} else {
		cs.Fundamentals["reason"] = "no parsed filings for this company yet"
	}
	var bars []cse.ChartPoint
	if repo != nil {
		bars, _ = repo.GetCandlesSince(ctx, sym, from)
	}
	cs.Bars = len(bars)
	if len(bars) > 0 {
		cs.LastBar = bars[len(bars)-1].Date
		if cs.Price == nil {
			cs.Price = optF(bars[len(bars)-1].Price, bars[len(bars)-1].Price > 0)
			cs.PriceSource = "close " + cs.LastBar
		}
		cs.Returns = priceReturns(bars)
		hi, lo := 0.0, math.Inf(1)
		cut := time.Now().AddDate(-1, 0, 0).Format("2006-01-02")
		var rets []float64
		var prev float64
		for _, b := range bars {
			if b.Date < cut || b.Price <= 0 {
				continue
			}
			hi = math.Max(hi, math.Max(b.High, b.Price))
			if b.Low > 0 {
				lo = math.Min(lo, b.Low)
			}
			lo = math.Min(lo, b.Price)
			if prev > 0 {
				rets = append(rets, b.Price/prev-1)
			}
			prev = b.Price
		}
		cs.High52 = optF(hi, hi > 0)
		cs.Low52 = optF(lo, !math.IsInf(lo, 1))
		if len(rets) >= portfolio.MinRiskObservations {
			m := 0.0
			for _, r := range rets {
				m += r
			}
			m /= float64(len(rets))
			v := 0.0
			for _, r := range rets {
				v += (r - m) * (r - m)
			}
			cs.Volatility = optF(math.Sqrt(v/float64(len(rets)-1))*math.Sqrt(242)*100, true)
		}
	} else {
		for _, k := range []string{"1M", "3M", "6M", "YTD", "1Y"} {
			cs.Returns[k] = nil
		}
	}
	return cs, bars
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	a := portfolio.NormalizeSymbol(s.resolveSymbol(r.URL.Query().Get("a")))
	b := portfolio.NormalizeSymbol(s.resolveSymbol(r.URL.Query().Get("b")))
	if a == "" || b == "" {
		writeError(w, http.StatusBadRequest, "two symbols are required: ?a=JKH&b=COMB")
		return
	}
	if a == b {
		writeError(w, http.StatusBadRequest, "choose two different stocks")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	from := time.Now().AddDate(-1, 0, -10).Format("2006-01-02")
	repo := s.store.Repo()
	sa, barsA := s.compareSide(ctx, repo, a, from)
	sb, barsB := s.compareSide(ctx, repo, b, from)
	ma := map[string]float64{}
	for _, p := range barsA {
		ma[p.Date] = p.Price
	}
	mb := map[string]float64{}
	for _, p := range barsB {
		mb[p.Date] = p.Price
	}
	// Rebase both to 100 on the first date both traded.
	var dates []string
	for d := range ma {
		if _, ok := mb[d]; ok {
			dates = append(dates, d)
		}
	}
	sort.Strings(dates)
	series := []ComparePoint{}
	if len(dates) > 0 {
		a0, b0 := ma[dates[0]], mb[dates[0]]
		all := map[string]bool{}
		for d := range ma {
			all[d] = true
		}
		for d := range mb {
			all[d] = true
		}
		var ds []string
		for d := range all {
			if d >= dates[0] {
				ds = append(ds, d)
			}
		}
		sort.Strings(ds)
		for _, d := range ds {
			pt := ComparePoint{Date: d}
			if v, ok := ma[d]; ok && a0 > 0 {
				pt.A = optF(v/a0*100, true)
			}
			if v, ok := mb[d]; ok && b0 > 0 {
				pt.B = optF(v/b0*100, true)
			}
			series = append(series, pt)
		}
	}
	corr := (*float64)(nil)
	if len(dates) > portfolio.MinRiskObservations {
		var ra, rb []float64
		for i := 1; i < len(dates); i++ {
			pa, pb := ma[dates[i-1]], mb[dates[i-1]]
			if pa > 0 && pb > 0 {
				ra = append(ra, ma[dates[i]]/pa-1)
				rb = append(rb, mb[dates[i]]/pb-1)
			}
		}
		corr = correlation(ra, rb)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"a":           sa,
		"b":           sb,
		"series":      series,
		"commonDays":  len(dates),
		"correlation": corr,
		"basis":       "Prices and multiples from the CSE feed; EPS, NAV and ROE from parsed filings (TTM); returns and 52-week range from stored daily closes. Correlation uses daily returns on days both stocks traded.",
	})
}

func correlation(a, b []float64) *float64 {
	if len(a) < portfolio.MinRiskObservations || len(a) != len(b) {
		return nil
	}
	ma, mb := 0.0, 0.0
	for i := range a {
		ma += a[i]
		mb += b[i]
	}
	ma /= float64(len(a))
	mb /= float64(len(b))
	var c, va, vb float64
	for i := range a {
		c += (a[i] - ma) * (b[i] - mb)
		va += (a[i] - ma) * (a[i] - ma)
		vb += (b[i] - mb) * (b[i] - mb)
	}
	if va <= 0 || vb <= 0 {
		return nil
	}
	return optF(c/math.Sqrt(va*vb), true)
}
