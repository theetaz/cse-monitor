package api

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/worldmkt"
)

// Phase 4 extras (roadmap 4.4 and 4.6): the world markets and FX board, food
// prices and tourism, trade partners, and a user's private broker-call notes.
func (s *Server) registerExtrasRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/world/board", s.handleWorldBoard)
	m.HandleFunc("GET /api/v1/world/food-tourism", s.handleWorldFoodTourism)
	m.HandleFunc("GET /api/v1/world/trade", s.handleWorldTrade)
	m.HandleFunc("GET /api/v1/broker-calls", s.handleListBrokerCalls)
	m.HandleFunc("POST /api/v1/broker-calls", s.handleCreateBrokerCall)
	m.HandleFunc("POST /api/v1/broker-calls/{id}", s.handleUpdateBrokerCall)
	m.HandleFunc("DELETE /api/v1/broker-calls/{id}", s.handleDeleteBrokerCall)
	s.registerPublicPages()
}

func (s *Server) worldService(w http.ResponseWriter) *worldmkt.Service {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required for world market data")
		return nil
	}
	return worldmkt.NewService(repo, nil)
}

func (s *Server) handleWorldBoard(w http.ResponseWriter, r *http.Request) {
	svc := s.worldService(w)
	if svc == nil {
		return
	}
	b, err := svc.Board(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleWorldFoodTourism(w http.ResponseWriter, r *http.Request) {
	svc := s.worldService(w)
	if svc == nil {
		return
	}
	v, err := svc.FoodTourism(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=600")
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleWorldTrade(w http.ResponseWriter, r *http.Request) {
	svc := s.worldService(w)
	if svc == nil {
		return
	}
	v, err := svc.Trade(r.Context(), s.listedUniverse(), 15)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=600")
	writeJSON(w, http.StatusOK, v)
}

// listedUniverse returns ordinary share lines with their industry group and
// market capitalisation from the latest snapshot.
func (s *Server) listedUniverse() []worldmkt.ListedCompany {
	ref := s.store.RefData()
	var out []worldmkt.ListedCompany
	for _, q := range s.store.Stocks() {
		if !strings.HasSuffix(q.Symbol, ".N0000") || q.MarketCap <= 0 {
			continue
		}
		sector := q.Sector
		if ref != nil {
			if sec, ok := ref.Security(q.Symbol); ok && sec.Sector != "" {
				sector = sec.Sector
			}
		}
		out = append(out, worldmkt.ListedCompany{Symbol: q.Symbol, Name: q.Name, Sector: sector, MarketCap: q.MarketCap})
	}
	return out
}

// ---- broker calls (X8): a user's private notes on brokers' research calls ----

// BrokerRatings are the accepted rating values.
var BrokerRatings = []string{"buy", "accumulate", "hold", "reduce", "sell", "not_rated"}

type brokerCallInput struct {
	Symbol      string   `json:"symbol"`
	Broker      string   `json:"broker"`
	Rating      string   `json:"rating"`
	TargetPrice *float64 `json:"targetPrice"`
	PriceAtCall *float64 `json:"priceAtCall"`
	CallDate    string   `json:"callDate"`
	Horizon     string   `json:"horizon"`
	SourceURL   string   `json:"sourceUrl"`
	Note        string   `json:"note"`
}

var errBrokerCall = errors.New("invalid broker call")

// cseSymbolRe matches a full CSE symbol such as "JKH.N0000".
var cseSymbolRe = regexp.MustCompile(`^[A-Z0-9&\-]{1,12}\.[A-Z][0-9]{4}$`)

// cleanBrokerCall validates and normalises a broker call. today is the
// current Colombo date (YYYY-MM-DD).
func cleanBrokerCall(in brokerCallInput, symbol, today string) (db.BrokerCall, error) {
	bad := func(msg string) (db.BrokerCall, error) {
		return db.BrokerCall{}, fmt.Errorf("%w: %s", errBrokerCall, msg)
	}
	c := db.BrokerCall{Symbol: symbol}
	if c.Symbol == "" || !cseSymbolRe.MatchString(c.Symbol) {
		return bad("symbol is not a CSE symbol")
	}
	c.Broker = strings.Join(strings.Fields(in.Broker), " ")
	if c.Broker == "" || len([]rune(c.Broker)) > 80 {
		return bad("broker is required (at most 80 characters)")
	}
	c.Rating = strings.ToLower(strings.TrimSpace(in.Rating))
	okRating := false
	for _, r := range BrokerRatings {
		if r == c.Rating {
			okRating = true
		}
	}
	if !okRating {
		return bad("rating must be one of " + strings.Join(BrokerRatings, ", "))
	}
	for _, p := range []struct {
		name string
		v    *float64
	}{{"targetPrice", in.TargetPrice}, {"priceAtCall", in.PriceAtCall}} {
		if p.v != nil && (math.IsNaN(*p.v) || math.IsInf(*p.v, 0) || *p.v <= 0 || *p.v > 1e7) {
			return bad(p.name + " must be a positive price")
		}
	}
	c.TargetPrice, c.PriceAtCall = in.TargetPrice, in.PriceAtCall
	d, err := time.Parse("2006-01-02", strings.TrimSpace(in.CallDate))
	if err != nil {
		return bad("callDate must be YYYY-MM-DD")
	}
	c.CallDate = d.Format("2006-01-02")
	if c.CallDate < "2000-01-01" || (today != "" && c.CallDate > today) {
		return bad("callDate must be between 2000-01-01 and today")
	}
	c.Horizon = strings.Join(strings.Fields(in.Horizon), " ")
	if len([]rune(c.Horizon)) > 40 {
		return bad("horizon is at most 40 characters")
	}
	c.SourceURL = strings.TrimSpace(in.SourceURL)
	if c.SourceURL != "" {
		u, err := url.Parse(c.SourceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(c.SourceURL) > 500 {
			return bad("sourceUrl must be an http(s) link of at most 500 characters")
		}
	}
	c.Note = strings.TrimSpace(in.Note)
	if len([]rune(c.Note)) > 2000 {
		return bad("note is at most 2000 characters")
	}
	return c, nil
}

// brokerCallView adds live comparisons to a stored call.
type brokerCallView struct {
	db.BrokerCall
	LastPrice     *float64 `json:"lastPrice"`
	UpsidePct     *float64 `json:"upsidePct"`     // (target - last) / last
	SinceCallPct  *float64 `json:"sinceCallPct"`  // (last - priceAtCall) / priceAtCall
	TargetReached *bool    `json:"targetReached"` // last price at or beyond target in the call's direction
}

func viewBrokerCall(c db.BrokerCall, last float64) brokerCallView {
	v := brokerCallView{BrokerCall: c}
	if last <= 0 {
		return v
	}
	lp := last
	v.LastPrice = &lp
	if c.TargetPrice != nil {
		up := math.Round((*c.TargetPrice-last)/last*1e4) / 1e2
		v.UpsidePct = &up
		var reached bool
		switch c.Rating {
		case "sell", "reduce":
			reached = last <= *c.TargetPrice
		default:
			reached = last >= *c.TargetPrice
		}
		v.TargetReached = &reached
	}
	if c.PriceAtCall != nil {
		sc := math.Round((last-*c.PriceAtCall)/(*c.PriceAtCall)*1e4) / 1e2
		v.SinceCallPct = &sc
	}
	return v
}

func (s *Server) lastPrice(sym string) float64 {
	if q, ok := s.store.FindStock(sym); ok {
		if q.Price > 0 {
			return q.Price
		}
		return q.PrevClose
	}
	return 0
}

func colomboToday() string {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+1800)
	}
	return time.Now().In(loc).Format("2006-01-02")
}

func writeBrokerErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errBrokerCall):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrBrokerCallLimit):
		writeError(w, http.StatusConflict, fmt.Sprintf("you can keep at most %d broker calls; delete some first", db.MaxBrokerCallsPerUser))
	default:
		writeRepoErr(w, err)
	}
}

func (s *Server) handleListBrokerCalls(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	sym := ""
	if raw := r.URL.Query().Get("symbol"); raw != "" {
		sym = s.resolveSymbol(raw)
	}
	resp := map[string]any{"personal": false, "calls": []brokerCallView{}, "ratings": BrokerRatings,
		"note": "Your own private record of brokers' calls. Not shared, not verified and not advice."}
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	calls, err := repo.ListBrokerCalls(r.Context(), uid, sym)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	views := make([]brokerCallView, 0, len(calls))
	for _, c := range calls {
		views = append(views, viewBrokerCall(c, s.lastPrice(c.Symbol)))
	}
	resp["personal"], resp["calls"] = true, views
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCreateBrokerCall(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var in brokerCallInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	c, err := cleanBrokerCall(in, s.resolveSymbol(in.Symbol), colomboToday())
	if err != nil {
		writeBrokerErr(w, err)
		return
	}
	saved, err := repo.CreateBrokerCall(r.Context(), uid, c)
	if err != nil {
		writeBrokerErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, viewBrokerCall(saved, s.lastPrice(saved.Symbol)))
}

func (s *Server) handleUpdateBrokerCall(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in brokerCallInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	c, err := cleanBrokerCall(in, s.resolveSymbol(in.Symbol), colomboToday())
	if err != nil {
		writeBrokerErr(w, err)
		return
	}
	saved, err := repo.UpdateBrokerCall(r.Context(), uid, id, c)
	if err != nil {
		writeBrokerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, viewBrokerCall(saved, s.lastPrice(saved.Symbol)))
}

func (s *Server) handleDeleteBrokerCall(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := repo.DeleteBrokerCall(r.Context(), uid, id); err != nil {
		writeBrokerErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
