package store

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/intel"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
)

// clampDays bounds a requested history length.
func clampDays(days, def, max int) int {
	if days <= 0 {
		return def
	}
	if days > max {
		return max
	}
	return days
}

// ------------------------------------------------------------ MA9 statistics

// MarketStatsRow is one session of CSE daily statistics with derived values.
type MarketStatsRow struct {
	cse.DailyMarketStats
	NetForeign      *float64  `json:"netForeign"`
	ForeignSharePct *float64  `json:"foreignSharePct"` // (foreign purchases + sales) ÷ (2 × equity turnover)
	CDSForeignPct   *float64  `json:"cdsForeignValuePct"`
	FetchedAt       time.Time `json:"fetchedAt"`
}

// MarketStatsView is the /market/stats payload.
type MarketStatsView struct {
	Available bool             `json:"available"`
	Reason    string           `json:"reason,omitempty"`
	Latest    *MarketStatsRow  `json:"latest"`
	History   []MarketStatsRow `json:"history"` // ascending
	Source    string           `json:"source"`
	SourceURL string           `json:"sourceUrl"`
	Note      string           `json:"note"`
	SyncedAt  *time.Time       `json:"syncedAt,omitempty"`
	Error     string           `json:"error,omitempty"`
}

// MarketStats returns stored CSE daily market statistics.
func (s *MarketStore) MarketStats(days int) MarketStatsView {
	s.ensureInternals()
	days = clampDays(days, 60, 400)
	st := s.mi()
	st.mu.RLock()
	rows := append([]db.StoredMarketStats(nil), st.stats...)
	synced, serr := st.statsSyncedAt, st.statsErr
	st.mu.RUnlock()
	return BuildMarketStatsView(rows, days, synced, serr)
}

// BuildMarketStatsView is the pure part of MarketStats.
func BuildMarketStatsView(rows []db.StoredMarketStats, days int, synced time.Time, serr string) MarketStatsView {
	v := MarketStatsView{
		History:   []MarketStatsRow{},
		Source:    "Colombo Stock Exchange daily market statistics",
		SourceURL: cse.DailyMarketSummaryURL,
		Note: "As published by CSE for each session. CSE lists only the latest two sessions, so history " +
			"starts on the day this terminal began collecting it.",
		Error: serr,
	}
	if !synced.IsZero() {
		t := synced
		v.SyncedAt = &t
	}
	if len(rows) > days {
		rows = rows[len(rows)-days:]
	}
	for _, r := range rows {
		mr := MarketStatsRow{DailyMarketStats: r.DailyMarketStats, NetForeign: r.NetForeign(), FetchedAt: r.FetchedAt}
		if r.ForeignPurchases != nil && r.ForeignSales != nil && r.EquityTurnover != nil && *r.EquityTurnover > 0 {
			x := math.Round(1000*(*r.ForeignPurchases+*r.ForeignSales)/(2**r.EquityTurnover)) / 10
			mr.ForeignSharePct = &x
		}
		if r.CDSValueForeign != nil && r.CDSValueTotal != nil && *r.CDSValueTotal > 0 {
			x := math.Round(1000**r.CDSValueForeign / *r.CDSValueTotal) / 10
			mr.CDSForeignPct = &x
		}
		v.History = append(v.History, mr)
	}
	if n := len(v.History); n > 0 {
		l := v.History[n-1]
		v.Latest = &l
		v.Available = true
	} else {
		v.Reason = "CSE daily market statistics have not been fetched yet (job market-stats, after the close)."
	}
	return v
}

// ------------------------------------------------------------ MA6 turnover

// TurnoverDay is one session on the turnover chart.
type TurnoverDay struct {
	Date             string   `json:"date"`
	Turnover         *float64 `json:"turnover"`
	TurnoverSource   string   `json:"turnoverSource"` // cse_stats | candles
	Volume           *int64   `json:"volume"`
	Trades           *int64   `json:"trades"`
	ForeignPurchases *float64 `json:"foreignPurchases"`
	ForeignSales     *float64 `json:"foreignSales"`
	NetForeign       *float64 `json:"netForeign"`
	Crossings        *float64 `json:"crossings"` // crossing value, LKR
	ASPI             *float64 `json:"aspi"`
}

// IntradayBucket is turnover traded in one time-of-day bucket.
type IntradayBucket struct {
	Time       string   `json:"time"` // HH:MM Asia/Colombo, bucket end
	Turnover   float64  `json:"turnover"`
	Cumulative float64  `json:"cumulative"`
	ASPI       *float64 `json:"aspi"`
	Carried    bool     `json:"carried,omitempty"` // includes turnover from before the first snapshot
}

// IntradayTurnover is turnover by time of day for one session.
type IntradayTurnover struct {
	Date      string           `json:"date"`
	BucketMin int              `json:"bucketMinutes"`
	Buckets   []IntradayBucket `json:"buckets"`
	Peak      *IntradayBucket  `json:"peak"`
	Source    string           `json:"source"`
	Note      string           `json:"note,omitempty"`
	Reason    string           `json:"reason,omitempty"`
}

// TurnoverView is the /market/turnover payload.
type TurnoverView struct {
	Daily    []TurnoverDay    `json:"daily"`
	Intraday IntradayTurnover `json:"intraday"`
	Notes    []string         `json:"notes"`
}

// MarketTurnover returns daily turnover history with foreign and crossing
// layers, and intraday turnover by time of day from stored index snapshots.
func (s *MarketStore) MarketTurnover(ctx context.Context, days, bucketMin int) TurnoverView {
	s.ensureInternals()
	days = clampDays(days, 120, 400)
	if bucketMin != 5 && bucketMin != 10 && bucketMin != 15 && bucketMin != 30 && bucketMin != 60 {
		bucketMin = 15
	}
	st := s.mi()
	st.mu.RLock()
	stats := map[string]db.StoredMarketStats{}
	for _, r := range st.stats {
		stats[r.TradeDate] = r
	}
	sessions := append([]string(nil), st.sessions...)
	turn, vol, cross := st.turnover, st.volume, st.crossings
	aspi := st.indexCloses["ASPI"]
	st.mu.RUnlock()

	aspiBy := map[string]float64{}
	for _, p := range aspi {
		aspiBy[p.Date] = p.Value
	}
	dates := map[string]bool{}
	for _, d := range sessions {
		dates[d] = true
	}
	for d := range stats {
		dates[d] = true
	}
	all := make([]string, 0, len(dates))
	for d := range dates {
		all = append(all, d)
	}
	sort.Strings(all)
	if len(all) > days {
		all = all[len(all)-days:]
	}
	v := TurnoverView{Daily: []TurnoverDay{}, Notes: []string{
		"Turnover is CSE's published equity turnover where daily statistics are stored, otherwise the sum of stored daily candles (labelled candles).",
		"Foreign purchases and sales come from CSE daily market statistics and start on the day collection began.",
		"Crossings are the stored crossing value per session where CSE published per-trade detail.",
	}}
	for _, d := range all {
		td := TurnoverDay{Date: d}
		if r, ok := stats[d]; ok && r.EquityTurnover != nil {
			td.Turnover, td.TurnoverSource = r.EquityTurnover, "cse_stats"
			td.Volume, td.Trades = r.ShareVolume, r.Trades
			td.ForeignPurchases, td.ForeignSales, td.NetForeign = r.ForeignPurchases, r.ForeignSales, r.NetForeign()
		} else if t, ok := turn[d]; ok {
			tv := t
			td.Turnover, td.TurnoverSource = &tv, "candles"
			if vv, ok := vol[d]; ok {
				x := vv
				td.Volume = &x
			}
		}
		if c, ok := cross[d]; ok {
			cv := c
			td.Crossings = &cv
		}
		if a, ok := aspiBy[d]; ok {
			av := a
			td.ASPI = &av
		}
		v.Daily = append(v.Daily, td)
	}
	v.Intraday = s.intradayTurnover(ctx, bucketMin)
	return v
}

func (s *MarketStore) intradayTurnover(ctx context.Context, bucketMin int) IntradayTurnover {
	it := IntradayTurnover{BucketMin: bucketMin, Buckets: []IntradayBucket{},
		Source: "Cumulative market turnover recorded with each ASPI snapshot during the session (CSE marketSummery), differenced per bucket."}
	if s.repo == nil {
		it.Reason = "Intraday turnover needs the database of stored snapshots."
		return it
	}
	days, err := s.repo.RecentIndexSnapshotDays(ctx, "ASPI", 10)
	if err != nil {
		it.Reason = err.Error()
		return it
	}
	loc := colomboLoc()
	cal := marketcal.Default()
	var day string
	var d time.Time
	for _, cand := range days {
		t, perr := time.ParseInLocation("2006-01-02", cand, loc)
		if perr == nil && cal.IsTradingDay(t) {
			day, d = cand, t
			break
		}
	}
	if day == "" {
		it.Reason = "No intraday snapshots stored during a trading session yet."
		return it
	}
	snaps, err := s.repo.IndexSnapshotsBetween(ctx, "ASPI", d.Add(9*time.Hour), d.Add(15*time.Hour))
	if err != nil {
		it.Reason = err.Error()
		return it
	}
	it.Date = day
	it.Buckets = BucketIntraday(snaps, d, bucketMin, loc)
	if len(it.Buckets) > 0 && it.Buckets[0].Carried {
		it.Note = "Snapshots for this session start after the open; the first bucket includes all turnover traded before monitoring began."
	}
	for i := range it.Buckets {
		if it.Peak == nil || it.Buckets[i].Turnover > it.Peak.Turnover {
			b := it.Buckets[i]
			it.Peak = &b
		}
	}
	if len(it.Buckets) == 0 {
		it.Reason = "Stored snapshots for the session carry no turnover."
	}
	return it
}

// BucketIntraday turns cumulative turnover snapshots into per-bucket
// turnover between 09:30 and 14:30 (Asia/Colombo).
func BucketIntraday(snaps []db.IndexSnapshotRow, day time.Time, bucketMin int, loc *time.Location) []IntradayBucket {
	open := day.Add(9*time.Hour + 30*time.Minute)
	close := day.Add(14*time.Hour + 30*time.Minute)
	var out []IntradayBucket
	prevCum := 0.0
	j := 0
	var lastCum *float64
	var lastVal *float64
	for end := open.Add(time.Duration(bucketMin) * time.Minute); !end.After(close.Add(time.Duration(bucketMin-1) * time.Minute)); end = end.Add(time.Duration(bucketMin) * time.Minute) {
		for j < len(snaps) && !snaps[j].CapturedAt.After(end) {
			if t := snaps[j].Turnover; t != nil && *t > 0 {
				c := *t
				lastCum = &c
			}
			v := snaps[j].Value
			lastVal = &v
			j++
		}
		if lastCum == nil {
			continue
		}
		b := IntradayBucket{Time: end.In(loc).Format("15:04"), Cumulative: *lastCum, Turnover: math.Max(0, *lastCum-prevCum)}
		// The first bucket with data holds everything traded since the
		// open; flag it when that is not the session's first bucket.
		if len(out) == 0 && end.After(open.Add(time.Duration(bucketMin)*time.Minute)) {
			b.Carried = true
		}
		if lastVal != nil {
			v := *lastVal
			b.ASPI = &v
		}
		prevCum = *lastCum
		out = append(out, b)
	}
	return out
}

func colomboLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Colombo", 5*3600+1800)
}

// ------------------------------------------------------------ M5 breadth

// BreadthPoint is a breadth day with percentages.
type BreadthPoint struct {
	intel.BreadthDay
	PctAboveSMA20  *float64 `json:"pctAboveSma20"`
	PctAboveSMA50  *float64 `json:"pctAboveSma50"`
	PctAboveSMA200 *float64 `json:"pctAboveSma200"`
	ADLine         int      `json:"adLine"` // cumulative advancers minus decliners over the window
}

// BreadthView is the /market/breadth payload.
type BreadthView struct {
	Latest  *BreadthPoint      `json:"latest"`
	Live    *cse.MarketBreadth `json:"live,omitempty"` // today's breadth from the live trade summary
	History []BreadthPoint     `json:"history"`
	Basis   []string           `json:"basis"`
	AsOf    *time.Time         `json:"computedAt,omitempty"`
	Reason  string             `json:"reason,omitempty"`
}

// MarketBreadthHistory returns breadth computed from stored daily candles.
func (s *MarketStore) MarketBreadthHistory(days int) BreadthView {
	s.ensureInternals()
	days = clampDays(days, 120, 300)
	st := s.mi()
	st.mu.RLock()
	hist := st.breadth
	at := st.computedAt
	st.mu.RUnlock()
	if len(hist) > days {
		hist = hist[len(hist)-days:]
	}
	v := BreadthView{History: []BreadthPoint{}, Basis: []string{
		"Advancers, decliners and unchanged: stocks that traded in the session, against their previous traded close (stored daily candles).",
		"% above SMA: stocks that traded in the last 20 sessions whose close is above the simple average of their last 20, 50 or 200 traded closes.",
		"New 52-week highs and lows: stocks that traded and exceeded every bar of the previous 365 days; only stocks with a full year of candles count.",
	}}
	ad := 0
	for _, b := range hist {
		ad += b.Advancers - b.Decliners
		v.History = append(v.History, BreadthPoint{BreadthDay: b, ADLine: ad,
			PctAboveSMA20: intel.PctOf(b.AboveSMA20, b.SMA20N), PctAboveSMA50: intel.PctOf(b.AboveSMA50, b.SMA50N),
			PctAboveSMA200: intel.PctOf(b.AboveSMA200, b.SMA200N)})
	}
	if n := len(v.History); n > 0 {
		l := v.History[n-1]
		v.Latest = &l
	} else {
		v.Reason = "Breadth has not been computed yet: it needs stored daily candles (database)."
	}
	if !at.IsZero() {
		v.AsOf = &at
	}
	ov := s.Overview()
	if ov.Breadth.Total > 0 {
		b := ov.Breadth
		v.Live = &b
	}
	return v
}

// ------------------------------------------------------------ MA8 internals

// VolatilityView covers ASPI and S&P SL20 realised volatility.
type VolatilityView struct {
	ASPIVol20 *float64            `json:"aspiVol20d"`
	ASPIVol60 *float64            `json:"aspiVol60d"`
	SL20Vol20 *float64            `json:"sl20Vol20d"`
	SL20Vol60 *float64            `json:"sl20Vol60d"`
	History   []intel.SeriesPoint `json:"aspiVol20dHistory"`
	AsOf      string              `json:"asOf,omitempty"`
	Basis     string              `json:"basis"`
}

// LiquidityView covers turnover concentration, idle stocks and price impact.
type LiquidityView struct {
	Today             *intel.Concentration  `json:"today"`
	TodaySource       string                `json:"todaySource,omitempty"`
	History           []intel.Concentration `json:"history"`
	ZeroTurnoverToday *int                  `json:"zeroTurnoverToday"`
	Listed            int                   `json:"listedOrdinary"`
	Idle5Sessions     *int                  `json:"idle5Sessions"`
	MedianImpactPerMn *float64              `json:"medianImpactPerMn"`
	ImpactBySector    []SectorImpact        `json:"impactBySector"`
	Basis             []string              `json:"basis"`
}

// SectorImpact is the median price impact per LKR 1 million in a sector.
type SectorImpact struct {
	Sector string   `json:"sector"`
	Median *float64 `json:"medianImpactPerMn"`
	Stocks int      `json:"stocks"`
}

// PressureView counts distribution and accumulation days (heuristic).
type PressureView struct {
	DistributionDays int    `json:"distributionDays"`
	AccumulationDays int    `json:"accumulationDays"`
	Window           int    `json:"windowSessions"`
	Basis            string `json:"basis"`
	Heuristic        bool   `json:"heuristic"`
}

// InternalsView is the /market/internals payload.
type InternalsView struct {
	Liquidity     LiquidityView          `json:"liquidity"`
	Volatility    VolatilityView         `json:"volatility"`
	Rotation      []intel.SectorRotation `json:"rotation"`
	Pressure      *PressureView          `json:"pressure"`
	RotationBasis string                 `json:"rotationBasis"`
	ComputedAt    *time.Time             `json:"computedAt,omitempty"`
	Reason        string                 `json:"reason,omitempty"`
}

// MarketInternals returns liquidity, volatility, sector rotation and
// pressure views.
func (s *MarketStore) MarketInternals() InternalsView {
	s.ensureInternals()
	st := s.mi()
	st.mu.RLock()
	bars, sessions := st.bars, st.sessions
	closes, names := st.indexCloses, st.indexNames
	turn := st.turnover
	stats := append([]db.StoredMarketStats(nil), st.stats...)
	at := st.computedAt
	st.mu.RUnlock()

	v := InternalsView{Rotation: []intel.SectorRotation{},
		RotationBasis: "Relative strength = sector index return minus ASPI return over the period. Momentum = change in 1M relative " +
			"strength over the last 5 sessions. Quadrants: leading (outperforming, gaining), weakening (outperforming, fading), " +
			"lagging (underperforming, fading), improving (underperforming, gaining). Descriptive, not a signal."}
	if !at.IsZero() {
		v.ComputedAt = &at
	}
	if len(bars) == 0 && len(closes) == 0 {
		v.Reason = "Market internals need stored candles and index closes (database)."
	}

	// Volatility.
	aspi := closes["ASPI"]
	ac := intel.Values(aspi)
	sl := intel.Values(closes["SL20"])
	v.Volatility = VolatilityView{
		ASPIVol20: intel.RealisedVolPct(ac, 20), ASPIVol60: intel.RealisedVolPct(ac, 60),
		SL20Vol20: intel.RealisedVolPct(sl, 20), SL20Vol60: intel.RealisedVolPct(sl, 60),
		History: []intel.SeriesPoint{},
		Basis:   "Annualised standard deviation of daily log returns of the stored index closes (× √252).",
	}
	if len(aspi) > 0 {
		v.Volatility.AsOf = aspi[len(aspi)-1].Date
	}
	for i := len(ac) - 120; i < len(ac); i++ {
		if i < 0 {
			continue
		}
		if x := intel.RealisedVolPct(ac[:i+1], 20); x != nil {
			v.Volatility.History = append(v.Volatility.History, intel.SeriesPoint{Date: aspi[i].Date, Value: *x})
		}
	}

	// Rotation by official sector index.
	for code, pts := range closes {
		if code == "ASPI" || code == "SL20" {
			continue
		}
		name := names[code]
		if name == "" {
			name = code
		}
		v.Rotation = append(v.Rotation, intel.ComputeRotation(code, name, pts, aspi))
	}
	sort.Slice(v.Rotation, func(i, j int) bool {
		a, b := v.Rotation[i].RS3M, v.Rotation[j].RS3M
		if a == nil || b == nil {
			return b == nil && a != nil
		}
		return *a > *b
	})

	// Liquidity.
	v.Liquidity = s.liquidityView(bars, sessions)

	// Pressure: distribution and accumulation days over the last 25 sessions.
	statTurn := map[string]float64{}
	for _, r := range stats {
		if r.EquityTurnover != nil {
			statTurn[r.TradeDate] = *r.EquityTurnover
		}
	}
	turnoverOn := func(d string) (float64, bool) {
		if t, ok := statTurn[d]; ok {
			return t, true
		}
		t, ok := turn[d]
		return t, ok
	}
	if len(aspi) > 26 {
		p := &PressureView{Window: 25, Heuristic: true,
			Basis: "Distribution day: ASPI fell at least 0.2% on higher turnover than the previous session; accumulation day: " +
				"ASPI rose at least 0.2% on higher turnover. Counted over the last 25 sessions. Heuristic."}
		for i := len(aspi) - 25; i < len(aspi); i++ {
			t0, ok0 := turnoverOn(aspi[i-1].Date)
			t1, ok1 := turnoverOn(aspi[i].Date)
			if !ok0 || !ok1 || aspi[i-1].Value <= 0 {
				continue
			}
			chg := (aspi[i].Value/aspi[i-1].Value - 1) * 100
			if t1 > t0 && chg <= -0.2 {
				p.DistributionDays++
			} else if t1 > t0 && chg >= 0.2 {
				p.AccumulationDays++
			}
		}
		v.Pressure = p
	}
	return v
}

func (s *MarketStore) liquidityView(bars map[string][]intel.Bar, sessions []string) LiquidityView {
	lv := LiquidityView{History: []intel.Concentration{}, ImpactBySector: []SectorImpact{}, Basis: []string{
		"Concentration: share of the session's equity turnover in the 5 and 10 most-traded stocks, and the Herfindahl-Hirschman index of turnover shares (10,000 = one stock).",
		"Idle: ordinary lines with stored candles in the last year but no trade in the last 5 sessions.",
		"Price impact: median absolute daily move per LKR 1 million traded over each stock's last 20 traded sessions (Amihud-style illiquidity; higher = thinner).",
	}}
	stocks := s.Stocks()
	sectorOf := map[string]string{}
	live := map[string]float64{}
	zero := 0
	for _, q := range stocks {
		if !isOrdinaryLine(q.Symbol) {
			continue
		}
		lv.Listed++
		if q.SectorSource == cse.SectorSourceCSE {
			sectorOf[q.Symbol] = q.Sector
		}
		if q.Turnover > 0 {
			live[q.Symbol] = q.Turnover
		} else {
			zero++
		}
	}
	ov := s.Overview()
	tradeDate := ""
	if ov.TradeDateMs > 0 {
		tradeDate = cse.ColomboDate(ov.TradeDateMs)
	}
	if len(live) > 0 {
		c := intel.TurnoverConcentration(tradeDate, live)
		lv.Today, lv.TodaySource = &c, "live trade summary"
		lv.ZeroTurnoverToday = &zero
	}
	// Concentration history from stored candles.
	byDate := map[string]map[string]float64{}
	keep := map[string]bool{}
	start := len(sessions) - 60
	if start < 0 {
		start = 0
	}
	for _, d := range sessions[start:] {
		keep[d] = true
		byDate[d] = map[string]float64{}
	}
	for sym, list := range bars {
		for i := len(list) - 1; i >= 0 && start < len(sessions) && list[i].Date >= sessions[start]; i-- {
			if keep[list[i].Date] {
				byDate[list[i].Date][sym] = list[i].Turnover
			}
		}
	}
	for _, d := range sessions[start:] {
		lv.History = append(lv.History, intel.TurnoverConcentration(d, byDate[d]))
	}
	if lv.Today == nil && len(lv.History) > 0 {
		c := lv.History[len(lv.History)-1]
		lv.Today, lv.TodaySource = &c, "stored daily candles"
	}
	// Idle stocks and price impact.
	if len(sessions) > 5 {
		cut := sessions[len(sessions)-5]
		idle := 0
		var all []float64
		bySector := map[string][]float64{}
		for sym, list := range bars {
			if !isOrdinaryLine(sym) || len(list) == 0 {
				continue
			}
			if list[len(list)-1].Date < cut {
				idle++
			}
			if x := intel.PriceImpactPerMn(list, 20); x != nil {
				all = append(all, *x)
				if sec := sectorOf[sym]; sec != "" {
					bySector[sec] = append(bySector[sec], *x)
				}
			}
		}
		lv.Idle5Sessions = &idle
		lv.MedianImpactPerMn = intel.MedianOf(all)
		for sec, vals := range bySector {
			lv.ImpactBySector = append(lv.ImpactBySector, SectorImpact{Sector: sec, Median: intel.MedianOf(vals), Stocks: len(vals)})
		}
		sort.Slice(lv.ImpactBySector, func(i, j int) bool {
			return *lv.ImpactBySector[i].Median > *lv.ImpactBySector[j].Median
		})
	}
	return lv
}

func isOrdinaryLine(sym string) bool {
	for i := 0; i < len(sym); i++ {
		if sym[i] == '.' {
			return i+1 < len(sym) && (sym[i+1] == 'N' || sym[i+1] == 'X')
		}
	}
	return false
}

// ------------------------------------------------------------ MA5 sentiment

// MarketSentiment returns the heuristic sentiment gauge.
func (s *MarketStore) MarketSentiment() intel.SentimentGauge {
	s.ensureInternals()
	st := s.mi()
	st.mu.RLock()
	aspi := st.indexCloses["ASPI"]
	breadth := st.breadth
	turn := st.turnover
	stats := append([]db.StoredMarketStats(nil), st.stats...)
	st.mu.RUnlock()

	statTurn := map[string]float64{}
	var foreign []intel.ForeignFlowDay
	for _, r := range stats {
		if r.EquityTurnover != nil {
			statTurn[r.TradeDate] = *r.EquityTurnover
		}
		if r.ForeignPurchases != nil && r.ForeignSales != nil {
			foreign = append(foreign, intel.ForeignFlowDay{Date: r.TradeDate, Purchases: *r.ForeignPurchases, Sales: *r.ForeignSales})
		}
	}
	var turnover []intel.SeriesPoint
	for _, p := range aspi {
		if t, ok := statTurn[p.Date]; ok {
			turnover = append(turnover, intel.SeriesPoint{Date: p.Date, Value: t})
		} else if t, ok := turn[p.Date]; ok {
			turnover = append(turnover, intel.SeriesPoint{Date: p.Date, Value: t})
		}
	}
	return intel.ComputeSentiment(intel.SentimentInputs{ASPI: aspi, Breadth: breadth, Turnover: turnover, Foreign: foreign}, 120)
}

// ------------------------------------------------------------ MA10 sectors

// SectorFundamentalsView is the /market/sector-fundamentals payload.
type SectorFundamentalsView struct {
	Sectors []intel.SectorFundamentals `json:"sectors"`
	Basis   string                     `json:"basis"`
	Total   struct {
		MarketCap float64 `json:"marketCap"`
		Turnover  float64 `json:"turnover"`
	} `json:"total"`
	Unclassified int `json:"unclassifiedLines"` // ordinary lines without an official sector
}

// SectorFundamentals aggregates valuation, size, turnover and returns per
// official CSE industry group, reusing the screener rows and its sector medians.
func (s *MarketStore) SectorFundamentals(ctx context.Context) SectorFundamentalsView {
	s.ensureInternals()
	rows, _ := s.ScreenerRows(ctx)
	medians := screener.SectorMedians(rows)

	st := s.mi()
	st.mu.RLock()
	closes, names := st.indexCloses, st.indexNames
	st.mu.RUnlock()
	indices := map[string]intel.SectorIndex{}
	for code, name := range names {
		if code == "ASPI" || code == "SL20" {
			continue
		}
		g, _, ok := cse.CanonicalIndustryGroup(name)
		if !ok {
			continue
		}
		indices[g] = intel.SectorIndex{Code: code, Name: name, Closes: closes[code]}
	}
	for _, sq := range s.Sectors() {
		g, _, ok := cse.CanonicalIndustryGroup(sq.Name)
		if !ok {
			continue
		}
		ix := indices[g]
		if ix.Code == "" {
			ix.Code, ix.Name = cse.IndexCode(sq.SectorID, sq.Symbol), sq.Name
		}
		if sq.Turnover > 0 {
			t := sq.Turnover
			ix.Turnover = &t
		}
		indices[g] = ix
	}
	v := SectorFundamentalsView{Sectors: intel.AggregateSectors(rows, medians, indices), Basis: intel.SectorFundamentalsBasis}
	for _, f := range v.Sectors {
		v.Total.MarketCap += f.MarketCap
		v.Total.Turnover += f.Turnover
	}
	for i := range rows {
		if isOrdinaryLine(rows[i].Symbol) && !rows[i].OfficialSector {
			v.Unclassified++
		}
	}
	return v
}
