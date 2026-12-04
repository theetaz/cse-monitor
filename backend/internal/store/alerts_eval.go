package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// evaluateLiveAlerts checks all active PostgreSQL alerts against the latest CSE quotes & announcements,
// marks newly triggered alerts, pushes live SSE "alert_triggered" notifications, and dispatches webhooks.
func (s *MarketStore) evaluateLiveAlerts(ctx context.Context, stockMap map[string]cse.StockQuote) {
	if s.repo == nil {
		return
	}
	triggered, err := s.repo.EvaluateAlerts(ctx, stockMap)
	if err != nil {
		log.Printf("evaluateLiveAlerts: %v", err)
		return
	}
	for _, al := range triggered {
		q := stockMap[strings.ToUpper(al.Symbol)]
		msg := fmt.Sprintf("%s hit LKR %.2f (%s target LKR %.2f)", al.Symbol, q.Price, al.Condition, al.TargetPrice)
		_ = s.repo.MarkAlertTriggered(ctx, al.ID, msg)
		s.broadcast(SSEEvent{
			Type:      "alert_triggered",
			Timestamp: time.Now().UTC(),
			Payload: map[string]any{
				"alert":   al,
				"message": msg,
				"price":   q.Price,
			},
		})
		if al.WebhookURL != "" && (strings.HasPrefix(al.WebhookURL, "https://") || strings.HasPrefix(al.WebhookURL, "http://")) {
			go dispatchAlertWebhook(al.WebhookURL, al, msg)
		}
	}
}

func dispatchAlertWebhook(url string, al db.PriceAlert, msg string) {
	payload, _ := json.Marshal(map[string]any{
		"content": fmt.Sprintf("[CSE Monitor Alert] %s", msg),
		"text":    fmt.Sprintf("[CSE Monitor Alert] %s", msg),
		"symbol":  al.Symbol,
		"message": msg,
	})
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}
