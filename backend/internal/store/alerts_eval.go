package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// AlertEventType is the SSE event name used for fired price alerts. It is
// deliberately distinct from "market_update" so clients never mistake an
// alert payload for a market overview.
const AlertEventType = "alert_triggered"

// AlertEvent is the payload of an alert_triggered SSE event.
type AlertEvent struct {
	Alert   db.PriceAlert `json:"alert"`
	Message string        `json:"message"`
	Price   float64       `json:"price"`
	Name    string        `json:"name,omitempty"`
}

// alertHub fans alert events out to the SSE connections of the alert's owner
// only. The zero value is ready to use.
type alertHub struct {
	mu     sync.Mutex
	byUser map[string]map[chan []byte]struct{}
	// evalMu ensures alert evaluation never overlaps between poll cycles.
	evalMu sync.Mutex
}

// SubscribeAlerts registers an SSE channel that receives alert events for userID.
func (s *MarketStore) SubscribeAlerts(userID string) chan []byte {
	ch := make(chan []byte, 8)
	if userID == "" {
		return ch
	}
	h := &s.alertHub
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byUser == nil {
		h.byUser = make(map[string]map[chan []byte]struct{})
	}
	if h.byUser[userID] == nil {
		h.byUser[userID] = make(map[chan []byte]struct{})
	}
	h.byUser[userID][ch] = struct{}{}
	return ch
}

// UnsubscribeAlerts removes and closes a channel returned by SubscribeAlerts.
func (s *MarketStore) UnsubscribeAlerts(userID string, ch chan []byte) {
	h := &s.alertHub
	h.mu.Lock()
	if subs := h.byUser[userID]; subs != nil {
		delete(subs, ch)
		if len(subs) == 0 {
			delete(h.byUser, userID)
		}
	}
	h.mu.Unlock()
	close(ch)
}

func (s *MarketStore) publishAlert(userID string, ev SSEEvent) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	h := &s.alertHub
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.byUser[userID] {
		select {
		case ch <- b:
		default:
		}
	}
}

func alertMessage(a db.PriceAlert, q cse.StockQuote) string {
	cond := "≥"
	if a.Condition == "below" {
		cond = "≤"
	}
	return fmt.Sprintf("%s at LKR %.2f (target %s LKR %.2f)", a.Symbol, q.Price, cond, a.TargetPrice)
}

// evaluateLiveAlerts runs once per market poll. It atomically marks newly hit
// alerts as triggered, pushes an alert_triggered SSE event to the owner's
// open sessions, and queues webhook delivery for alerts that have a URL.
func (s *MarketStore) evaluateLiveAlerts(ctx context.Context, stockMap map[string]cse.StockQuote) {
	if s.repo == nil {
		return
	}
	// A slow cycle must not overlap the next one; skip instead of queueing.
	if !s.alertHub.evalMu.TryLock() {
		return
	}
	defer s.alertHub.evalMu.Unlock()

	fired, err := s.repo.EvaluateAlerts(ctx, stockMap, alertMessage)
	if err != nil {
		log.Printf("evaluateLiveAlerts: %v", err)
	}
	for _, al := range fired {
		q := stockMap[strings.ToUpper(al.Symbol)]
		s.publishAlert(al.UserID, SSEEvent{
			Type:      AlertEventType,
			Timestamp: time.Now().UTC(),
			Payload: AlertEvent{
				Alert:   al,
				Message: al.TriggerMsg,
				Price:   q.Price,
				Name:    q.Name,
			},
		})
		if al.WebhookURL != "" {
			s.queueAlertWebhook(al, q)
		}
	}
}
