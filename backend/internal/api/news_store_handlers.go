package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerNewsStoreRoutes mounts the stored news views (roadmap 3.9 and 4.7): clustered stories,
// feed signals, the sentiment trend, the policy feed and user-managed RSS/Atom feeds.
func (s *Server) registerNewsStoreRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/news/stories", s.handleNewsStories)
	m.HandleFunc("GET /api/v1/news/signals", s.handleNewsSignals)
	m.HandleFunc("GET /api/v1/news/sentiment-trend", s.handleNewsSentimentTrend)
	m.HandleFunc("GET /api/v1/news/policy", s.handleNewsPolicy)
	m.HandleFunc("GET /api/v1/news/my", s.handleMyNews)
	m.HandleFunc("GET /api/v1/news/feeds", s.handleListUserFeeds)
	m.HandleFunc("POST /api/v1/news/feeds/validate", s.handleValidateUserFeed)
	m.HandleFunc("POST /api/v1/news/feeds", s.handleAddUserFeed)
	m.HandleFunc("PATCH /api/v1/news/feeds/{id}", s.handlePatchUserFeed)
	m.HandleFunc("POST /api/v1/news/feeds/{id}/refresh", s.handleRefreshUserFeed)
	m.HandleFunc("DELETE /api/v1/news/feeds/{id}", s.handleDeleteUserFeed)
	s.registerConcentrationRoutes()
}

func storiesQuery(s *Server, r *http.Request, defHours int) store.StoriesQuery {
	q := store.StoriesQuery{
		Hours: queryInt(r, "hours", defHours, 1, 720),
		Topic: strings.TrimSpace(r.URL.Query().Get("topic")),
		Limit: queryInt(r, "limit", 60, 1, 300),
	}
	if k := r.URL.Query().Get("kind"); k == "wire" || k == "policy" {
		q.Kind = k
	}
	if sym := strings.TrimSpace(r.URL.Query().Get("symbol")); sym != "" {
		q.Symbol = s.resolveSymbol(sym)
	}
	return q
}

func (s *Server) handleNewsStories(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.NewsStories(ctx, storiesQuery(s, r, 72)))
}

func (s *Server) handleNewsSignals(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.NewsSignals(ctx))
}

func (s *Server) handleNewsSentimentTrend(w http.ResponseWriter, r *http.Request) {
	by := orDefaultParam(r.URL.Query().Get("by"), "category")
	bucket := orDefaultParam(r.URL.Query().Get("bucket"), "day")
	if (by != "category" && by != "sector") || (bucket != "day" && bucket != "week") {
		writeError(w, http.StatusBadRequest, "by must be category or sector, bucket must be day or week")
		return
	}
	days := queryInt(r, "days", 30, 7, 365)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.NewsSentimentTrend(ctx, by, bucket, days))
}

func (s *Server) handleNewsPolicy(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.PolicyNews(ctx, queryInt(r, "limit", 24, 1, 100)))
}

func (s *Server) handleMyNews(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.UserNews(ctx, s.currentUserID(r), storiesQuery(s, r, 168)))
}

func (s *Server) handleListUserFeeds(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"feeds": []db.UserFeed{}, "personal": false, "stored": repo != nil})
		return
	}
	feeds, err := repo.ListUserFeeds(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"feeds": feeds, "personal": true, "stored": true})
}

type feedURLBody struct {
	URL string `json:"url"`
}

func (s *Server) handleValidateUserFeed(w http.ResponseWriter, r *http.Request) {
	var body feedURLBody
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.URL) == "" {
		writeError(w, http.StatusBadRequest, "body must be {\"url\": \"https://...\"}")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	p, err := s.store.ValidateUserFeed(ctx, body.URL)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "preview": p})
}

func (s *Server) handleAddUserFeed(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.feedRepo(w, r)
	if !ok {
		return
	}
	var body feedURLBody
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.URL) == "" {
		writeError(w, http.StatusBadRequest, "body must be {\"url\": \"https://...\"}")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	feed, err := s.store.AddUserFeed(ctx, uid, body.URL)
	switch {
	case errors.Is(err, db.ErrDuplicateFeed):
		writeError(w, http.StatusConflict, "you have already added this feed")
	case errors.Is(err, store.ErrFeedLimit):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeJSON(w, http.StatusCreated, feed)
	}
}

func orDefaultParam(v, def string) string {
	if v = strings.TrimSpace(v); v == "" {
		return def
	}
	return v
}

// feedRepo is userRepo with a message about feeds rather than portfolios.
func (s *Server) feedRepo(w http.ResponseWriter, r *http.Request) (*db.Repo, string, bool) {
	if s.store.Repo() == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required for personal feeds")
		return nil, "", false
	}
	return s.userRepo(w, r)
}

func feedID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid feed id")
		return 0, false
	}
	return id, true
}

func (s *Server) handlePatchUserFeed(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.feedRepo(w, r)
	if !ok {
		return
	}
	id, ok := feedID(w, r)
	if !ok {
		return
	}
	var body struct {
		Paused *bool `json:"paused"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Paused == nil {
		writeError(w, http.StatusBadRequest, "body must be {\"paused\": true|false}")
		return
	}
	if err := repo.SetUserFeedPaused(r.Context(), uid, id, *body.Paused); err != nil {
		writeRepoErr(w, err)
		return
	}
	feed, err := repo.GetUserFeed(r.Context(), uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleRefreshUserFeed(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.feedRepo(w, r)
	if !ok {
		return
	}
	id, ok := feedID(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	feed, err := s.store.RefreshUserFeed(ctx, uid, id)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleDeleteUserFeed(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.feedRepo(w, r)
	if !ok {
		return
	}
	id, ok := feedID(w, r)
	if !ok {
		return
	}
	if err := repo.DeleteUserFeed(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
