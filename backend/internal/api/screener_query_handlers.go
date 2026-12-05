package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// maxScreenerSpecBytes bounds the JSON spec accepted by the screener query.
const maxScreenerSpecBytes = 16 << 10

// registerScreenerRoutes adds the screener parity routes (roadmap 2.1).
func (s *Server) registerScreenerRoutes() {
	s.mux.HandleFunc("GET /api/v1/screener/query", s.handleScreenerQuery)
	s.mux.HandleFunc("GET /api/v1/screener/presets", s.handleScreenerPresets)
	s.mux.HandleFunc("GET /api/v1/screener/metrics", s.handleScreenerMetrics)
	s.mux.HandleFunc("GET /api/v1/screener/sector-medians", s.handleSectorMedians)
	s.mux.HandleFunc("GET /api/v1/screener/prefs", s.handleGetScreenerPrefs)
	s.mux.HandleFunc("POST /api/v1/screener/prefs", s.handleSaveScreenerPrefs)
	s.mux.HandleFunc("GET /api/v1/stocks/{symbol}/peers", s.handleStockPeers)
}

// parseScreenerSpec reads the request's spec: a JSON document in the "spec" query
// parameter (GET keeps the read-only query free of the session requirement on
// writes), with convenience parameters preset, q, sector, sort and dir.
func parseScreenerSpec(r *http.Request) (screener.Spec, error) {
	var spec screener.Spec
	qv := r.URL.Query()
	if raw := qv.Get("spec"); raw != "" {
		if len(raw) > maxScreenerSpecBytes {
			return spec, errors.New("spec too large")
		}
		if err := json.Unmarshal([]byte(raw), &spec); err != nil {
			return spec, errors.New("invalid spec JSON: " + err.Error())
		}
	}
	if v := qv.Get("preset"); v != "" {
		spec.Preset = v
	}
	if v := qv.Get("q"); v != "" {
		spec.Query = v
	}
	if v := qv.Get("sector"); v != "" {
		spec.Sectors = append(spec.Sectors, v)
	}
	if v := qv.Get("sort"); v != "" {
		spec.Sort = v
	}
	if v := qv.Get("dir"); v != "" {
		spec.Dir = v
	}
	if v := qv.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			spec.Limit = n
		}
	}
	if len(spec.Ranges) > 40 || len(spec.Symbols) > 400 || len(spec.Sectors) > 40 {
		return spec, errors.New("spec has too many entries")
	}
	return spec, nil
}

func (s *Server) handleScreenerQuery(w http.ResponseWriter, r *http.Request) {
	spec, err := parseScreenerSpec(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res := s.store.ScreenerQuery(ctx, spec)
	writeJSON(w, http.StatusOK, map[string]any{
		"result":      res,
		"verdictNote": screener.VerdictNote,
		"signalNote":  screener.SignalNote,
		"capturedAt":  time.Now().UTC(),
	})
}

func (s *Server) handleScreenerPresets(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{"presets": s.store.ScreenerPresets(ctx)})
}

func (s *Server) handleScreenerMetrics(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"metrics":       screener.Metrics,
		"signals":       screener.SignalCatalog,
		"smartSortNote": screener.SmartSortNote,
		"verdictNote":   screener.VerdictNote,
		"signalNote":    screener.SignalNote,
	})
}

func (s *Server) handleSectorMedians(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	m := s.store.SectorMedians(ctx)
	list := make([]screener.SectorStats, 0, len(m))
	for _, v := range m {
		list = append(list, v)
	}
	sortSectorStats(list)
	writeJSON(w, http.StatusOK, map[string]any{
		"sectors":   list,
		"minSample": screener.MinSectorSample,
		"note": "Medians over issuers in each official CSE sector, one share line per issuer; " +
			"a median needs at least 3 issuers with the value.",
		"verdictNote": screener.VerdictNote,
	})
}

func sortSectorStats(list []screener.SectorStats) {
	sort.Slice(list, func(i, j int) bool { return list[i].Sector < list[j].Sector })
}

func (s *Server) handleStockPeers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.store.Peers(ctx, r.PathValue("symbol"))
	if errors.Is(err, store.ErrUnknownSymbol) {
		writeError(w, http.StatusNotFound, "unknown symbol")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleGetScreenerPrefs(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	userID := s.currentUserID(r)
	if repo == nil || userID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"prefs": nil, "personal": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	raw, at, err := repo.GetScreenerPrefs(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]any{"prefs": json.RawMessage("null"), "personal": true}
	if raw != nil {
		out["prefs"] = json.RawMessage(raw)
		out["updatedAt"] = at
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveScreenerPrefs(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL is required to save screener preferences")
		return
	}
	userID := s.currentUserID(r)
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "a session is required")
		return
	}
	body := http.MaxBytesReader(w, r.Body, db.MaxScreenerPrefsBytes)
	var raw json.RawMessage
	if err := json.NewDecoder(body).Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if t := strings.TrimSpace(string(raw)); !strings.HasPrefix(t, "{") {
		writeError(w, http.StatusBadRequest, "preferences must be a JSON object")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	at, err := repo.SaveScreenerPrefs(ctx, userID, raw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "updatedAt": at})
}
