package worldmkt

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// BoardItem is one series on the world board with its latest value, the
// change against the previous observation and a short history.
type BoardItem struct {
	Spec
	Value     *float64           `json:"value"`
	Prev      *float64           `json:"prev,omitempty"`
	Change    *float64           `json:"change,omitempty"`
	ChangePct *float64           `json:"changePct,omitempty"`
	AsOf      string             `json:"asOf,omitempty"`
	PrevAsOf  string             `json:"prevAsOf,omitempty"`
	Stale     bool               `json:"stale,omitempty"`
	Reason    string             `json:"reason,omitempty"`
	Extra     map[string]float64 `json:"extra,omitempty"`
	Spark     []macro.Point      `json:"spark,omitempty"` // oldest first
}

// BoardGroup is one section of the board.
type BoardGroup struct {
	ID    string      `json:"id"`
	Title string      `json:"title"`
	Items []BoardItem `json:"items"`
}

// Board is the world markets and FX board (MA11).
type Board struct {
	GeneratedAt time.Time    `json:"generatedAt"`
	Groups      []BoardGroup `json:"groups"`
	Gaps        []Gap        `json:"gaps"`
	Note        string       `json:"note"`
}

// staleAfter is how old a value may be before it is flagged.
func staleAfter(freq string) time.Duration {
	switch freq {
	case FreqDaily:
		return 10 * 24 * time.Hour
	case FreqWeekly:
		return 21 * 24 * time.Hour
	case FreqMonthly:
		return 80 * 24 * time.Hour
	}
	return 500 * 24 * time.Hour
}

// buildItem fills an item from observations, newest first.
func buildItem(sp Spec, list []db.MacroObservation, sparkLen int, now time.Time) BoardItem {
	it := BoardItem{Spec: sp}
	if len(list) == 0 {
		it.Reason = "not synced yet"
		return it
	}
	v := list[0].Value
	it.Value, it.AsOf = &v, list[0].ObsDate
	if list[0].SourceURL != "" && sp.SourceURL == "" {
		it.SourceURL = list[0].SourceURL
	}
	if len(list) > 1 {
		p := list[1].Value
		it.Prev, it.PrevAsOf = &p, list[1].ObsDate
		ch := round4(v - p)
		it.Change = &ch
		if p != 0 {
			pct := math.Round((v-p)/p*1e4) / 1e2
			it.ChangePct = &pct
		}
	}
	if t, err := time.Parse("2006-01-02", it.AsOf); err == nil && now.Sub(t) > staleAfter(sp.Frequency) {
		it.Stale = true
	}
	n := len(list)
	if sparkLen > 0 && n > sparkLen {
		n = sparkLen
	}
	it.Spark = make([]macro.Point, 0, n)
	for i := n - 1; i >= 0; i-- {
		it.Spark = append(it.Spark, macro.Point{Date: list[i].ObsDate, Value: list[i].Value})
	}
	return it
}

// Board builds the world markets and FX board from stored series.
func (s *Service) Board(ctx context.Context) (Board, error) {
	b := Board{GeneratedAt: s.now().UTC(), Gaps: BoardGaps,
		Note: "End-of-day and monthly reference values from official or openly licensed sources, refreshed on a schedule. Not live quotes."}
	if err := s.ready(); err != nil {
		return b, err
	}
	now := s.now()
	wm, err := s.repo.MacroSeriesByPrefix(ctx, "wm.", 90)
	if err != nil {
		return b, err
	}
	wb, err := s.repo.MacroSeriesByPrefix(ctx, "wb.", 36)
	if err != nil {
		return b, err
	}
	brent, _ := s.repo.MacroSeries(ctx, SeriesFREDBrent, 90)
	usdInd, _ := s.repo.MacroSeries(ctx, SeriesCBSLUSDLKR, 90)

	fx := BoardGroup{ID: GroupFX, Title: "Rupee FX (LKR per unit)"}
	for _, sp := range FXSpecs() {
		it := buildItem(sp, wm[sp.ID], 60, now)
		if !sp.Derived {
			extra := map[string]float64{}
			if l := wm[sp.ID+".buy"]; len(l) > 0 && l[0].ObsDate == it.AsOf {
				extra["buy"] = l[0].Value
			}
			if l := wm[sp.ID+".sell"]; len(l) > 0 && l[0].ObsDate == it.AsOf {
				extra["sell"] = l[0].Value
			}
			if len(extra) > 0 {
				it.Extra = extra
			}
		}
		fx.Items = append(fx.Items, it)
	}
	if len(usdInd) > 0 {
		fx.Items = append(fx.Items, buildItem(Spec{ID: SeriesCBSLUSDLKR, Label: "USD/LKR indicative spot", Group: GroupFX, Unit: "lkr",
			Frequency: FreqDaily, Source: "Central Bank of Sri Lanka (indicative USD/LKR spot rate)",
			SourceURL: "https://www.cbsl.gov.lk/en/rates-and-indicators/exchange-rates/daily-indicative-usd-spot-exchange-rates",
			AsOfBasis: "trade date"}, usdInd, 60, now))
	}
	idx := BoardGroup{ID: GroupIndices, Title: "World indices"}
	reg := BoardGroup{ID: GroupRegional, Title: "Regional markets"}
	for _, sp := range FREDSpecs {
		it := buildItem(sp, wm[sp.ID], 60, now)
		if sp.Group == GroupRegional {
			reg.Items = append(reg.Items, it)
		} else {
			idx.Items = append(idx.Items, it)
		}
	}
	com := BoardGroup{ID: GroupCommodities, Title: "Commodities"}
	// Daily Brent comes from the macro-external job; the Pink Sheet monthly
	// average stands in until that series exists.
	if len(brent) > 0 {
		com.Items = append(com.Items, buildItem(Spec{ID: SeriesFREDBrent, Label: "Brent crude (spot)", Group: GroupCommodities, Unit: "usd_bbl",
			Frequency: FreqDaily, Source: macro.SourceFRED, SourceURL: macro.FREDBrentPage, AsOfBasis: "trade date"}, brent, 60, now))
	}
	for _, sp := range PinkSpecs {
		if sp.Group != GroupCommodities || (sp.ID == "wb.brent_usd_bbl" && len(brent) > 0) {
			continue
		}
		com.Items = append(com.Items, buildItem(sp, wb[sp.ID], 24, now))
	}
	b.Groups = []BoardGroup{fx, idx, reg, com}
	return b, nil
}

// FoodPrice is one local retail price with its recent history.
type FoodPrice struct {
	SeriesID  string        `json:"seriesId"`
	Commodity string        `json:"commodity"`
	Category  string        `json:"category"`
	Unit      string        `json:"unit"`
	Price     float64       `json:"price"`
	AsOf      string        `json:"asOf"`
	MoMPct    *float64      `json:"momPct,omitempty"`
	YoYPct    *float64      `json:"yoyPct,omitempty"`
	History   []macro.Point `json:"history"` // oldest first
}

// FoodTourism is the food prices and tourism view (MA12).
type FoodTourism struct {
	GeneratedAt time.Time `json:"generatedAt"`
	Tourism     struct {
		Series    []macro.Point `json:"series"` // monthly arrivals, oldest first
		Latest    *macro.Point  `json:"latest"`
		MoMPct    *float64      `json:"momPct,omitempty"`
		YoYPct    *float64      `json:"yoyPct,omitempty"`
		YTD       *float64      `json:"ytd,omitempty"`
		YTDMonths int           `json:"ytdMonths,omitempty"`
		Source    string        `json:"source"`
		SourceURL string        `json:"sourceUrl"`
		Reason    string        `json:"reason,omitempty"`
	} `json:"tourism"`
	FoodInflation struct {
		Food      []macro.Point `json:"food"`
		NonFood   []macro.Point `json:"nonFood"`
		Source    string        `json:"source"`
		SourceURL string        `json:"sourceUrl"`
		Reason    string        `json:"reason,omitempty"`
	} `json:"foodInflation"`
	Retail struct {
		Market    string      `json:"market"`
		AsOf      string      `json:"asOf,omitempty"`
		Stale     bool        `json:"stale"`
		Items     []FoodPrice `json:"items"`
		Source    string      `json:"source"`
		SourceURL string      `json:"sourceUrl"`
		Reason    string      `json:"reason,omitempty"`
	} `json:"retail"`
	Global []BoardItem `json:"global"`
	Gaps   []Gap       `json:"gaps"`
}

// FoodTourism builds the food prices and tourism view.
func (s *Service) FoodTourism(ctx context.Context) (FoodTourism, error) {
	var v FoodTourism
	v.GeneratedAt = s.now().UTC()
	v.Gaps = FoodGaps
	v.Tourism.Source, v.Tourism.SourceURL = SourceWEI, SourceWEIURL
	v.FoodInflation.Source, v.FoodInflation.SourceURL = SourceWEI, SourceWEIURL
	v.Retail.Market, v.Retail.Source, v.Retail.SourceURL = WFPMarket, SourceWFP, SourceWFPURL
	v.Retail.Items = []FoodPrice{}
	if err := s.ready(); err != nil {
		return v, err
	}
	now := s.now()

	tour, err := s.repo.MacroSeries(ctx, SeriesTourists, 48)
	if err != nil {
		return v, err
	}
	v.Tourism.Series = ascending(tour)
	if n := len(v.Tourism.Series); n > 0 {
		last := v.Tourism.Series[n-1]
		v.Tourism.Latest = &last
		if len(tour) > 0 && tour[0].SourceURL != "" {
			v.Tourism.SourceURL = tour[0].SourceURL
		}
		byDate := map[string]float64{}
		for _, p := range v.Tourism.Series {
			byDate[p.Date] = p.Value
		}
		lt, _ := time.Parse("2006-01-02", last.Date)
		if prev, ok := byDate[monthEnd(lt.Year(), lt.Month()-1)]; ok && prev > 0 {
			v.Tourism.MoMPct = pctPtr(last.Value, prev)
		}
		if ya, ok := byDate[monthEnd(lt.Year()-1, lt.Month())]; ok && ya > 0 {
			v.Tourism.YoYPct = pctPtr(last.Value, ya)
		}
		// Year to date only when every month of the year is present.
		sum, months := 0.0, 0
		for m := time.January; m <= lt.Month(); m++ {
			if val, ok := byDate[monthEnd(lt.Year(), m)]; ok {
				sum += val
				months++
			}
		}
		if months == int(lt.Month()) {
			v.Tourism.YTD, v.Tourism.YTDMonths = &sum, months
		}
	} else {
		v.Tourism.Reason = "not synced yet: run the wei-highlights job"
	}

	food, _ := s.repo.MacroSeries(ctx, SeriesCCPIFoodYoY, 36)
	nonFood, _ := s.repo.MacroSeries(ctx, SeriesCCPINonFoodYoY, 36)
	v.FoodInflation.Food, v.FoodInflation.NonFood = ascending(food), ascending(nonFood)
	if len(food) == 0 {
		v.FoodInflation.Reason = "not synced yet: run the wei-highlights job"
	}

	retail, err := s.repo.MacroSeriesByPrefix(ctx, WFPSeriesPrefix, 30)
	if err != nil {
		return v, err
	}
	for id, list := range retail {
		if len(list) == 0 {
			continue
		}
		name, cat, _ := strings.Cut(list[0].Label, " | ")
		fp := FoodPrice{SeriesID: id, Commodity: name, Category: cat, Unit: list[0].Unit, Price: list[0].Value, AsOf: list[0].ObsDate, History: ascending(list)}
		lt, _ := time.Parse("2006-01-02", fp.AsOf)
		for _, o := range list[1:] {
			ot, _ := time.Parse("2006-01-02", o.ObsDate)
			if fp.MoMPct == nil && ot.Year()*12+int(ot.Month()) == lt.Year()*12+int(lt.Month())-1 {
				fp.MoMPct = pctPtr(fp.Price, o.Value)
			}
			if fp.YoYPct == nil && ot.Year() == lt.Year()-1 && ot.Month() == lt.Month() {
				fp.YoYPct = pctPtr(fp.Price, o.Value)
			}
		}
		if fp.AsOf > v.Retail.AsOf {
			v.Retail.AsOf = fp.AsOf
		}
		v.Retail.Items = append(v.Retail.Items, fp)
	}
	sort.Slice(v.Retail.Items, func(i, j int) bool {
		a, b := v.Retail.Items[i], v.Retail.Items[j]
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.Commodity < b.Commodity
	})
	if len(v.Retail.Items) == 0 {
		v.Retail.Reason = "not synced yet: run the food-prices job"
	} else if t, err := time.Parse("2006-01-02", v.Retail.AsOf); err == nil && now.Sub(t) > 75*24*time.Hour {
		v.Retail.Stale = true
		v.Retail.Reason = "WFP has not published newer Colombo prices; values are as of " + v.Retail.AsOf
	}

	wb, err := s.repo.MacroSeriesByPrefix(ctx, "wb.", 36)
	if err != nil {
		return v, err
	}
	for _, sp := range PinkSpecs {
		if sp.Group == GroupFoodGlobal {
			v.Global = append(v.Global, buildItem(sp, wb[sp.ID], 36, now))
		}
	}
	return v, nil
}

func ascending(list []db.MacroObservation) []macro.Point {
	out := make([]macro.Point, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		out = append(out, macro.Point{Date: list[i].ObsDate, Value: list[i].Value})
	}
	return out
}

func pctPtr(cur, base float64) *float64 {
	if base == 0 {
		return nil
	}
	p := math.Round((cur-base)/base*1e4) / 1e2
	return &p
}

// TradeEntry is one partner or HS chapter in the trade view.
type TradeEntry struct {
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	ISO3     string    `json:"iso3,omitempty"`
	ValueUSD float64   `json:"valueUsd"`
	SharePct float64   `json:"sharePct"`
	PrevUSD  *float64  `json:"prevUsd,omitempty"`
	YoYPct   *float64  `json:"yoyPct,omitempty"`
	Exposure *Exposure `json:"exposure,omitempty"`
}

// TradeSide is exports or imports of one year.
type TradeSide struct {
	TotalUSD  *float64     `json:"totalUsd"`
	PrevTotal *float64     `json:"prevTotalUsd,omitempty"`
	YoYPct    *float64     `json:"yoyPct,omitempty"`
	Partners  []TradeEntry `json:"partners"`
	Products  []TradeEntry `json:"products"`
}

// TradeView is Sri Lanka's trade partners and products (MA18).
type TradeView struct {
	Year         int       `json:"year"`
	PrevYear     int       `json:"prevYear,omitempty"`
	Exports      TradeSide `json:"exports"`
	Imports      TradeSide `json:"imports"`
	Source       string    `json:"source"`
	SourceURL    string    `json:"sourceUrl"`
	FetchedAt    string    `json:"fetchedAt,omitempty"`
	ExposureNote string    `json:"exposureNote"`
	Reason       string    `json:"reason,omitempty"`
}

// Trade builds the trade view for the newest stored year; universe is used
// for the labelled company exposure links on products.
func (s *Service) Trade(ctx context.Context, universe []ListedCompany, top int) (TradeView, error) {
	v := TradeView{Source: SourceComtrade, SourceURL: SourceComtradeUR, ExposureNote: ExposureNote,
		Exports: TradeSide{Partners: []TradeEntry{}, Products: []TradeEntry{}},
		Imports: TradeSide{Partners: []TradeEntry{}, Products: []TradeEntry{}}}
	if err := s.ready(); err != nil {
		return v, err
	}
	if top <= 0 {
		top = 15
	}
	years, err := s.repo.TradeYears(ctx)
	if err != nil {
		return v, err
	}
	if len(years) == 0 {
		v.Reason = "not synced yet: run the trade-partners job"
		return v, nil
	}
	v.Year = years[0]
	cur, err := s.repo.ListTradeFlows(ctx, v.Year)
	if err != nil {
		return v, err
	}
	var prev []db.TradeFlow
	if len(years) > 1 && years[1] == v.Year-1 {
		v.PrevYear = years[1]
		prev, _ = s.repo.ListTradeFlows(ctx, v.PrevYear)
	}
	prevVal := map[string]float64{}
	for _, t := range prev {
		prevVal[t.Flow+"|"+t.Kind+"|"+t.Code] = t.ValueUSD
	}
	var fetched time.Time
	for _, t := range cur {
		if t.FetchedAt.After(fetched) {
			fetched = t.FetchedAt
		}
	}
	if !fetched.IsZero() {
		v.FetchedAt = fetched.UTC().Format(time.RFC3339)
	}
	v.Exports = buildSide(cur, prevVal, FlowExport, universe, top)
	v.Imports = buildSide(cur, prevVal, FlowImport, universe, top)
	return v, nil
}

func buildSide(rows []db.TradeFlow, prev map[string]float64, flow string, universe []ListedCompany, top int) TradeSide {
	side := TradeSide{Partners: []TradeEntry{}, Products: []TradeEntry{}}
	var productSum float64
	for _, t := range rows {
		if t.Flow == flow && t.Kind == KindPartner && t.Code == "0" {
			v := t.ValueUSD
			side.TotalUSD = &v
			if p, ok := prev[flow+"|"+KindPartner+"|0"]; ok {
				side.PrevTotal = &p
				side.YoYPct = pctPtr(v, p)
			}
		}
		if t.Flow == flow && t.Kind == KindProduct {
			productSum += t.ValueUSD
		}
	}
	total := productSum
	if side.TotalUSD != nil {
		total = *side.TotalUSD
	}
	for _, t := range rows {
		if t.Flow != flow || t.Code == "0" {
			continue
		}
		if t.Kind == KindPartner {
			if _, _, country := PartnerName(atoiSafe(t.Code)); !country {
				continue // areas "nes", free zones and groups are not partners
			}
		}
		e := TradeEntry{Code: t.Code, Name: t.Name, ISO3: t.ISO3, ValueUSD: t.ValueUSD}
		if total > 0 {
			e.SharePct = math.Round(t.ValueUSD/total*1e4) / 1e2
		}
		if p, ok := prev[t.Flow+"|"+t.Kind+"|"+t.Code]; ok {
			e.PrevUSD = &p
			e.YoYPct = pctPtr(t.ValueUSD, p)
		}
		switch t.Kind {
		case KindPartner:
			if len(side.Partners) < top {
				side.Partners = append(side.Partners, e)
			}
		case KindProduct:
			if len(side.Products) < top {
				e.Exposure = ExposureFor(t.Code, universe, 4)
				side.Products = append(side.Products, e)
			}
		}
	}
	return side
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}
