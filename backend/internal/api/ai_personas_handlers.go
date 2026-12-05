package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/agent"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/prefs"
)

// Persona agents and AI portfolio diversification (roadmap 4.5, matrix I8 and I11).

// DiversificationPath serves the diversification report (GET) and its AI narrative (POST).
const DiversificationPath = "/api/v1/ai/diversification"

func (s *Server) registerPersonaRoutes() {
	s.mux.HandleFunc("GET /api/v1/ai/personas", s.handlePersonas)
	s.mux.HandleFunc("GET "+DiversificationPath, s.handleDiversification)
	s.mux.HandleFunc("POST "+DiversificationPath, s.handleDiversificationAI)
}

func (s *Server) handlePersonas(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"personas": agent.Personas,
		"general": map[string]string{"id": "", "name": "Research assistant", "tag": "GENERAL",
			"description": "Every tool, no specialist focus."},
		"note": "Each persona has its own system prompt, preferred tools and answer template; answers keep the AI labels and citations.",
	})
}

func diversificationPortfolio(raw string) (int64, bool) {
	if raw == "" || raw == "all" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id >= 0
}

func (s *Server) handleDiversification(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	pid, ok := diversificationPortfolio(r.URL.Query().Get("portfolio"))
	if !ok {
		writeError(w, http.StatusBadRequest, "portfolio must be a portfolio id or 'all'")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	v, err := s.store.PortfolioDiversification(ctx, uid, pid, true)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleDiversificationAI(w http.ResponseWriter, r *http.Request) {
	_, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Portfolio string     `json:"portfolio"`
		LLM       llm.Config `json:"llm"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
	}
	pid, ok := diversificationPortfolio(body.Portfolio)
	if !ok {
		writeError(w, http.StatusBadRequest, "portfolio must be a portfolio id or 'all'")
		return
	}
	cfg := llm.ResolveConfig(body.LLM.WithLang(prefs.RequestLanguage(r)))
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	v, sum, err := s.store.PortfolioDiversificationAI(ctx, uid, pid, cfg)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report": v, "summary": sum})
}
