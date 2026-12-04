package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// MacroObservation is one dated value of an official macro series.
type MacroObservation struct {
	SeriesID  string    `json:"seriesId"`
	ObsDate   string    `json:"asOf"` // YYYY-MM-DD
	Value     float64   `json:"value"`
	Unit      string    `json:"unit"`
	Label     string    `json:"label"`
	AsOfBasis string    `json:"asOfBasis"`
	Source    string    `json:"source"`
	SourceURL string    `json:"sourceUrl"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// YieldCurveRow is one persisted Treasury quote.
type YieldCurveRow struct {
	AsOf         string   `json:"asOf"`
	Market       string   `json:"market"`
	Instrument   string   `json:"instrument"`
	Tenor        string   `json:"tenor"`
	Days         int      `json:"days"`
	MaturityDate string   `json:"maturityDate,omitempty"`
	BuyYieldPct  *float64 `json:"buyYieldPct,omitempty"`
	SellYieldPct *float64 `json:"sellYieldPct,omitempty"`
	MidYieldPct  float64  `json:"midYieldPct"`
	Source       string   `json:"source"`
	SourceURL    string   `json:"sourceUrl"`
}

// NewsArticle is one persisted wire item.
type NewsArticle struct {
	DedupeKey   string
	Title       string
	Link        string
	Source      string
	SourceID    string
	Category    string
	Summary     string
	PublishedAt *time.Time
}

// UpsertMacroObservations stores observations keyed by (series, date).
func (r *Repo) UpsertMacroObservations(ctx context.Context, obs []MacroObservation) error {
	if len(obs) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, o := range obs {
		batch.Queue(`
			INSERT INTO macro_observations (series_id, obs_date, value, unit, label, as_of_basis, source, source_url, fetched_at)
			VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, NOW())
			ON CONFLICT (series_id, obs_date) DO UPDATE SET
				value = EXCLUDED.value, unit = EXCLUDED.unit, label = EXCLUDED.label,
				as_of_basis = EXCLUDED.as_of_basis, source = EXCLUDED.source,
				source_url = EXCLUDED.source_url, fetched_at = NOW()
		`, o.SeriesID, o.ObsDate, o.Value, o.Unit, o.Label, o.AsOfBasis, o.Source, o.SourceURL)
	}
	return execMacroBatch(ctx, r, batch)
}

// LatestMacroObservations returns the newest observation of every series.
func (r *Repo) LatestMacroObservations(ctx context.Context) ([]MacroObservation, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (series_id) series_id, TO_CHAR(obs_date, 'YYYY-MM-DD'), value, unit, label, as_of_basis, source, source_url, fetched_at
		FROM macro_observations
		ORDER BY series_id, obs_date DESC
	`)
	if err != nil {
		return nil, err
	}
	return scanMacroRows(rows)
}

// MacroSeries returns up to limit observations of one series, newest first.
func (r *Repo) MacroSeries(ctx context.Context, seriesID string, limit int) ([]MacroObservation, error) {
	if limit <= 0 || limit > 2000 {
		limit = 60
	}
	rows, err := r.pool.Query(ctx, `
		SELECT series_id, TO_CHAR(obs_date, 'YYYY-MM-DD'), value, unit, label, as_of_basis, source, source_url, fetched_at
		FROM macro_observations WHERE series_id = $1
		ORDER BY obs_date DESC LIMIT $2
	`, seriesID, limit)
	if err != nil {
		return nil, err
	}
	return scanMacroRows(rows)
}

func scanMacroRows(rows pgx.Rows) ([]MacroObservation, error) {
	defer rows.Close()
	var out []MacroObservation
	for rows.Next() {
		var o MacroObservation
		if err := rows.Scan(&o.SeriesID, &o.ObsDate, &o.Value, &o.Unit, &o.Label, &o.AsOfBasis, &o.Source, &o.SourceURL, &o.FetchedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// UpsertYieldCurve stores a set of quotes sharing one as-of date.
func (r *Repo) UpsertYieldCurve(ctx context.Context, rowsIn []YieldCurveRow) error {
	if len(rowsIn) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, p := range rowsIn {
		var mat any
		if p.MaturityDate != "" {
			mat = p.MaturityDate
		}
		batch.Queue(`
			INSERT INTO yield_curve_points (as_of, market, instrument, tenor, days_to_maturity, maturity_date,
				buy_yield_pct, sell_yield_pct, mid_yield_pct, source, source_url, fetched_at)
			VALUES ($1::date, $2, $3, $4, $5, $6::date, $7, $8, $9, $10, $11, NOW())
			ON CONFLICT (as_of, market, instrument, tenor) DO UPDATE SET
				days_to_maturity = EXCLUDED.days_to_maturity, maturity_date = EXCLUDED.maturity_date,
				buy_yield_pct = EXCLUDED.buy_yield_pct, sell_yield_pct = EXCLUDED.sell_yield_pct,
				mid_yield_pct = EXCLUDED.mid_yield_pct, source = EXCLUDED.source,
				source_url = EXCLUDED.source_url, fetched_at = NOW()
		`, p.AsOf, p.Market, p.Instrument, p.Tenor, p.Days, mat, p.BuyYieldPct, p.SellYieldPct, p.MidYieldPct, p.Source, p.SourceURL)
	}
	return execMacroBatch(ctx, r, batch)
}

// YieldCurveDates returns the most recent distinct quote dates, newest first.
func (r *Repo) YieldCurveDates(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 2
	}
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT TO_CHAR(as_of, 'YYYY-MM-DD') AS d FROM yield_curve_points ORDER BY d DESC LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// YieldCurveOn returns all quotes for one as-of date.
func (r *Repo) YieldCurveOn(ctx context.Context, asOf string) ([]YieldCurveRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT TO_CHAR(as_of, 'YYYY-MM-DD'), market, instrument, tenor, days_to_maturity,
			COALESCE(TO_CHAR(maturity_date, 'YYYY-MM-DD'), ''), buy_yield_pct, sell_yield_pct, mid_yield_pct, source, source_url
		FROM yield_curve_points WHERE as_of = $1::date
		ORDER BY days_to_maturity
	`, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []YieldCurveRow
	for rows.Next() {
		var p YieldCurveRow
		if err := rows.Scan(&p.AsOf, &p.Market, &p.Instrument, &p.Tenor, &p.Days, &p.MaturityDate,
			&p.BuyYieldPct, &p.SellYieldPct, &p.MidYieldPct, &p.Source, &p.SourceURL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpsertNewsArticles stores wire items keyed by their de-duplication key.
func (r *Repo) UpsertNewsArticles(ctx context.Context, items []NewsArticle) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, a := range items {
		batch.Queue(`
			INSERT INTO news_articles (dedupe_key, title, link, source, source_id, category, summary, published_at, fetched_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			ON CONFLICT (dedupe_key) DO UPDATE SET
				summary = CASE WHEN news_articles.summary = '' THEN EXCLUDED.summary ELSE news_articles.summary END,
				published_at = COALESCE(news_articles.published_at, EXCLUDED.published_at)
		`, a.DedupeKey, a.Title, a.Link, a.Source, a.SourceID, a.Category, a.Summary, a.PublishedAt)
	}
	return execMacroBatch(ctx, r, batch)
}

// RecentNewsArticles returns the newest persisted wire items.
func (r *Repo) RecentNewsArticles(ctx context.Context, limit int) ([]NewsArticle, error) {
	if limit <= 0 || limit > 500 {
		limit = 80
	}
	rows, err := r.pool.Query(ctx, `
		SELECT dedupe_key, title, link, source, source_id, category, summary, published_at
		FROM news_articles
		ORDER BY published_at DESC NULLS LAST, fetched_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NewsArticle
	for rows.Next() {
		var a NewsArticle
		if err := rows.Scan(&a.DedupeKey, &a.Title, &a.Link, &a.Source, &a.SourceID, &a.Category, &a.Summary, &a.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func execMacroBatch(ctx context.Context, r *Repo, batch *pgx.Batch) error {
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}
