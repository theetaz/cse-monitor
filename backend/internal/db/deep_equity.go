package db

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// QuarterlyFinancial represents a parsed CSE interim/annual PDF filing with YoY deltas.
type QuarterlyFinancial struct {
	Symbol         string    `json:"symbol"`
	PDFURL         string    `json:"pdfUrl"`
	DocType        string    `json:"docType"` // "quarterly" | "annual" | "other"
	Title          string    `json:"title"`
	FilingDate     string    `json:"filingDate"`
	UploadedDate   string    `json:"uploadedDate"`
	RevenueLKR     *float64  `json:"revenueLkr,omitempty"`
	GrossProfitLKR *float64  `json:"grossProfitLkr,omitempty"`
	PBTLKR         *float64  `json:"pbtLkr,omitempty"`
	NetProfitLKR   *float64  `json:"netProfitLkr,omitempty"`
	GPMarginPct    *float64  `json:"gpMarginPct,omitempty"`
	NPMarginPct    *float64  `json:"npMarginPct,omitempty"`
	EPS            *float64  `json:"eps,omitempty"`
	NAV            *float64  `json:"nav,omitempty"`
	ROEPct         *float64  `json:"roePct,omitempty"`
	RevYoYPct      *float64  `json:"revYoyPct,omitempty"`
	PBTYoYPct      *float64  `json:"pbtYoyPct,omitempty"`
	NPYoYPct       *float64  `json:"npYoyPct,omitempty"`
	EPSYoYPct      *float64  `json:"epsYoyPct,omitempty"`
	SummaryText    string    `json:"summaryText,omitempty"`
	ParsedAt       time.Time `json:"parsedAt"`
}

// ShareholderRecord is one row from a listed company's Top 20 Largest Shareholders table.
type ShareholderRecord struct {
	Symbol          string    `json:"symbol"`
	AsOfLabel       string    `json:"asOfLabel,omitempty"`
	Rank            int       `json:"rank"`
	ShareholderName string    `json:"shareholderName"`
	Shares          int64     `json:"shares"`
	PctHolding      float64   `json:"pctHolding"`
	SourcePDFURL    string    `json:"sourcePdfUrl,omitempty"`
	UpdatedAt       time.Time `json:"updatedAt"`
	// Set by the filings sync (migration 004); empty for rows written by the legacy parser.
	HolderKey  string     `json:"holderKey,omitempty"`
	HolderType string     `json:"holderType,omitempty"`
	AsOfDate   *time.Time `json:"asOfDate,omitempty"`
	Status     string     `json:"status,omitempty"`
}

// shareholderCols / scanShareholder keep the company_shareholders readers in one shape.
const shareholderCols = `symbol, as_of_label, rank, shareholder_name, shares, pct_holding, source_pdf_url, updated_at,
	holder_key, holder_type, as_of_date, status`

func scanShareholder(rows pgx.Rows) (ShareholderRecord, error) {
	var s ShareholderRecord
	err := rows.Scan(&s.Symbol, &s.AsOfLabel, &s.Rank, &s.ShareholderName, &s.Shares, &s.PctHolding, &s.SourcePDFURL,
		&s.UpdatedAt, &s.HolderKey, &s.HolderType, &s.AsOfDate, &s.Status)
	return s, err
}

// CrossingRecord stores a daily off-market block crossing summary for a CSE symbol.
type CrossingRecord struct {
	TradeDate      string    `json:"tradeDate"`
	Symbol         string    `json:"symbol"`
	Name           string    `json:"name"`
	Sector         string    `json:"sector,omitempty"`
	Price          float64   `json:"price"`
	CrossingVolume int64     `json:"crossingVolume"`
	CrossingTrades int64     `json:"crossingTrades"`
	CrossingValue  float64   `json:"crossingValue"`
	// ValueSource is "detailedTrades" (exact) or "lastPriceEstimate".
	ValueSource string    `json:"valueSource,omitempty"`
	CapturedAt  time.Time `json:"capturedAt"`
}

// ScreenerSection is a user-saved custom stock screener section.
type ScreenerSection struct {
	ID          int64           `json:"id"`
	UserID      string          `json:"userId"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	FiltersJSON json.RawMessage `json:"filters"`
	SortBy      string          `json:"sortBy"`
	SortDir     string          `json:"sortDir"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// PortfolioTransaction is a real (manual/ATrad) or paper trading execution ledger entry.
type PortfolioTransaction struct {
	ID          int64     `json:"id"`
	UserID      string    `json:"userId"`
	AccountType string    `json:"accountType"` // "real" | "paper"
	TradeDate   string    `json:"tradeDate"`   // YYYY-MM-DD
	Symbol      string    `json:"symbol"`
	Side        string    `json:"side"` // "BUY" | "SELL"
	Shares      float64   `json:"shares"`
	Price       float64   `json:"price"`
	FeesLKR     float64   `json:"feesLkr"`
	Source      string    `json:"source"` // "manual" | "atrad" | "paper"
	Note        string    `json:"note,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// PaperAccount stores simulated LKR cash for paper trading.
type PaperAccount struct {
	UserID         string    `json:"userId"`
	CashLKR        float64   `json:"cashLkr"`
	InitialCashLKR float64   `json:"initialCashLkr"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// SavedWorkflow persists a visual node-editor research pipeline.
type SavedWorkflow struct {
	ID          int64           `json:"id"`
	UserID      string          `json:"userId"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	GraphJSON   json.RawMessage `json:"graph"`
	LastRunAt   *time.Time      `json:"lastRunAt,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// User represents an authenticated terminal user (e.g., via Google OAuth).
type User struct {
	ID          string    `json:"id"`
	GoogleSub   string    `json:"-"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	AvatarURL   string    `json:"avatarUrl,omitempty"`
	Kind        string    `json:"kind"` // "google" | "guest" | "legacy"
	CreatedAt   time.Time `json:"createdAt"`
	LastLoginAt time.Time `json:"lastLoginAt"`
}

// UpsertQuarterlyFinancial stores or updates a parsed quarterly/annual filing record.
func (r *Repo) UpsertQuarterlyFinancial(ctx context.Context, q QuarterlyFinancial) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO company_quarterly_financials (
			symbol, pdf_url, doc_type, title, filing_date, uploaded_date,
			revenue_lkr, gross_profit_lkr, pbt_lkr, net_profit_lkr,
			gp_margin_pct, np_margin_pct, eps, nav, roe_pct,
			rev_yoy_pct, pbt_yoy_pct, np_yoy_pct, eps_yoy_pct,
			summary_text, parsed_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10,
			$11, $12, $13, $14, $15,
			$16, $17, $18, $19,
			$20, NOW()
		)
		ON CONFLICT (symbol, pdf_url) DO UPDATE SET
			doc_type         = EXCLUDED.doc_type,
			title            = COALESCE(NULLIF(EXCLUDED.title, ''), company_quarterly_financials.title),
			filing_date      = COALESCE(NULLIF(EXCLUDED.filing_date, ''), company_quarterly_financials.filing_date),
			uploaded_date    = COALESCE(NULLIF(EXCLUDED.uploaded_date, ''), company_quarterly_financials.uploaded_date),
			revenue_lkr      = COALESCE(EXCLUDED.revenue_lkr, company_quarterly_financials.revenue_lkr),
			gross_profit_lkr = COALESCE(EXCLUDED.gross_profit_lkr, company_quarterly_financials.gross_profit_lkr),
			pbt_lkr          = COALESCE(EXCLUDED.pbt_lkr, company_quarterly_financials.pbt_lkr),
			net_profit_lkr   = COALESCE(EXCLUDED.net_profit_lkr, company_quarterly_financials.net_profit_lkr),
			gp_margin_pct    = COALESCE(EXCLUDED.gp_margin_pct, company_quarterly_financials.gp_margin_pct),
			np_margin_pct    = COALESCE(EXCLUDED.np_margin_pct, company_quarterly_financials.np_margin_pct),
			eps              = COALESCE(EXCLUDED.eps, company_quarterly_financials.eps),
			nav              = COALESCE(EXCLUDED.nav, company_quarterly_financials.nav),
			roe_pct          = COALESCE(EXCLUDED.roe_pct, company_quarterly_financials.roe_pct),
			rev_yoy_pct      = COALESCE(EXCLUDED.rev_yoy_pct, company_quarterly_financials.rev_yoy_pct),
			pbt_yoy_pct      = COALESCE(EXCLUDED.pbt_yoy_pct, company_quarterly_financials.pbt_yoy_pct),
			np_yoy_pct       = COALESCE(EXCLUDED.np_yoy_pct, company_quarterly_financials.np_yoy_pct),
			eps_yoy_pct      = COALESCE(EXCLUDED.eps_yoy_pct, company_quarterly_financials.eps_yoy_pct),
			summary_text     = COALESCE(NULLIF(EXCLUDED.summary_text, ''), company_quarterly_financials.summary_text),
			parsed_at        = NOW()
	`,
		strings.ToUpper(q.Symbol), q.PDFURL, q.DocType, q.Title, q.FilingDate, q.UploadedDate,
		q.RevenueLKR, q.GrossProfitLKR, q.PBTLKR, q.NetProfitLKR,
		q.GPMarginPct, q.NPMarginPct, q.EPS, q.NAV, q.ROEPct,
		q.RevYoYPct, q.PBTYoYPct, q.NPYoYPct, q.EPSYoYPct,
		q.SummaryText,
	)
	return err
}

// ListQuarterlyFinancials returns all parsed quarterly/annual filings for a symbol.
func (r *Repo) ListQuarterlyFinancials(ctx context.Context, symbol string) ([]QuarterlyFinancial, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, pdf_url, doc_type, title, filing_date, uploaded_date,
		       revenue_lkr, gross_profit_lkr, pbt_lkr, net_profit_lkr,
		       gp_margin_pct, np_margin_pct, eps, nav, roe_pct,
		       rev_yoy_pct, pbt_yoy_pct, np_yoy_pct, eps_yoy_pct,
		       summary_text, parsed_at
		FROM company_quarterly_financials
		WHERE symbol = $1
		ORDER BY filing_date DESC, parsed_at DESC
		LIMIT 32
	`, strings.ToUpper(symbol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []QuarterlyFinancial
	for rows.Next() {
		var q QuarterlyFinancial
		if err := rows.Scan(
			&q.Symbol, &q.PDFURL, &q.DocType, &q.Title, &q.FilingDate, &q.UploadedDate,
			&q.RevenueLKR, &q.GrossProfitLKR, &q.PBTLKR, &q.NetProfitLKR,
			&q.GPMarginPct, &q.NPMarginPct, &q.EPS, &q.NAV, &q.ROEPct,
			&q.RevYoYPct, &q.PBTYoYPct, &q.NPYoYPct, &q.EPSYoYPct,
			&q.SummaryText, &q.ParsedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// ReplaceShareholders replaces the Top 20 shareholder snapshot for a symbol.
func (r *Repo) ReplaceShareholders(ctx context.Context, symbol string, items []ShareholderRecord) error {
	if len(items) == 0 {
		return nil
	}
	sym := strings.ToUpper(symbol)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM company_shareholders WHERE symbol = $1`, sym); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO company_shareholders (symbol, as_of_label, rank, shareholder_name, shares, pct_holding, source_pdf_url, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (symbol, rank) DO UPDATE SET
				as_of_label      = EXCLUDED.as_of_label,
				shareholder_name = EXCLUDED.shareholder_name,
				shares           = EXCLUDED.shares,
				pct_holding      = EXCLUDED.pct_holding,
				source_pdf_url   = EXCLUDED.source_pdf_url,
				updated_at       = NOW()
		`, sym, it.AsOfLabel, it.Rank, it.ShareholderName, it.Shares, it.PctHolding, it.SourcePDFURL); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ListShareholders returns the stored Top 20 shareholders for a symbol.
func (r *Repo) ListShareholders(ctx context.Context, symbol string) ([]ShareholderRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+shareholderCols+`
		FROM company_shareholders
		WHERE symbol = $1
		ORDER BY rank ASC
	`, strings.ToUpper(symbol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ShareholderRecord
	for rows.Next() {
		s, err := scanShareholder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SearchShareholders searches across all parsed CSE Top 20 shareholder tables by investor name.
func (r *Repo) SearchShareholders(ctx context.Context, query string, limit int) ([]ShareholderRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	q := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	var rows pgx.Rows
	var err error
	if strings.TrimSpace(query) == "" {
		rows, err = r.pool.Query(ctx, `
			SELECT `+shareholderCols+`
			FROM company_shareholders
			ORDER BY pct_holding DESC
			LIMIT $1
		`, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT `+shareholderCols+`
			FROM company_shareholders
			WHERE LOWER(shareholder_name) LIKE $1 OR holder_key LIKE $1
			ORDER BY pct_holding DESC, shares DESC
			LIMIT $2
		`, q, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ShareholderRecord
	for rows.Next() {
		s, err := scanShareholder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpsertMarketCrossings persists today's off-market block crossings for historical crossings tracking.
func (r *Repo) UpsertMarketCrossings(ctx context.Context, tradeDate string, stocks []cse.StockQuote) error {
	if tradeDate == "" {
		return nil
	}
	batch := &pgx.Batch{}
	count := 0
	for _, st := range stocks {
		// CrossingVolume is the negotiated (crossing) quantity only; see
		// cse.CrossingQuantity. Stocks without crossings are not stored.
		if st.CrossingVolume <= 0 {
			continue
		}
		val := st.CrossingValue
		src := st.CrossingValueSource
		if val <= 0 || src == "" {
			val = float64(st.CrossingVolume) * st.Price
			src = "lastPriceEstimate"
		}
		batch.Queue(`
			INSERT INTO market_crossings (trade_date, symbol, name, sector, price, crossing_volume, crossing_trades, crossing_value, value_source, captured_at)
			VALUES ($1::date, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
			ON CONFLICT (trade_date, symbol) DO UPDATE SET
				name            = EXCLUDED.name,
				sector          = COALESCE(NULLIF(EXCLUDED.sector, ''), market_crossings.sector),
				price           = EXCLUDED.price,
				crossing_volume = EXCLUDED.crossing_volume,
				crossing_trades = EXCLUDED.crossing_trades,
				crossing_value  = CASE
					WHEN EXCLUDED.value_source = 'detailedTrades' OR market_crossings.value_source IS DISTINCT FROM 'detailedTrades'
					THEN EXCLUDED.crossing_value ELSE market_crossings.crossing_value END,
				value_source    = CASE
					WHEN EXCLUDED.value_source = 'detailedTrades' OR market_crossings.value_source IS DISTINCT FROM 'detailedTrades'
					THEN EXCLUDED.value_source ELSE market_crossings.value_source END,
				captured_at     = NOW()
		`, tradeDate, strings.ToUpper(st.Symbol), st.Name, st.Sector, st.Price, st.CrossingVolume, st.CrossingTrades, val, src)
		count++
	}
	if count == 0 {
		return nil
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < count; i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// ListMarketCrossings returns historical CSE block crossings across recent trading days.
func (r *Repo) ListMarketCrossings(ctx context.Context, limit int) ([]CrossingRecord, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	rows, err := r.pool.Query(ctx, `
		SELECT TO_CHAR(trade_date, 'YYYY-MM-DD'), symbol, name, sector, price, crossing_volume, crossing_trades, crossing_value, COALESCE(value_source, ''), captured_at
		FROM market_crossings
		ORDER BY trade_date DESC, crossing_value DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CrossingRecord
	for rows.Next() {
		var c CrossingRecord
		if err := rows.Scan(&c.TradeDate, &c.Symbol, &c.Name, &c.Sector, &c.Price, &c.CrossingVolume, &c.CrossingTrades, &c.CrossingValue, &c.ValueSource, &c.CapturedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListScreenerSections returns custom saved screener sections for a user.
func (r *Repo) ListScreenerSections(ctx context.Context, userID string) ([]ScreenerSection, error) {
	if userID == "" {
		userID = "default"
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, description, filters_json, sort_by, sort_dir, created_at, updated_at
		FROM screener_sections
		WHERE user_id = $1
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ScreenerSection
	for rows.Next() {
		var s ScreenerSection
		if err := rows.Scan(&s.ID, &s.UserID, &s.Name, &s.Description, &s.FiltersJSON, &s.SortBy, &s.SortDir, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CreateScreenerSection inserts a new saved custom screener section.
func (r *Repo) CreateScreenerSection(ctx context.Context, sec ScreenerSection) (ScreenerSection, error) {
	if sec.UserID == "" {
		sec.UserID = "default"
	}
	if len(sec.FiltersJSON) == 0 {
		sec.FiltersJSON = json.RawMessage(`{}`)
	}
	if sec.SortBy == "" {
		sec.SortBy = "turnover"
	}
	if sec.SortDir == "" {
		sec.SortDir = "desc"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO screener_sections (user_id, name, description, filters_json, sort_by, sort_dir)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`, sec.UserID, strings.TrimSpace(sec.Name), strings.TrimSpace(sec.Description), sec.FiltersJSON, sec.SortBy, sec.SortDir).
		Scan(&sec.ID, &sec.CreatedAt, &sec.UpdatedAt)
	return sec, err
}

// DeleteScreenerSection deletes a saved custom screener section by ID.
func (r *Repo) DeleteScreenerSection(ctx context.Context, userID string, id int64) error {
	if userID == "" {
		userID = "default"
	}
	_, err := r.pool.Exec(ctx, `DELETE FROM screener_sections WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

// ListTransactions returns portfolio or paper trading transactions ordered chronologically.
func (r *Repo) ListTransactions(ctx context.Context, userID, accountType string) ([]PortfolioTransaction, error) {
	if userID == "" {
		userID = "default"
	}
	if accountType == "" {
		accountType = "real"
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, account_type, TO_CHAR(trade_date, 'YYYY-MM-DD'), symbol, side, shares, price, fees_lkr, source, note, created_at
		FROM portfolio_transactions
		WHERE user_id = $1 AND account_type = $2
		ORDER BY trade_date ASC, id ASC
	`, userID, accountType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PortfolioTransaction
	for rows.Next() {
		var t PortfolioTransaction
		if err := rows.Scan(&t.ID, &t.UserID, &t.AccountType, &t.TradeDate, &t.Symbol, &t.Side, &t.Shares, &t.Price, &t.FeesLKR, &t.Source, &t.Note, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AddTransaction inserts a single real or paper transaction.
func (r *Repo) AddTransaction(ctx context.Context, t PortfolioTransaction) (PortfolioTransaction, error) {
	if t.UserID == "" {
		t.UserID = "default"
	}
	if t.AccountType == "" {
		t.AccountType = "real"
	}
	if t.Source == "" {
		t.Source = "manual"
	}
	if t.TradeDate == "" {
		t.TradeDate = tz.Today()
	}
	t.Symbol = strings.ToUpper(strings.TrimSpace(t.Symbol))
	t.Side = strings.ToUpper(strings.TrimSpace(t.Side))
	err := r.pool.QueryRow(ctx, `
		INSERT INTO portfolio_transactions (user_id, account_type, trade_date, symbol, side, shares, price, fees_lkr, source, note)
		VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at
	`, t.UserID, t.AccountType, t.TradeDate, t.Symbol, t.Side, t.Shares, t.Price, t.FeesLKR, t.Source, t.Note).
		Scan(&t.ID, &t.CreatedAt)
	return t, err
}

// DeleteTransaction deletes a transaction by ID.
func (r *Repo) DeleteTransaction(ctx context.Context, userID string, id int64) error {
	if userID == "" {
		userID = "default"
	}
	_, err := r.pool.Exec(ctx, `DELETE FROM portfolio_transactions WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

// GetOrCreatePaperAccount returns the simulated paper trading cash account.
func (r *Repo) GetOrCreatePaperAccount(ctx context.Context, userID string) (PaperAccount, error) {
	if userID == "" {
		userID = "default"
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO paper_accounts (user_id, cash_lkr, initial_cash_lkr)
		VALUES ($1, 1000000, 1000000)
		ON CONFLICT (user_id) DO NOTHING
	`, userID)
	if err != nil {
		return PaperAccount{}, err
	}
	var acct PaperAccount
	err = r.pool.QueryRow(ctx, `
		SELECT user_id, cash_lkr, initial_cash_lkr, updated_at
		FROM paper_accounts WHERE user_id = $1
	`, userID).Scan(&acct.UserID, &acct.CashLKR, &acct.InitialCashLKR, &acct.UpdatedAt)
	return acct, err
}

// UpdatePaperCash updates the paper account LKR cash balance.
func (r *Repo) UpdatePaperCash(ctx context.Context, userID string, newCash float64) error {
	if userID == "" {
		userID = "default"
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE paper_accounts SET cash_lkr = $2, updated_at = NOW() WHERE user_id = $1
	`, userID, newCash)
	return err
}

// ResetPaperAccount resets cash to initialCash and clears paper transactions for userID.
func (r *Repo) ResetPaperAccount(ctx context.Context, userID string, initialCash float64) (PaperAccount, error) {
	if userID == "" {
		userID = "default"
	}
	if initialCash <= 0 {
		initialCash = 1000000
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return PaperAccount{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM portfolio_transactions WHERE user_id = $1 AND account_type = 'paper'`, userID); err != nil {
		return PaperAccount{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE paper_orders SET status = 'cancelled', reason = 'paper account reset', updated_at = NOW()
		WHERE user_id = $1 AND status = 'pending'`, userID); err != nil {
		return PaperAccount{}, err
	}
	var acct PaperAccount
	err = tx.QueryRow(ctx, `
		INSERT INTO paper_accounts (user_id, cash_lkr, initial_cash_lkr, updated_at)
		VALUES ($1, $2, $2, NOW())
		ON CONFLICT (user_id) DO UPDATE SET cash_lkr = $2, initial_cash_lkr = $2, updated_at = NOW()
		RETURNING user_id, cash_lkr, initial_cash_lkr, updated_at
	`, userID, initialCash).Scan(&acct.UserID, &acct.CashLKR, &acct.InitialCashLKR, &acct.UpdatedAt)
	if err != nil {
		return PaperAccount{}, err
	}
	return acct, tx.Commit(ctx)
}

// ListSavedWorkflows returns visual workflows saved by a user.
func (r *Repo) ListSavedWorkflows(ctx context.Context, userID string) ([]SavedWorkflow, error) {
	if userID == "" {
		userID = "default"
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, user_id, name, description, graph_json, last_run_at, created_at, updated_at
		FROM saved_workflows
		WHERE user_id = $1
		ORDER BY updated_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SavedWorkflow
	for rows.Next() {
		var w SavedWorkflow
		if err := rows.Scan(&w.ID, &w.UserID, &w.Name, &w.Description, &w.GraphJSON, &w.LastRunAt, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// SaveWorkflow inserts or updates a visual workflow graph.
func (r *Repo) SaveWorkflow(ctx context.Context, w SavedWorkflow) (SavedWorkflow, error) {
	if w.UserID == "" {
		w.UserID = "default"
	}
	if len(w.GraphJSON) == 0 {
		w.GraphJSON = json.RawMessage(`{"nodes":[],"edges":[]}`)
	}
	if w.ID > 0 {
		err := r.pool.QueryRow(ctx, `
			UPDATE saved_workflows
			SET name = $3, description = $4, graph_json = $5, updated_at = NOW()
			WHERE id = $1 AND user_id = $2
			RETURNING created_at, updated_at
		`, w.ID, w.UserID, w.Name, w.Description, w.GraphJSON).Scan(&w.CreatedAt, &w.UpdatedAt)
		return w, err
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO saved_workflows (user_id, name, description, graph_json)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, w.UserID, w.Name, w.Description, w.GraphJSON).Scan(&w.ID, &w.CreatedAt, &w.UpdatedAt)
	return w, err
}

// DeleteWorkflow removes a saved workflow by ID.
func (r *Repo) DeleteWorkflow(ctx context.Context, userID string, id int64) error {
	if userID == "" {
		userID = "default"
	}
	_, err := r.pool.Exec(ctx, `DELETE FROM saved_workflows WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

// UpsertGoogleUser creates or updates a user authenticated via Google OAuth 2.0.
func (r *Repo) UpsertGoogleUser(ctx context.Context, u User) (User, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (id, google_sub, email, name, avatar_url, kind, last_login_at)
		VALUES ($1, $2, $3, $4, $5, 'google', NOW())
		ON CONFLICT (email) DO UPDATE SET
			google_sub    = COALESCE(NULLIF(EXCLUDED.google_sub, ''), users.google_sub),
			name          = COALESCE(NULLIF(EXCLUDED.name, ''), users.name),
			avatar_url    = COALESCE(NULLIF(EXCLUDED.avatar_url, ''), users.avatar_url),
			last_login_at = NOW()
		RETURNING id, COALESCE(email, ''), name, avatar_url, kind, created_at, last_login_at
	`, u.ID, u.GoogleSub, strings.ToLower(strings.TrimSpace(u.Email)), u.Name, u.AvatarURL).
		Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.Kind, &u.CreatedAt, &u.LastLoginAt)
	return u, err
}

// CreateSession stores a hashed session token with expiry.
func (r *Repo) CreateSession(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (token_hash) DO UPDATE SET user_id = EXCLUDED.user_id, expires_at = EXCLUDED.expires_at
	`, tokenHash, userID, expiresAt)
	return err
}

// GetUserBySession resolves a non-expired session token hash to its User.
func (r *Repo) GetUserBySession(ctx context.Context, tokenHash string) (*User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, COALESCE(u.email, ''), u.name, u.avatar_url, u.kind, u.created_at, u.last_login_at
		FROM user_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()
	`, tokenHash).Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.Kind, &u.CreatedAt, &u.LastLoginAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// DeleteSession invalidates a session token.
func (r *Repo) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM user_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// MarkAlertTriggered marks an alert as triggered with a human-readable trigger message.
func (r *Repo) MarkAlertTriggered(ctx context.Context, id int64, triggerMsg string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE price_alerts
		SET triggered = TRUE, triggered_at = NOW(), trigger_msg = $2
		WHERE id = $1
	`, id, triggerMsg)
	return err
}

// ListAllShareholders returns all persisted Top 20 shareholder rows across all parsed CSE companies.
func (r *Repo) ListAllShareholders(ctx context.Context) ([]ShareholderRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+shareholderCols+`
		FROM company_shareholders
		ORDER BY symbol ASC, rank ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ShareholderRecord
	for rows.Next() {
		s, err := scanShareholder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
