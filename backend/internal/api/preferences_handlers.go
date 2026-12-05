package api

import (
	"net/http"

	"github.com/theetaz/cse-monitor/backend/internal/prefs"
)

// Preference routes (roadmap item 3.13): the user's UI language, saved per
// user (guest or signed in) so it follows them across devices and reloads.
func (s *Server) registerPreferenceRoutes() {
	s.mux.HandleFunc("GET /api/v1/preferences", s.handleGetPreferences)
	s.mux.HandleFunc("POST /api/v1/preferences", s.handleSavePreferences)
}

func (s *Server) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"personal": false, "language": prefs.DefaultLanguage,
			"updatedAt": nil, "languages": prefs.Languages()})
		return
	}
	p, err := repo.GetUserPreferences(r.Context(), uid, prefs.DefaultLanguage)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"personal": true, "language": p.Language,
		"updatedAt": p.UpdatedAt, "languages": prefs.Languages()})
}

func (s *Server) handleSavePreferences(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Language string `json:"language"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	lang, err := prefs.NormalizeLanguage(body.Language)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p, err := repo.SetUserLanguage(r.Context(), uid, lang)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"personal": true, "language": p.Language,
		"updatedAt": p.UpdatedAt, "languages": prefs.Languages()})
}
