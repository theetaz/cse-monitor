package api

import "net/http"

// registerStorageRoutes adds the operator storage report. It is guarded by
// ADMIN_TOKEN like other operator routes: table names and sizes are not for
// every visitor.
func (s *Server) registerStorageRoutes() {
	s.mux.HandleFunc("GET /api/v1/admin/storage", s.handleStorageReport)
}

// handleStorageReport returns database and table sizes, hypertable chunk
// counts, policies and compression ratios (see docs/STORAGE.md).
func (s *Server) handleStorageReport(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	rep, err := repo.StorageReport(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
