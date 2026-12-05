package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

//go:embed migrations/014_alerts.sql
var alertsMigrationSQL string

func (r *Repo) migrateAlerts(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, alertsMigrationSQL); err != nil {
		return fmt.Errorf("apply 014_alerts.sql: %w", err)
	}
	return nil
}

// AlertRule is a persisted alert rule (table price_alerts, extended by 014).
type AlertRule struct {
	ID        int64         `json:"id"`
	UserID    string        `json:"-"`
	Kind      string        `json:"kind"`
	Scope     string        `json:"scope"`
	Symbol    string        `json:"symbol"`
	Condition string        `json:"condition"`
	Threshold float64       `json:"threshold"`
	Params    alerts.Params `json:"params"`
	Repeat    string        `json:"repeat"`
	Active    bool          `json:"active"`
	Push      bool          `json:"push"`
	Note      string        `json:"note,omitempty"`
	// WebhookURL / WebhookStatus: optional per-rule webhook (Phase 1).
	WebhookURL    string     `json:"webhookUrl,omitempty"`
	WebhookStatus string     `json:"webhookStatus,omitempty"`
	TriggerMsg    string     `json:"triggerMsg,omitempty"`
	Triggered     bool       `json:"triggered"`
	TriggeredAt   *time.Time `json:"triggeredAt,omitempty"`
	FireCount     int        `json:"fireCount"`
	LastFiredAt   *time.Time `json:"lastFiredAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	// Summary is a readable description, filled by the API.
	Summary string `json:"summary,omitempty"`
	// TargetPrice mirrors Threshold for clients of the Phase 1 API.
	TargetPrice float64 `json:"targetPrice"`
	// Channels lists the external channels (telegram, email, whatsapp,
	// webhook) the rule delivers to, besides in-app and Web Push.
	Channels []string `json:"channels"`
}

// Rule converts a stored row to the evaluator's model.
func (a AlertRule) Rule() alerts.Rule {
	return alerts.Rule{ID: a.ID, UserID: a.UserID, Kind: a.Kind, Scope: a.Scope, Symbol: a.Symbol,
		Condition: a.Condition, Threshold: a.Threshold, Params: a.Params, Repeat: a.Repeat, Note: a.Note, CreatedAt: a.CreatedAt}
}

const alertRuleColumns = `id, user_id, kind, scope, symbol, condition, target_price, params, repeat_mode, active, push,
	note, webhook_url, webhook_status, trigger_msg, triggered, triggered_at, fire_count, last_fired_at, created_at, channels`

func scanAlertRule(row pgx.Row) (AlertRule, error) {
	var a AlertRule
	var params []byte
	err := row.Scan(&a.ID, &a.UserID, &a.Kind, &a.Scope, &a.Symbol, &a.Condition, &a.Threshold, &params, &a.Repeat,
		&a.Active, &a.Push, &a.Note, &a.WebhookURL, &a.WebhookStatus, &a.TriggerMsg, &a.Triggered, &a.TriggeredAt,
		&a.FireCount, &a.LastFiredAt, &a.CreatedAt, &a.Channels)
	if err != nil {
		return a, err
	}
	if a.Channels == nil {
		a.Channels = []string{}
	}
	if len(params) > 0 {
		_ = json.Unmarshal(params, &a.Params)
	}
	a.TargetPrice = a.Threshold
	return a, nil
}

func collectRules(rows pgx.Rows) ([]AlertRule, error) {
	defer rows.Close()
	out := make([]AlertRule, 0)
	for rows.Next() {
		a, err := scanAlertRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAlertRules returns the user's rules, active first, newest first.
func (r *Repo) ListAlertRules(ctx context.Context, userID string) ([]AlertRule, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+alertRuleColumns+` FROM price_alerts
		WHERE user_id = $1 ORDER BY active DESC, created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return collectRules(rows)
}

// GetAlertRule returns one of the user's rules.
func (r *Repo) GetAlertRule(ctx context.Context, userID string, id int64) (AlertRule, error) {
	a, err := scanAlertRule(r.pool.QueryRow(ctx, `SELECT `+alertRuleColumns+` FROM price_alerts WHERE id = $1 AND user_id = $2`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// CreateAlertRule stores a normalised rule (see alerts.Normalize). The webhook
// URL must already be validated.
func (r *Repo) CreateAlertRule(ctx context.Context, userID string, a AlertRule) (AlertRule, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM price_alerts WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return a, err
	}
	if n >= MaxAlertsPerUser {
		return a, ErrAlertLimit
	}
	params, _ := json.Marshal(a.Params)
	return scanAlertRule(r.pool.QueryRow(ctx, `
		INSERT INTO price_alerts (user_id, kind, scope, symbol, condition, target_price, params, repeat_mode, active, push, note, webhook_url, channels)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE, $9, $10, $11, $12)
		RETURNING `+alertRuleColumns,
		userID, a.Kind, a.Scope, normSymbol(a.Symbol), a.Condition, a.Threshold, params, a.Repeat, a.Push,
		strings.TrimSpace(a.Note), strings.TrimSpace(a.WebhookURL), nonNil(a.Channels)))
}

// AlertRulePatch changes a rule's switches. Re-activating a one-shot rule
// re-arms it (clears its triggered flag and evaluation state).
type AlertRulePatch struct {
	Active *bool   `json:"active,omitempty"`
	Push   *bool   `json:"push,omitempty"`
	Note   *string `json:"note,omitempty"`
	Repeat *string `json:"repeat,omitempty"`
	// Channels replaces the rule's external channels when set (validated by the caller).
	Channels *[]string `json:"channels,omitempty"`
}

// UpdateAlertRule applies a patch to one of the user's rules.
func (r *Repo) UpdateAlertRule(ctx context.Context, userID string, id int64, p AlertRulePatch) (AlertRule, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return AlertRule{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cur, err := scanAlertRule(tx.QueryRow(ctx, `SELECT `+alertRuleColumns+` FROM price_alerts WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return cur, ErrNotFound
	}
	if err != nil {
		return cur, err
	}
	if p.Push != nil {
		cur.Push = *p.Push
	}
	if p.Note != nil {
		cur.Note = strings.TrimSpace(*p.Note)
	}
	if p.Repeat != nil {
		cur.Repeat = *p.Repeat
	}
	if p.Channels != nil {
		cur.Channels = nonNil(*p.Channels)
	}
	rearm := false
	if p.Active != nil {
		if *p.Active && !cur.Active {
			rearm = true
		}
		cur.Active = *p.Active
	}
	if rearm {
		cur.Triggered = false
		if _, err := tx.Exec(ctx, `DELETE FROM alert_state WHERE alert_id = $1`, id); err != nil {
			return cur, err
		}
	}
	out, err := scanAlertRule(tx.QueryRow(ctx, `
		UPDATE price_alerts SET active = $3, push = $4, note = $5, repeat_mode = $6, triggered = $7, channels = $8
		WHERE id = $1 AND user_id = $2
		RETURNING `+alertRuleColumns, id, userID, cur.Active, cur.Push, cur.Note, cur.Repeat, cur.Triggered, nonNil(cur.Channels)))
	if err != nil {
		return out, err
	}
	// A re-armed "once" rule may fire again for the same occurrence key.
	if rearm {
		if _, err := tx.Exec(ctx, `UPDATE alert_events SET dedupe_key = dedupe_key || ':r' || id
			WHERE alert_id = $1 AND dedupe_key LIKE '%:once'`, id); err != nil {
			return out, err
		}
	}
	return out, tx.Commit(ctx)
}

// ActiveAlertRules returns every active rule of every user (the evaluator's input).
func (r *Repo) ActiveAlertRules(ctx context.Context) ([]AlertRule, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+alertRuleColumns+` FROM price_alerts WHERE active ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return collectRules(rows)
}

// AlertStateKey identifies a (rule, symbol) state row.
type AlertStateKey struct {
	AlertID int64
	Symbol  string
}

// LoadAlertStates returns the stored state of the given rules.
func (r *Repo) LoadAlertStates(ctx context.Context, ids []int64) (map[AlertStateKey]alerts.State, error) {
	out := map[AlertStateKey]alerts.State{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT alert_id, symbol, hit, level, seq FROM alert_state WHERE alert_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k AlertStateKey
		st := alerts.State{Known: true}
		if err := rows.Scan(&k.AlertID, &k.Symbol, &st.Hit, &st.Level, &st.Seq); err != nil {
			return nil, err
		}
		out[k] = st
	}
	return out, rows.Err()
}

// SaveAlertStates upserts changed state rows.
func (r *Repo) SaveAlertStates(ctx context.Context, states map[AlertStateKey]alerts.State) error {
	if len(states) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for k, st := range states {
		b.Queue(`INSERT INTO alert_state (alert_id, symbol, hit, level, seq, updated_at)
			VALUES ($1, $2, $3, $4, $5, NOW())
			ON CONFLICT (alert_id, symbol) DO UPDATE SET hit = EXCLUDED.hit, level = EXCLUDED.level, seq = EXCLUDED.seq, updated_at = NOW()`,
			k.AlertID, k.Symbol, st.Hit, st.Level, st.Seq)
	}
	br := r.pool.SendBatch(ctx, b)
	defer br.Close()
	for range states {
		if _, err := br.Exec(); err != nil {
			// The rule may have been deleted mid-pass (foreign key); skip it.
			if strings.Contains(err.Error(), "foreign key") {
				continue
			}
			return err
		}
	}
	return nil
}

// AlertEvent is one delivered notification (alert history / notification centre).
type AlertEvent struct {
	ID        int64          `json:"id"`
	UserID    string         `json:"-"`
	AlertID   *int64         `json:"alertId,omitempty"`
	Source    string         `json:"source"` // alert | topic | test
	Kind      string         `json:"kind"`
	Symbol    string         `json:"symbol,omitempty"`
	Title     string         `json:"title"`
	Message   string         `json:"message"`
	Value     *float64       `json:"value,omitempty"`
	Link      string         `json:"link,omitempty"`
	DedupeKey string         `json:"-"`
	Data      map[string]any `json:"data,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
	ReadAt    *time.Time     `json:"readAt,omitempty"`
	// Repeat is the firing rule's repeat mode ("once" deactivates the rule).
	Repeat string `json:"-"`
	// Note and WebhookURL are copied from the rule for delivery.
	Note       string `json:"note,omitempty"`
	WebhookURL string `json:"-"`
	Push       bool   `json:"-"`
	// Channels are the external channels to deliver to (from the rule or monitor).
	Channels []string `json:"-"`
	// Deliveries are the external delivery records, filled by the API.
	Deliveries []Delivery `json:"deliveries,omitempty"`
}

const alertEventColumns = `id, user_id, alert_id, source, kind, symbol, title, message, value, link, dedupe_key, data, created_at, read_at`

func scanAlertEvent(row pgx.Row) (AlertEvent, error) {
	var e AlertEvent
	var data []byte
	err := row.Scan(&e.ID, &e.UserID, &e.AlertID, &e.Source, &e.Kind, &e.Symbol, &e.Title, &e.Message, &e.Value,
		&e.Link, &e.DedupeKey, &data, &e.CreatedAt, &e.ReadAt)
	if err == nil && len(data) > 2 {
		_ = json.Unmarshal(data, &e.Data)
	}
	return e, err
}

// RecordAlertEvents inserts notifications, skipping any whose (user,
// dedupe_key) already exists, and updates the firing rules (fire count, last
// trigger message; "once" rules switch off). It returns only the newly
// inserted events, so callers deliver each occurrence exactly once.
func (r *Repo) RecordAlertEvents(ctx context.Context, evs []AlertEvent) ([]AlertEvent, error) {
	if len(evs) == 0 {
		return nil, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var out []AlertEvent
	for _, e := range evs {
		data, _ := json.Marshal(e.Data)
		if e.Data == nil {
			data = []byte("{}")
		}
		var id int64
		var created time.Time
		err := tx.QueryRow(ctx, `
			INSERT INTO alert_events (user_id, alert_id, source, kind, symbol, title, message, value, link, dedupe_key, data)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
			WHERE $2::bigint IS NULL OR EXISTS (SELECT 1 FROM price_alerts WHERE id = $2 AND active)
			ON CONFLICT (user_id, dedupe_key) DO NOTHING
			RETURNING id, created_at`,
			e.UserID, e.AlertID, e.Source, e.Kind, normSymbol(e.Symbol), e.Title, e.Message, e.Value, e.Link, e.DedupeKey, data,
		).Scan(&id, &created)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // already delivered, or the rule was switched off meanwhile
		}
		if err != nil {
			return nil, err
		}
		e.ID, e.CreatedAt = id, created
		if e.AlertID != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE price_alerts
				SET fire_count = fire_count + 1, last_fired_at = $2, trigger_msg = $3,
				    triggered = TRUE, triggered_at = $2,
				    active = CASE WHEN repeat_mode = 'once' THEN FALSE ELSE active END
				WHERE id = $1`, *e.AlertID, created, e.Message); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, tx.Commit(ctx)
}

// ListAlertEvents returns the user's notifications, newest first. beforeID
// pages backwards (0 = from the newest).
func (r *Repo) ListAlertEvents(ctx context.Context, userID string, limit int, beforeID int64, unreadOnly bool) ([]AlertEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT ` + alertEventColumns + ` FROM alert_events WHERE user_id = $1`
	args := []any{userID}
	if beforeID > 0 {
		args = append(args, beforeID)
		q += fmt.Sprintf(" AND id < $%d", len(args))
	}
	if unreadOnly {
		q += " AND read_at IS NULL"
	}
	args = append(args, limit)
	q += fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args))
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AlertEvent, 0)
	for rows.Next() {
		e, err := scanAlertEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UnreadAlertEvents counts the user's unread notifications.
func (r *Repo) UnreadAlertEvents(ctx context.Context, userID string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM alert_events WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkAlertEventsRead marks the given notifications (or all when ids is
// empty) as read and returns how many changed.
func (r *Repo) MarkAlertEventsRead(ctx context.Context, userID string, ids []int64) (int64, error) {
	var tag interface{ RowsAffected() int64 }
	var err error
	if len(ids) == 0 {
		tag, err = r.pool.Exec(ctx, `UPDATE alert_events SET read_at = NOW() WHERE user_id = $1 AND read_at IS NULL`, userID)
	} else {
		tag, err = r.pool.Exec(ctx, `UPDATE alert_events SET read_at = NOW() WHERE user_id = $1 AND id = ANY($2) AND read_at IS NULL`, userID, ids)
	}
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ClearAlertEvents deletes the user's read notifications.
func (r *Repo) ClearAlertEvents(ctx context.Context, userID string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM alert_events WHERE user_id = $1 AND read_at IS NOT NULL`, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// MarkSeenItems records announcement or filing ids and returns the ones not
// seen before. On the very first call for a source (empty table) everything is
// recorded and nothing is returned, so a fresh start does not replay the feed.
func (r *Repo) MarkSeenItems(ctx context.Context, source string, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var any bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM alert_seen_items WHERE source = $1)`, source).Scan(&any); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		INSERT INTO alert_seen_items (source, item_id)
		SELECT $1, unnest($2::bigint[])
		ON CONFLICT DO NOTHING
		RETURNING item_id`, source, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var fresh []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		fresh = append(fresh, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !any {
		return nil, nil
	}
	return fresh, nil
}

// PruneAlertData drops old notifications and seen-item markers.
func (r *Repo) PruneAlertData(ctx context.Context, keepEvents, keepSeen time.Duration) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM alert_events WHERE created_at < $1`, time.Now().Add(-keepEvents)); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx, `DELETE FROM alert_seen_items WHERE seen_at < $1`, time.Now().Add(-keepSeen))
	return err
}

// ---- Bulk-alert members ----

// WatchlistMembers returns the symbols on any of each user's named
// watchlists. Users who never opened a named watchlist still have only the
// legacy single-list rows, which are used for them.
func (r *Repo) WatchlistMembers(ctx context.Context, userIDs []string) (map[string][]string, error) {
	return r.membersQuery(ctx, `
		SELECT user_id, symbol FROM (
			SELECT w.user_id, s.symbol, MIN(s.added_at) AS added_at
			FROM watchlist_symbols s JOIN watchlists w ON w.id = s.watchlist_id
			WHERE w.user_id = ANY($1)
			GROUP BY w.user_id, s.symbol
			UNION ALL
			SELECT i.user_id, i.symbol, i.added_at FROM watchlist_items i
			WHERE i.user_id = ANY($1) AND NOT EXISTS (SELECT 1 FROM watchlists w WHERE w.user_id = i.user_id)
		) m ORDER BY user_id, added_at, symbol`, userIDs)
}

// PortfolioMembers returns each user's held symbols: the open positions of all their portfolios,
// replayed from the trade ledger (portfolio_transactions) with the recorded corporate actions,
// so splits, bonus issues and full sales are reflected exactly as on the portfolio desk.
func (r *Repo) PortfolioMembers(ctx context.Context, userIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(userIDs) == 0 {
		return out, nil
	}
	type bookKey struct {
		user string
		id   int64
	}
	trades := map[bookKey][]portfolio.Trade{}
	rows, err := r.pool.Query(ctx, `
		SELECT user_id, portfolio_id, id, TO_CHAR(trade_date, 'YYYY-MM-DD'), symbol, side, shares, price, fees_lkr
		FROM portfolio_transactions
		WHERE user_id = ANY($1) AND account_type = 'real' AND portfolio_id IS NOT NULL
		ORDER BY trade_date ASC, id ASC
	`, userIDs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k bookKey
		var t portfolio.Trade
		if err := rows.Scan(&k.user, &k.id, &t.ID, &t.Date, &t.Symbol, &t.Side, &t.Shares, &t.Price, &t.Fees); err != nil {
			rows.Close()
			return nil, err
		}
		trades[k] = append(trades[k], t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(trades) == 0 {
		return out, nil
	}
	actions := map[bookKey][]portfolio.Action{}
	arows, err := r.pool.Query(ctx, `SELECT user_id, portfolio_id, `+actionCols+` FROM portfolio_corporate_actions
		WHERE user_id = ANY($1) ORDER BY ex_date, id`, userIDs)
	if err != nil {
		return nil, err
	}
	for arows.Next() {
		var k bookKey
		var a portfolio.Action
		if err := arows.Scan(&k.user, &k.id, &a.ID, &a.Symbol, &a.Kind, &a.ExDate, &a.PayDate, &a.DPS, &a.RatioHeld, &a.Factor,
			&a.Price, &a.Shares, &a.WHTPct, &a.Status, &a.Auto, &a.SourceKey, &a.Note); err != nil {
			arows.Close()
			return nil, err
		}
		actions[k] = append(actions[k], a)
	}
	arows.Close()
	if err := arows.Err(); err != nil {
		return nil, err
	}
	today := tz.Today()
	seen := map[string]map[string]bool{}
	for k, ts := range trades {
		res := portfolio.Replay(ts, actions[k], today, 0)
		for sym, pos := range res.Positions {
			if pos == nil || pos.Shares <= 0 {
				continue
			}
			sym = normSymbol(sym)
			if seen[k.user] == nil {
				seen[k.user] = map[string]bool{}
			}
			if !seen[k.user][sym] {
				seen[k.user][sym] = true
				out[k.user] = append(out[k.user], sym)
			}
		}
	}
	for u := range out {
		sort.Strings(out[u])
	}
	return out, nil
}

func (r *Repo) membersQuery(ctx context.Context, q string, userIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, q, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u, s string
		if err := rows.Scan(&u, &s); err != nil {
			return nil, err
		}
		out[u] = append(out[u], normSymbol(s))
	}
	return out, rows.Err()
}

// ---- Public topics ----

// ListTopicSubscriptions returns the topics the user follows.
func (r *Repo) ListTopicSubscriptions(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT topic FROM alert_topic_subscriptions WHERE user_id = $1 ORDER BY topic`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetTopicSubscription follows or unfollows a topic.
func (r *Repo) SetTopicSubscription(ctx context.Context, userID, topic string, on bool) error {
	var err error
	if on {
		_, err = r.pool.Exec(ctx, `INSERT INTO alert_topic_subscriptions (user_id, topic) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, topic)
	} else {
		_, err = r.pool.Exec(ctx, `DELETE FROM alert_topic_subscriptions WHERE user_id = $1 AND topic = $2`, userID, topic)
	}
	return err
}

// TopicSubscribers returns the followers of every topic.
func (r *Repo) TopicSubscribers(ctx context.Context) (map[string][]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT topic, user_id FROM alert_topic_subscriptions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var t, u string
		if err := rows.Scan(&t, &u); err != nil {
			return nil, err
		}
		out[t] = append(out[t], u)
	}
	return out, rows.Err()
}

// ---- Web Push subscriptions ----

// PushSubscription is one browser or device registered for push.
type PushSubscription struct {
	ID            int64      `json:"id"`
	UserID        string     `json:"-"`
	Endpoint      string     `json:"-"`
	EndpointHost  string     `json:"endpointHost"`
	P256dh        string     `json:"-"`
	Auth          string     `json:"-"`
	UserAgent     string     `json:"userAgent,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	Failures      int        `json:"failures"`
}

const pushColumns = `id, user_id, endpoint, p256dh, auth, user_agent, created_at, last_success_at, last_error, failures`

func scanPush(row pgx.Row) (PushSubscription, error) {
	var p PushSubscription
	err := row.Scan(&p.ID, &p.UserID, &p.Endpoint, &p.P256dh, &p.Auth, &p.UserAgent, &p.CreatedAt, &p.LastSuccessAt, &p.LastError, &p.Failures)
	if err == nil {
		p.EndpointHost = endpointHost(p.Endpoint)
	}
	return p, err
}

func endpointHost(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	return u
}

// MaxPushSubscriptionsPerUser caps registered devices per user.
const MaxPushSubscriptionsPerUser = 10

// UpsertPushSubscription registers (or moves to userID) a browser subscription.
func (r *Repo) UpsertPushSubscription(ctx context.Context, userID string, p PushSubscription) (PushSubscription, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM push_subscriptions WHERE user_id = $1 AND endpoint <> $2`, userID, p.Endpoint).Scan(&n); err != nil {
		return p, err
	}
	if n >= MaxPushSubscriptionsPerUser {
		// Drop the oldest device instead of refusing the new one.
		if _, err := r.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = (
			SELECT id FROM push_subscriptions WHERE user_id = $1 ORDER BY created_at LIMIT 1)`, userID); err != nil {
			return p, err
		}
	}
	ua := p.UserAgent
	if len(ua) > 300 {
		ua = ua[:300]
	}
	return scanPush(r.pool.QueryRow(ctx, `
		INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, user_agent)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth,
			user_agent = EXCLUDED.user_agent, failures = 0, last_error = ''
		RETURNING `+pushColumns, userID, p.Endpoint, p.P256dh, p.Auth, ua))
}

// DeletePushSubscription removes one of the user's devices by endpoint or id.
func (r *Repo) DeletePushSubscription(ctx context.Context, userID, endpoint string, id int64) (int64, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND (endpoint = $2 OR id = $3)`, userID, endpoint, id)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ListPushSubscriptions returns the user's devices.
func (r *Repo) ListPushSubscriptions(ctx context.Context, userID string) ([]PushSubscription, error) {
	return r.pushQuery(ctx, `SELECT `+pushColumns+` FROM push_subscriptions WHERE user_id = $1 ORDER BY created_at`, userID)
}

// PushSubscriptionsFor returns the devices of several users.
func (r *Repo) PushSubscriptionsFor(ctx context.Context, userIDs []string) ([]PushSubscription, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return r.pushQuery(ctx, `SELECT `+pushColumns+` FROM push_subscriptions WHERE user_id = ANY($1)`, userIDs)
}

func (r *Repo) pushQuery(ctx context.Context, q string, arg any) ([]PushSubscription, error) {
	rows, err := r.pool.Query(ctx, q, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PushSubscription, 0)
	for rows.Next() {
		p, err := scanPush(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// MaxPushFailures removes a device after this many consecutive failures.
const MaxPushFailures = 8

// RecordPushResult stores a delivery outcome. Gone subscriptions (404/410)
// and ones that keep failing are deleted.
func (r *Repo) RecordPushResult(ctx context.Context, id int64, sendErr error, gone bool) error {
	if gone {
		_, err := r.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, id)
		return err
	}
	if sendErr == nil {
		_, err := r.pool.Exec(ctx, `UPDATE push_subscriptions SET last_success_at = NOW(), failures = 0, last_error = '' WHERE id = $1`, id)
		return err
	}
	msg := sendErr.Error()
	if len(msg) > 300 {
		msg = msg[:300]
	}
	_, err := r.pool.Exec(ctx, `UPDATE push_subscriptions SET failures = failures + 1, last_error = $2 WHERE id = $1`, id, msg)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1 AND failures >= $2`, id, MaxPushFailures)
	return err
}

// reassignAlertData moves notifications, topic subscriptions and push devices
// with the rest of a user's data (see ReassignUserData).
func reassignAlertData(ctx context.Context, tx pgx.Tx, fromID, toID string) error {
	stmts := []string{
		`DELETE FROM alert_events src WHERE src.user_id = $1 AND EXISTS (
			SELECT 1 FROM alert_events dst WHERE dst.user_id = $2 AND dst.dedupe_key = src.dedupe_key)`,
		`UPDATE alert_events SET user_id = $2 WHERE user_id = $1`,
		`INSERT INTO alert_topic_subscriptions (user_id, topic, created_at)
			SELECT $2, topic, created_at FROM alert_topic_subscriptions WHERE user_id = $1 ON CONFLICT DO NOTHING`,
		`DELETE FROM alert_topic_subscriptions WHERE user_id = $1 AND $2 <> ''`,
		`UPDATE push_subscriptions SET user_id = $2 WHERE user_id = $1`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, fromID, toID); err != nil {
			return fmt.Errorf("reassign alert data: %w", err)
		}
	}
	return reassignChannelData(ctx, tx, fromID, toID)
}
