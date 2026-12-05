package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// cseStatutoryFeeRate is the standard CSE equity transaction cost (brokerage
// plus SEC, CSE, CDS and STL levies), 1.12% of consideration.
const cseStatutoryFeeRate = portfolio.FeeRate

// PortfolioHistoryPoint is one daily point on the 400-day portfolio valuation curve.
type PortfolioHistoryPoint struct {
	Date        string  `json:"date"`
	EquityValue float64 `json:"equityValue"`
	CashValue   float64 `json:"cashValue"`
	TotalValue  float64 `json:"totalValue"`
	CostBasis   float64 `json:"costBasis"`
	ReturnPct   float64 `json:"returnPct"`
}

// PaperPosition summarizes an open paper trading position.
type PaperPosition struct {
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	Sector        string  `json:"sector,omitempty"`
	Shares        float64 `json:"shares"`
	AvgCost       float64 `json:"avgCost"`
	LastPrice     float64 `json:"lastPrice"`
	MarketValue   float64 `json:"marketValue"`
	CostBasis     float64 `json:"costBasis"`
	UnrealizedPnL float64 `json:"unrealizedPnl"`
	UnrealizedPct float64 `json:"unrealizedPct"`
}

func (s *Server) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"transactions": []db.PortfolioTransaction{}})
		return
	}
	acct := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("account")))
	if acct != "paper" {
		acct = "real"
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"transactions": []db.PortfolioTransaction{}, "personal": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	items, err := repo.ListTransactions(ctx, uid, acct)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.PortfolioTransaction{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": items})
}

// handleAddTransaction records a trade. Real trades go to the user's default
// portfolio (see /api/v1/portfolios for named portfolios); paper trades use
// /api/v1/paper/orders.
func (s *Server) handleAddTransaction(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		tradeBody
		TradeDate string   `json:"tradeDate"`
		FeesLKR   *float64 `json:"feesLkr"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	tb := body.tradeBody
	if tb.Date == "" {
		tb.Date = body.TradeDate
	}
	if tb.Fees == nil && body.FeesLKR != nil && *body.FeesLKR > 0 {
		tb.Fees = body.FeesLKR
	}
	t, err := validTrade(tb, tz.Today())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	p, err := repo.EnsureDefaultPortfolio(ctx, uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	created, err := repo.AddPortfolioTrade(ctx, uid, p.ID, t)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, db.PortfolioTransaction{ID: created.ID, UserID: uid, AccountType: "real", TradeDate: created.Date,
		Symbol: created.Symbol, Side: created.Side, Shares: created.Shares, Price: created.Price, FeesLKR: created.Fees,
		Source: created.Source, Note: created.Note})
}

func (s *Server) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid transaction id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := repo.DeleteTransaction(ctx, s.currentUserID(r), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// handleImportATrad imports a broker trade file (ATrad blotter, CSE trade
// history, JBS trades or the template) into the default portfolio. Kept for
// older clients; the portfolio desk uses /portfolios/{id}/import/preview and
// /apply, which also handle holdings snapshots.
func (s *Server) handleImportATrad(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	data, ok := readUpload(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := repo.EnsureDefaultPortfolio(ctx, uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	bk, err := s.loadBook(ctx, repo, uid, p, false)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	plan, err := s.planImport(ctx, repo, uid, bk, data, portfolio.FormatAuto)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if plan.parsed.Kind != portfolio.KindTrades {
		writeError(w, http.StatusBadRequest, "this is a holdings file; use the portfolio desk's sync import to preview and apply it")
		return
	}
	var rows []portfolio.ImportedTrade
	for _, t := range plan.trades {
		if t.Status != "duplicate" {
			rows = append(rows, t.ImportedTrade)
		}
	}
	if len(plan.trades) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "no valid trade rows found", "skippedRows": len(plan.parsed.Skipped), "skipped": plan.parsed.Skipped})
		return
	}
	out, err := repo.ApplyImportedTrades(ctx, uid, p.ID, importSource(plan.parsed.Format), rows)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"portfolioId":           p.ID,
		"format":                plan.parsed.Format,
		"importedTransactions":  out.Inserted,
		"updatedTransactions":   out.Updated,
		"duplicateTransactions": out.Duplicates + len(plan.trades) - len(rows),
		"skippedRows":           len(plan.parsed.Skipped),
		"skipped":               plan.parsed.Skipped,
		"warnings":              plan.parsed.Warnings,
	})
}

// handlePortfolioHistory returns the daily valuation of the default real
// portfolio or the paper account. History exists only from the first
// recorded trade: with no ledger the series is empty and the response says
// why (it is never back-projected from current holdings).
func (s *Server) handlePortfolioHistory(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"days": 400, "series": []PortfolioHistoryPoint{}, "empty": true, "reason": "PostgreSQL is not configured"})
		return
	}
	acct := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("account")))
	if acct != "paper" {
		acct = "real"
	}
	days := 400
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 30 && n <= 1200 {
			days = n
		}
	}

	userID := s.currentUserID(r)
	if userID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"account": acct, "days": days, "series": []PortfolioHistoryPoint{}, "personal": false,
			"empty": true, "reason": "No session: start a guest session or sign in to record trades."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if acct == "real" {
		p, err := repo.EnsureDefaultPortfolio(ctx, userID)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		bk, err := s.loadBook(ctx, repo, userID, p, true)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		hd, err := s.bookHistory(ctx, repo, bk, days)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		series := make([]PortfolioHistoryPoint, 0, len(hd.points))
		for _, pt := range hd.points {
			series = append(series, PortfolioHistoryPoint{Date: pt.Date, EquityValue: pt.MarketValue, TotalValue: pt.MarketValue,
				CostBasis: pt.Cost, ReturnPct: pt.ReturnPct})
		}
		resp := map[string]any{"account": acct, "days": days, "portfolioId": p.ID, "series": series}
		if len(bk.trades) == 0 {
			resp["empty"] = true
			resp["reason"] = "No trades recorded yet. Value history starts at the first recorded trade; it is never back-projected from current holdings."
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	txs, _ := repo.ListTransactions(ctx, userID, acct)
	if len(txs) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"account": acct, "days": days, "series": []PortfolioHistoryPoint{},
			"empty": true, "reason": "No paper trades yet."})
		return
	}

	symSet := make(map[string]bool)
	for _, t := range txs {
		symSet[strings.ToUpper(t.Symbol)] = true
	}

	// Fetch historical daily closing prices from TimescaleDB for every portfolio symbol.
	pricesBySymDate := make(map[string]map[string]float64)
	dateSet := make(map[string]bool)

	for sym := range symSet {
		candles, err := repo.GetCandles(ctx, sym, days)
		if err != nil {
			continue
		}
		m := make(map[string]float64, len(candles))
		for _, c := range candles {
			if c.Date != "" && c.Price > 0 {
				m[c.Date] = c.Price
				dateSet[c.Date] = true
			}
		}
		// Ensure today's live spot quote is included.
		if q, ok := s.store.StockBySymbol(sym); ok && q.Price > 0 {
			today := tz.Today()
			m[today] = q.Price
			dateSet[today] = true
		}
		pricesBySymDate[sym] = m
	}

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	if len(dates) > days {
		dates = dates[len(dates)-days:]
	}

	initialCash := 0.0
	if acct == "paper" {
		if pa, err := repo.GetOrCreatePaperAccount(ctx, userID); err == nil {
			initialCash = pa.InitialCashLKR
		}
	}

	lastKnownPrice := make(map[string]float64)
	heldShares := make(map[string]float64)
	costBySym := make(map[string]float64)
	cash := initialCash
	txIdx := 0

	series := make([]PortfolioHistoryPoint, 0, len(dates))
	for _, d := range dates {
		// Apply any transactions on or before date d.
		for txIdx < len(txs) && txs[txIdx].TradeDate <= d {
			t := txs[txIdx]
			txIdx++
			sym := strings.ToUpper(t.Symbol)
			if t.Side == "BUY" {
				heldShares[sym] += t.Shares
				costBySym[sym] += t.Shares*t.Price + t.FeesLKR
				if acct == "paper" {
					cash -= t.Shares*t.Price + t.FeesLKR
				}
			} else if t.Side == "SELL" {
				if heldShares[sym] > 0 {
					ratio := math.Min(1, t.Shares/heldShares[sym])
					costBySym[sym] *= (1 - ratio)
					heldShares[sym] = math.Max(0, heldShares[sym]-t.Shares)
				}
				if acct == "paper" {
					cash += t.Shares*t.Price - t.FeesLKR
				}
			}
			if lastKnownPrice[sym] == 0 {
				lastKnownPrice[sym] = t.Price
			}
		}

		eqVal := 0.0
		costSum := 0.0
		for sym, sh := range heldShares {
			if sh <= 0.0001 {
				continue
			}
			if p, ok := pricesBySymDate[sym][d]; ok && p > 0 {
				lastKnownPrice[sym] = p
			}
			px := lastKnownPrice[sym]
			if px <= 0 {
				if q, ok := s.store.StockBySymbol(sym); ok {
					px = q.Price
				}
			}
			eqVal += sh * px
			costSum += costBySym[sym]
		}

		totalVal := eqVal
		if acct == "paper" {
			totalVal += cash
		}

		retPct := 0.0
		if acct == "paper" && initialCash > 0 {
			retPct = ((totalVal - initialCash) / initialCash) * 100
		} else if costSum > 0 {
			retPct = ((eqVal - costSum) / costSum) * 100
		}

		series = append(series, PortfolioHistoryPoint{
			Date:        d,
			EquityValue: math.Round(eqVal*100) / 100,
			CashValue:   math.Round(cash*100) / 100,
			TotalValue:  math.Round(totalVal*100) / 100,
			CostBasis:   math.Round(costSum*100) / 100,
			ReturnPct:   math.Round(retPct*100) / 100,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"account": acct,
		"days":    days,
		"series":  series,
	})
}

func (s *Server) handlePaperSummary(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required for paper trading")
		return
	}
	userID := s.currentUserID(r)
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "a session is required for paper trading", "code": "session_required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	acct, err := repo.GetOrCreatePaperAccount(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	txs, _ := repo.ListTransactions(ctx, userID, "paper")
	if txs == nil {
		txs = []db.PortfolioTransaction{}
	}

	sharesBySym := make(map[string]float64)
	costBySym := make(map[string]float64)
	realizedPnL := 0.0
	totalFees := 0.0

	for _, t := range txs {
		totalFees += t.FeesLKR
		sym := strings.ToUpper(t.Symbol)
		if t.Side == "BUY" {
			sharesBySym[sym] += t.Shares
			costBySym[sym] += t.Shares*t.Price + t.FeesLKR
		} else {
			if sharesBySym[sym] > 0 {
				avg := costBySym[sym] / sharesBySym[sym]
				sold := math.Min(t.Shares, sharesBySym[sym])
				proceeds := sold*t.Price - t.FeesLKR
				realizedPnL += proceeds - sold*avg
				sharesBySym[sym] -= sold
				costBySym[sym] -= sold * avg
			}
		}
	}

	positions := []PaperPosition{}
	equityVal := 0.0
	unrealizedPnL := 0.0
	for sym, sh := range sharesBySym {
		if sh <= 0.001 {
			continue
		}
		q, _ := s.store.StockBySymbol(sym)
		avg := costBySym[sym] / sh
		lastPx := q.Price
		if lastPx <= 0 {
			lastPx = avg
		}
		mktVal := sh * lastPx
		uPnL := mktVal - costBySym[sym]
		uPct := 0.0
		if costBySym[sym] > 0 {
			uPct = (uPnL / costBySym[sym]) * 100
		}
		equityVal += mktVal
		unrealizedPnL += uPnL
		positions = append(positions, PaperPosition{
			Symbol:        sym,
			Name:          q.Name,
			Sector:        q.Sector,
			Shares:        math.Round(sh*100) / 100,
			AvgCost:       math.Round(avg*100) / 100,
			LastPrice:     math.Round(lastPx*100) / 100,
			MarketValue:   math.Round(mktVal*100) / 100,
			CostBasis:     math.Round(costBySym[sym]*100) / 100,
			UnrealizedPnL: math.Round(uPnL*100) / 100,
			UnrealizedPct: math.Round(uPct*100) / 100,
		})
	}
	sort.Slice(positions, func(i, j int) bool { return positions[i].MarketValue > positions[j].MarketValue })

	totalVal := acct.CashLKR + equityVal
	totalRetPct := 0.0
	if acct.InitialCashLKR > 0 {
		totalRetPct = ((totalVal - acct.InitialCashLKR) / acct.InitialCashLKR) * 100
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"account":       acct,
		"equityValue":   math.Round(equityVal*100) / 100,
		"totalValue":    math.Round(totalVal*100) / 100,
		"totalRetPct":   math.Round(totalRetPct*100) / 100,
		"realizedPnl":   math.Round(realizedPnL*100) / 100,
		"unrealizedPnl": math.Round(unrealizedPnL*100) / 100,
		"totalFees":     math.Round(totalFees*100) / 100,
		"feeRatePct":    1.12,
		"positions":     positions,
		"orders":        txs,
	})
}

func (s *Server) handlePlacePaperOrder(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required for paper trading")
		return
	}
	var req struct {
		Symbol     string  `json:"symbol"`
		Side       string  `json:"side"` // BUY | SELL
		Shares     float64 `json:"shares"`
		LimitPrice float64 `json:"limitPrice,omitempty"`
		Note       string  `json:"note,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	sym := normalizeCSESymbol(req.Symbol)
	side := strings.ToUpper(strings.TrimSpace(req.Side))
	if sym == "" || (side != "BUY" && side != "SELL") || req.Shares <= 0 {
		writeError(w, http.StatusBadRequest, "symbol, side (BUY/SELL), and positive shares are required")
		return
	}

	if req.Shares != math.Trunc(req.Shares) {
		writeError(w, http.StatusBadRequest, "shares must be a whole number (CSE trades whole shares)")
		return
	}
	q, ok := s.store.StockBySymbol(sym)
	if !ok || q.Price <= 0 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("no live market price for %s; paper orders fill only at a known last traded price", sym))
		return
	}
	execPrice, err := paperFillPrice(side, q.Price, req.LimitPrice)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	fees := math.Round(req.Shares*execPrice*cseStatutoryFeeRate*100) / 100

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	created, _, err := repo.PlacePaperOrder(ctx, db.PaperOrder{
		UserID:    s.currentUserID(r),
		TradeDate: tz.Today(),
		Symbol:    sym,
		Side:      side,
		Shares:    req.Shares,
		Price:     execPrice,
		FeesLKR:   fees,
		Note:      req.Note,
	})
	var orderErr *db.PaperOrderError
	if errors.As(err, &orderErr) {
		writeError(w, http.StatusBadRequest, orderErr.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// paperFillPrice decides the fill price of a paper order. Paper trading has
// no order book, so orders fill immediately at the last traded price or not
// at all: a market order (no limit) fills at last; a buy limit fills at last
// only when the limit is at or above it, a sell limit only when the limit is
// at or below it. Limits far from the market are rejected as input errors.
func paperFillPrice(side string, last, limit float64) (float64, error) {
	if last <= 0 {
		return 0, fmt.Errorf("no last traded price")
	}
	if limit < 0 {
		return 0, fmt.Errorf("limitPrice must be positive")
	}
	if limit == 0 {
		return last, nil
	}
	if limit > last*1.5 || limit < last*0.5 {
		return 0, fmt.Errorf("limit price LKR %.2f is more than 50%% away from the last traded price LKR %.2f", limit, last)
	}
	switch side {
	case "BUY":
		if limit+1e-9 < last {
			return 0, fmt.Errorf("buy limit LKR %.2f is below the last traded price LKR %.2f; paper orders do not rest, so it cannot fill", limit, last)
		}
	case "SELL":
		if limit-1e-9 > last {
			return 0, fmt.Errorf("sell limit LKR %.2f is above the last traded price LKR %.2f; paper orders do not rest, so it cannot fill", limit, last)
		}
	}
	return last, nil
}

func (s *Server) handleResetPaperAccount(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required")
		return
	}
	var req struct {
		InitialCash float64 `json:"initialCash"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.InitialCash <= 0 {
		req.InitialCash = 1_000_000
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	acct, err := repo.ResetPaperAccount(ctx, s.currentUserID(r), req.InitialCash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, acct)
}

func normalizeCSESymbol(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	if !strings.Contains(s, ".") {
		s += ".N0000"
	}
	return s
}
