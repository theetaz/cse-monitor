package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

func (s *Server) handleListScreenerSections(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"sections": []db.ScreenerSection{}})
		return
	}
	userID := s.currentUserID(r)
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	items, err := repo.ListScreenerSections(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.ScreenerSection{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": items})
}

func (s *Server) handleCreateScreenerSection(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required to save custom screener sections")
		return
	}
	var body db.ScreenerSection
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "section name is required")
		return
	}
	body.UserID = s.currentUserID(r)

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	created, err := repo.CreateScreenerSection(ctx, body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteScreenerSection(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid section id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := repo.DeleteScreenerSection(ctx, s.currentUserID(r), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// currentUserID resolves the authenticated user ID from session cookie, falling back to "default".
func (s *Server) currentUserID(r *http.Request) string {
	cookie, err := r.Cookie("cse_session")
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return "default"
	}
	repo := s.store.Repo()
	if repo == nil {
		return "default"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	u, err := repo.GetUserBySession(ctx, hashSessionToken(cookie.Value))
	if err != nil || u == nil {
		return "default"
	}
	return u.ID
}
