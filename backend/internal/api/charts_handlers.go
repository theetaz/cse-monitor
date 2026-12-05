package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// Chart API (Phase 2 item 2.7): bars with server-computed indicators,
// comparison, corporate-action markers, signals, and per-user settings and
// drawings. Everything is computed from stored daily candles.
func (s *Server) registerChartRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/charts/catalog", s.handleChartCatalog)
	mux.HandleFunc("GET /api/v1/charts/settings", s.handleGetChartSettings)
	mux.HandleFunc("POST /api/v1/charts/settings", s.handleSaveChartSettings)
	mux.HandleFunc("GET /api/v1/charts/compare", s.handleChartCompare)
	mux.HandleFunc("GET /api/v1/charts/{symbol}", s.handleChart)
	mux.HandleFunc("GET /api/v1/charts/{symbol}/events", s.handleChartEvents)
	mux.HandleFunc("GET /api/v1/charts/{symbol}/signals", s.handleChartSignals)
	mux.HandleFunc("GET /api/v1/charts/{symbol}/drawings", s.handleListDrawings)
	mux.HandleFunc("POST /api/v1/charts/{symbol}/drawings", s.handleSaveDrawing)
	mux.HandleFunc("DELETE /api/v1/charts/{symbol}/drawings", s.handleClearDrawings)
	mux.HandleFunc("DELETE /api/v1/charts/{symbol}/drawings/{id}", s.handleDeleteDrawing)
}

// cseHistoryNote explains why stored history is short.
const cseHistoryNote = "CSE publishes at most about one year of daily history (companyChartDataByStock period 5); older bars accumulate from the nightly append or can be loaded with 'backfill candles-csv'."

const noOpenNote = "CSE's historical chart endpoint publishes no opening price; only sessions captured live from the trade summary carry a real open. Bars without an open are drawn as high-low-close bars."

func (s *Server) handleChartCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"indicators": prices.Catalog,
		"ranges":     prices.ChartRanges(),
		"intervals":  []string{prices.IntervalDaily, prices.IntervalWeekly, prices.IntervalMonthly},
		"eventKinds": prices.EventKinds,
		"defaults":   prices.DefaultChartSettings(),
		"maxCompare": prices.MaxCompareSeries - 1,
	})
}

func (s *Server) handleChart(w http.ResponseWriter, r *http.Request) {
	sym := s.resolveSymbol(r.PathValue("symbol"))
	q := r.URL.Query()
	rng, err := prices.NormalizeChartRange(q.Get("range"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	interval, err := prices.NormalizeInterval(q.Get("interval"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	specs, err := prices.ParseIndicatorList(strings.Join(q["ind"], "|"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rng == prices.RangeIntraday {
		s.writeIntradayChart(w, r, sym, specs)
		return
	}
	pts, src := s.store.ChartDailyBars(r.Context(), sym)
	provisional := ""
	if quote, ok := s.store.FindStock(sym); ok {
		last := ""
		if len(pts) > 0 {
			last = pts[len(pts)-1].Date
		}
		if p, ok := prices.ProvisionalBar(quote, marketcal.DateString(time.Now()), last); ok {
			pts = append(pts, p)
			provisional = p.Date
		}
	}
	bars := prices.BarsFromPoints(pts)
	var notes []string
	if len(bars) > 0 {
		first, _ := time.Parse("2006-01-02", bars[0].Time)
		if time.Since(first) < 400*24*time.Hour {
			notes = append(notes, cseHistoryNote)
		}
	}
	if provisional != "" {
		notes = append(notes, "The last bar ("+provisional+") is today's live session from the trade summary; it is replaced by the stored candle after the close.")
	}
	res := prices.BuildChart(bars, provisional, prices.ChartOptions{
		Symbol: sym, Range: rng, Interval: interval, Indicators: specs,
		Source: src, Notes: notes, Calendar: marketcal.Default(),
	})
	if res.Meta.OpenCoverage != "all" && len(res.Bars) > 0 {
		res.Meta.Notes = append(res.Meta.Notes, noOpenNote)
	}
	writeJSON(w, http.StatusOK, res) // no bars: empty state, the UI shows n/a
}

// compareInput loads one comparison series: "^CODE" is a stored index,
// "@B<id>" a saved custom basket, anything else a stock symbol.
func (s *Server) compareInput(r *http.Request, key string, names map[string]string) prices.CompareInput {
	key = strings.ToUpper(strings.TrimSpace(key))
	if strings.HasPrefix(key, "@B") {
		return s.basketCompareInput(r, key)
	}
	if strings.HasPrefix(key, "^") {
		code := strings.TrimPrefix(key, "^")
		in := prices.CompareInput{Key: "^" + code, Label: names[code], Kind: "index"}
		if in.Label == "" {
			in.Label = code
		}
		if repo := s.store.Repo(); repo != nil {
			if rows, err := repo.GetIndexHistory(r.Context(), code, "1900-01-01"); err == nil {
				for _, row := range rows {
					in.Bars = append(in.Bars, ta.Bar{Time: row.Date, Close: row.Close, High: row.Close, Low: row.Close})
				}
			}
		}
		return in
	}
	sym := s.resolveSymbol(key)
	in := prices.CompareInput{Key: sym, Label: strings.Split(sym, ".")[0], Kind: "stock"}
	if repo := s.store.Repo(); repo != nil {
		if pts, err := repo.GetAllCandles(r.Context(), sym); err == nil {
			in.Bars = prices.BarsFromPoints(pts)
		}
	}
	return in
}

func (s *Server) handleChartCompare(w http.ResponseWriter, r *http.Request) {
	if s.requireRepo(w) == nil {
		return
	}
	q := r.URL.Query()
	rng, err := prices.NormalizeRange(q.Get("range"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	interval, err := prices.NormalizeInterval(q.Get("interval"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var keys []string
	seen := map[string]bool{}
	for _, k := range strings.Split(q.Get("symbols"), ",") {
		k = strings.ToUpper(strings.TrimSpace(k))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		writeError(w, http.StatusBadRequest, "symbols is required (comma-separated; prefix indices with ^, e.g. ^ASPI)")
		return
	}
	if len(keys) > prices.MaxCompareSeries {
		writeError(w, http.StatusBadRequest, "at most "+strconv.Itoa(prices.MaxCompareSeries)+" series")
		return
	}
	names := map[string]string{}
	if list, err := s.store.Repo().ListMarketIndices(r.Context()); err == nil {
		for _, ix := range list {
			names[ix.Code] = ix.Name
		}
	}
	inputs := make([]prices.CompareInput, 0, len(keys))
	for _, k := range keys {
		inputs = append(inputs, s.compareInput(r, k, names))
	}
	writeJSON(w, http.StatusOK, prices.NormaliseCompare(inputs, rng, interval))
}

func (s *Server) handleChartEvents(w http.ResponseWriter, r *http.Request) {
	sym := s.resolveSymbol(r.PathValue("symbol"))
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			writeError(w, http.StatusBadRequest, "from must be YYYY-MM-DD")
			return
		}
	}
	code, class := sym, "N"
	if i := strings.Index(sym, "."); i > 0 {
		code = sym[:i]
		if len(sym) > i+1 {
			class = sym[i+1 : i+2]
		}
	}
	in := prices.EventInputs{ShareClass: class}
	sources := map[string]any{}
	var notes []string
	if repo := s.store.Repo(); repo != nil {
		ctx := r.Context()
		if divs, err := repo.ListDividendHistory(ctx, code); err == nil {
			in.Dividends = divs
			sources["dividends"] = len(divs)
		} else {
			notes = append(notes, "dividend history unavailable: "+err.Error())
		}
		if splits, err := repo.ListShareSplitsFor(ctx, code); err == nil {
			in.Splits = splits
			sources["splits"] = len(splits)
		}
		if docs, err := repo.ListFilingDocuments(ctx, sym); err == nil {
			for _, d := range docs {
				ref := prices.FilingRef{PDFURL: d.PDFURL, Title: d.Title, DocType: d.DocType, UploadedDate: d.UploadedDate}
				if d.PeriodEnd != nil {
					ref.PeriodEnd = d.PeriodEnd.Format("2006-01-02")
				}
				in.Filings = append(in.Filings, ref)
			}
			sources["filings"] = len(docs)
		}
	} else {
		notes = append(notes, "PostgreSQL not configured: dividends, splits and filings are unavailable")
	}
	if anns, err := s.store.CompanyAnnouncementsCached(r.Context(), sym); err == nil {
		in.Announcements = anns
		sources["announcements"] = len(anns)
	} else {
		sources["announcements"] = nil
		notes = append(notes, "CSE announcement list unavailable (rights, bonus and meeting markers missing): "+err.Error())
	}
	events := prices.BuildChartEvents(in, from)
	if events == nil {
		events = []prices.ChartEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":  sym,
		"events":  events,
		"sources": sources,
		"notes":   notes,
	})
}

func (s *Server) handleChartSignals(w http.ResponseWriter, r *http.Request) {
	sym := s.resolveSymbol(r.PathValue("symbol"))
	pts, _ := s.store.ChartDailyBars(r.Context(), sym)
	writeJSON(w, http.StatusOK, prices.BuildSignals(sym, prices.BarsFromPoints(pts)))
}

func (s *Server) handleGetChartSettings(w http.ResponseWriter, r *http.Request) {
	settings := prices.DefaultChartSettings()
	uid := s.currentUserID(r)
	repo := s.store.Repo()
	if uid == "" || repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "personal": false})
		return
	}
	raw, err := repo.GetChartSettings(r.Context(), uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	saved := false
	if raw != nil {
		var stored prices.ChartSettings
		if json.Unmarshal(raw, &stored) == nil {
			// Re-validate: a catalogue change must not break old documents.
			if norm, err := prices.NormalizeSettings(stored); err == nil {
				settings, saved = norm, true
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "personal": true, "saved": saved})
}

func (s *Server) handleSaveChartSettings(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeError(w, http.StatusUnauthorized, "a session is required")
		return
	}
	var in prices.ChartSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid settings payload")
		return
	}
	norm, err := prices.NormalizeSettings(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, _ := json.Marshal(norm)
	if err := repo.SaveChartSettings(r.Context(), uid, raw); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": norm, "personal": true, "saved": true})
}

func (s *Server) handleListDrawings(w http.ResponseWriter, r *http.Request) {
	sym := s.resolveSymbol(r.PathValue("symbol"))
	uid := s.currentUserID(r)
	repo := s.store.Repo()
	if uid == "" || repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "drawings": []db.ChartDrawing{}, "personal": false})
		return
	}
	list, err := repo.ListChartDrawings(r.Context(), uid, sym)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": sym, "drawings": list, "personal": true})
}

func (s *Server) handleSaveDrawing(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeError(w, http.StatusUnauthorized, "a session is required")
		return
	}
	var in db.ChartDrawing
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid drawing payload")
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if err := prices.ValidateDrawing(in.Kind, in.Points, in.Text, in.Color); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Symbol = s.resolveSymbol(r.PathValue("symbol"))
	saved, err := repo.SaveChartDrawing(r.Context(), uid, in)
	switch {
	case isNotFound(err):
		writeError(w, http.StatusNotFound, "drawing not found")
		return
	case errors.Is(err, db.ErrDrawingLimit):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteDrawing(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeError(w, http.StatusUnauthorized, "a session is required")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid drawing id")
		return
	}
	if err := repo.DeleteChartDrawing(r.Context(), uid, s.resolveSymbol(r.PathValue("symbol")), id); err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "drawing not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleClearDrawings(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeError(w, http.StatusUnauthorized, "a session is required")
		return
	}
	n, err := repo.ClearChartDrawings(r.Context(), uid, s.resolveSymbol(r.PathValue("symbol")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}
