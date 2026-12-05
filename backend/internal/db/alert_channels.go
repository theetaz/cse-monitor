package db

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/019_alert_channels.sql
var channelsMigrationSQL string

func (r *Repo) migrateChannels(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, channelsMigrationSQL); err != nil {
		return fmt.Errorf("apply 019_alert_channels.sql: %w", err)
	}
	return nil
}

// Errors of the channel verification flow.
var (
	ErrCodeInvalid  = errors.New("the code is wrong or has expired")
	ErrCodeAttempts = errors.New("too many wrong codes; request a new one")
)

// MaxCodeAttempts is how many wrong verification codes are accepted.
const MaxCodeAttempts = 5

// HashCode hashes a one-time code for storage.
func HashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

// NotificationChannel is one user's settings for an external channel. Target
// is never serialised; the API sends Label (masked) instead.
type NotificationChannel struct {
	UserID        string     `json:"-"`
	Channel       string     `json:"channel"`
	Target        string     `json:"-"`
	Label         string     `json:"label,omitempty"`
	Verified      bool       `json:"verified"`
	Enabled       bool       `json:"enabled"`
	PendingTarget string     `json:"-"`
	PendingLabel  string     `json:"pendingLabel,omitempty"`
	CodeExpiresAt *time.Time `json:"codeExpiresAt,omitempty"`
	LastStatus    string     `json:"lastStatus,omitempty"`
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	Failures      int        `json:"failures"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

const channelColumns = `user_id, channel, target, label, verified, enabled, pending_target, code_expires_at,
	last_status, last_success_at, last_error, failures, updated_at`

func scanChannel(row pgx.Row) (NotificationChannel, error) {
	var c NotificationChannel
	err := row.Scan(&c.UserID, &c.Channel, &c.Target, &c.Label, &c.Verified, &c.Enabled, &c.PendingTarget,
		&c.CodeExpiresAt, &c.LastStatus, &c.LastSuccessAt, &c.LastError, &c.Failures, &c.UpdatedAt)
	return c, err
}

// ListChannels returns the user's channel rows.
func (r *Repo) ListChannels(ctx context.Context, userID string) ([]NotificationChannel, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+channelColumns+` FROM notification_channels WHERE user_id = $1 ORDER BY channel`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]NotificationChannel, 0)
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetChannel returns one channel row (ErrNotFound when absent).
func (r *Repo) GetChannel(ctx context.Context, userID, channel string) (NotificationChannel, error) {
	c, err := scanChannel(r.pool.QueryRow(ctx, `SELECT `+channelColumns+` FROM notification_channels
		WHERE user_id = $1 AND channel = $2`, userID, channel))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// ChannelsFor returns the channel rows of several users, keyed by user then channel.
func (r *Repo) ChannelsFor(ctx context.Context, userIDs []string) (map[string]map[string]NotificationChannel, error) {
	out := map[string]map[string]NotificationChannel{}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+channelColumns+` FROM notification_channels WHERE user_id = ANY($1)`, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		if out[c.UserID] == nil {
			out[c.UserID] = map[string]NotificationChannel{}
		}
		out[c.UserID][c.Channel] = c
	}
	return out, rows.Err()
}

// StartChannelVerification stores a pending target (e-mail address, phone
// number, or "" for a Telegram link) with a hashed one-time code. The current
// verified target, if any, keeps working until the new one is confirmed.
func (r *Repo) StartChannelVerification(ctx context.Context, userID, channel, pendingTarget, code string, ttl time.Duration) (NotificationChannel, error) {
	return scanChannel(r.pool.QueryRow(ctx, `
		INSERT INTO notification_channels (user_id, channel, pending_target, code_hash, code_expires_at, code_attempts, updated_at)
		VALUES ($1, $2, $3, $4, $5, 0, NOW())
		ON CONFLICT (user_id, channel) DO UPDATE SET pending_target = EXCLUDED.pending_target, code_hash = EXCLUDED.code_hash,
			code_expires_at = EXCLUDED.code_expires_at, code_attempts = 0, updated_at = NOW()
		RETURNING `+channelColumns, userID, channel, pendingTarget, HashCode(code), time.Now().Add(ttl)))
}

// ConfirmChannelCode checks a verification code entered by the user and, when
// it matches, makes the pending target the verified one.
func (r *Repo) ConfirmChannelCode(ctx context.Context, userID, channel, code, label string) (NotificationChannel, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return NotificationChannel{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var hash, pending string
	var expires *time.Time
	var attempts int
	err = tx.QueryRow(ctx, `SELECT code_hash, pending_target, code_expires_at, code_attempts FROM notification_channels
		WHERE user_id = $1 AND channel = $2 FOR UPDATE`, userID, channel).Scan(&hash, &pending, &expires, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return NotificationChannel{}, ErrCodeInvalid
	}
	if err != nil {
		return NotificationChannel{}, err
	}
	if hash == "" || pending == "" || expires == nil || time.Now().After(*expires) {
		return NotificationChannel{}, ErrCodeInvalid
	}
	if attempts >= MaxCodeAttempts {
		return NotificationChannel{}, ErrCodeAttempts
	}
	if HashCode(code) != hash {
		if _, err := tx.Exec(ctx, `UPDATE notification_channels SET code_attempts = code_attempts + 1 WHERE user_id = $1 AND channel = $2`, userID, channel); err != nil {
			return NotificationChannel{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return NotificationChannel{}, err
		}
		if attempts+1 >= MaxCodeAttempts {
			return NotificationChannel{}, ErrCodeAttempts
		}
		return NotificationChannel{}, ErrCodeInvalid
	}
	c, err := scanChannel(tx.QueryRow(ctx, `
		UPDATE notification_channels SET target = pending_target, label = $3, verified = TRUE, enabled = TRUE,
			pending_target = '', code_hash = '', code_expires_at = NULL, code_attempts = 0,
			failures = 0, last_error = '', updated_at = NOW()
		WHERE user_id = $1 AND channel = $2
		RETURNING `+channelColumns, userID, channel, label))
	if err != nil {
		return c, err
	}
	return c, tx.Commit(ctx)
}

// LinkTelegramByCode completes a /start deep link: the code identifies the
// user, the chat id becomes the verified target. It returns the user id.
func (r *Repo) LinkTelegramByCode(ctx context.Context, code, chatID, label string) (string, error) {
	var uid string
	err := r.pool.QueryRow(ctx, `
		UPDATE notification_channels SET target = $2, label = $3, verified = TRUE, enabled = TRUE,
			pending_target = '', code_hash = '', code_expires_at = NULL, code_attempts = 0,
			failures = 0, last_error = '', updated_at = NOW()
		WHERE channel = 'telegram' AND code_hash = $1 AND code_expires_at > NOW()
		RETURNING user_id`, HashCode(code), chatID, label).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrCodeInvalid
	}
	return uid, err
}

// UnlinkTelegramChat disables every channel row pointing at a chat (the user
// sent /stop or blocked the bot). It returns how many rows changed.
func (r *Repo) UnlinkTelegramChat(ctx context.Context, chatID string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE notification_channels SET verified = FALSE, enabled = FALSE, target = '',
		last_error = 'unlinked from Telegram', updated_at = NOW() WHERE channel = 'telegram' AND target = $1`, chatID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// TelegramChatLinked reports whether a chat is linked to any user.
func (r *Repo) TelegramChatLinked(ctx context.Context, chatID string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notification_channels
		WHERE channel = 'telegram' AND target = $1 AND verified)`, chatID).Scan(&ok)
	return ok, err
}

// SetVerifiedChannel stores a target that needs no code (a validated webhook URL).
func (r *Repo) SetVerifiedChannel(ctx context.Context, userID, channel, target, label string) (NotificationChannel, error) {
	return scanChannel(r.pool.QueryRow(ctx, `
		INSERT INTO notification_channels (user_id, channel, target, label, verified, enabled, updated_at)
		VALUES ($1, $2, $3, $4, TRUE, TRUE, NOW())
		ON CONFLICT (user_id, channel) DO UPDATE SET target = EXCLUDED.target, label = EXCLUDED.label, verified = TRUE,
			enabled = TRUE, pending_target = '', code_hash = '', code_expires_at = NULL, failures = 0, last_error = '', updated_at = NOW()
		RETURNING `+channelColumns, userID, channel, target, label))
}

// SetChannelEnabled switches a channel on or off without forgetting it.
func (r *Repo) SetChannelEnabled(ctx context.Context, userID, channel string, on bool) (NotificationChannel, error) {
	c, err := scanChannel(r.pool.QueryRow(ctx, `UPDATE notification_channels SET enabled = $3, updated_at = NOW()
		WHERE user_id = $1 AND channel = $2 RETURNING `+channelColumns, userID, channel, on))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// DeleteChannel forgets a channel.
func (r *Repo) DeleteChannel(ctx context.Context, userID, channel string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM notification_channels WHERE user_id = $1 AND channel = $2`, userID, channel)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MaxChannelFailures switches a channel off after this many consecutive failed deliveries.
const MaxChannelFailures = 10

// RecordChannelResult stores the outcome of a delivery on the channel row.
// gone switches the channel off and marks it unverified (the recipient can no
// longer be reached and must be linked again).
func (r *Repo) RecordChannelResult(ctx context.Context, userID, channel, status string, sendErr error, gone bool) error {
	if sendErr == nil {
		_, err := r.pool.Exec(ctx, `UPDATE notification_channels SET last_status = $3, last_success_at = NOW(), last_error = '',
			failures = 0 WHERE user_id = $1 AND channel = $2`, userID, channel, clip(status, 200))
		return err
	}
	msg := clip(sendErr.Error(), 300)
	if gone {
		_, err := r.pool.Exec(ctx, `UPDATE notification_channels SET last_status = $3, last_error = $3, failures = failures + 1,
			verified = FALSE, enabled = FALSE WHERE user_id = $1 AND channel = $2`, userID, channel, msg)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE notification_channels SET last_status = $3, last_error = $3, failures = failures + 1,
		enabled = CASE WHEN failures + 1 >= $4 THEN FALSE ELSE enabled END
		WHERE user_id = $1 AND channel = $2`, userID, channel, msg, MaxChannelFailures)
	return err
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ---- Delivery queue ----

// Delivery statuses.
const (
	DeliveryPending   = "pending"
	DeliverySending   = "sending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
	DeliverySkipped   = "skipped"
)

// Delivery is one (notification, channel) delivery attempt record.
type Delivery struct {
	ID            int64      `json:"id"`
	EventID       int64      `json:"eventId"`
	UserID        string     `json:"-"`
	Channel       string     `json:"channel"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt *time.Time `json:"nextAttemptAt,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	Detail        string     `json:"detail,omitempty"`
	DeliveredAt   *time.Time `json:"deliveredAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}

const deliveryColumns = `id, event_id, user_id, channel, status, attempts, next_attempt_at, last_error, detail, delivered_at, created_at`

func scanDelivery(row pgx.Row) (Delivery, error) {
	var d Delivery
	var next time.Time
	err := row.Scan(&d.ID, &d.EventID, &d.UserID, &d.Channel, &d.Status, &d.Attempts, &next, &d.LastError, &d.Detail, &d.DeliveredAt, &d.CreatedAt)
	if err == nil && (d.Status == DeliveryPending || d.Status == DeliverySending) {
		d.NextAttemptAt = &next
	}
	return d, err
}

// NewDelivery is a queue entry to create.
type NewDelivery struct {
	EventID int64
	UserID  string
	Channel string
	// Status is pending, or skipped with Detail explaining why.
	Status string
	Detail string
}

// EnqueueDeliveries inserts queue rows (an existing (event, channel) row is kept).
func (r *Repo) EnqueueDeliveries(ctx context.Context, ds []NewDelivery) (int, error) {
	if len(ds) == 0 {
		return 0, nil
	}
	b := &pgx.Batch{}
	for _, d := range ds {
		st := d.Status
		if st == "" {
			st = DeliveryPending
		}
		b.Queue(`INSERT INTO notification_deliveries (event_id, user_id, channel, status, detail, attempts, delivered_at)
			VALUES ($1, $2, $3, $4, $5, CASE WHEN $4 IN ('delivered', 'failed') THEN 1 ELSE 0 END,
				CASE WHEN $4 = 'delivered' THEN NOW() END)
			ON CONFLICT (event_id, channel) DO NOTHING`, d.EventID, d.UserID, d.Channel, st, clip(d.Detail, 300))
	}
	br := r.pool.SendBatch(ctx, b)
	defer br.Close()
	n := 0
	for range ds {
		tag, err := br.Exec()
		if err != nil {
			if strings.Contains(err.Error(), "foreign key") {
				continue // the notification was deleted meanwhile
			}
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// DeliveryJob is a claimed queue row with what is needed to send it.
type DeliveryJob struct {
	Delivery
	Event AlertEvent
}

// DeliveryLease is how long a claimed row stays invisible to other workers.
// A worker that dies mid-send leaves the row "sending"; it becomes due again
// when the lease expires.
const DeliveryLease = 3 * time.Minute

// ClaimDeliveries marks up to limit due rows as sending (attempt counted) and
// returns them with their notification. Safe with several workers.
func (r *Repo) ClaimDeliveries(ctx context.Context, limit int) ([]DeliveryJob, error) {
	rows, err := r.pool.Query(ctx, `
		UPDATE notification_deliveries d SET status = 'sending', attempts = d.attempts + 1,
			next_attempt_at = NOW() + $2::interval, updated_at = NOW()
		WHERE d.id IN (
			SELECT id FROM notification_deliveries
			WHERE status IN ('pending', 'sending') AND next_attempt_at <= NOW()
			ORDER BY next_attempt_at LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING `+deliveryColumns, limit, fmt.Sprintf("%d seconds", int(DeliveryLease.Seconds())))
	if err != nil {
		return nil, err
	}
	var ds []Delivery
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ds = append(ds, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ds) == 0 {
		return nil, err
	}
	ids := make([]int64, 0, len(ds))
	for _, d := range ds {
		ids = append(ids, d.EventID)
	}
	evRows, err := r.pool.Query(ctx, `SELECT `+alertEventColumns+` FROM alert_events WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer evRows.Close()
	evs := map[int64]AlertEvent{}
	for evRows.Next() {
		e, err := scanAlertEvent(evRows)
		if err != nil {
			return nil, err
		}
		evs[e.ID] = e
	}
	if err := evRows.Err(); err != nil {
		return nil, err
	}
	out := make([]DeliveryJob, 0, len(ds))
	for _, d := range ds {
		out = append(out, DeliveryJob{Delivery: d, Event: evs[d.EventID]})
	}
	return out, nil
}

// FinishDelivery records the outcome of an attempt. status is delivered,
// failed, skipped, or pending with retryAt set for another attempt.
func (r *Repo) FinishDelivery(ctx context.Context, id int64, status, detail string, sendErr error, retryAt time.Time) error {
	errText := ""
	if sendErr != nil {
		errText = clip(sendErr.Error(), 300)
	}
	switch status {
	case DeliveryDelivered:
		_, err := r.pool.Exec(ctx, `UPDATE notification_deliveries SET status = 'delivered', detail = $2, last_error = '',
			delivered_at = NOW(), updated_at = NOW() WHERE id = $1`, id, clip(detail, 300))
		return err
	case DeliveryPending:
		_, err := r.pool.Exec(ctx, `UPDATE notification_deliveries SET status = 'pending', last_error = $2, next_attempt_at = $3,
			updated_at = NOW() WHERE id = $1`, id, errText, retryAt)
		return err
	default:
		_, err := r.pool.Exec(ctx, `UPDATE notification_deliveries SET status = $2, last_error = $3, detail = $4, updated_at = NOW()
			WHERE id = $1`, id, status, errText, clip(detail, 300))
		return err
	}
}

// DeliveredSince counts deliveries made to a user's channel since t (rate limiting).
func (r *Repo) DeliveredSince(ctx context.Context, userID, channel string, since time.Time) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM notification_deliveries
		WHERE user_id = $1 AND channel = $2 AND status = 'delivered' AND delivered_at >= $3`, userID, channel, since).Scan(&n)
	return n, err
}

// DeliveriesForEvents returns the delivery rows of the user's notifications.
func (r *Repo) DeliveriesForEvents(ctx context.Context, userID string, eventIDs []int64) (map[int64][]Delivery, error) {
	out := map[int64][]Delivery{}
	if len(eventIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+deliveryColumns+` FROM notification_deliveries
		WHERE user_id = $1 AND event_id = ANY($2) ORDER BY channel`, userID, eventIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		out[d.EventID] = append(out[d.EventID], d)
	}
	return out, rows.Err()
}

// reassignChannelData moves channels, monitors and their hits with the rest
// of a user's data. Channels the target already has are kept.
func reassignChannelData(ctx context.Context, tx pgx.Tx, fromID, toID string) error {
	stmts := []string{
		`UPDATE notification_channels SET user_id = $2 WHERE user_id = $1
			AND NOT EXISTS (SELECT 1 FROM notification_channels t WHERE t.user_id = $2 AND t.channel = notification_channels.channel)`,
		`DELETE FROM notification_channels WHERE user_id = $1 AND $2 <> ''`,
		`UPDATE notification_deliveries SET user_id = $2 WHERE user_id = $1`,
		`UPDATE keyword_monitors SET user_id = $2 WHERE user_id = $1`,
		`UPDATE keyword_monitor_hits SET user_id = $2 WHERE user_id = $1`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, fromID, toID); err != nil {
			return fmt.Errorf("reassign channel data: %w", err)
		}
	}
	return nil
}
