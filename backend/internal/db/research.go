package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/econcal"
)

//go:embed migrations/020_research.sql
var researchMigrationSQL string

// migrateResearch applies migration 020 (economic calendar and company offices).
func (r *Repo) migrateResearch(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, researchMigrationSQL); err != nil {
		return fmt.Errorf("apply 020_research.sql: %w", err)
	}
	return nil
}

// ------------------------------------------------------------ calendar

// EconSource is the stored state of one calendar source.
type EconSource struct {
	Source     string          `json:"source"`
	URLs       []string        `json:"urls"`
	Meta       json.RawMessage `json:"-"`
	EventCount int             `json:"eventCount"`
	Error      string          `json:"error,omitempty"`
	FetchedAt  time.Time       `json:"fetchedAt"`
	OKAt       *time.Time      `json:"okAt,omitempty"`
}

// ReplaceEconEvents swaps a source's stored events for a fresh set and
// records the fetch.
func (r *Repo) ReplaceEconEvents(ctx context.Context, source string, events []econcal.Event, urls []string, meta any) error {
	var metaJSON []byte
	if meta != nil {
		b, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		metaJSON = b
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM econ_calendar_events WHERE source = $1`, source); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, e := range events {
		batch.Queue(`
			INSERT INTO econ_calendar_events (source, id, kind, title, event_date, ref_period, status, basis, detail,
				importance, agency, source_url, fetched_at)
			VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, $9, $10, $11, $12, NOW())
			ON CONFLICT (source, id) DO UPDATE SET title = EXCLUDED.title, detail = EXCLUDED.detail`,
			source, e.ID, e.Kind, e.Title, e.Date, e.RefPeriod, e.Status, e.Basis, e.Detail, e.Importance, e.Agency, e.SourceURL)
	}
	if batch.Len() > 0 {
		br := tx.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return err
			}
		}
		if err := br.Close(); err != nil {
			return err
		}
	}
	if urls == nil {
		urls = []string{}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO econ_calendar_sources (source, urls, meta, event_count, error, fetched_at, ok_at)
		VALUES ($1, $2, $3, $4, '', NOW(), NOW())
		ON CONFLICT (source) DO UPDATE SET urls = EXCLUDED.urls, meta = EXCLUDED.meta,
			event_count = EXCLUDED.event_count, error = '', fetched_at = NOW(), ok_at = NOW()`,
		source, urls, metaJSON, len(events)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RecordEconSourceError stores a failed fetch without touching its events.
func (r *Repo) RecordEconSourceError(ctx context.Context, source string, urls []string, msg string) error {
	if urls == nil {
		urls = []string{}
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO econ_calendar_sources (source, urls, error, fetched_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (source) DO UPDATE SET error = EXCLUDED.error, fetched_at = NOW()`, source, urls, msg)
	return err
}

// ListEconEvents returns every stored calendar event.
func (r *Repo) ListEconEvents(ctx context.Context) ([]econcal.Event, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, kind, title, TO_CHAR(event_date, 'YYYY-MM-DD'), ref_period, status, basis, detail, importance,
			agency, source, source_url
		FROM econ_calendar_events ORDER BY event_date, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []econcal.Event
	for rows.Next() {
		var e econcal.Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.Title, &e.Date, &e.RefPeriod, &e.Status, &e.Basis, &e.Detail,
			&e.Importance, &e.Agency, &e.Source, &e.SourceURL); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListEconSources returns the stored state of every calendar source.
func (r *Repo) ListEconSources(ctx context.Context) ([]EconSource, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT source, urls, meta, event_count, error, fetched_at, ok_at FROM econ_calendar_sources ORDER BY source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EconSource
	for rows.Next() {
		var s EconSource
		var meta []byte
		if err := rows.Scan(&s.Source, &s.URLs, &meta, &s.EventCount, &s.Error, &s.FetchedAt, &s.OKAt); err != nil {
			return nil, err
		}
		s.Meta = meta
		out = append(out, s)
	}
	return out, rows.Err()
}

// ------------------------------------------------------------ offices

// CompanyOffice is a stored registered office.
type CompanyOffice struct {
	CompanyCode      string    `json:"companyCode"`
	RegisteredOffice string    `json:"registeredOffice"`
	District         string    `json:"district,omitempty"`
	Province         string    `json:"province,omitempty"`
	Hub              string    `json:"hub,omitempty"`
	Matched          string    `json:"matched,omitempty"`
	Source           string    `json:"source"`
	FetchedAt        time.Time `json:"fetchedAt"`
}

// UpsertCompanyOffices stores registered offices.
func (r *Repo) UpsertCompanyOffices(ctx context.Context, offices []CompanyOffice) error {
	batch := &pgx.Batch{}
	for _, o := range offices {
		src := o.Source
		if src == "" {
			src = "cse_company_profile"
		}
		batch.Queue(`
			INSERT INTO company_offices (company_code, registered_office, district, province, hub, matched, source, fetched_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
			ON CONFLICT (company_code) DO UPDATE SET registered_office = EXCLUDED.registered_office,
				district = EXCLUDED.district, province = EXCLUDED.province, hub = EXCLUDED.hub,
				matched = EXCLUDED.matched, source = EXCLUDED.source, fetched_at = NOW()`,
			strings.ToUpper(o.CompanyCode), o.RegisteredOffice, o.District, o.Province, o.Hub, o.Matched, src)
	}
	if batch.Len() == 0 {
		return nil
	}
	return r.execBatch(ctx, batch)
}

// ListCompanyOffices returns every stored registered office.
func (r *Repo) ListCompanyOffices(ctx context.Context) ([]CompanyOffice, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT company_code, registered_office, district, province, hub, matched, source, fetched_at
		FROM company_offices ORDER BY company_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CompanyOffice
	for rows.Next() {
		var o CompanyOffice
		if err := rows.Scan(&o.CompanyCode, &o.RegisteredOffice, &o.District, &o.Province, &o.Hub, &o.Matched, &o.Source, &o.FetchedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// CompaniesWithoutOffice lists active companies (with their preferred
// ordinary line) that have no stored registered office.
func (r *Repo) CompaniesWithoutOffice(ctx context.Context, limit int) ([][2]string, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (s.company_code) s.company_code, s.symbol
		FROM security_master s
		LEFT JOIN company_offices o ON o.company_code = s.company_code
		WHERE o.company_code IS NULL AND s.listing_status = 'active'
		ORDER BY s.company_code, CASE s.share_class WHEN 'N' THEN 0 WHEN 'X' THEN 1 ELSE 2 END, s.symbol
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var code, sym string
		if err := rows.Scan(&code, &sym); err != nil {
			return nil, err
		}
		out = append(out, [2]string{code, sym})
	}
	return out, rows.Err()
}

// ------------------------------------------------------------ events

// FilingEvent is a parsed quarterly filing with its headline quarterly EPS.
type FilingEvent struct {
	Symbol       string   `json:"symbol"`
	PDFURL       string   `json:"pdfUrl"`
	Title        string   `json:"title"`
	UploadedDate string   `json:"uploadedDate"`
	PeriodEnd    string   `json:"periodEnd,omitempty"`
	Status       string   `json:"status"`
	EPS          *float64 `json:"eps,omitempty"`      // quarterly basic EPS (3 months)
	EPSPrior     *float64 `json:"epsPrior,omitempty"` // same quarter a year earlier (comparative column)
	EPSEntity    string   `json:"epsEntity,omitempty"`
}

// ListFilingEvents returns parsed quarterly filings uploaded on or after
// from (status ok or needs_review), with the 3-month basic EPS and its
// comparative from the same document (group figures preferred).
func (r *Repo) ListFilingEvents(ctx context.Context, from, symbol string) ([]FilingEvent, error) {
	q := `
		SELECT d.symbol, d.pdf_url, d.title, d.uploaded_date, COALESCE(TO_CHAR(d.period_end, 'YYYY-MM-DD'), ''), d.status,
			cur.value, prior.value, COALESCE(cur.entity, '')
		FROM filing_documents d
		LEFT JOIN LATERAL (
			SELECT f.value, f.entity, f.period_end FROM filing_facts f
			WHERE f.symbol = d.symbol AND f.pdf_url = d.pdf_url AND f.field = 'eps_basic' AND f.months = 3
				AND NOT f.comparative AND f.status <> 'rejected'
			ORDER BY CASE f.entity WHEN 'group' THEN 0 ELSE 1 END, f.period_end DESC LIMIT 1
		) cur ON TRUE
		LEFT JOIN LATERAL (
			SELECT f.value FROM filing_facts f
			WHERE f.symbol = d.symbol AND f.pdf_url = d.pdf_url AND f.field = 'eps_basic' AND f.months = 3
				AND f.comparative AND f.status <> 'rejected' AND f.entity = cur.entity
				AND f.period_end BETWEEN cur.period_end - INTERVAL '13 months' AND cur.period_end - INTERVAL '11 months'
			ORDER BY f.period_end DESC LIMIT 1
		) prior ON TRUE
		WHERE d.doc_type = 'quarterly' AND d.status IN ('ok', 'needs_review') AND d.uploaded_date >= $1`
	args := []any{from}
	if symbol != "" {
		q += ` AND d.symbol = $2`
		args = append(args, strings.ToUpper(symbol))
	}
	q += ` ORDER BY d.uploaded_date DESC, d.symbol`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FilingEvent
	for rows.Next() {
		var f FilingEvent
		if err := rows.Scan(&f.Symbol, &f.PDFURL, &f.Title, &f.UploadedDate, &f.PeriodEnd, &f.Status, &f.EPS, &f.EPSPrior, &f.EPSEntity); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DividendRow is a stored dividend with the dates the research views use.
type DividendRow struct {
	CompanyCode   string   `json:"companyCode"`
	EventKey      string   `json:"eventKey"`
	Kind          string   `json:"kind"`
	PeriodType    string   `json:"periodType"`
	FinancialYear string   `json:"financialYear,omitempty"`
	VotingDPS     *float64 `json:"votingDps,omitempty"`
	NonVotingDPS  *float64 `json:"nonVotingDps,omitempty"`
	AnnouncedOn   string   `json:"announcedOn,omitempty"`
	XDDate        string   `json:"xdDate,omitempty"`
}

// ListDividendsSince returns dividends announced or going ex on or after from.
func (r *Repo) ListDividendsSince(ctx context.Context, from string) ([]DividendRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT company_code, event_key, kind, period_type, COALESCE(financial_year, ''), voting_dps, non_voting_dps,
			COALESCE(TO_CHAR(announced_on, 'YYYY-MM-DD'), ''), COALESCE(TO_CHAR(xd_date, 'YYYY-MM-DD'), '')
		FROM dividend_history
		WHERE announced_on >= $1::date OR xd_date >= $1::date
		ORDER BY COALESCE(announced_on, xd_date)`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DividendRow
	for rows.Next() {
		var d DividendRow
		if err := rows.Scan(&d.CompanyCode, &d.EventKey, &d.Kind, &d.PeriodType, &d.FinancialYear, &d.VotingDPS,
			&d.NonVotingDPS, &d.AnnouncedOn, &d.XDDate); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// MacroSeriesSince returns a macro series from a date, ascending.
func (r *Repo) MacroSeriesSince(ctx context.Context, seriesID, from string) ([]MacroObservation, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT series_id, TO_CHAR(obs_date, 'YYYY-MM-DD'), value, unit, label, as_of_basis, source, source_url, fetched_at
		FROM macro_observations WHERE series_id = $1 AND obs_date >= $2::date
		ORDER BY obs_date`, seriesID, from)
	if err != nil {
		return nil, err
	}
	return scanMacroRows(rows)
}
