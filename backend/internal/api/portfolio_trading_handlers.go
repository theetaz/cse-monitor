package api

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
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

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

const cseStatutoryFeeRate = 0.0112 // 1.12% standard CSE equity transaction fee (brokerage + SEC + CSE + CDS + STL)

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

func (s *Server) handleAddTransaction(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required")
		return
	}
	var body db.PortfolioTransaction
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	body.Symbol = normalizeCSESymbol(body.Symbol)
	body.Side = strings.ToUpper(strings.TrimSpace(body.Side))
	if body.Symbol == "" || (body.Side != "BUY" && body.Side != "SELL") || body.Shares <= 0 || body.Price <= 0 {
		writeError(w, http.StatusBadRequest, "valid symbol, side (BUY/SELL), shares, and price are required")
		return
	}
	if body.FeesLKR <= 0 {
		body.FeesLKR = math.Round(body.Shares*body.Price*cseStatutoryFeeRate*100) / 100
	}
	if body.TradeDate != "" {
		d, ok := parseFlexibleDate(body.TradeDate)
		if !ok {
			writeError(w, http.StatusBadRequest, "tradeDate must be a date such as 2026-12-04")
			return
		}
		body.TradeDate = d
	} else {
		body.TradeDate = tz.Today()
	}
	body.UserID = s.currentUserID(r)
	if body.AccountType != "paper" {
		body.AccountType = "real"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	created, err := repo.AddTransaction(ctx, body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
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

// handleImportATrad parses ATrad CSV/TSV transaction exports into portfolio_transactions & holdings.
func (s *Server) handleImportATrad(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required for ATrad import")
		return
	}
	rawBytes, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil || len(rawBytes) == 0 {
		writeError(w, http.StatusBadRequest, "empty ATrad import payload")
		return
	}
	parsed, skipped := parseATradText(string(rawBytes))
	if len(parsed) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":       "no valid ATrad rows found (expected columns: Date, Symbol, Side/Buy/Sell, Quantity, Price)",
			"skippedRows": skipped,
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res, err := repo.ImportBrokerTransactions(ctx, s.currentUserID(r), "atrad", parsed)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"importedTransactions":  res.Inserted,
		"duplicateTransactions": res.Duplicates,
		"syncedHoldings":        res.SyncedHoldings,
		"skippedRows":           skipped,
	})
}

// handlePortfolioHistory builds up to a 400-day actual historical portfolio valuation series.
func (s *Server) handlePortfolioHistory(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"days": 400, "series": []PortfolioHistoryPoint{}})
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
		writeJSON(w, http.StatusOK, map[string]any{"account": acct, "days": days, "series": []PortfolioHistoryPoint{}, "personal": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	txs, _ := repo.ListTransactions(ctx, userID, acct)

	// If real account has no transaction ledger yet, synthesize positions from current portfolio_holdings
	// so users immediately see a real 400-day historical valuation curve of their current holdings!
	syntheticStatic := false
	if acct == "real" && len(txs) == 0 {
		holdings, _ := repo.ListHoldings(ctx, userID)
		if len(holdings) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{"days": days, "series": []PortfolioHistoryPoint{}})
			return
		}
		syntheticStatic = true
		startDate := tz.AddDays(-days)
		for _, h := range holdings {
			txs = append(txs, db.PortfolioTransaction{
				TradeDate: startDate,
				Symbol:    strings.ToUpper(h.Symbol),
				Side:      "BUY",
				Shares:    h.Shares,
				Price:     h.AvgCost,
			})
		}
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
		if totalVal <= 0 && !syntheticStatic && acct == "real" {
			continue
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
		"account":         acct,
		"days":            days,
		"syntheticStatic": syntheticStatic,
		"series":          series,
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

// parseATradText parses CSV or tab-separated ATrad transaction history
// exports. Rows whose date, quantity or price cannot be parsed are skipped
// (never guessed) and counted. Each row gets a fingerprint so that importing
// the same file again is a no-op; identical rows within one file are kept
// apart by their occurrence number.
func parseATradText(raw string) ([]db.ImportedTransaction, int) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, 0
	}
	// Auto-detect delimiter (tab vs comma).
	firstLine := strings.SplitN(raw, "\n", 2)[0]
	comma := ','
	if strings.Count(firstLine, "\t") > strings.Count(firstLine, ",") {
		comma = '\t'
	}

	reader := csv.NewReader(bufio.NewReader(strings.NewReader(raw)))
	reader.Comma = comma
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	rows, err := reader.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, 0
	}

	// Default column mapping: Date, Symbol, Side, Qty, Price, Fees
	idxDate, idxSym, idxSide, idxQty, idxPrice, idxFees := 0, 1, 2, 3, 4, 5
	startRow := 0

	// Detect header row automatically.
	head := rows[0]
	hasHeader := false
	for i, h := range head {
		low := strings.ToLower(strings.TrimSpace(h))
		switch {
		case strings.Contains(low, "date"):
			idxDate = i
			hasHeader = true
		case strings.Contains(low, "symbol") || strings.Contains(low, "security") || strings.Contains(low, "stock") || strings.Contains(low, "code"):
			idxSym = i
			hasHeader = true
		case strings.Contains(low, "side") || strings.Contains(low, "type") || strings.Contains(low, "action") || strings.Contains(low, "b/s"):
			idxSide = i
			hasHeader = true
		case strings.Contains(low, "qty") || strings.Contains(low, "quant") || strings.Contains(low, "shares") || strings.Contains(low, "vol"):
			idxQty = i
			hasHeader = true
		case strings.Contains(low, "price") || strings.Contains(low, "rate"):
			idxPrice = i
			hasHeader = true
		case strings.Contains(low, "fee") || strings.Contains(low, "comm") || strings.Contains(low, "brok"):
			idxFees = i
			hasHeader = true
		}
	}
	if hasHeader {
		startRow = 1
	}

	get := func(r []string, i int) string {
		if i < 0 || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}

	var out []db.ImportedTransaction
	skipped := 0
	seen := map[string]int{}
	for _, r := range rows[startRow:] {
		if len(r) < 4 {
			if strings.TrimSpace(strings.Join(r, "")) != "" {
				skipped++
			}
			continue
		}
		sym := normalizeCSESymbol(get(r, idxSym))
		if sym == "" {
			skipped++
			continue
		}
		sideRaw := strings.ToUpper(get(r, idxSide))
		side := "BUY"
		if strings.HasPrefix(sideRaw, "S") || strings.Contains(sideRaw, "SELL") {
			side = "SELL"
		}
		qty, err1 := parseLooseFloat(get(r, idxQty))
		price, err2 := parseLooseFloat(get(r, idxPrice))
		if err1 != nil || err2 != nil || qty <= 0 || price <= 0 {
			skipped++
			continue
		}
		dateISO, ok := parseFlexibleDate(get(r, idxDate))
		if !ok {
			skipped++
			continue
		}
		fees, _ := parseLooseFloat(get(r, idxFees))
		if fees <= 0 {
			fees = math.Round(qty*price*cseStatutoryFeeRate*100) / 100
		}
		key := fmt.Sprintf("%s|%s|%s|%.4f|%.4f|%.2f", dateISO, sym, side, qty, price, fees)
		seen[key]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", key, seen[key])))
		out = append(out, db.ImportedTransaction{
			PortfolioTransaction: db.PortfolioTransaction{
				TradeDate: dateISO,
				Symbol:    sym,
				Side:      side,
				Shares:    qty,
				Price:     price,
				FeesLKR:   fees,
				Source:    "atrad",
				Note:      "ATrad import",
			},
			ExternalRef: "atrad:" + hex.EncodeToString(sum[:16]),
		})
	}
	return out, skipped
}

func parseLooseFloat(s string) (float64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	cleaned = strings.TrimPrefix(cleaned, "LKR")
	cleaned = strings.TrimPrefix(cleaned, "Rs.")
	cleaned = strings.TrimSpace(cleaned)
	return strconv.ParseFloat(cleaned, 64)
}

// parseFlexibleDate parses the date formats seen in broker exports
// (day-first for slash and dash forms, as used in Sri Lanka). It reports
// false instead of guessing when the value cannot be parsed.
func parseFlexibleDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " T"); i == 10 {
		// "2026-12-04 10:31:00" / "2026-12-04T10:31:00": keep the date part.
		s = s[:10]
	}
	layouts := []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006", "2-1-2006", "2006/01/02", "02 Jan 2006", "2 Jan 2006", "02-Jan-2006", "Jan 02, 2006", "Jan 2, 2006"}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1990 || t.After(tz.Now().AddDate(0, 0, 1)) {
				return "", false
			}
			return t.Format(tz.DateLayout), true
		}
	}
	return "", false
}
