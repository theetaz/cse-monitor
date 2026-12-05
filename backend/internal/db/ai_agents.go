package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/022_ai_agents.sql
var aiAgentsMigrationSQL string

func (r *Repo) migrateAIAgents(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, aiAgentsMigrationSQL); err != nil {
		return fmt.Errorf("apply 022_ai_agents.sql: %w", err)
	}
	return nil
}

// ---- Personal API tokens (MCP endpoint) ----

// APIToken is one personal API token. The token itself is never stored.
type APIToken struct {
	ID         int64      `json:"id"`
	UserID     string     `json:"-"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"` // first characters, to recognise the token
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
}

// MaxAPITokensPerUser caps live tokens per user.
const MaxAPITokensPerUser = 20

// ErrTooManyTokens is returned when the user already has MaxAPITokensPerUser live tokens.
var ErrTooManyTokens = fmt.Errorf("at most %d active API tokens per user; revoke one first", MaxAPITokensPerUser)

const apiTokenCols = `id, user_id, name, prefix, scopes, created_at, last_used_at, expires_at, revoked_at`

func scanAPIToken(row pgx.Row) (APIToken, error) {
	var t APIToken
	err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.Scopes, &t.CreatedAt, &t.LastUsedAt, &t.ExpiresAt, &t.RevokedAt)
	return t, err
}

// CreateAPIToken stores a token by its hash.
func (r *Repo) CreateAPIToken(ctx context.Context, userID, name, hash, prefix string, scopes []string, expires *time.Time) (APIToken, error) {
	if strings.TrimSpace(userID) == "" {
		return APIToken{}, errors.New("a user is required")
	}
	var live int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL
		AND (expires_at IS NULL OR expires_at > NOW())`, userID).Scan(&live); err != nil {
		return APIToken{}, err
	}
	if live >= MaxAPITokensPerUser {
		return APIToken{}, ErrTooManyTokens
	}
	return scanAPIToken(r.pool.QueryRow(ctx, `
		INSERT INTO api_tokens (user_id, name, token_hash, prefix, scopes, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+apiTokenCols, userID, name, hash, prefix, scopes, expires))
}

// ListAPITokens lists the user's tokens, newest first (revoked ones included).
func (r *Repo) ListAPITokens(ctx context.Context, userID string) ([]APIToken, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+apiTokenCols+` FROM api_tokens WHERE user_id = $1 ORDER BY created_at DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		t, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeAPIToken revokes one of the user's tokens.
func (r *Repo) RevokeAPIToken(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `UPDATE api_tokens SET revoked_at = COALESCE(revoked_at, NOW()) WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LookupAPIToken returns the live token with this hash (not revoked, not expired).
func (r *Repo) LookupAPIToken(ctx context.Context, hash string) (*APIToken, error) {
	t, err := scanAPIToken(r.pool.QueryRow(ctx, `SELECT `+apiTokenCols+` FROM api_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > NOW())`, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// TouchAPIToken records a use, at most once a minute per token.
func (r *Repo) TouchAPIToken(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = NOW()
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '1 minute')`, id)
	return err
}

// ---- Morning brief and news digest ----

// BriefSettings is a user's opt-in and schedule (Asia/Colombo HH:MM).
type BriefSettings struct {
	MorningEnabled  bool       `json:"morningEnabled"`
	MorningTime     string     `json:"morningTime"`
	DigestEnabled   bool       `json:"digestEnabled"`
	DigestTime      string     `json:"digestTime"`
	Push            bool       `json:"push"`
	LastMorningDate string     `json:"lastMorningDate,omitempty"`
	LastDigestDate  string     `json:"lastDigestDate,omitempty"`
	UpdatedAt       *time.Time `json:"updatedAt,omitempty"`
}

// DefaultBriefSettings is what a user who never saved settings has (opted out).
func DefaultBriefSettings() BriefSettings {
	return BriefSettings{MorningTime: "08:45", DigestTime: "16:00", Push: true}
}

func dateText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// GetBriefSettings returns the user's settings, or the defaults.
func (r *Repo) GetBriefSettings(ctx context.Context, userID string) (BriefSettings, error) {
	s := DefaultBriefSettings()
	var lm, ld *time.Time
	var up time.Time
	err := r.pool.QueryRow(ctx, `SELECT morning_enabled, morning_time, digest_enabled, digest_time, push,
		last_morning_date, last_digest_date, updated_at FROM ai_brief_settings WHERE user_id = $1`, userID).
		Scan(&s.MorningEnabled, &s.MorningTime, &s.DigestEnabled, &s.DigestTime, &s.Push, &lm, &ld, &up)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s.LastMorningDate, s.LastDigestDate, s.UpdatedAt = dateText(lm), dateText(ld), &up
	return s, nil
}

// SaveBriefSettings stores the user's settings (the last-run dates are kept).
func (r *Repo) SaveBriefSettings(ctx context.Context, userID string, s BriefSettings) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO ai_brief_settings (user_id, morning_enabled, morning_time, digest_enabled, digest_time, push, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (user_id) DO UPDATE SET morning_enabled = EXCLUDED.morning_enabled, morning_time = EXCLUDED.morning_time,
			digest_enabled = EXCLUDED.digest_enabled, digest_time = EXCLUDED.digest_time, push = EXCLUDED.push, updated_at = NOW()
	`, userID, s.MorningEnabled, s.MorningTime, s.DigestEnabled, s.DigestTime, s.Push)
	return err
}

// BriefSubscriber is a user with a brief due.
type BriefSubscriber struct {
	UserID string
	Push   bool
}

// DueBriefSubscribers returns the users who opted in to kind, whose scheduled time (HH:MM) is at
// or before now and who have not had it on date.
func (r *Repo) DueBriefSubscribers(ctx context.Context, kind, date, nowHHMM string) ([]BriefSubscriber, error) {
	var q string
	switch kind {
	case "morning":
		q = `SELECT user_id, push FROM ai_brief_settings WHERE morning_enabled AND morning_time <= $2
			AND (last_morning_date IS NULL OR last_morning_date < $1::date) ORDER BY user_id LIMIT 500`
	case "digest":
		q = `SELECT user_id, push FROM ai_brief_settings WHERE digest_enabled AND digest_time <= $2
			AND (last_digest_date IS NULL OR last_digest_date < $1::date) ORDER BY user_id LIMIT 500`
	default:
		return nil, fmt.Errorf("unknown brief kind %q", kind)
	}
	rows, err := r.pool.Query(ctx, q, date, nowHHMM)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BriefSubscriber
	for rows.Next() {
		var b BriefSubscriber
		if err := rows.Scan(&b.UserID, &b.Push); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// MarkBriefDelivered records that the scheduled brief of kind ran on date for the user.
func (r *Repo) MarkBriefDelivered(ctx context.Context, userID, kind, date string) error {
	col := "last_morning_date"
	if kind == "digest" {
		col = "last_digest_date"
	}
	_, err := r.pool.Exec(ctx, `UPDATE ai_brief_settings SET `+col+` = $2::date WHERE user_id = $1`, userID, date)
	return err
}

// Brief is one stored brief.
type Brief struct {
	ID        int64           `json:"id"`
	Kind      string          `json:"kind"`
	ForDate   string          `json:"forDate"`
	Title     string          `json:"title"`
	UsedLLM   bool            `json:"usedLlm"`
	Model     string          `json:"model,omitempty"`
	Trigger   string          `json:"trigger"`
	CreatedAt time.Time       `json:"createdAt"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

// SaveBrief stores the day's brief of a kind, replacing an earlier one.
func (r *Repo) SaveBrief(ctx context.Context, userID string, b Brief) (Brief, error) {
	var fd time.Time
	err := r.pool.QueryRow(ctx, `
		INSERT INTO ai_briefs (user_id, kind, for_date, title, payload, used_llm, model, trigger)
		VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id, kind, for_date) DO UPDATE SET title = EXCLUDED.title, payload = EXCLUDED.payload,
			used_llm = EXCLUDED.used_llm, model = EXCLUDED.model, trigger = EXCLUDED.trigger, created_at = NOW()
		RETURNING id, for_date, created_at
	`, userID, b.Kind, b.ForDate, b.Title, []byte(b.Payload), b.UsedLLM, b.Model, b.Trigger).Scan(&b.ID, &fd, &b.CreatedAt)
	b.ForDate = fd.Format("2006-01-02")
	if err == nil {
		// Keep a year of briefs per user.
		_, _ = r.pool.Exec(ctx, `DELETE FROM ai_briefs WHERE user_id = $1 AND for_date < CURRENT_DATE - 400`, userID)
	}
	return b, err
}

// ListBriefs lists the user's briefs, newest first, without payloads.
func (r *Repo) ListBriefs(ctx context.Context, userID, kind string, limit int) ([]Brief, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	rows, err := r.pool.Query(ctx, `SELECT id, kind, for_date, title, used_llm, model, trigger, created_at
		FROM ai_briefs WHERE user_id = $1 AND ($2 = '' OR kind = $2) ORDER BY for_date DESC, id DESC LIMIT $3`, userID, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Brief{}
	for rows.Next() {
		var b Brief
		var fd time.Time
		if err := rows.Scan(&b.ID, &b.Kind, &fd, &b.Title, &b.UsedLLM, &b.Model, &b.Trigger, &b.CreatedAt); err != nil {
			return nil, err
		}
		b.ForDate = fd.Format("2006-01-02")
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBrief returns one of the user's briefs with its payload.
func (r *Repo) GetBrief(ctx context.Context, userID string, id int64) (Brief, error) {
	var b Brief
	var fd time.Time
	var payload []byte
	err := r.pool.QueryRow(ctx, `SELECT id, kind, for_date, title, used_llm, model, trigger, created_at, payload
		FROM ai_briefs WHERE id = $1 AND user_id = $2`, id, userID).
		Scan(&b.ID, &b.Kind, &fd, &b.Title, &b.UsedLLM, &b.Model, &b.Trigger, &b.CreatedAt, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	b.ForDate = fd.Format("2006-01-02")
	b.Payload = payload
	return b, err
}

// reassignAIAgentData moves a guest's API tokens, brief settings and briefs to the account they
// signed in to (part of ReassignUserData). Settings and briefs the account already has win.
func reassignAIAgentData(ctx context.Context, tx pgx.Tx, fromID, toID string) error {
	both, from := []any{fromID, toID}, []any{fromID}
	steps := []struct {
		sql  string
		args []any
	}{
		{`UPDATE api_tokens SET user_id = $2 WHERE user_id = $1`, both},
		{`INSERT INTO ai_brief_settings (user_id, morning_enabled, morning_time, digest_enabled, digest_time, push,
			last_morning_date, last_digest_date, updated_at)
		 SELECT $2, morning_enabled, morning_time, digest_enabled, digest_time, push, last_morning_date, last_digest_date, updated_at
		 FROM ai_brief_settings WHERE user_id = $1
		 ON CONFLICT (user_id) DO NOTHING`, both},
		{`DELETE FROM ai_brief_settings WHERE user_id = $1`, from},
		{`UPDATE ai_briefs b SET user_id = $2 WHERE b.user_id = $1 AND NOT EXISTS (
			SELECT 1 FROM ai_briefs t WHERE t.user_id = $2 AND t.kind = b.kind AND t.for_date = b.for_date)`, both},
		{`DELETE FROM ai_briefs WHERE user_id = $1`, from},
	}
	for _, st := range steps {
		if _, err := tx.Exec(ctx, st.sql, st.args...); err != nil {
			return fmt.Errorf("reassign ai agent data: %w", err)
		}
	}
	return nil
}
