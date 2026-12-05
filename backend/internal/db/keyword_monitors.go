package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/keywords"
)

// ErrMonitorLimit is returned when a user already has keywords.MaxMonitors monitors.
var ErrMonitorLimit = errors.New("keyword monitor limit reached")

// KeywordMonitor is a stored keyword monitor.
type KeywordMonitor struct {
	ID          int64      `json:"id"`
	UserID      string     `json:"-"`
	Name        string     `json:"name"`
	Terms       []string   `json:"terms"`
	Exclude     []string   `json:"exclude"`
	Symbols     []string   `json:"symbols"`
	Categories  []string   `json:"categories"`
	Mode        string     `json:"mode"`
	Sources     []string   `json:"sources"`
	Channels    []string   `json:"channels"`
	Push        bool       `json:"push"`
	Active      bool       `json:"active"`
	MatchCount  int        `json:"matchCount"`
	LastMatchAt *time.Time `json:"lastMatchAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Spec returns the matcher definition.
func (m KeywordMonitor) Spec() keywords.Spec {
	return keywords.Spec{Terms: m.Terms, Exclude: m.Exclude, Symbols: m.Symbols, Categories: m.Categories, Mode: m.Mode, Sources: m.Sources}
}

const monitorColumns = `id, user_id, name, terms, exclude_terms, symbols, categories, match_mode, sources, channels,
	push, active, match_count, last_match_at, created_at, updated_at`

func scanMonitor(row pgx.Row) (KeywordMonitor, error) {
	var m KeywordMonitor
	err := row.Scan(&m.ID, &m.UserID, &m.Name, &m.Terms, &m.Exclude, &m.Symbols, &m.Categories, &m.Mode, &m.Sources,
		&m.Channels, &m.Push, &m.Active, &m.MatchCount, &m.LastMatchAt, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

func collectMonitors(rows pgx.Rows) ([]KeywordMonitor, error) {
	defer rows.Close()
	out := make([]KeywordMonitor, 0)
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ListMonitors returns the user's monitors, newest first.
func (r *Repo) ListMonitors(ctx context.Context, userID string) ([]KeywordMonitor, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+monitorColumns+` FROM keyword_monitors WHERE user_id = $1 ORDER BY active DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	return collectMonitors(rows)
}

// ActiveMonitors returns every active monitor (the matcher's input).
func (r *Repo) ActiveMonitors(ctx context.Context) ([]KeywordMonitor, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+monitorColumns+` FROM keyword_monitors WHERE active ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return collectMonitors(rows)
}

// GetMonitor returns one of the user's monitors.
func (r *Repo) GetMonitor(ctx context.Context, userID string, id int64) (KeywordMonitor, error) {
	m, err := scanMonitor(r.pool.QueryRow(ctx, `SELECT `+monitorColumns+` FROM keyword_monitors WHERE id = $1 AND user_id = $2`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// CreateMonitor stores a normalised monitor.
func (r *Repo) CreateMonitor(ctx context.Context, userID string, m KeywordMonitor) (KeywordMonitor, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM keyword_monitors WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return m, err
	}
	if n >= keywords.MaxMonitors {
		return m, ErrMonitorLimit
	}
	return scanMonitor(r.pool.QueryRow(ctx, `
		INSERT INTO keyword_monitors (user_id, name, terms, exclude_terms, symbols, categories, match_mode, sources, channels, push, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, TRUE)
		RETURNING `+monitorColumns, userID, strings.TrimSpace(m.Name), nonNil(m.Terms), nonNil(m.Exclude), nonNil(m.Symbols),
		nonNil(m.Categories), m.Mode, nonNil(m.Sources), nonNil(m.Channels), m.Push))
}

// UpdateMonitor replaces a monitor's definition and switches. Changing the
// definition clears earlier matches so the feed reflects the new terms.
func (r *Repo) UpdateMonitor(ctx context.Context, userID string, m KeywordMonitor, specChanged bool) (KeywordMonitor, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return m, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out, err := scanMonitor(tx.QueryRow(ctx, `
		UPDATE keyword_monitors SET name = $3, terms = $4, exclude_terms = $5, symbols = $6, categories = $7, match_mode = $8,
			sources = $9, channels = $10, push = $11, active = $12, updated_at = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING `+monitorColumns, m.ID, userID, strings.TrimSpace(m.Name), nonNil(m.Terms), nonNil(m.Exclude), nonNil(m.Symbols),
		nonNil(m.Categories), m.Mode, nonNil(m.Sources), nonNil(m.Channels), m.Push, m.Active))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if specChanged {
		if _, err := tx.Exec(ctx, `DELETE FROM keyword_monitor_hits WHERE monitor_id = $1`, m.ID); err != nil {
			return out, err
		}
		if _, err := tx.Exec(ctx, `UPDATE keyword_monitors SET match_count = 0, last_match_at = NULL WHERE id = $1`, m.ID); err != nil {
			return out, err
		}
		out.MatchCount, out.LastMatchAt = 0, nil
	}
	return out, tx.Commit(ctx)
}

// DeleteMonitor removes a monitor and its matches.
func (r *Repo) DeleteMonitor(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM keyword_monitors WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MonitorHit is one matched item in a monitor's results feed.
type MonitorHit struct {
	ID          int64           `json:"id"`
	MonitorID   int64           `json:"monitorId"`
	MonitorName string          `json:"monitorName,omitempty"`
	UserID      string          `json:"-"`
	Source      string          `json:"source"`
	ItemKey     string          `json:"itemKey"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary,omitempty"`
	Link        string          `json:"link,omitempty"`
	Symbol      string          `json:"symbol,omitempty"`
	Publisher   string          `json:"publisher,omitempty"`
	Matched     []string        `json:"matched"`
	Spans       []keywords.Span `json:"spans"`
	PublishedAt *time.Time      `json:"publishedAt,omitempty"`
	Backfill    bool            `json:"backfill"`
	EventID     *int64          `json:"eventId,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
}

const hitColumns = `h.id, h.monitor_id, m.name, h.user_id, h.source, h.item_key, h.title, h.summary, h.link, h.symbol, h.publisher,
	h.matched, h.spans, h.published_at, h.backfill, h.event_id, h.created_at`

func scanHit(row pgx.Row) (MonitorHit, error) {
	var h MonitorHit
	var spans []byte
	err := row.Scan(&h.ID, &h.MonitorID, &h.MonitorName, &h.UserID, &h.Source, &h.ItemKey, &h.Title, &h.Summary, &h.Link,
		&h.Symbol, &h.Publisher, &h.Matched, &spans, &h.PublishedAt, &h.Backfill, &h.EventID, &h.CreatedAt)
	if err == nil && len(spans) > 0 {
		_ = json.Unmarshal(spans, &h.Spans)
	}
	if h.Spans == nil {
		h.Spans = []keywords.Span{}
	}
	return h, err
}

// InsertMonitorHits records matches, skipping items already recorded for the
// monitor, and returns only the new rows. Match counters are updated for
// non-backfill hits.
func (r *Repo) InsertMonitorHits(ctx context.Context, hits []MonitorHit) ([]MonitorHit, error) {
	if len(hits) == 0 {
		return nil, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var out []MonitorHit
	counts := map[int64]int{}
	for _, h := range hits {
		spans, _ := json.Marshal(h.Spans)
		if h.Spans == nil {
			spans = []byte("[]")
		}
		var id int64
		var created time.Time
		err := tx.QueryRow(ctx, `
			INSERT INTO keyword_monitor_hits (monitor_id, user_id, source, item_key, title, summary, link, symbol, publisher,
				matched, spans, published_at, backfill)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
			WHERE EXISTS (SELECT 1 FROM keyword_monitors WHERE id = $1)
			ON CONFLICT (monitor_id, item_key) DO NOTHING
			RETURNING id, created_at`,
			h.MonitorID, h.UserID, h.Source, clip(h.ItemKey, 200), clip(h.Title, 500), clip(h.Summary, 1000), clip(h.Link, 1000),
			h.Symbol, clip(h.Publisher, 120), nonNil(h.Matched), spans, h.PublishedAt, h.Backfill).Scan(&id, &created)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		h.ID, h.CreatedAt = id, created
		out = append(out, h)
		counts[h.MonitorID]++
	}
	for id, n := range counts {
		if _, err := tx.Exec(ctx, `UPDATE keyword_monitors SET match_count = match_count + $2, last_match_at = NOW() WHERE id = $1`, id, n); err != nil {
			return nil, err
		}
	}
	return out, tx.Commit(ctx)
}

// SetHitEvents links hits to the notifications they produced.
func (r *Repo) SetHitEvents(ctx context.Context, links map[int64]int64) error {
	if len(links) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for hit, ev := range links {
		b.Queue(`UPDATE keyword_monitor_hits SET event_id = $2 WHERE id = $1`, hit, ev)
	}
	br := r.pool.SendBatch(ctx, b)
	defer br.Close()
	for range links {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// ListMonitorHits returns the user's results feed, newest first. monitorID
// filters to one monitor (0 = all); beforeID pages backwards.
func (r *Repo) ListMonitorHits(ctx context.Context, userID string, monitorID, beforeID int64, limit int) ([]MonitorHit, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT ` + hitColumns + ` FROM keyword_monitor_hits h JOIN keyword_monitors m ON m.id = h.monitor_id WHERE h.user_id = $1`
	args := []any{userID}
	if monitorID > 0 {
		args = append(args, monitorID)
		q += fmt.Sprintf(" AND h.monitor_id = $%d", len(args))
	}
	if beforeID > 0 {
		args = append(args, beforeID)
		q += fmt.Sprintf(" AND h.id < $%d", len(args))
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY h.id DESC LIMIT $%d", len(args))
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MonitorHit, 0)
	for rows.Next() {
		h, err := scanHit(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// PruneMonitorHits drops matches older than keep.
func (r *Repo) PruneMonitorHits(ctx context.Context, keep time.Duration) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM keyword_monitor_hits WHERE created_at < $1`, time.Now().Add(-keep))
	return err
}
