package db

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/016_events_ai.sql
var eventsAIMigrationSQL string

func (r *Repo) migrateEventsAI(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, eventsAIMigrationSQL); err != nil {
		return fmt.Errorf("apply 016_events_ai.sql: %w", err)
	}
	return nil
}

// ---- Corporate event notices and dated events ----

// EventNotice is one fetched CSE announcement that announces dated events.
type EventNotice struct {
	AnnouncementID int64           `json:"announcementId"`
	CompanyCode    string          `json:"companyCode"`
	Symbol         string          `json:"symbol"`
	Company        string          `json:"company"`
	Category       string          `json:"category"`
	EventType      string          `json:"eventType"`
	AnnouncedOn    string          `json:"announcedOn,omitempty"` // YYYY-MM-DD
	DetailType     string          `json:"detailType,omitempty"`
	Raw            json.RawMessage `json:"raw,omitempty"`
	FetchError     string          `json:"fetchError,omitempty"`
}

// CorporateEventRow is one dated event extracted from a notice.
type CorporateEventRow struct {
	AnnouncementID int64             `json:"announcementId"`
	DateKind       string            `json:"dateKind"`
	DateLabel      string            `json:"dateLabel"`
	EventDate      string            `json:"eventDate"` // YYYY-MM-DD
	EventType      string            `json:"eventType"`
	CompanyCode    string            `json:"companyCode"`
	Symbol         string            `json:"symbol"`
	Company        string            `json:"company"`
	Title          string            `json:"title"`
	Category       string            `json:"category,omitempty"`
	AnnouncedOn    string            `json:"announcedOn,omitempty"`
	Details        map[string]string `json:"details,omitempty"`
}

func nullDate(s string) any {
	s = strings.TrimSpace(s)
	if len(s) < 10 {
		return nil
	}
	return s[:10]
}

// KnownEventNotices returns which of the given announcement ids need no fetch:
// fetched successfully, or failed within the last day (retried daily).
func (r *Repo) KnownEventNotices(ctx context.Context, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT announcement_id FROM corporate_event_notices
		WHERE announcement_id = ANY($1) AND (fetch_error = '' OR fetched_at > NOW() - INTERVAL '1 day')
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SaveEventNotice stores a notice and replaces its dated events in one transaction.
func (r *Repo) SaveEventNotice(ctx context.Context, n EventNotice, events []CorporateEventRow) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var raw any
	if len(n.Raw) > 0 {
		raw = []byte(n.Raw)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO corporate_event_notices (announcement_id, company_code, symbol, company, category, event_type,
			announced_on, detail_type, raw, fetch_error, fetched_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7::date,$8,$9,$10,NOW())
		ON CONFLICT (announcement_id) DO UPDATE SET
			company_code = EXCLUDED.company_code, symbol = EXCLUDED.symbol, company = EXCLUDED.company,
			category = EXCLUDED.category, event_type = EXCLUDED.event_type, announced_on = EXCLUDED.announced_on,
			detail_type = EXCLUDED.detail_type, raw = COALESCE(EXCLUDED.raw, corporate_event_notices.raw),
			fetch_error = EXCLUDED.fetch_error, fetched_at = NOW()
	`, n.AnnouncementID, n.CompanyCode, n.Symbol, n.Company, n.Category, n.EventType,
		nullDate(n.AnnouncedOn), n.DetailType, raw, n.FetchError); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM corporate_events WHERE announcement_id = $1`, n.AnnouncementID); err != nil {
		return err
	}
	for _, e := range events {
		if nullDate(e.EventDate) == nil {
			continue
		}
		details, _ := json.Marshal(e.Details)
		if e.Details == nil {
			details = []byte("{}")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO corporate_events (announcement_id, date_kind, event_date, event_type, company_code, symbol, company, title, details, date_label)
			VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (announcement_id, date_kind) DO UPDATE SET
				event_date = EXCLUDED.event_date, event_type = EXCLUDED.event_type, title = EXCLUDED.title,
				details = EXCLUDED.details, date_label = EXCLUDED.date_label
		`, n.AnnouncementID, e.DateKind, nullDate(e.EventDate), e.EventType, n.CompanyCode, n.Symbol, n.Company, e.Title, details, e.DateLabel); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ListEventNotices returns stored notices (with their raw payloads), newest first.
func (r *Repo) ListEventNotices(ctx context.Context) ([]EventNotice, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT announcement_id, company_code, symbol, company, category, event_type,
		       COALESCE(to_char(announced_on, 'YYYY-MM-DD'), ''), detail_type, raw, fetch_error
		FROM corporate_event_notices ORDER BY announced_on DESC NULLS LAST, announcement_id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EventNotice
	for rows.Next() {
		var n EventNotice
		var raw []byte
		if err := rows.Scan(&n.AnnouncementID, &n.CompanyCode, &n.Symbol, &n.Company, &n.Category, &n.EventType,
			&n.AnnouncedOn, &n.DetailType, &raw, &n.FetchError); err != nil {
			return nil, err
		}
		n.Raw = raw
		out = append(out, n)
	}
	return out, rows.Err()
}

// ListCorporateEvents returns dated events between from and to (inclusive, YYYY-MM-DD).
func (r *Repo) ListCorporateEvents(ctx context.Context, from, to string) ([]CorporateEventRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.announcement_id, e.date_kind, to_char(e.event_date, 'YYYY-MM-DD'), e.event_type, e.company_code,
		       e.symbol, e.company, e.title, e.details, e.date_label, n.category, COALESCE(to_char(n.announced_on, 'YYYY-MM-DD'), '')
		FROM corporate_events e
		JOIN corporate_event_notices n ON n.announcement_id = e.announcement_id
		WHERE e.event_date BETWEEN $1::date AND $2::date
		ORDER BY e.event_date, e.company_code, e.date_kind
	`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CorporateEventRow
	for rows.Next() {
		var e CorporateEventRow
		var details []byte
		if err := rows.Scan(&e.AnnouncementID, &e.DateKind, &e.EventDate, &e.EventType, &e.CompanyCode, &e.Symbol,
			&e.Company, &e.Title, &details, &e.DateLabel, &e.Category, &e.AnnouncedOn); err != nil {
			return nil, err
		}
		if len(details) > 0 {
			_ = json.Unmarshal(details, &e.Details)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// FilingPeriodRow is the filing history used to estimate results due dates.
type FilingPeriodRow struct {
	Symbol       string
	PeriodEnd    string // YYYY-MM-DD
	UploadedDate string // YYYY-MM-DD
	FYEMonth     int
	DocType      string
}

// ListFilingPeriods returns every filing with a period end and upload date.
func (r *Repo) ListFilingPeriods(ctx context.Context) ([]FilingPeriodRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, to_char(period_end, 'YYYY-MM-DD'), uploaded_date, fye_month, doc_type
		FROM filing_documents
		WHERE period_end IS NOT NULL AND uploaded_date <> ''
		ORDER BY symbol, period_end DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FilingPeriodRow
	for rows.Next() {
		var f FilingPeriodRow
		if err := rows.Scan(&f.Symbol, &f.PeriodEnd, &f.UploadedDate, &f.FYEMonth, &f.DocType); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---- Calendar feed tokens ----

func newFeedToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CalendarFeedToken returns the user's feed token, creating one when missing
// or when rotate is true.
func (r *Repo) CalendarFeedToken(ctx context.Context, userID string, rotate bool) (string, error) {
	if strings.TrimSpace(userID) == "" {
		return "", errors.New("a user is required")
	}
	if !rotate {
		var tok string
		err := r.pool.QueryRow(ctx, `SELECT token FROM calendar_feed_tokens WHERE user_id = $1`, userID).Scan(&tok)
		if err == nil {
			return tok, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	tok, err := newFeedToken()
	if err != nil {
		return "", err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO calendar_feed_tokens (user_id, token) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET token = EXCLUDED.token, created_at = NOW()
	`, userID, tok)
	return tok, err
}

// UserForCalendarToken resolves a feed token to its user id.
func (r *Repo) UserForCalendarToken(ctx context.Context, token string) (string, error) {
	token = strings.TrimSpace(token)
	if len(token) < 16 || len(token) > 128 {
		return "", ErrNotFound
	}
	var uid string
	err := r.pool.QueryRow(ctx, `SELECT user_id FROM calendar_feed_tokens WHERE token = $1`, token).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return uid, err
}

// ---- AI summaries cache ----

// AISummaryRow is one cached summary.
type AISummaryRow struct {
	Kind        string
	Subject     string
	FactsHash   string
	Payload     json.RawMessage
	UsedLLM     bool
	Model       string
	GeneratedAt time.Time
}

// GetAISummary returns a cached summary, or ErrNotFound.
func (r *Repo) GetAISummary(ctx context.Context, kind, subject string) (*AISummaryRow, error) {
	row := AISummaryRow{Kind: kind, Subject: subject}
	var payload []byte
	err := r.pool.QueryRow(ctx, `
		SELECT facts_hash, payload, used_llm, model, generated_at FROM ai_summaries WHERE kind = $1 AND subject = $2
	`, kind, subject).Scan(&row.FactsHash, &payload, &row.UsedLLM, &row.Model, &row.GeneratedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	row.Payload = payload
	return &row, nil
}

// SaveAISummary upserts a cached summary.
func (r *Repo) SaveAISummary(ctx context.Context, s AISummaryRow) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO ai_summaries (kind, subject, facts_hash, payload, used_llm, model, generated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (kind, subject) DO UPDATE SET facts_hash = EXCLUDED.facts_hash, payload = EXCLUDED.payload,
			used_llm = EXCLUDED.used_llm, model = EXCLUDED.model, generated_at = NOW()
	`, s.Kind, s.Subject, s.FactsHash, []byte(s.Payload), s.UsedLLM, s.Model)
	return err
}

// ---- AI chat history ----

// ChatThread is one saved conversation.
type ChatThread struct {
	ID        int64         `json:"id"`
	Title     string        `json:"title"`
	Symbols   []string      `json:"symbols"`
	Scope     string        `json:"scope"` // stock | market
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
	Messages  []ChatMessage `json:"messages,omitempty"`
	Count     int           `json:"messageCount"`
}

// ChatMessage is one turn of a thread.
type ChatMessage struct {
	ID        int64           `json:"id"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Citations json.RawMessage `json:"citations"`
	UsedLLM   bool            `json:"usedLlm"`
	Model     string          `json:"model,omitempty"`
	ToolCalls json.RawMessage `json:"toolCalls,omitempty"` // tools the answer called (see llm.ToolCallRecord)
	Persona   string          `json:"persona,omitempty"`   // persona agent that wrote the answer ('' = general)
	CreatedAt time.Time       `json:"createdAt"`
}

// MaxChatThreadsPerUser caps saved threads; the oldest are pruned.
const MaxChatThreadsPerUser = 100

// CreateChatThread creates a thread for the user.
func (r *Repo) CreateChatThread(ctx context.Context, userID, title string, symbols []string) (ChatThread, error) {
	return r.CreateScopedChatThread(ctx, userID, title, "stock", symbols)
}

// CreateScopedChatThread creates a stock thread (one or two symbols) or a market-wide thread.
func (r *Repo) CreateScopedChatThread(ctx context.Context, userID, title, scope string, symbols []string) (ChatThread, error) {
	if symbols == nil {
		symbols = []string{}
	}
	if scope != "market" {
		scope = "stock"
	}
	t := ChatThread{Title: title, Symbols: symbols, Scope: scope}
	if strings.TrimSpace(userID) == "" {
		return t, errors.New("a user is required")
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO ai_chat_threads (user_id, title, symbols, scope) VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, userID, title, symbols, scope).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	_, _ = r.pool.Exec(ctx, `
		DELETE FROM ai_chat_threads WHERE user_id = $1 AND id NOT IN (
			SELECT id FROM ai_chat_threads WHERE user_id = $1 ORDER BY updated_at DESC LIMIT $2)
	`, userID, MaxChatThreadsPerUser)
	return t, nil
}

// ListChatThreads lists the user's threads, newest first, optionally only
// those that include symbol.
func (r *Repo) ListChatThreads(ctx context.Context, userID, symbol string) ([]ChatThread, error) {
	return r.ListScopedChatThreads(ctx, userID, symbol, "")
}

// ListScopedChatThreads lists the user's threads, optionally only those of one scope
// (stock | market) or that include symbol.
func (r *Repo) ListScopedChatThreads(ctx context.Context, userID, symbol, scope string) ([]ChatThread, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.title, t.symbols, t.scope, t.created_at, t.updated_at,
		       (SELECT COUNT(*) FROM ai_chat_messages m WHERE m.thread_id = t.id)
		FROM ai_chat_threads t
		WHERE t.user_id = $1 AND ($2 = '' OR $2 = ANY(t.symbols)) AND ($3 = '' OR t.scope = $3)
		ORDER BY t.updated_at DESC LIMIT 200
	`, userID, normSymbol(symbol), scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatThread{}
	for rows.Next() {
		var t ChatThread
		if err := rows.Scan(&t.ID, &t.Title, &t.Symbols, &t.Scope, &t.CreatedAt, &t.UpdatedAt, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetChatThread returns one of the user's threads with its messages.
func (r *Repo) GetChatThread(ctx context.Context, userID string, id int64) (*ChatThread, error) {
	var t ChatThread
	err := r.pool.QueryRow(ctx, `
		SELECT id, title, symbols, scope, created_at, updated_at FROM ai_chat_threads WHERE id = $1 AND user_id = $2
	`, id, userID).Scan(&t.ID, &t.Title, &t.Symbols, &t.Scope, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, role, content, citations, used_llm, model, tool_calls, persona, created_at
		FROM ai_chat_messages WHERE thread_id = $1 ORDER BY id
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	t.Messages = []ChatMessage{}
	for rows.Next() {
		var m ChatMessage
		var cites, calls []byte
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &cites, &m.UsedLLM, &m.Model, &calls, &m.Persona, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Citations = cites
		if len(calls) > 2 {
			m.ToolCalls = calls
		}
		t.Messages = append(t.Messages, m)
	}
	t.Count = len(t.Messages)
	return &t, rows.Err()
}

// AppendChatMessage adds a message to one of the user's threads.
func (r *Repo) AppendChatMessage(ctx context.Context, userID string, threadID int64, m ChatMessage) (ChatMessage, error) {
	cites := []byte(m.Citations)
	if len(cites) == 0 {
		cites = []byte("[]")
	}
	calls := []byte(m.ToolCalls)
	if len(calls) == 0 {
		calls = []byte("[]")
	}
	err := r.pool.QueryRow(ctx, `
		WITH owned AS (
			UPDATE ai_chat_threads SET updated_at = NOW() WHERE id = $1 AND user_id = $2 RETURNING id
		)
		INSERT INTO ai_chat_messages (thread_id, role, content, citations, used_llm, model, tool_calls, persona)
		SELECT id, $3, $4, $5, $6, $7, $8, $9 FROM owned
		RETURNING id, created_at
	`, threadID, userID, m.Role, m.Content, cites, m.UsedLLM, m.Model, calls, m.Persona).Scan(&m.ID, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	m.Citations = cites
	return m, err
}

// RenameChatThread sets a thread's title.
func (r *Repo) RenameChatThread(ctx context.Context, userID string, id int64, title string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE ai_chat_threads SET title = $3 WHERE id = $1 AND user_id = $2`, id, userID, title)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteChatThread removes one of the user's threads.
func (r *Repo) DeleteChatThread(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM ai_chat_threads WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
