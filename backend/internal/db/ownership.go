package db

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/011_ownership.sql
var ownershipMigrationSQL string

func (r *Repo) migrateOwnership(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, ownershipMigrationSQL); err != nil {
		return fmt.Errorf("apply 011_ownership.sql: %w", err)
	}
	return nil
}

// ListAllShareholderSnapshots returns every stored Top-20 row of every company and period,
// ordered by symbol, period (newest first) and rank.
func (r *Repo) ListAllShareholderSnapshots(ctx context.Context) ([]ShareholderSnapshotRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, as_of_date, rank, share_class, holder_name, holder_key, holder_display, holder_type,
		       shares, pct_holding, source_pdf_url, status
		FROM shareholder_snapshots ORDER BY symbol, as_of_date DESC, rank ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShareholderSnapshotRow
	for rows.Next() {
		var s ShareholderSnapshotRow
		if err := rows.Scan(&s.Symbol, &s.AsOfDate, &s.Rank, &s.ShareClass, &s.HolderName, &s.HolderKey, &s.HolderDisplay,
			&s.HolderType, &s.Shares, &s.PctHolding, &s.SourcePDFURL, &s.Status); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// HasShareholderSnapshot reports whether a Top-20 table is stored for the symbol and date.
func (r *Repo) HasShareholderSnapshot(ctx context.Context, symbol string, asOf time.Time) (bool, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM shareholder_snapshots WHERE symbol = $1 AND as_of_date = $2`,
		strings.ToUpper(symbol), asOf).Scan(&n)
	return n > 0, err
}

// PublicHoldingRow is one public-holding disclosure.
type PublicHoldingRow struct {
	Symbol          string    `json:"symbol"`
	AsOfDate        time.Time `json:"asOfDate"`
	PublicPct       float64   `json:"publicPct"`
	PublicHolders   *int      `json:"publicHolders,omitempty"`
	FloatAdjMcapLKR *float64  `json:"floatAdjMcapLkr,omitempty"`
	SourceLine      string    `json:"sourceLine,omitempty"`
	SourcePDFURL    string    `json:"sourcePdfUrl,omitempty"`
}

// SavePublicHolding upserts one disclosure.
func (r *Repo) SavePublicHolding(ctx context.Context, p PublicHoldingRow) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO public_holdings (symbol, as_of_date, public_pct, public_holders, float_adj_mcap_lkr, source_line, source_pdf_url, parsed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,NOW())
		ON CONFLICT (symbol, as_of_date) DO UPDATE SET
			public_pct = EXCLUDED.public_pct, public_holders = EXCLUDED.public_holders,
			float_adj_mcap_lkr = EXCLUDED.float_adj_mcap_lkr, source_line = EXCLUDED.source_line,
			source_pdf_url = EXCLUDED.source_pdf_url, parsed_at = NOW()
	`, strings.ToUpper(p.Symbol), p.AsOfDate, p.PublicPct, p.PublicHolders, p.FloatAdjMcapLKR, p.SourceLine, p.SourcePDFURL)
	return err
}

// ListPublicHoldings returns stored disclosures, for one symbol or (symbol "") all of them,
// ordered by symbol and date (newest first).
func (r *Repo) ListPublicHoldings(ctx context.Context, symbol string) ([]PublicHoldingRow, error) {
	q := `SELECT symbol, as_of_date, public_pct, public_holders, float_adj_mcap_lkr, source_line, source_pdf_url
		FROM public_holdings`
	args := []any{}
	if symbol != "" {
		q += ` WHERE symbol = $1`
		args = append(args, strings.ToUpper(symbol))
	}
	q += ` ORDER BY symbol, as_of_date DESC`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PublicHoldingRow
	for rows.Next() {
		var p PublicHoldingRow
		if err := rows.Scan(&p.Symbol, &p.AsOfDate, &p.PublicPct, &p.PublicHolders, &p.FloatAdjMcapLKR, &p.SourceLine, &p.SourcePDFURL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// OwnershipDoc records one filing read by the ownership backfill.
type OwnershipDoc struct {
	Symbol        string
	PDFURL        string
	PeriodEnd     *time.Time
	Shareholders  string
	PublicHolding string
	Reason        string
}

// SaveOwnershipDoc upserts a backfill record.
func (r *Repo) SaveOwnershipDoc(ctx context.Context, d OwnershipDoc) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO ownership_docs (symbol, pdf_url, period_end, shareholders, public_holding, reason, parsed_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (symbol, pdf_url) DO UPDATE SET period_end = EXCLUDED.period_end,
			shareholders = EXCLUDED.shareholders, public_holding = EXCLUDED.public_holding,
			reason = EXCLUDED.reason, parsed_at = NOW()
	`, strings.ToUpper(d.Symbol), d.PDFURL, d.PeriodEnd, d.Shareholders, d.PublicHolding, d.Reason)
	return err
}

// OwnershipDocDone reports whether the backfill already read a filing without a failure.
func (r *Repo) OwnershipDocDone(ctx context.Context, symbol, pdfURL string) (bool, error) {
	var sh, ph string
	err := r.pool.QueryRow(ctx, `SELECT shareholders, public_holding FROM ownership_docs WHERE symbol = $1 AND pdf_url = $2`,
		strings.ToUpper(symbol), pdfURL).Scan(&sh, &ph)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return sh != "failed" && ph != "failed", nil
}

// DirectorDealingRow is one transaction line of a director dealing notice.
type DirectorDealingRow struct {
	AnnouncementID int64      `json:"announcementId"`
	LineID         int64      `json:"lineId"`
	Symbol         string     `json:"symbol"`
	CompanyCode    string     `json:"companyCode"`
	Company        string     `json:"company"`
	Director       string     `json:"director"`
	Nature         string     `json:"nature,omitempty"`
	Account        string     `json:"account,omitempty"`
	RelatedParty   string     `json:"relatedParty,omitempty"`
	TransType      string     `json:"transType"`
	Side           string     `json:"side"`
	TradeDate      *time.Time `json:"-"`
	Quantity       float64    `json:"quantity"`
	Price          float64    `json:"price"`
	ValueLKR       float64    `json:"valueLkr"`
	AnnouncedDate  *time.Time `json:"-"`
	DocumentURL    string     `json:"documentUrl,omitempty"`
}

// SaveDirectorDealing replaces the lines of one notice and records the notice as read.
func (r *Repo) SaveDirectorDealing(ctx context.Context, announcementID int64, company string, announced *time.Time, lines []DirectorDealingRow) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM director_dealings WHERE announcement_id = $1`, announcementID); err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO director_dealings (announcement_id, line_id, symbol, company_code, company, director, nature, account,
				related_party, trans_type, side, trade_date, quantity, price, value_lkr, announced_date, document_url, fetched_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,NOW())
		`, announcementID, l.LineID, strings.ToUpper(l.Symbol), l.CompanyCode, l.Company, l.Director, l.Nature, l.Account,
			l.RelatedParty, l.TransType, l.Side, l.TradeDate, l.Quantity, l.Price, l.ValueLKR, l.AnnouncedDate, l.DocumentURL); err != nil {
			return err
		}
	}
	status := "ok"
	if len(lines) == 0 {
		status = "empty"
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO director_dealing_notices (announcement_id, company, announced_date, status, reason, attempts, fetched_at)
		VALUES ($1,$2,$3,$4,'',1,NOW())
		ON CONFLICT (announcement_id) DO UPDATE SET company = EXCLUDED.company, announced_date = EXCLUDED.announced_date,
			status = EXCLUDED.status, reason = '', attempts = director_dealing_notices.attempts + 1, fetched_at = NOW()
	`, announcementID, company, announced, status); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MarkDirectorDealingFailed records a notice that could not be read.
func (r *Repo) MarkDirectorDealingFailed(ctx context.Context, announcementID int64, company string, announced *time.Time, reason string) error {
	if len(reason) > 300 {
		reason = reason[:300]
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO director_dealing_notices (announcement_id, company, announced_date, status, reason, attempts, fetched_at)
		VALUES ($1,$2,$3,'failed',$4,1,NOW())
		ON CONFLICT (announcement_id) DO UPDATE SET status = 'failed', reason = EXCLUDED.reason,
			attempts = director_dealing_notices.attempts + 1, fetched_at = NOW()
	`, announcementID, company, announced, reason)
	return err
}

// DirectorDealingNoticeState returns the stored status and attempt count of a notice ("" when unseen).
func (r *Repo) DirectorDealingNoticeState(ctx context.Context, announcementID int64) (string, int, error) {
	var status string
	var attempts int
	err := r.pool.QueryRow(ctx, `SELECT status, attempts FROM director_dealing_notices WHERE announcement_id = $1`, announcementID).
		Scan(&status, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil
	}
	return status, attempts, err
}

// DealingFilter narrows ListDirectorDealings.
type DealingFilter struct {
	Symbol string    // full symbol; "" for all
	Side   string    // buy | sell | other | ""
	Since  time.Time // zero for no bound (on announced date)
	Limit  int
}

// ListDirectorDealings returns dealing lines, newest announcement first.
func (r *Repo) ListDirectorDealings(ctx context.Context, f DealingFilter) ([]DirectorDealingRow, error) {
	if f.Limit <= 0 || f.Limit > 2000 {
		f.Limit = 200
	}
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Symbol != "" {
		add("symbol = $%d", strings.ToUpper(f.Symbol))
	}
	if f.Side != "" {
		add("side = $%d", f.Side)
	}
	if !f.Since.IsZero() {
		add("COALESCE(announced_date, trade_date) >= $%d", f.Since)
	}
	args = append(args, f.Limit)
	rows, err := r.pool.Query(ctx, `
		SELECT announcement_id, line_id, symbol, company_code, company, director, nature, account, related_party,
		       trans_type, side, trade_date, quantity, price, value_lkr, announced_date, document_url
		FROM director_dealings WHERE `+strings.Join(where, " AND ")+`
		ORDER BY COALESCE(announced_date, trade_date) DESC NULLS LAST, announcement_id DESC, trade_date DESC NULLS LAST, line_id
		LIMIT $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DirectorDealingRow
	for rows.Next() {
		var d DirectorDealingRow
		if err := rows.Scan(&d.AnnouncementID, &d.LineID, &d.Symbol, &d.CompanyCode, &d.Company, &d.Director, &d.Nature,
			&d.Account, &d.RelatedParty, &d.TransType, &d.Side, &d.TradeDate, &d.Quantity, &d.Price, &d.ValueLKR,
			&d.AnnouncedDate, &d.DocumentURL); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DirectorDealingSides returns the net side per notice ("buy", "sell", "mixed", "other") for the
// given announcements, used to label announcements.
func (r *Repo) DirectorDealingSides(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT announcement_id, BOOL_OR(side = 'buy'), BOOL_OR(side = 'sell')
		FROM director_dealings WHERE announcement_id = ANY($1) GROUP BY announcement_id
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var buy, sell bool
		if err := rows.Scan(&id, &buy, &sell); err != nil {
			return nil, err
		}
		switch {
		case buy && sell:
			out[id] = "mixed"
		case buy:
			out[id] = "buy"
		case sell:
			out[id] = "sell"
		default:
			out[id] = "other"
		}
	}
	return out, rows.Err()
}
