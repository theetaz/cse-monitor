package api

import (
	"net/http"

	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

// writeIntradayChart serves range=1D: the latest stored session as 5-minute bars.
func (s *Server) writeIntradayChart(w http.ResponseWriter, r *http.Request, sym string, specs []prices.IndicatorSpec) {
	mins, err := s.store.ChartIntraday(r.Context(), sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "intraday samples unavailable")
		return
	}
	writeJSON(w, http.StatusOK, prices.BuildIntradayChart(mins, prices.ChartOptions{
		Symbol: sym, Range: prices.RangeIntraday, Interval: prices.IntervalIntraday, Indicators: specs,
	}))
}
