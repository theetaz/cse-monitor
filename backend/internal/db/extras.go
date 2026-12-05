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

//go:embed migrations/025_extras.sql
var extrasMigrationSQL string

func (r *Repo) migrateExtras(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, extrasMigrationSQL); err != nil {
		return fmt.Errorf("apply 025_extras.sql: %w", err)
	}
	return nil
}

// MacroSeriesByPrefix returns the newest `perSeries` observations of every
// series whose id starts with prefix, newest first within each series.
func (r *Repo) MacroSeriesByPrefix(ctx context.Context, prefix string, perSeries int) (map[string][]MacroObservation, error) {
	if perSeries <= 0 || perSeries > 2000 {
		perSeries = 60
	}
	rows, err := r.pool.Query(ctx, `
		SELECT series_id, TO_CHAR(obs_date, 'YYYY-MM-DD'), value, unit, label, as_of_basis, source, source_url, fetched_at
		FROM (
			SELECT *, ROW_NUMBER() OVER (PARTITION BY series_id ORDER BY obs_date DESC) AS rn
			FROM macro_observations
			WHERE series_id LIKE $1
		) s
		WHERE rn <= $2
		ORDER BY series_id, obs_date DESC
	`, escapeLike(prefix)+"%", perSeries)
	if err != nil {
		return nil, err
	}
	list, err := scanMacroRows(rows)
	if err != nil {
		return nil, err
	}
	out := map[string][]MacroObservation{}
	for _, o := range list {
		out[o.SeriesID] = append(out[o.SeriesID], o)
	}
	return out, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// TradeFlow is one stored annual trade value (see worldmkt.TradeRow).
type TradeFlow struct {
	Year      int       `json:"year"`
	Flow      string    `json:"flow"`
	Kind      string    `json:"kind"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	ISO3      string    `json:"iso3,omitempty"`
	ValueUSD  float64   `json:"valueUsd"`
	Source    string    `json:"source"`
	SourceURL string    `json:"sourceUrl"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// ReplaceTradeFlows replaces every row of one year, flow and kind.
func (r *Repo) ReplaceTradeFlows(ctx context.Context, year int, flow, kind string, rows []TradeFlow) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM trade_flows WHERE year = $1 AND flow = $2 AND kind = $3`, year, flow, kind); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, t := range rows {
		batch.Queue(`INSERT INTO trade_flows (year, flow, kind, code, name, iso3, value_usd, source, source_url, fetched_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
			ON CONFLICT (year, flow, kind, code) DO UPDATE SET name = EXCLUDED.name, iso3 = EXCLUDED.iso3,
				value_usd = EXCLUDED.value_usd, source = EXCLUDED.source, source_url = EXCLUDED.source_url, fetched_at = NOW()`,
			year, flow, kind, t.Code, t.Name, t.ISO3, t.ValueUSD, t.Source, t.SourceURL)
	}
	if batch.Len() > 0 {
		br := tx.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return err
			}
		}
		if err := br.Close(); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// TradeYears returns the years with stored trade rows, newest first.
func (r *Repo) TradeYears(ctx context.Context) ([]int, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT year FROM trade_flows ORDER BY year DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, rows.Err()
}

// ListTradeFlows returns every stored row of one year, largest first.
func (r *Repo) ListTradeFlows(ctx context.Context, year int) ([]TradeFlow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT year, flow, kind, code, name, iso3, value_usd, source, source_url, fetched_at
		FROM trade_flows WHERE year = $1 ORDER BY flow, kind, value_usd DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TradeFlow
	for rows.Next() {
		var t TradeFlow
		if err := rows.Scan(&t.Year, &t.Flow, &t.Kind, &t.Code, &t.Name, &t.ISO3, &t.ValueUSD, &t.Source, &t.SourceURL, &t.FetchedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// BrokerCall is a user's private record of a broker's call on a stock.
type BrokerCall struct {
	ID          int64     `json:"id"`
	Symbol      string    `json:"symbol"`
	Broker      string    `json:"broker"`
	Rating      string    `json:"rating"`
	TargetPrice *float64  `json:"targetPrice"`
	PriceAtCall *float64  `json:"priceAtCall"`
	CallDate    string    `json:"callDate"` // YYYY-MM-DD
	Horizon     string    `json:"horizon"`
	SourceURL   string    `json:"sourceUrl"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// MaxBrokerCallsPerUser bounds the rows one user can keep.
const MaxBrokerCallsPerUser = 2000

// ErrBrokerCallLimit is returned when a user already has the maximum number of calls.
var ErrBrokerCallLimit = errors.New("broker call limit reached")

const brokerCallCols = `id, symbol, broker, rating, target_price, price_at_call, TO_CHAR(call_date, 'YYYY-MM-DD'), horizon, source_url, note, created_at, updated_at`

func scanBrokerCall(row pgx.Row) (BrokerCall, error) {
	var c BrokerCall
	err := row.Scan(&c.ID, &c.Symbol, &c.Broker, &c.Rating, &c.TargetPrice, &c.PriceAtCall, &c.CallDate, &c.Horizon, &c.SourceURL, &c.Note, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// ListBrokerCalls returns the user's calls, newest call first; symbol "" lists all.
func (r *Repo) ListBrokerCalls(ctx context.Context, userID, symbol string) ([]BrokerCall, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+brokerCallCols+` FROM broker_calls
		WHERE user_id = $1 AND ($2 = '' OR symbol = $2)
		ORDER BY call_date DESC, id DESC LIMIT 2000`, userID, symbol)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrokerCall{}
	for rows.Next() {
		c, err := scanBrokerCall(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateBrokerCall stores a new call for the user.
func (r *Repo) CreateBrokerCall(ctx context.Context, userID string, c BrokerCall) (BrokerCall, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM broker_calls WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return BrokerCall{}, err
	}
	if n >= MaxBrokerCallsPerUser {
		return BrokerCall{}, ErrBrokerCallLimit
	}
	return scanBrokerCall(r.pool.QueryRow(ctx, `
		INSERT INTO broker_calls (user_id, symbol, broker, rating, target_price, price_at_call, call_date, horizon, source_url, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10)
		RETURNING `+brokerCallCols,
		userID, c.Symbol, c.Broker, c.Rating, c.TargetPrice, c.PriceAtCall, c.CallDate, c.Horizon, c.SourceURL, c.Note))
}

// UpdateBrokerCall replaces the editable fields of one of the user's calls.
func (r *Repo) UpdateBrokerCall(ctx context.Context, userID string, id int64, c BrokerCall) (BrokerCall, error) {
	return scanBrokerCall(r.pool.QueryRow(ctx, `
		UPDATE broker_calls SET symbol = $3, broker = $4, rating = $5, target_price = $6, price_at_call = $7,
			call_date = $8::date, horizon = $9, source_url = $10, note = $11, updated_at = NOW()
		WHERE user_id = $1 AND id = $2
		RETURNING `+brokerCallCols,
		userID, id, c.Symbol, c.Broker, c.Rating, c.TargetPrice, c.PriceAtCall, c.CallDate, c.Horizon, c.SourceURL, c.Note))
}

// DeleteBrokerCall removes one of the user's calls.
func (r *Repo) DeleteBrokerCall(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM broker_calls WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
