package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// FilingDocument is one parsed CSE filing (see migration 004).
type FilingDocument struct {
	Symbol             string     `json:"symbol"`
	PDFURL             string     `json:"pdfUrl"`
	CSEDocID           int64      `json:"cseDocId,omitempty"`
	DocType            string     `json:"docType"`
	Title              string     `json:"title"`
	UploadedDate       string     `json:"uploadedDate"`
	PeriodEnd          *time.Time `json:"periodEnd,omitempty"`
	FYEMonth           int        `json:"fyeMonth,omitempty"`
	Layout             string     `json:"layout,omitempty"`
	Status             string     `json:"status"`
	StatusReason       string     `json:"statusReason,omitempty"`
	ShareholdersStatus string     `json:"shareholdersStatus,omitempty"`
	Pages              int        `json:"pages"`
	ParserVersion      int        `json:"parserVersion"`
	ParsedAt           time.Time  `json:"parsedAt"`
}

// FilingFact is one number extracted from one column of a filing.
type FilingFact struct {
	Symbol       string    `json:"symbol"`
	PDFURL       string    `json:"pdfUrl"`
	Field        string    `json:"field"`
	Entity       string    `json:"entity"`
	Months       int       `json:"months"`
	PeriodEnd    time.Time `json:"periodEnd"`
	Comparative  bool      `json:"comparative"`
	Value        float64   `json:"value"`
	Unit         string    `json:"unit"`
	Scale        float64   `json:"scale"`
	SourceLabel  string    `json:"sourceLabel,omitempty"`
	Page         int       `json:"page,omitempty"`
	Status       string    `json:"status"`
	CheckNotes   string    `json:"checkNotes,omitempty"`
	AsOf         time.Time `json:"asOf"`
	UploadedDate string    `json:"uploadedDate,omitempty"` // of the source document (join)
}

// ShareholderSnapshotRow is one row of a period-dated Top-20 table.
type ShareholderSnapshotRow struct {
	Symbol        string    `json:"symbol"`
	AsOfDate      time.Time `json:"asOfDate"`
	Rank          int       `json:"rank"`
	ShareClass    string    `json:"shareClass"`
	HolderName    string    `json:"holderName"`
	HolderKey     string    `json:"holderKey"`
	HolderDisplay string    `json:"holderDisplay"`
	HolderType    string    `json:"holderType"`
	Shares        int64     `json:"shares"`
	PctHolding    float64   `json:"pctHolding"`
	SourcePDFURL  string    `json:"sourcePdfUrl"`
	Status        string    `json:"status"`
}

const filingDocCols = `symbol, pdf_url, cse_doc_id, doc_type, title, uploaded_date, period_end, fye_month, layout,
	status, status_reason, shareholders_status, pages, parser_version, parsed_at`

func scanFilingDoc(row pgx.Row) (FilingDocument, error) {
	var d FilingDocument
	err := row.Scan(&d.Symbol, &d.PDFURL, &d.CSEDocID, &d.DocType, &d.Title, &d.UploadedDate, &d.PeriodEnd, &d.FYEMonth,
		&d.Layout, &d.Status, &d.StatusReason, &d.ShareholdersStatus, &d.Pages, &d.ParserVersion, &d.ParsedAt)
	return d, err
}

// SaveFilingParse stores a parsed document and replaces its facts atomically.
func (r *Repo) SaveFilingParse(ctx context.Context, doc FilingDocument, facts []FilingFact) error {
	sym := strings.ToUpper(doc.Symbol)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO filing_documents (`+filingDocCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NOW())
		ON CONFLICT (symbol, pdf_url) DO UPDATE SET
			cse_doc_id = EXCLUDED.cse_doc_id, doc_type = EXCLUDED.doc_type, title = EXCLUDED.title,
			uploaded_date = EXCLUDED.uploaded_date, period_end = EXCLUDED.period_end, fye_month = EXCLUDED.fye_month,
			layout = EXCLUDED.layout, status = EXCLUDED.status, status_reason = EXCLUDED.status_reason,
			shareholders_status = EXCLUDED.shareholders_status, pages = EXCLUDED.pages,
			parser_version = EXCLUDED.parser_version, parsed_at = NOW()
	`, sym, doc.PDFURL, doc.CSEDocID, doc.DocType, doc.Title, doc.UploadedDate, doc.PeriodEnd, doc.FYEMonth, doc.Layout,
		doc.Status, doc.StatusReason, doc.ShareholdersStatus, doc.Pages, doc.ParserVersion); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM filing_facts WHERE symbol = $1 AND pdf_url = $2`, sym, doc.PDFURL); err != nil {
		return err
	}
	if len(facts) > 0 {
		rows := make([][]any, 0, len(facts))
		for _, f := range facts {
			rows = append(rows, []any{sym, doc.PDFURL, f.Field, f.Entity, f.Months, f.PeriodEnd, f.Comparative, f.Value,
				f.Unit, f.Scale, f.SourceLabel, f.Page, f.Status, f.CheckNotes})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"filing_facts"},
			[]string{"symbol", "pdf_url", "field", "entity", "months", "period_end", "comparative", "value",
				"unit", "scale", "source_label", "page", "status", "check_notes"},
			pgx.CopyFromRows(rows)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// GetFilingDocument returns a stored document, or nil when it has not been parsed.
func (r *Repo) GetFilingDocument(ctx context.Context, symbol, pdfURL string) (*FilingDocument, error) {
	d, err := scanFilingDoc(r.pool.QueryRow(ctx, `SELECT `+filingDocCols+` FROM filing_documents WHERE symbol = $1 AND pdf_url = $2`,
		strings.ToUpper(symbol), pdfURL))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// ListFilingDocuments returns a symbol's parsed documents, newest period first.
func (r *Repo) ListFilingDocuments(ctx context.Context, symbol string) ([]FilingDocument, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+filingDocCols+` FROM filing_documents WHERE symbol = $1
		ORDER BY period_end DESC NULLS LAST, uploaded_date DESC`, strings.ToUpper(symbol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FilingDocument
	for rows.Next() {
		d, err := scanFilingDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListFilingDocumentsByStatus powers the review queue (status "" lists every non-ok document).
func (r *Repo) ListFilingDocumentsByStatus(ctx context.Context, status string, limit int) ([]FilingDocument, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var rows pgx.Rows
	var err error
	if status == "" {
		rows, err = r.pool.Query(ctx, `SELECT `+filingDocCols+` FROM filing_documents WHERE status <> 'ok'
			ORDER BY parsed_at DESC LIMIT $1`, limit)
	} else {
		rows, err = r.pool.Query(ctx, `SELECT `+filingDocCols+` FROM filing_documents WHERE status = $1
			ORDER BY parsed_at DESC LIMIT $2`, status, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FilingDocument
	for rows.Next() {
		d, err := scanFilingDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

const filingFactSelect = `SELECT f.symbol, f.pdf_url, f.field, f.entity, f.months, f.period_end, f.comparative, f.value,
	f.unit, f.scale, f.source_label, f.page, f.status, f.check_notes, f.as_of, d.uploaded_date
	FROM filing_facts f JOIN filing_documents d ON d.symbol = f.symbol AND d.pdf_url = f.pdf_url`

func scanFacts(rows pgx.Rows) ([]FilingFact, error) {
	defer rows.Close()
	var out []FilingFact
	for rows.Next() {
		var f FilingFact
		if err := rows.Scan(&f.Symbol, &f.PDFURL, &f.Field, &f.Entity, &f.Months, &f.PeriodEnd, &f.Comparative, &f.Value,
			&f.Unit, &f.Scale, &f.SourceLabel, &f.Page, &f.Status, &f.CheckNotes, &f.AsOf, &f.UploadedDate); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListFilingFacts returns every stored fact for a symbol.
func (r *Repo) ListFilingFacts(ctx context.Context, symbol string) ([]FilingFact, error) {
	rows, err := r.pool.Query(ctx, filingFactSelect+` WHERE f.symbol = $1 ORDER BY f.period_end DESC, f.field`, strings.ToUpper(symbol))
	if err != nil {
		return nil, err
	}
	return scanFacts(rows)
}

// ListAllFilingFacts returns every stored fact grouped by symbol (used to derive valuations at startup).
func (r *Repo) ListAllFilingFacts(ctx context.Context) (map[string][]FilingFact, error) {
	rows, err := r.pool.Query(ctx, filingFactSelect+` ORDER BY f.symbol`)
	if err != nil {
		return nil, err
	}
	facts, err := scanFacts(rows)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]FilingFact)
	for _, f := range facts {
		out[f.Symbol] = append(out[f.Symbol], f)
	}
	return out, nil
}

// SaveShareholderSnapshot stores one period-dated Top-20 table. When it is the newest snapshot for the
// symbol, company_shareholders (read by the investor features) is replaced with it as well.
func (r *Repo) SaveShareholderSnapshot(ctx context.Context, symbol string, asOf time.Time, rows []ShareholderSnapshotRow) error {
	if len(rows) == 0 {
		return nil
	}
	sym := strings.ToUpper(symbol)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM shareholder_snapshots WHERE symbol = $1 AND as_of_date = $2`, sym, asOf); err != nil {
		return err
	}
	for _, it := range rows {
		if _, err := tx.Exec(ctx, `
			INSERT INTO shareholder_snapshots (symbol, as_of_date, rank, share_class, holder_name, holder_key, holder_display,
				holder_type, shares, pct_holding, source_pdf_url, status, parsed_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NOW())
		`, sym, asOf, it.Rank, it.ShareClass, it.HolderName, it.HolderKey, it.HolderDisplay, it.HolderType,
			it.Shares, it.PctHolding, it.SourcePDFURL, it.Status); err != nil {
			return err
		}
	}
	// Promote to company_shareholders when this is the newest verified snapshot, or when no
	// verified snapshot exists yet and this is the newest one of any status.
	var newestOK, newestAny *time.Time
	if err := tx.QueryRow(ctx, `SELECT MAX(as_of_date) FILTER (WHERE status = 'ok'), MAX(as_of_date)
		FROM shareholder_snapshots WHERE symbol = $1`, sym).Scan(&newestOK, &newestAny); err != nil {
		return err
	}
	promote := false
	switch {
	case rows[0].Status == "ok":
		promote = newestOK == nil || !asOf.Before(*newestOK)
	case newestOK == nil:
		promote = newestAny == nil || !asOf.Before(*newestAny)
	}
	if promote {
		if _, err := tx.Exec(ctx, `DELETE FROM company_shareholders WHERE symbol = $1`, sym); err != nil {
			return err
		}
		label := asOf.Format("2006-01-02")
		for _, it := range rows {
			if _, err := tx.Exec(ctx, `
				INSERT INTO company_shareholders (symbol, as_of_label, rank, shareholder_name, shares, pct_holding,
					source_pdf_url, updated_at, holder_key, holder_type, as_of_date, status)
				VALUES ($1,$2,$3,$4,$5,$6,$7,NOW(),$8,$9,$10,$11)
			`, sym, label, it.Rank, it.HolderName, it.Shares, it.PctHolding, it.SourcePDFURL, it.HolderKey, it.HolderType, asOf, it.Status); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// ListShareholderSnapshots returns all stored snapshots for a symbol, newest first.
func (r *Repo) ListShareholderSnapshots(ctx context.Context, symbol string) ([]ShareholderSnapshotRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, as_of_date, rank, share_class, holder_name, holder_key, holder_display, holder_type,
		       shares, pct_holding, source_pdf_url, status
		FROM shareholder_snapshots WHERE symbol = $1 ORDER BY as_of_date DESC, rank ASC
	`, strings.ToUpper(symbol))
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

// ListShareholderPeriods returns the as-of dates (YYYY-MM-DD) of a symbol's stored Top-20 snapshots, newest first.
func (r *Repo) ListShareholderPeriods(ctx context.Context, symbol string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT as_of_date FROM shareholder_snapshots WHERE symbol = $1 ORDER BY as_of_date DESC`,
		strings.ToUpper(symbol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d.Format("2006-01-02"))
	}
	return out, rows.Err()
}
