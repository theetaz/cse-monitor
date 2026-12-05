package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

const (
	webhookTimeout     = 8 * time.Second
	webhookMaxInFlight = 4
)

// webhookBackoff is the wait before each retry (three attempts in total).
var webhookBackoff = []time.Duration{2 * time.Second, 8 * time.Second}

var webhookSlots = make(chan struct{}, webhookMaxInFlight)

// webhookAllowPrivate reports whether the operator allows alert webhooks to
// loopback/private hosts (for example a self-hosted ntfy on the LAN).
func webhookAllowPrivate() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ALERT_WEBHOOK_ALLOW_PRIVATE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// ValidateWebhookURL checks a user-supplied alert webhook URL. It must be
// https and must not point at a loopback, private or link-local address
// (unless ALERT_WEBHOOK_ALLOW_PRIVATE is set). DNS is resolved so that host
// names pointing at internal addresses are refused up front; the delivery
// client re-checks the dialled address.
func ValidateWebhookURL(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	allowPrivate := webhookAllowPrivate()
	u, err := netguard.ValidateURL(raw, netguard.Options{AllowPrivate: allowPrivate})
	if err != nil {
		return "", err
	}
	if !allowPrivate {
		rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if err := netguard.ResolveCheck(rctx, u.Hostname()); err != nil {
			return "", err
		}
	}
	return u.String(), nil
}

// webhookPayload is compatible with Discord ("content"), Slack and Mattermost
// ("text") incoming webhooks and carries structured fields for other receivers.
func webhookPayload(ev db.AlertEvent, q cse.StockQuote) []byte {
	text := fmt.Sprintf("[CSE Monitor alert] %s", ev.Message)
	if ev.Note != "" {
		text += " — " + ev.Note
	}
	var alertID int64
	if ev.AlertID != nil {
		alertID = *ev.AlertID
	}
	b, _ := json.Marshal(map[string]any{
		"content":     text,
		"text":        text,
		"event":       AlertEventType,
		"alertId":     alertID,
		"kind":        ev.Kind,
		"symbol":      ev.Symbol,
		"name":        q.Name,
		"title":       ev.Title,
		"condition":   ev.Data["condition"],
		"threshold":   ev.Data["threshold"],
		"targetPrice": ev.Data["threshold"],
		"price":       q.Price,
		"value":       ev.Value,
		"message":     ev.Message,
		"note":        ev.Note,
		"triggeredAt": ev.CreatedAt,
	})
	return b
}

// errPermanent marks a response that should not be retried.
var errPermanent = errors.New("permanent failure")

func postWebhookOnce(ctx context.Context, client *http.Client, url string, body []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("%w: %v", errPermanent, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "cse-monitor-alerts/1")
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, netguard.ErrBlockedAddress) {
			return 0, fmt.Errorf("%w: %v", errPermanent, err)
		}
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return resp.StatusCode, nil
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	default:
		return resp.StatusCode, fmt.Errorf("%w: HTTP %d", errPermanent, resp.StatusCode)
	}
}

// deliverWebhook posts body with retries and exponential backoff. Network
// errors, 429 and 5xx are retried; other 4xx responses and blocked
// destinations are not. It returns a short status string for the UI.
func deliverWebhook(ctx context.Context, client *http.Client, url string, body []byte, backoff []time.Duration) (string, error) {
	attempts := len(backoff) + 1
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			t := time.NewTimer(backoff[i-1])
			select {
			case <-ctx.Done():
				t.Stop()
				return fmt.Sprintf("failed after %d attempts: %v", i, ctx.Err()), ctx.Err()
			case <-t.C:
			}
		}
		actx, cancel := context.WithTimeout(ctx, webhookTimeout)
		code, err := postWebhookOnce(actx, client, url, body)
		cancel()
		if err == nil {
			return fmt.Sprintf("delivered (HTTP %d, attempt %d)", code, i+1), nil
		}
		lastErr = err
		if errors.Is(err, errPermanent) {
			return fmt.Sprintf("failed: %v", err), err
		}
	}
	return fmt.Sprintf("failed after %d attempts: %v", attempts, lastErr), lastErr
}

// queueAlertWebhook delivers a fired alert's webhook in the background and
// records the outcome on the alert row.
func (s *MarketStore) queueAlertWebhook(al db.AlertEvent, q cse.StockQuote) {
	body := webhookPayload(al, q)
	alertID := *al.AlertID
	client := netguard.NewClient(webhookTimeout, webhookAllowPrivate())
	go func() {
		webhookSlots <- struct{}{}
		defer func() { <-webhookSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		status, err := deliverWebhook(ctx, client, al.WebhookURL, body, webhookBackoff)
		if err != nil {
			log.Printf("alert %d webhook: %s", alertID, status)
		}
		if s.repo != nil {
			rctx, rcancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer rcancel()
			if err := s.repo.RecordWebhookResult(rctx, alertID, status); err != nil {
				log.Printf("alert %d webhook status: %v", alertID, err)
			}
		}
	}()
}
