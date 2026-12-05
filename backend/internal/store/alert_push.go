package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/webpush"
)

// pushMaxInFlight bounds concurrent push requests across all deliveries.
const pushMaxInFlight = 6

var pushSlots = make(chan struct{}, pushMaxInFlight)

// PushStatus describes whether Web Push is configured on this server.
type PushStatus struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"publicKey,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// pushSender loads the VAPID keys from the environment once.
func (s *MarketStore) pushSender() (*webpush.Sender, string) {
	h := &s.alertHub
	h.pushOnce.Do(func() {
		v, err := webpush.FromEnv()
		switch {
		case err != nil:
			h.pushErr = "VAPID keys are invalid: " + err.Error()
			log.Printf("web push disabled: %s", h.pushErr)
		case v == nil:
			h.pushErr = "web push is not configured on this server (set VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY and VAPID_SUBJECT; generate keys with `go run ./cmd/vapid`)"
		default:
			h.push = webpush.NewSender(v)
		}
	})
	return h.push, h.pushErr
}

// PushStatus reports the VAPID public key browsers subscribe with.
func (s *MarketStore) PushStatus() PushStatus {
	sender, reason := s.pushSender()
	if sender == nil {
		return PushStatus{Reason: reason}
	}
	return PushStatus{Enabled: true, PublicKey: sender.VAPID.PublicKey()}
}

// pushPayload is what the service worker receives (see web/public/sw.js).
type pushPayload struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	Tag     string `json:"tag"`
	URL     string `json:"url"`
	Symbol  string `json:"symbol,omitempty"`
	Kind    string `json:"kind"`
	EventID int64  `json:"eventId"`
	TS      int64  `json:"ts"`
}

func pushMessage(ev db.AlertEvent) webpush.Message {
	body := ev.Message
	if ev.Note != "" {
		body += "\n" + ev.Note
	}
	tag := "cse-" + ev.Kind
	if ev.Symbol != "" {
		tag += "-" + ev.Symbol
	}
	p := pushPayload{Title: ev.Title, Body: body, Tag: tag, URL: ev.Link, Symbol: ev.Symbol, Kind: ev.Kind,
		EventID: ev.ID, TS: ev.CreatedAt.UnixMilli()}
	b, _ := json.Marshal(p)
	for len(b) > webpush.MaxPayload && len(p.Body) > 40 {
		p.Body = p.Body[:len(p.Body)/2] + "…"
		b, _ = json.Marshal(p)
	}
	urgency := "normal"
	if strings.HasPrefix(ev.Kind, "price") || ev.Kind == "level" || ev.Kind == "pct_move" {
		urgency = "high"
	}
	return webpush.Message{Payload: b, TTL: 12 * time.Hour, Urgency: urgency}
}

// queuePush delivers events to every push device of their owners in the
// background. Expired subscriptions are removed.
func (s *MarketStore) queuePush(evs []db.AlertEvent, users map[string]bool) {
	sender, _ := s.pushSender()
	if sender == nil || s.repo == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		subs, err := s.repo.PushSubscriptionsFor(ctx, keys(users))
		if err != nil {
			log.Printf("push: load subscriptions: %v", err)
			return
		}
		byUser := map[string][]db.PushSubscription{}
		for _, sub := range subs {
			byUser[sub.UserID] = append(byUser[sub.UserID], sub)
		}
		var wg sync.WaitGroup
		for _, ev := range evs {
			if !ev.Push {
				continue
			}
			msg := pushMessage(ev)
			for _, sub := range byUser[ev.UserID] {
				wg.Add(1)
				go func(sub db.PushSubscription) {
					defer wg.Done()
					_, _ = s.sendPush(ctx, sender, sub, msg)
				}(sub)
			}
		}
		wg.Wait()
	}()
}

func (s *MarketStore) sendPush(ctx context.Context, sender *webpush.Sender, sub db.PushSubscription, msg webpush.Message) (webpush.Result, error) {
	pushSlots <- struct{}{}
	defer func() { <-pushSlots }()
	sctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := sender.Send(sctx, webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}, msg)
	if err != nil {
		log.Printf("push to %s (device %d): %v", sub.EndpointHost, sub.ID, err)
	}
	rctx, rcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer rcancel()
	if rerr := s.repo.RecordPushResult(rctx, sub.ID, err, res.Gone); rerr != nil {
		log.Printf("push: record result: %v", rerr)
	}
	return res, err
}

// PushTestResult is the outcome of a test push to one device.
type PushTestResult struct {
	DeviceID     int64  `json:"deviceId"`
	EndpointHost string `json:"endpointHost"`
	OK           bool   `json:"ok"`
	Status       int    `json:"status,omitempty"`
	Removed      bool   `json:"removed,omitempty"`
	Error        string `json:"error,omitempty"`
}

// ErrPushDisabled is returned when no VAPID keys are configured.
var ErrPushDisabled = errors.New("web push is not configured on this server")

// SendTestNotification records a test notification for userID and pushes it
// synchronously to all of the user's devices (or only deviceID when > 0).
func (s *MarketStore) SendTestNotification(ctx context.Context, userID string, deviceID int64) (*db.AlertEvent, []PushTestResult, error) {
	if s.repo == nil {
		return nil, nil, ErrNoDatabase
	}
	now := time.Now()
	ev := db.AlertEvent{UserID: userID, Source: "test", Kind: "test", Title: "CSE Monitor test notification",
		Message: fmt.Sprintf("Notifications are working on this device (%s Colombo time).", now.In(marketcal.Colombo).Format("15:04:05")),
		Link:    "/?alerts=1", DedupeKey: fmt.Sprintf("test:%d", now.UnixNano()), Push: true}
	recorded, err := s.repo.RecordAlertEvents(ctx, []db.AlertEvent{ev})
	if err != nil {
		return nil, nil, err
	}
	if len(recorded) == 1 {
		ev = recorded[0]
		ev.Push = true
	}
	created := ev.CreatedAt
	s.publishAlert(userID, SSEEvent{Type: AlertEventType, Timestamp: now.UTC(), Payload: AlertEvent{
		Alert: AlertRef{Kind: ev.Kind, TriggerMsg: ev.Message, TriggeredAt: &created}, Event: &ev, Title: ev.Title, Message: ev.Message}})

	sender, reason := s.pushSender()
	if sender == nil {
		return &ev, nil, fmt.Errorf("%w: %s", ErrPushDisabled, reason)
	}
	subs, err := s.repo.ListPushSubscriptions(ctx, userID)
	if err != nil {
		return &ev, nil, err
	}
	msg := pushMessage(ev)
	out := make([]PushTestResult, 0, len(subs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, sub := range subs {
		if deviceID > 0 && sub.ID != deviceID {
			continue
		}
		wg.Add(1)
		go func(sub db.PushSubscription) {
			defer wg.Done()
			res, err := s.sendPush(ctx, sender, sub, msg)
			r := PushTestResult{DeviceID: sub.ID, EndpointHost: sub.EndpointHost, OK: err == nil, Status: res.Status, Removed: res.Gone}
			if err != nil {
				r.Error = err.Error()
			}
			mu.Lock()
			out = append(out, r)
			mu.Unlock()
		}(sub)
	}
	wg.Wait()
	return &ev, out, nil
}
