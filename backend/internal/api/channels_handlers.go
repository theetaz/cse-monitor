package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/keywords"
	"github.com/theetaz/cse-monitor/backend/internal/notify"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// External alert channels and keyword monitors (roadmap items 3.3 and 3.4).
// Every route is per user (guest or Google session). Channel targets and
// provider secrets never leave the server; responses carry masked labels.
func (s *Server) registerChannelRoutes() {
	s.mux.HandleFunc("GET /api/v1/channels", s.handleListChannels)
	s.mux.HandleFunc("POST /api/v1/channels/telegram/link", s.handleTelegramLink)
	s.mux.HandleFunc("POST /api/v1/channels/telegram/webhook", s.handleTelegramWebhook)
	s.mux.HandleFunc("POST /api/v1/channels/{channel}/verify", s.handleStartVerification)
	s.mux.HandleFunc("POST /api/v1/channels/{channel}/confirm", s.handleConfirmChannel)
	s.mux.HandleFunc("PUT /api/v1/channels/webhook", s.handleSetWebhookChannel)
	s.mux.HandleFunc("PATCH /api/v1/channels/{channel}", s.handlePatchChannel)
	s.mux.HandleFunc("DELETE /api/v1/channels/{channel}", s.handleDeleteChannel)
	s.mux.HandleFunc("POST /api/v1/channels/{channel}/test", s.handleTestChannel)

	s.mux.HandleFunc("GET /api/v1/monitors", s.handleListMonitors)
	s.mux.HandleFunc("POST /api/v1/monitors", s.handleCreateMonitor)
	s.mux.HandleFunc("GET /api/v1/monitors/presets", s.handleMonitorPresets)
	s.mux.HandleFunc("POST /api/v1/monitors/preview", s.handlePreviewMonitor)
	s.mux.HandleFunc("GET /api/v1/monitors/hits", s.handleMonitorHits)
	s.mux.HandleFunc("PUT /api/v1/monitors/{id}", s.handleUpdateMonitor)
	s.mux.HandleFunc("PATCH /api/v1/monitors/{id}", s.handlePatchMonitor)
	s.mux.HandleFunc("DELETE /api/v1/monitors/{id}", s.handleDeleteMonitor)
}

func channelParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	ch := strings.ToLower(strings.TrimSpace(r.PathValue("channel")))
	if !notify.IsChannel(ch) {
		writeError(w, http.StatusNotFound, "unknown channel")
		return "", false
	}
	return ch, true
}

// writeChannelError maps store errors to HTTP statuses.
func writeChannelError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrChannelUnavailable):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, store.ErrChannelNotLinked):
		writeError(w, http.StatusConflict, "link or verify this channel first")
	case errors.Is(err, store.ErrTooManyRequests):
		w.Header().Set("Retry-After", "600")
		writeError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, db.ErrCodeInvalid), errors.Is(err, db.ErrCodeAttempts):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrNoDatabase):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case isNotFound(err):
		writeError(w, http.StatusNotFound, "channel not set up")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) channelsResponse(w http.ResponseWriter, r *http.Request, status int, extra map[string]any) {
	views, err := s.store.ChannelViews(r.Context(), s.currentUserID(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := map[string]any{"channels": views, "maxPerHour": channelMaxPerHour(), "personal": s.currentUserID(r) != ""}
	for k, v := range extra {
		resp[k] = v
	}
	writeJSON(w, status, resp)
}

func channelMaxPerHour() int { return envInt("ALERT_CHANNEL_MAX_PER_HOUR", 30) }

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	s.channelsResponse(w, r, http.StatusOK, nil)
}

func (s *Server) handleTelegramLink(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	link, err := s.store.StartTelegramLink(r.Context(), s.currentUserID(r))
	if err != nil {
		writeChannelError(w, err)
		return
	}
	s.channelsResponse(w, r, http.StatusCreated, map[string]any{"link": link})
}

// handleTelegramWebhook receives bot updates when TELEGRAM_WEBHOOK_SECRET is
// set (register it with setWebhook and the same secret_token). The route
// needs no session; the secret header authenticates Telegram.
func (s *Server) handleTelegramWebhook(w http.ResponseWriter, r *http.Request) {
	secret := s.store.TelegramWebhookSecret()
	got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var u notify.Update
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&u); err != nil {
		writeError(w, http.StatusBadRequest, "invalid update")
		return
	}
	s.store.HandleTelegramUpdate(r.Context(), u)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStartVerification(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	if ch != notify.ChannelEmail && ch != notify.ChannelWhatsApp {
		writeError(w, http.StatusBadRequest, "only e-mail and WhatsApp are verified with a code")
		return
	}
	var body struct {
		Address string `json:"address"`
		Phone   string `json:"phone"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	target := body.Address
	if ch == notify.ChannelWhatsApp {
		target = body.Phone
	}
	row, err := s.store.StartChannelVerification(r.Context(), s.currentUserID(r), ch, target)
	if err != nil {
		writeChannelError(w, err)
		return
	}
	s.channelsResponse(w, r, http.StatusOK, map[string]any{"sentTo": row.PendingLabel, "expiresAt": row.CodeExpiresAt})
}

func (s *Server) handleConfirmChannel(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil || strings.TrimSpace(body.Code) == "" {
		writeError(w, http.StatusBadRequest, "code required")
		return
	}
	if _, err := s.store.ConfirmChannelCode(r.Context(), s.currentUserID(r), ch, body.Code); err != nil {
		writeChannelError(w, err)
		return
	}
	s.channelsResponse(w, r, http.StatusOK, nil)
}

func (s *Server) handleSetWebhookChannel(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if _, err := s.store.SetWebhookChannel(r.Context(), s.currentUserID(r), body.URL); err != nil {
		writeError(w, http.StatusBadRequest, "webhook rejected: "+err.Error())
		return
	}
	s.channelsResponse(w, r, http.StatusOK, nil)
}

func (s *Server) handlePatchChannel(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil || body.Enabled == nil {
		writeError(w, http.StatusBadRequest, "enabled (true or false) required")
		return
	}
	if _, err := repo.SetChannelEnabled(r.Context(), s.currentUserID(r), ch, *body.Enabled); err != nil {
		writeChannelError(w, err)
		return
	}
	s.channelsResponse(w, r, http.StatusOK, nil)
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	if err := repo.DeleteChannel(r.Context(), s.currentUserID(r), ch); err != nil {
		writeChannelError(w, err)
		return
	}
	s.channelsResponse(w, r, http.StatusOK, nil)
}

func (s *Server) handleTestChannel(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	res, err := s.store.SendChannelTest(r.Context(), s.currentUserID(r), ch)
	if err != nil {
		writeChannelError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ---- keyword monitors ----

type monitorRequest struct {
	Name       string   `json:"name"`
	Terms      []string `json:"terms"`
	Exclude    []string `json:"exclude"`
	Symbols    []string `json:"symbols"`
	Categories []string `json:"categories"`
	Mode       string   `json:"mode"`
	Sources    []string `json:"sources"`
	Channels   []string `json:"channels"`
	Push       *bool    `json:"push"`
	Active     *bool    `json:"active"`
}

func (s *Server) normalizeMonitor(body monitorRequest) (db.KeywordMonitor, error) {
	spec := keywords.Spec{Terms: body.Terms, Exclude: body.Exclude, Symbols: body.Symbols, Categories: body.Categories,
		Mode: body.Mode, Sources: body.Sources}
	for i, sym := range spec.Symbols {
		if strings.TrimSpace(sym) != "" {
			spec.Symbols[i] = s.resolveSymbol(strings.TrimPrefix(strings.TrimSpace(sym), "$"))
		}
	}
	if err := keywords.Normalize(&spec); err != nil {
		return db.KeywordMonitor{}, err
	}
	chans, err := notify.NormalizeChannels(body.Channels)
	if err != nil {
		return db.KeywordMonitor{}, err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		parts := append(append([]string{}, spec.Terms...), spec.Symbols...)
		for _, c := range spec.Categories {
			if p, ok := keywords.PresetByKey(c); ok {
				parts = append(parts, p.Label)
			}
		}
		name = strings.Join(parts, ", ")
	}
	if r := []rune(name); len(r) > 60 {
		name = string(r[:59]) + "…"
	}
	m := db.KeywordMonitor{Name: name, Terms: spec.Terms, Exclude: spec.Exclude, Symbols: spec.Symbols,
		Categories: spec.Categories, Mode: spec.Mode, Sources: spec.Sources, Channels: chans, Push: true, Active: true}
	if body.Push != nil {
		m.Push = *body.Push
	}
	if body.Active != nil {
		m.Active = *body.Active
	}
	return m, nil
}

func (s *Server) handleListMonitors(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"monitors": []db.KeywordMonitor{}, "limit": keywords.MaxMonitors, "personal": false})
		return
	}
	list, err := repo.ListMonitors(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitors": list, "limit": keywords.MaxMonitors, "personal": true})
}

func (s *Server) handleMonitorPresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"presets": keywords.Presets,
		"sources": []map[string]string{
			{"value": keywords.SourceNews, "label": "News headlines"},
			{"value": keywords.SourceAnnouncement, "label": "CSE announcements"},
			{"value": keywords.SourceFiling, "label": "Financial filings"},
		},
		"limits": map[string]int{"monitors": keywords.MaxMonitors, "terms": keywords.MaxTerms, "symbols": keywords.MaxSymbols},
		"syntax": "Separate terms with commas. Phrases match whole words in order, ignoring case and punctuation (\"rights issue\" matches Rights-Issue). End a word with * to match its endings (acqui* matches acquire and acquisition). Short all-capital terms such as CBSL or IMF match only in capitals. Tickers match the code, the company name and items filed for that company.",
	})
}

func (s *Server) handlePreviewMonitor(w http.ResponseWriter, r *http.Request) {
	var body monitorRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	m, err := s.normalizeMonitor(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	hits, scanned, err := s.store.PreviewMonitor(r.Context(), m.Spec(), 30)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "scanned": scanned, "spec": m.Spec()})
}

func (s *Server) handleCreateMonitor(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	var body monitorRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	m, err := s.normalizeMonitor(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := repo.CreateMonitor(r.Context(), s.currentUserID(r), m)
	if errors.Is(err, db.ErrMonitorLimit) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("monitor limit reached (%d per user)", keywords.MaxMonitors))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	n, err := s.store.BackfillMonitor(r.Context(), created)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	created.MatchCount = n
	writeJSON(w, http.StatusCreated, created)
}

func specEqual(a, b db.KeywordMonitor) bool {
	eq := func(x, y []string) bool { return strings.Join(x, "\x00") == strings.Join(y, "\x00") }
	return eq(a.Terms, b.Terms) && eq(a.Exclude, b.Exclude) && eq(a.Symbols, b.Symbols) && eq(a.Categories, b.Categories) &&
		eq(a.Sources, b.Sources) && a.Mode == b.Mode
}

func (s *Server) handleUpdateMonitor(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid monitor id")
		return
	}
	uid := s.currentUserID(r)
	cur, err := repo.GetMonitor(r.Context(), uid, id)
	if err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "monitor not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var body monitorRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if body.Active == nil {
		body.Active = &cur.Active
	}
	if body.Push == nil {
		body.Push = &cur.Push
	}
	m, err := s.normalizeMonitor(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.ID = id
	changed := !specEqual(cur, m)
	out, err := repo.UpdateMonitor(r.Context(), uid, m, changed)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if changed {
		if n, err := s.store.BackfillMonitor(r.Context(), out); err == nil {
			out.MatchCount = n
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePatchMonitor changes switches only (active, push, channels).
func (s *Server) handlePatchMonitor(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid monitor id")
		return
	}
	var body struct {
		Active   *bool     `json:"active"`
		Push     *bool     `json:"push"`
		Channels *[]string `json:"channels"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	uid := s.currentUserID(r)
	cur, err := repo.GetMonitor(r.Context(), uid, id)
	if err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "monitor not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if body.Active != nil {
		cur.Active = *body.Active
	}
	if body.Push != nil {
		cur.Push = *body.Push
	}
	if body.Channels != nil {
		chans, err := notify.NormalizeChannels(*body.Channels)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		cur.Channels = chans
	}
	out, err := repo.UpdateMonitor(r.Context(), uid, cur, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteMonitor(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid monitor id")
		return
	}
	if err := repo.DeleteMonitor(r.Context(), s.currentUserID(r), id); err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "monitor not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMonitorHits(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"hits": []db.MonitorHit{}})
		return
	}
	q := r.URL.Query()
	monitorID, _ := strconv.ParseInt(q.Get("monitor"), 10, 64)
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	hits, err := repo.ListMonitorHits(r.Context(), uid, monitorID, before, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits})
}
