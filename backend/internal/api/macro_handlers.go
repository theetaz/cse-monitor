package api

import (
	"net/http"
)

// handleCBSLYields serves the secondary-market Treasury curve, policy rates
// and dividend-yield spreads, all from CBSL data with as-of dates. When CBSL
// data is not available the payload says so (available=false, reason) and
// numeric fields are null.
func (s *Server) handleCBSLYields(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Yields())
}

// handleCBSLData serves every CBSL series the backend holds: policy rates,
// WEI indicators, USD/LKR history and the full bill and bond quote tables.
func (s *Server) handleCBSLData(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.CBSLData())
}

// handleMarketCoverage reports per-column data coverage for the screener.
func (s *Server) handleMarketCoverage(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Coverage())
}

// handleNewsSources reports per-source health of the news wire.
func (s *Server) handleNewsSources(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sources": s.store.NewsSources()})
}
