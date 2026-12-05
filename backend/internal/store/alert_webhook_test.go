package store

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/netguard"
)

var fastBackoff = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}

func TestDeliverWebhookRetriesThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["symbol"] != "JKH.N0000" {
			t.Errorf("bad payload: %v %v", body, err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	id := int64(1)
	body := webhookPayload(db.AlertEvent{AlertID: &id, Kind: "price", Symbol: "JKH.N0000", Message: "JKH hit",
		Data: map[string]any{"condition": "above", "threshold": 20.0}}, cse.StockQuote{Price: 21})
	status, err := deliverWebhook(context.Background(), netguard.NewClient(2*time.Second, true), srv.URL, body, fastBackoff)
	if err != nil || calls.Load() != 3 || !strings.Contains(status, "attempt 3") {
		t.Fatalf("status=%q err=%v calls=%d", status, err, calls.Load())
	}
}

func TestDeliverWebhookDoesNotRetryClientErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	_, err := deliverWebhook(context.Background(), netguard.NewClient(2*time.Second, true), srv.URL, []byte(`{}`), fastBackoff)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("err=%v calls=%d, want one attempt", err, calls.Load())
	}
}

func TestDeliverWebhookBlocksPrivateDestinations(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
	}))
	defer srv.Close()
	status, err := deliverWebhook(context.Background(), netguard.NewClient(2*time.Second, false), srv.URL, []byte(`{}`), fastBackoff)
	if err == nil || calls.Load() != 0 || !strings.Contains(status, "not a public") {
		t.Fatalf("loopback webhook not blocked: status=%q err=%v calls=%d", status, err, calls.Load())
	}
}

func TestValidateWebhookURL(t *testing.T) {
	t.Setenv("ALERT_WEBHOOK_ALLOW_PRIVATE", "")
	ctx := context.Background()
	if u, err := ValidateWebhookURL(ctx, ""); err != nil || u != "" {
		t.Fatalf("empty webhook should be allowed and empty: %q %v", u, err)
	}
	for _, bad := range []string{"http://8.8.8.8/x", "https://127.0.0.1/x", "https://localhost/x", "https://10.0.0.1/x", "javascript:alert(1)"} {
		if _, err := ValidateWebhookURL(ctx, bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if _, err := ValidateWebhookURL(ctx, "https://8.8.8.8/hook"); err != nil {
		t.Errorf("public https literal rejected: %v", err)
	}
}

func TestAlertHubDeliversOnlyToOwner(t *testing.T) {
	s := &MarketStore{}
	a := s.SubscribeAlerts("u1")
	b := s.SubscribeAlerts("u2")
	defer s.UnsubscribeAlerts("u1", a)
	defer s.UnsubscribeAlerts("u2", b)

	s.publishAlert("u1", SSEEvent{Type: AlertEventType, Payload: AlertEvent{Message: "x"}})
	select {
	case msg := <-a:
		if !strings.Contains(string(msg), `"type":"alert_triggered"`) {
			t.Fatalf("unexpected frame %s", msg)
		}
	default:
		t.Fatal("owner did not receive alert")
	}
	select {
	case msg := <-b:
		t.Fatalf("other user received alert: %s", msg)
	default:
	}
}
