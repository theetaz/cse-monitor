package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/notify"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/webpush"
)

// Alert rules, notification centre, public topics and Web Push (roadmap items
// 2.10 and 2.11). Every route is per user (guest or Google session).
func (s *Server) registerAlertRoutes() {
	s.mux.HandleFunc("GET /api/v1/alerts", s.handleListAlerts)
	s.mux.HandleFunc("POST /api/v1/alerts", s.handleAddAlert)
	s.mux.HandleFunc("PATCH /api/v1/alerts/{id}", s.handleUpdateAlert)
	s.mux.HandleFunc("DELETE /api/v1/alerts/{id}", s.handleDeleteAlert)
	s.mux.HandleFunc("GET /api/v1/alerts/catalog", s.handleAlertCatalog)
	s.mux.HandleFunc("GET /api/v1/alerts/topics", s.handleListTopics)
	s.mux.HandleFunc("POST /api/v1/alerts/topics/{topic}", s.handleSetTopic)

	s.mux.HandleFunc("GET /api/v1/notifications", s.handleListNotifications)
	s.mux.HandleFunc("GET /api/v1/notifications/unread", s.handleUnreadNotifications)
	s.mux.HandleFunc("POST /api/v1/notifications/read", s.handleMarkNotificationsRead)
	s.mux.HandleFunc("DELETE /api/v1/notifications", s.handleClearNotifications)

	s.mux.HandleFunc("GET /api/v1/push/config", s.handlePushConfig)
	s.mux.HandleFunc("GET /api/v1/push/subscriptions", s.handleListPushSubscriptions)
	s.mux.HandleFunc("POST /api/v1/push/subscriptions", s.handleAddPushSubscription)
	s.mux.HandleFunc("DELETE /api/v1/push/subscriptions/{id}", s.handleDeletePushSubscription)
	s.mux.HandleFunc("POST /api/v1/push/unsubscribe", s.handlePushUnsubscribe)
	s.mux.HandleFunc("POST /api/v1/push/test", s.handlePushTest)
}

// alertRequest is the body of POST /api/v1/alerts. targetPrice is accepted as
// an alias of threshold for Phase 1 clients.
type alertRequest struct {
	Kind        string        `json:"kind"`
	Scope       string        `json:"scope"`
	Symbol      string        `json:"symbol"`
	Condition   string        `json:"condition"`
	Threshold   *float64      `json:"threshold"`
	TargetPrice *float64      `json:"targetPrice"`
	Params      alerts.Params `json:"params"`
	Repeat      string        `json:"repeat"`
	Note        string        `json:"note"`
	WebhookURL  string        `json:"webhookUrl"`
	Push        *bool         `json:"push"`
	Channels    []string      `json:"channels"`
}

func withSummary(items []db.AlertRule) []db.AlertRule {
	for i := range items {
		items[i].Summary = alerts.Describe(items[i].Rule())
	}
	return items
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"alerts": []db.AlertRule{}, "personal": false, "limit": db.MaxAlertsPerUser})
		return
	}
	items, err := repo.ListAlertRules(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": withSummary(items), "personal": true, "limit": db.MaxAlertsPerUser})
}

func (s *Server) handleAddAlert(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body alertRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	rule := alerts.Rule{Kind: body.Kind, Scope: body.Scope, Symbol: body.Symbol, Condition: body.Condition,
		Params: body.Params, Repeat: body.Repeat, Note: body.Note}
	switch {
	case body.Threshold != nil:
		rule.Threshold = *body.Threshold
	case body.TargetPrice != nil:
		rule.Threshold = *body.TargetPrice
	}
	if strings.TrimSpace(rule.Symbol) != "" {
		rule.Symbol = s.resolveSymbol(rule.Symbol)
	}
	if err := alerts.Normalize(&rule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rule.Scope == alerts.ScopeSymbol {
		if _, ok := s.store.FindStock(rule.Symbol); !ok && len(s.store.Stocks()) > 0 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown symbol %q", rule.Symbol))
			return
		}
	}
	webhook, err := store.ValidateWebhookURL(r.Context(), body.WebhookURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "webhookUrl rejected: "+err.Error())
		return
	}
	push := true
	if body.Push != nil {
		push = *body.Push
	}
	channels, err := notify.NormalizeChannels(body.Channels)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := repo.CreateAlertRule(r.Context(), s.currentUserID(r), db.AlertRule{
		Kind: rule.Kind, Scope: rule.Scope, Symbol: rule.Symbol, Condition: rule.Condition, Threshold: rule.Threshold,
		Params: rule.Params, Repeat: rule.Repeat, Push: push, Note: rule.Note, WebhookURL: webhook, Channels: channels,
	})
	if errors.Is(err, db.ErrAlertLimit) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("alert limit reached (%d per user); delete old alerts first", db.MaxAlertsPerUser))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	created.Summary = alerts.Describe(created.Rule())
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateAlert(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid alert id")
		return
	}
	var p db.AlertRulePatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if p.Repeat != nil {
		v := strings.ToLower(strings.TrimSpace(*p.Repeat))
		if v != alerts.RepeatOnce && v != alerts.RepeatEvery && v != alerts.RepeatDaily {
			writeError(w, http.StatusBadRequest, "repeat must be once, every or daily")
			return
		}
		p.Repeat = &v
	}
	if p.Channels != nil {
		chans, err := notify.NormalizeChannels(*p.Channels)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		p.Channels = &chans
	}
	if p.Note != nil && len(*p.Note) > 300 {
		v := (*p.Note)[:300]
		p.Note = &v
	}
	out, err := repo.UpdateAlertRule(r.Context(), s.currentUserID(r), id, p)
	if err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out.Summary = alerts.Describe(out.Rule())
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteAlert(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid alert id")
		return
	}
	if err := repo.DeleteAlert(r.Context(), s.currentUserID(r), id); err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAlertCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"kinds":      alerts.Catalog,
		"categories": alerts.CategoryOptions,
		"topics":     alerts.Topics,
		"repeatModes": []alerts.Option{
			{Value: alerts.RepeatOnce, Label: "Once, then switch off"},
			{Value: alerts.RepeatEvery, Label: "Every time it crosses"},
			{Value: alerts.RepeatDaily, Label: "At most once a trading day"},
		},
		"scopes": []alerts.Option{
			{Value: alerts.ScopeSymbol, Label: "One stock"},
			{Value: alerts.ScopeWatchlist, Label: "Every watchlist stock"},
			{Value: alerts.ScopePortfolio, Label: "Every holding"},
			{Value: alerts.ScopeMarket, Label: "Whole market"},
		},
		"limit":                  db.MaxAlertsPerUser,
		"minMarketCrossingValue": alerts.MinMarketCrossingValue,
		"evaluation":             "Rules are evaluated on the server once per market poll (every 15 s while the market is open). Technical and valuation inputs come from stored daily candles and parsed filings; they are heuristics, not advice.",
	})
}

func (s *Server) handleListTopics(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	subs := map[string]bool{}
	if uid := s.currentUserID(r); uid != "" {
		list, err := repo.ListTopicSubscriptions(r.Context(), uid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, t := range list {
			subs[t] = true
		}
	}
	type topicView struct {
		alerts.Topic
		Subscribed bool `json:"subscribed"`
	}
	out := make([]topicView, 0, len(alerts.Topics))
	for _, t := range alerts.Topics {
		out = append(out, topicView{Topic: t, Subscribed: subs[t.Key]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"topics": out})
}

func (s *Server) handleSetTopic(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	topic := strings.ToLower(strings.TrimSpace(r.PathValue("topic")))
	if !alerts.IsTopic(topic) {
		writeError(w, http.StatusNotFound, "unknown topic")
		return
	}
	var body struct {
		Subscribed bool `json:"subscribed"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := repo.SetTopicSubscription(r.Context(), s.currentUserID(r), topic, body.Subscribed); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": topic, "subscribed": body.Subscribed})
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"events": []db.AlertEvent{}, "unread": 0})
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	unreadOnly := q.Get("unread") == "1" || q.Get("unread") == "true"
	evs, err := repo.ListAlertEvents(r.Context(), uid, limit, before, unreadOnly)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	n, err := repo.UnreadAlertEvents(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// External delivery status (Telegram, e-mail, WhatsApp, webhook) per notification.
	ids := make([]int64, 0, len(evs))
	for _, e := range evs {
		ids = append(ids, e.ID)
	}
	if ds, err := repo.DeliveriesForEvents(r.Context(), uid, ids); err == nil {
		for i := range evs {
			evs[i].Deliveries = ds[evs[i].ID]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs, "unread": n})
}

func (s *Server) handleUnreadNotifications(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"unread": 0})
		return
	}
	n, err := repo.UnreadAlertEvents(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unread": n})
}

func (s *Server) handleMarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if !body.All && len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids or all:true required")
		return
	}
	if len(body.IDs) > 500 {
		body.IDs = body.IDs[:500]
	}
	ids := body.IDs
	if body.All {
		ids = nil
	}
	uid := s.currentUserID(r)
	n, err := repo.MarkAlertEventsRead(r.Context(), uid, ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	unread, _ := repo.UnreadAlertEvents(r.Context(), uid)
	writeJSON(w, http.StatusOK, map[string]any{"marked": n, "unread": unread})
}

func (s *Server) handleClearNotifications(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	n, err := repo.ClearAlertEvents(r.Context(), s.currentUserID(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

func (s *Server) handlePushConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.PushStatus())
}

func (s *Server) handleListPushSubscriptions(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"devices": []db.PushSubscription{}})
		return
	}
	devs, err := repo.ListPushSubscriptions(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devs})
}

// pushSubscriptionBody accepts the browser's PushSubscription.toJSON() shape.
type pushSubscriptionBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (s *Server) handleAddPushSubscription(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	if !s.store.PushStatus().Enabled {
		writeError(w, http.StatusServiceUnavailable, s.store.PushStatus().Reason)
		return
	}
	var body pushSubscriptionBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	sub := webpush.Subscription{Endpoint: strings.TrimSpace(body.Endpoint), P256dh: body.Keys.P256dh, Auth: body.Keys.Auth}
	if err := webpush.ValidateSubscription(sub); err != nil {
		writeError(w, http.StatusBadRequest, "subscription rejected: "+err.Error())
		return
	}
	dev, err := repo.UpsertPushSubscription(r.Context(), s.currentUserID(r), db.PushSubscription{
		Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth, UserAgent: r.UserAgent(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dev)
}

func (s *Server) handleDeletePushSubscription(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid device id")
		return
	}
	n, err := repo.DeletePushSubscription(r.Context(), s.currentUserID(r), "", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil || strings.TrimSpace(body.Endpoint) == "" {
		writeError(w, http.StatusBadRequest, "endpoint required")
		return
	}
	n, err := repo.DeletePushSubscription(r.Context(), s.currentUserID(r), strings.TrimSpace(body.Endpoint), -1)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n})
}

func (s *Server) handlePushTest(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	var body struct {
		DeviceID int64 `json:"deviceId"`
	}
	if r.ContentLength > 0 {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body)
	}
	ev, results, err := s.store.SendTestNotification(r.Context(), s.currentUserID(r), body.DeviceID)
	resp := map[string]any{"event": ev, "devices": results}
	switch {
	case errors.Is(err, store.ErrPushDisabled):
		resp["pushEnabled"] = false
		resp["reason"] = s.store.PushStatus().Reason
		writeJSON(w, http.StatusOK, resp)
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
	default:
		resp["pushEnabled"] = true
		writeJSON(w, http.StatusOK, resp)
	}
}
