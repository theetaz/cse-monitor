package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

//go:embed migrations/008_refdata.sql
var refDataMigrationSQL string

func (r *Repo) migrateRefData(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, refDataMigrationSQL); err != nil {
		return fmt.Errorf("apply 008_refdata.sql: %w", err)
	}
	return nil
}

func nullStr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// UpsertSecurities writes security master rows.
func (r *Repo) UpsertSecurities(ctx context.Context, secs []cse.Security) error {
	if len(secs) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, s := range secs {
		batch.Queue(`
			INSERT INTO security_master (
				symbol, company_code, stock_id, security_id, company_name, name_key,
				share_class, share_class_label, voting, board, sector, sector_source,
				isin, shares_in_issue, par_value, issue_date, fin_year_end,
				listing_status, last_seen_at, details_updated_at, sector_label, sector_mapping, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,NOW())
			ON CONFLICT (symbol) DO UPDATE SET
				company_code = EXCLUDED.company_code,
				stock_id = COALESCE(EXCLUDED.stock_id, security_master.stock_id),
				security_id = COALESCE(EXCLUDED.security_id, security_master.security_id),
				company_name = EXCLUDED.company_name,
				name_key = EXCLUDED.name_key,
				share_class = EXCLUDED.share_class,
				share_class_label = EXCLUDED.share_class_label,
				voting = EXCLUDED.voting,
				board = COALESCE(EXCLUDED.board, security_master.board),
				sector = COALESCE(EXCLUDED.sector, security_master.sector),
				sector_source = COALESCE(EXCLUDED.sector_source, security_master.sector_source),
				isin = COALESCE(EXCLUDED.isin, security_master.isin),
				shares_in_issue = COALESCE(EXCLUDED.shares_in_issue, security_master.shares_in_issue),
				par_value = COALESCE(EXCLUDED.par_value, security_master.par_value),
				issue_date = COALESCE(EXCLUDED.issue_date, security_master.issue_date),
				fin_year_end = COALESCE(EXCLUDED.fin_year_end, security_master.fin_year_end),
				listing_status = EXCLUDED.listing_status,
				last_seen_at = EXCLUDED.last_seen_at,
				details_updated_at = COALESCE(EXCLUDED.details_updated_at, security_master.details_updated_at),
				sector_label = EXCLUDED.sector_label,
				sector_mapping = EXCLUDED.sector_mapping,
				updated_at = NOW()
		`, s.Symbol, s.CompanyCode, nullInt(s.StockID), nullInt(s.SecurityID), s.CompanyName,
			cse.NormalizeCompanyName(s.CompanyName), s.ShareClass, s.ShareClassLabel, s.Voting,
			nullStr(s.Board), nullStr(s.Sector), nullStr(s.SectorSource), nullStr(s.ISIN),
			s.SharesInIssue, s.ParValue, nullStr(s.IssueDate), nullStr(s.FinYearEnd),
			s.ListingStatus, s.LastSeenAt, s.DetailsAt, nullStr(s.SectorLabel), nullStr(s.SectorMapping))
	}
	return r.execBatch(ctx, batch)
}

func nullInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// MarkSecuritiesNotListed flags rows missing from the latest allSecurityCode
// list. It returns the number of rows changed.
func (r *Repo) MarkSecuritiesNotListed(ctx context.Context, seen []string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE security_master SET listing_status = $2, updated_at = NOW()
		WHERE NOT (symbol = ANY($1)) AND listing_status <> $2
	`, seen, cse.ListingNotListed)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ListSecurities returns every security master row.
func (r *Repo) ListSecurities(ctx context.Context) ([]cse.Security, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, company_code, COALESCE(stock_id, 0), COALESCE(security_id, 0), company_name,
			share_class, share_class_label, voting, COALESCE(board, ''), COALESCE(sector, ''),
			COALESCE(sector_source, ''), COALESCE(isin, ''), shares_in_issue, par_value,
			COALESCE(issue_date, ''), COALESCE(fin_year_end, ''), listing_status,
			details_updated_at, last_seen_at, COALESCE(sector_label, ''), COALESCE(sector_mapping, '')
		FROM security_master
		ORDER BY symbol
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cse.Security
	for rows.Next() {
		var s cse.Security
		if err := rows.Scan(&s.Symbol, &s.CompanyCode, &s.StockID, &s.SecurityID, &s.CompanyName,
			&s.ShareClass, &s.ShareClassLabel, &s.Voting, &s.Board, &s.Sector, &s.SectorSource,
			&s.ISIN, &s.SharesInIssue, &s.ParValue, &s.IssueDate, &s.FinYearEnd, &s.ListingStatus,
			&s.DetailsAt, &s.LastSeenAt, &s.SectorLabel, &s.SectorMapping); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// DividendFetchKey identifies a fetched announcement in the fetch log.
func DividendFetchKey(legacy bool, id int64) string {
	if legacy {
		return fmt.Sprintf("old:%d", id)
	}
	return fmt.Sprintf("new:%d", id)
}

// KnownDividendAnnouncements returns the fetch-log keys already stored for a company.
func (r *Repo) KnownDividendAnnouncements(ctx context.Context, companyCode string) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT legacy, announcement_id FROM dividend_announcements WHERE company_code = $1`, companyCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var legacy bool
		var id int64
		if err := rows.Scan(&legacy, &id); err != nil {
			return nil, err
		}
		out[DividendFetchKey(legacy, id)] = true
	}
	return out, rows.Err()
}

// SaveDividendAnnouncement records a fetched announcement. rec is nil when
// the detail could not be parsed; note explains why.
func (r *Repo) SaveDividendAnnouncement(ctx context.Context, companyCode string, ref cse.AnnouncementRef, rec *cse.DividendRecord, note string) error {
	var recJSON []byte
	if rec != nil {
		b, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		recJSON = b
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO dividend_announcements (announcement_id, legacy, company_code, category, announced_on, parsed, parse_note, record, fetched_at)
		VALUES ($1, $2, $3, $4, $5::date, $6, $7, $8, NOW())
		ON CONFLICT (legacy, announcement_id) DO UPDATE SET
			company_code = EXCLUDED.company_code, category = EXCLUDED.category,
			announced_on = EXCLUDED.announced_on, parsed = EXCLUDED.parsed,
			parse_note = EXCLUDED.parse_note, record = EXCLUDED.record, fetched_at = NOW()
	`, ref.AnnouncementID, ref.Legacy, companyCode, ref.Category, nullStr(ref.DateISO), rec != nil, nullStr(note), recJSON)
	return err
}

// ListDividendRecords returns the parsed announcement records of a company.
func (r *Repo) ListDividendRecords(ctx context.Context, companyCode string) ([]cse.DividendRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT record, COALESCE(announced_on::text, '') FROM dividend_announcements
		WHERE company_code = $1 AND parsed AND record IS NOT NULL
	`, companyCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cse.DividendRecord
	for rows.Next() {
		var raw []byte
		var listed string
		if err := rows.Scan(&raw, &listed); err != nil {
			return nil, err
		}
		var rec cse.DividendRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			return nil, err
		}
		// Records stored before the publication-date fix keep the detail's edit date.
		rec.AnnouncedOn = cse.PublicationDate(rec.AnnouncedOn, listed)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ReplaceDividendHistory swaps a company's dividend history for a freshly
// merged set, in one transaction.
func (r *Repo) ReplaceDividendHistory(ctx context.Context, companyCode string, events []cse.DividendEvent) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM dividend_history WHERE company_code = $1`, companyCode); err != nil {
		return err
	}
	for _, e := range events {
		ids := e.SourceIDs
		if ids == nil {
			ids = []int64{}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO dividend_history (
				company_code, event_key, kind, period_type, financial_year, voting_dps, non_voting_dps,
				announced_on, xd_date, payment_date, record_date, agm_date, wht_pct, wht_note,
				scrip_voting_ratio, scrip_non_voting_ratio, scrip_voting_price, scrip_non_voting_price,
				remarks, parse_method, source_announcement_ids, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,$9::date,$10::date,$11::date,$12::date,$13,$14,$15,$16,$17,$18,$19,$20,$21,NOW())
		`, companyCode, e.EventKey, e.Kind, e.PeriodType, nullStr(e.FinancialYear), e.VotingDPS, e.NonVotingDPS,
			nullStr(e.AnnouncedOn), nullStr(e.XDDate), nullStr(e.PaymentDate), nullStr(e.RecordDate), nullStr(e.AGMDate),
			e.WHTPct, nullStr(e.WHTNote), e.ScripVotingRatio, e.ScripNonVotingRatio, e.ScripVotingPrice, e.ScripNonVotingPrice,
			nullStr(e.Remarks), e.Method, ids); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

const dividendHistoryCols = `
	company_code, event_key, kind, period_type, COALESCE(financial_year, ''), voting_dps, non_voting_dps,
	COALESCE(to_char(announced_on, 'YYYY-MM-DD'), ''), COALESCE(to_char(xd_date, 'YYYY-MM-DD'), ''),
	COALESCE(to_char(payment_date, 'YYYY-MM-DD'), ''), COALESCE(to_char(record_date, 'YYYY-MM-DD'), ''),
	COALESCE(to_char(agm_date, 'YYYY-MM-DD'), ''), wht_pct, COALESCE(wht_note, ''),
	scrip_voting_ratio, scrip_non_voting_ratio, scrip_voting_price, scrip_non_voting_price,
	COALESCE(remarks, ''), parse_method, source_announcement_ids`

func scanDividendEvent(row pgx.Row) (cse.DividendEvent, error) {
	var e cse.DividendEvent
	err := row.Scan(&e.CompanyCode, &e.EventKey, &e.Kind, &e.PeriodType, &e.FinancialYear, &e.VotingDPS, &e.NonVotingDPS,
		&e.AnnouncedOn, &e.XDDate, &e.PaymentDate, &e.RecordDate, &e.AGMDate, &e.WHTPct, &e.WHTNote,
		&e.ScripVotingRatio, &e.ScripNonVotingRatio, &e.ScripVotingPrice, &e.ScripNonVotingPrice,
		&e.Remarks, &e.Method, &e.SourceIDs)
	return e, err
}

// ListDividendHistory returns a company's dividends, newest first.
func (r *Repo) ListDividendHistory(ctx context.Context, companyCode string) ([]cse.DividendEvent, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+dividendHistoryCols+` FROM dividend_history
		WHERE company_code = $1 ORDER BY COALESCE(xd_date, payment_date, announced_on) DESC NULLS LAST`, companyCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cse.DividendEvent
	for rows.Next() {
		e, err := scanDividendEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListAllDividendHistory returns every company's dividends grouped by company code.
func (r *Repo) ListAllDividendHistory(ctx context.Context) (map[string][]cse.DividendEvent, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+dividendHistoryCols+` FROM dividend_history`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]cse.DividendEvent)
	for rows.Next() {
		e, err := scanDividendEvent(rows)
		if err != nil {
			return nil, err
		}
		out[e.CompanyCode] = append(out[e.CompanyCode], e)
	}
	return out, rows.Err()
}

// DividendSyncStatus is the outcome of the last dividend sync of a company.
type DividendSyncStatus struct {
	CompanyCode     string    `json:"companyCode"`
	SyncedAt        time.Time `json:"syncedAt"`
	SinceDate       string    `json:"sinceDate,omitempty"`
	DividendNotices int       `json:"dividendNotices"`
	Error           string    `json:"error,omitempty"`
}

// SaveDividendSyncStatus records the outcome of a company's dividend sync.
func (r *Repo) SaveDividendSyncStatus(ctx context.Context, st DividendSyncStatus) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO dividend_sync_status (company_code, synced_at, since_date, dividend_notices, error)
		VALUES ($1, NOW(), $2::date, $3, $4)
		ON CONFLICT (company_code) DO UPDATE SET
			synced_at = NOW(), since_date = EXCLUDED.since_date,
			dividend_notices = EXCLUDED.dividend_notices, error = EXCLUDED.error
	`, st.CompanyCode, nullStr(st.SinceDate), st.DividendNotices, nullStr(st.Error))
	return err
}

// ListDividendSyncStatus returns sync status by company code.
func (r *Repo) ListDividendSyncStatus(ctx context.Context) (map[string]DividendSyncStatus, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT company_code, synced_at, COALESCE(to_char(since_date, 'YYYY-MM-DD'), ''), dividend_notices, COALESCE(error, '')
		FROM dividend_sync_status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]DividendSyncStatus)
	for rows.Next() {
		var s DividendSyncStatus
		if err := rows.Scan(&s.CompanyCode, &s.SyncedAt, &s.SinceDate, &s.DividendNotices, &s.Error); err != nil {
			return nil, err
		}
		out[s.CompanyCode] = s
	}
	return out, rows.Err()
}

// ReplaceDividendMetrics rewrites the TTM dividend table.
func (r *Repo) ReplaceDividendMetrics(ctx context.Context, metrics []cse.DividendMetrics) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM dividend_metrics`); err != nil {
		return err
	}
	for _, m := range metrics {
		if _, err := tx.Exec(ctx, `
			INSERT INTO dividend_metrics (symbol, dps_ttm, cash_dps_ttm, scrip_dps_ttm, events_ttm, last_xd_date, as_of, basis, partial, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6::date,$7::date,$8,$9,NOW())
		`, m.Symbol, m.DPSTTM, m.CashDPSTTM, m.ScripDPSTTM, m.EventsTTM, nullStr(m.LastXDDate), m.AsOf, m.Basis, m.Partial); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ListDividendMetrics returns TTM dividend metrics by symbol.
func (r *Repo) ListDividendMetrics(ctx context.Context) (map[string]cse.DividendMetrics, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, dps_ttm, cash_dps_ttm, scrip_dps_ttm, events_ttm,
			COALESCE(to_char(last_xd_date, 'YYYY-MM-DD'), ''), to_char(as_of, 'YYYY-MM-DD'), basis, partial
		FROM dividend_metrics`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]cse.DividendMetrics)
	for rows.Next() {
		var m cse.DividendMetrics
		if err := rows.Scan(&m.Symbol, &m.DPSTTM, &m.CashDPSTTM, &m.ScripDPSTTM, &m.EventsTTM, &m.LastXDDate, &m.AsOf, &m.Basis, &m.Partial); err != nil {
			return nil, err
		}
		out[m.Symbol] = m
	}
	return out, rows.Err()
}
