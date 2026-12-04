package api

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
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
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	items, err := repo.ListTransactions(ctx, s.currentUserID(r), acct)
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
	parsed := parseATradText(string(rawBytes))
	if len(parsed) == 0 {
		writeError(w, http.StatusBadRequest, "no valid ATrad rows found (expected columns: Date, Symbol, Side/Buy/Sell, Quantity, Price)")
		return
	}

	userID := s.currentUserID(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	imported := 0
	netShares := make(map[string]float64)
	netCost := make(map[string]float64)

	for _, tx := range parsed {
		tx.UserID = userID
		tx.AccountType = "real"
		tx.Source = "atrad"
		if _, err := repo.AddTransaction(ctx, tx); err == nil {
			imported++
			if tx.Side == "BUY" {
				netShares[tx.Symbol] += tx.Shares
				netCost[tx.Symbol] += tx.Shares*tx.Price + tx.FeesLKR
			} else {
				if netShares[tx.Symbol] > 0 {
					avg := netCost[tx.Symbol] / netShares[tx.Symbol]
					netShares[tx.Symbol] -= tx.Shares
					netCost[tx.Symbol] -= tx.Shares * avg
				}
			}
		}
	}

	// Sync net positive positions into portfolio_holdings for immediate portfolio view.
	holdingsAdded := 0
	for sym, sh := range netShares {
		if sh > 0.001 && netCost[sym] > 0 {
			avg := math.Round((netCost[sym]/sh)*100) / 100
			if _, err := repo.AddHolding(ctx, db.Holding{
				Symbol:  sym,
				Shares:  math.Round(sh*100) / 100,
				AvgCost: avg,
				Note:    "Imported from ATrad",
			}); err == nil {
				holdingsAdded++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"importedTransactions": imported,
		"syncedHoldings":       holdingsAdded,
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
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	txs, _ := repo.ListTransactions(ctx, userID, acct)

	// If real account has no transaction ledger yet, synthesize positions from current portfolio_holdings
	// so users immediately see a real 400-day historical valuation curve of their current holdings!
	syntheticStatic := false
	if acct == "real" && len(txs) == 0 {
		holdings, _ := repo.ListHoldings(ctx)
		if len(holdings) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{"days": days, "series": []PortfolioHistoryPoint{}})
			return
		}
		syntheticStatic = true
		startDate := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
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
			today := time.Now().Format("2006-01-02")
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

	execPrice := req.LimitPrice
	if execPrice <= 0 {
		q, ok := s.store.StockBySymbol(sym)
		if !ok || q.Price <= 0 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unable to resolve live market price for %s", sym))
			return
		}
		execPrice = q.Price
	}

	gross := req.Shares * execPrice
	fees := math.Round(gross*cseStatutoryFeeRate*100) / 100

	userID := s.currentUserID(r)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	acct, err := repo.GetOrCreatePaperAccount(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if side == "BUY" {
		totalNeed := gross + fees
		if totalNeed > acct.CashLKR+0.01 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("insufficient paper cash: need LKR %.2f (incl. 1.12%% CSE fees), have LKR %.2f", totalNeed, acct.CashLKR))
			return
		}
		if err := repo.UpdatePaperCash(ctx, userID, math.Round((acct.CashLKR-totalNeed)*100)/100); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else {
		// Verify sufficient shares held in paper account.
		txs, _ := repo.ListTransactions(ctx, userID, "paper")
		held := 0.0
		for _, t := range txs {
			if strings.EqualFold(t.Symbol, sym) {
				if t.Side == "BUY" {
					held += t.Shares
				} else {
					held -= t.Shares
				}
			}
		}
		if req.Shares > held+0.001 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("insufficient %s shares to sell: requested %.2f, held %.2f", sym, req.Shares, held))
			return
		}
		proceeds := gross - fees
		if err := repo.UpdatePaperCash(ctx, userID, math.Round((acct.CashLKR+proceeds)*100)/100); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	created, err := repo.AddTransaction(ctx, db.PortfolioTransaction{
		UserID:      userID,
		AccountType: "paper",
		TradeDate:   time.Now().Format("2006-01-02"),
		Symbol:      sym,
		Side:        side,
		Shares:      req.Shares,
		Price:       execPrice,
		FeesLKR:     fees,
		Source:      "paper",
		Note:        req.Note,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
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

// parseATradText parses CSV or tab-separated ATrad transaction history exports.
func parseATradText(raw string) []db.PortfolioTransaction {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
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
		return nil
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

	var out []db.PortfolioTransaction
	for _, r := range rows[startRow:] {
		if len(r) < 4 {
			continue
		}
		sym := normalizeCSESymbol(get(r, idxSym))
		if sym == "" {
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
			continue
		}
		fees, _ := parseLooseFloat(get(r, idxFees))
		if fees <= 0 {
			fees = math.Round(qty*price*cseStatutoryFeeRate*100) / 100
		}
		dateISO := parseFlexibleDate(get(r, idxDate))
		out = append(out, db.PortfolioTransaction{
			TradeDate: dateISO,
			Symbol:    sym,
			Side:      side,
			Shares:    qty,
			Price:     price,
			FeesLKR:   fees,
			Source:    "atrad",
			Note:      "ATrad import",
		})
	}
	return out
}

func parseLooseFloat(s string) (float64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	cleaned = strings.TrimPrefix(cleaned, "LKR")
	cleaned = strings.TrimPrefix(cleaned, "Rs.")
	cleaned = strings.TrimSpace(cleaned)
	return strconv.ParseFloat(cleaned, 64)
}

func parseFlexibleDate(s string) string {
	s = strings.TrimSpace(s)
	layouts := []string{"2006-01-02", "02/01/2006", "02-01-2006", "2006/01/02", "02 Jan 2006", "Jan 02, 2006", "2/1/2006"}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return time.Now().Format("2006-01-02")
}
