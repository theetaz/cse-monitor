package intel

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Client fetches World Bank Sri Lanka macro data and Sri Lankan geopolitical/policy news feeds.
type Client struct {
	httpClient *http.Client
}

// NewClient creates an intelligence data client.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

type wbSpec struct {
	id        string
	name      string
	unit      string
	scale     float64
	plainNote string
}

var sriLankaIndicators = []wbSpec{
	{
		id:        "NY.GDP.MKTP.KD.ZG",
		name:      "Real GDP Growth",
		unit:      "%",
		scale:     1,
		plainNote: "Measures how fast Sri Lanka's overall economy is expanding. Stronger GDP growth supports corporate revenue across Banks, Retail, and Capital Goods.",
	},
	{
		id:        "FP.CPI.TOTL.ZG",
		name:      "Consumer Inflation (CPI)",
		unit:      "%",
		scale:     1,
		plainNote: "Tracks the annual rise in cost of living. Lower, stable inflation gives CBSL room to keep interest rates supportive for equities.",
	},
	{
		id:        "FI.RES.TOTL.CD",
		name:      "Total Foreign Reserves",
		unit:      "USD B",
		scale:     1e9,
		plainNote: "Buffers the Sri Lankan Rupee (LKR) and covers imports/debt service. Rising reserves reduce currency shock risk for import-dependent CSE companies.",
	},
	{
		id:        "BX.TRF.PWKR.CD.DT",
		name:      "Worker Remittances",
		unit:      "USD B",
		scale:     1e9,
		plainNote: "Inflows sent home by Sri Lankans abroad — a primary source of USD liquidity supporting domestic consumption and banking deposits.",
	},
	{
		id:        "NE.EXP.GNFS.ZS",
		name:      "Exports of Goods & Services",
		unit:      "% of GDP",
		scale:     1,
		plainNote: "Captures export strength (apparel, tea, IT services, tourism, port logistics). Higher export share strengthens USD-earning CSE stocks.",
	},
	{
		id:        "SL.UEM.TOTL.ZS",
		name:      "Unemployment Rate",
		unit:      "%",
		scale:     1,
		plainNote: "Share of the labor force seeking work. Lower unemployment supports household spending and loan repayment quality at banks.",
	},
}

// FetchSriLankaEconomics pulls multi-year Sri Lanka macro series concurrently from World Bank Open Data.
func (c *Client) FetchSriLankaEconomics(ctx context.Context, usdToLKR float64, fxDate string) *EconomicsPayload {
	results := make([]MacroIndicator, len(sriLankaIndicators))
	var wg sync.WaitGroup
	for i, spec := range sriLankaIndicators {
		wg.Add(1)
		go func(idx int, sp wbSpec) {
			defer wg.Done()
			ind, err := c.fetchWorldBankIndicator(ctx, sp)
			if err == nil {
				results[idx] = ind
			} else {
				results[idx] = MacroIndicator{
					ID:        sp.id,
					Name:      sp.name,
					Unit:      sp.unit,
					Source:    "World Bank (LKA)",
					PlainNote: sp.plainNote,
				}
			}
		}(i, spec)
	}
	wg.Wait()

	return &EconomicsPayload{
		Country:    "Sri Lanka (LKA)",
		CapturedAt: time.Now().UTC(),
		USDToLKR:   usdToLKR,
		FXDate:     fxDate,
		Indicators: results,
	}
}

func (c *Client) fetchWorldBankIndicator(ctx context.Context, sp wbSpec) (MacroIndicator, error) {
	endpoint := fmt.Sprintf("https://api.worldbank.org/v2/country/LKA/indicator/%s?format=json&per_page=15", sp.id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return MacroIndicator{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return MacroIndicator{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return MacroIndicator{}, fmt.Errorf("worldbank %s http %d", sp.id, resp.StatusCode)
	}

	var envelope []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil || len(envelope) < 2 {
		return MacroIndicator{}, fmt.Errorf("worldbank %s bad payload", sp.id)
	}

	var rows []struct {
		Date  string   `json:"date"`
		Value *float64 `json:"value"`
	}
	if err := json.Unmarshal(envelope[1], &rows); err != nil {
		return MacroIndicator{}, err
	}

	var series []MacroPoint
	for _, r := range rows {
		if r.Value == nil || r.Date == "" {
			continue
		}
		v := math.Round((*r.Value/sp.scale)*100) / 100
		series = append(series, MacroPoint{Year: r.Date, Value: v})
	}
	// World Bank returns newest-first; sort ascending chronologically.
	sort.Slice(series, func(i, j int) bool { return series[i].Year < series[j].Year })
	if len(series) > 10 {
		series = series[len(series)-10:]
	}

	ind := MacroIndicator{
		ID:        sp.id,
		Name:      sp.name,
		Unit:      sp.unit,
		Source:    "World Bank (LKA)",
		PlainNote: sp.plainNote,
		Series:    series,
	}
	if len(series) >= 1 {
		last := series[len(series)-1]
		ind.LatestValue = last.Value
		ind.LatestYear = last.Year
	}
	if len(series) >= 2 {
		prev := series[len(series)-2]
		ind.PrevValue = prev.Value
		ind.Delta = math.Round((ind.LatestValue-prev.Value)*100) / 100
	}
	return ind, nil
}

// FetchGeopoliticalEvents pulls live Sri Lanka political, IMF, trade, energy, and macro-policy news
// from EconomyNext WP REST API and Google News Sri Lanka RSS, classifying theme and tone.
func (c *Client) FetchGeopoliticalEvents(ctx context.Context) []GeoEvent {
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		events []GeoEvent
		seen   = make(map[string]struct{})
	)

	addEvent := func(title, link, source, dateISO string) {
		title = strings.TrimSpace(html.UnescapeString(title))
		if title == "" {
			return
		}
		key := strings.ToLower(title)
		mu.Lock()
		defer mu.Unlock()
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		theme, sectors := classifyThemeAndSectors(title)
		tone, score := scoreTone(title)
		events = append(events, GeoEvent{
			Title:     title,
			Link:      link,
			Source:    source,
			DateISO:   dateISO,
			Theme:     theme,
			Tone:      tone,
			ToneScore: score,
			Sectors:   sectors,
		})
	}

	queries := []string{
		"https://news.google.com/rss/search?q=%22Sri+Lanka%22+(IMF+OR+parliament+OR+budget+OR+policy+OR+inflation+OR+tariff)+when:30d&hl=en-US&gl=LK&ceid=LK:en",
		"https://news.google.com/rss/search?q=%22Sri+Lanka%22+(port+OR+oil+OR+tourism+OR+protest+OR+rupee+OR+debt)+when:30d&hl=en-US&gl=LK&ceid=LK:en",
	}

	for _, q := range queries {
		wg.Add(1)
		go func(feedURL string) {
			defer wg.Done()
			items, err := c.fetchGoogleRSS(ctx, feedURL, 10)
			if err != nil {
				return
			}
			for _, it := range items {
				addEvent(it.title, it.link, it.source, it.dateISO)
			}
		}(q)
	}

	// Also fetch EconomyNext recent policy/economy articles via WP REST API.
	wg.Add(1)
	go func() {
		defer wg.Done()
		u := "https://economynext.com/wp-json/wp/v2/posts?search=" + url.QueryEscape("IMF central bank policy") + "&per_page=8&_fields=date,title,link"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return
		}
		var posts []struct {
			Date  string `json:"date"`
			Link  string `json:"link"`
			Title struct {
				Rendered string `json:"rendered"`
			} `json:"title"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&posts); err != nil {
			return
		}
		for _, p := range posts {
			iso := ""
			if len(p.Date) >= 10 {
				iso = p.Date[:10]
			}
			addEvent(p.Title.Rendered, p.Link, "EconomyNext", iso)
		}
	}()

	wg.Wait()

	sort.Slice(events, func(i, j int) bool { return events[i].DateISO > events[j].DateISO })
	if len(events) > 18 {
		events = events[:18]
	}
	return events
}

type simpleRSSItem struct {
	title   string
	link    string
	source  string
	dateISO string
}

func (c *Client) fetchGoogleRSS(ctx context.Context, feedURL string, limit int) ([]simpleRSSItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rss http %d", resp.StatusCode)
	}
	var doc struct {
		Channel struct {
			Items []struct {
				Title   string `xml:"title"`
				Link    string `xml:"link"`
				PubDate string `xml:"pubDate"`
				Source  string `xml:"source"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	out := make([]simpleRSSItem, 0, min(limit, len(doc.Channel.Items)))
	for i, it := range doc.Channel.Items {
		if i >= limit {
			break
		}
		src := strings.TrimSpace(it.Source)
		if src == "" {
			src = "News"
		}
		iso := ""
		if t, err := time.Parse(time.RFC1123, strings.TrimSpace(it.PubDate)); err == nil {
			iso = t.Format("2006-01-02")
		} else if t, err := time.Parse(time.RFC1123Z, strings.TrimSpace(it.PubDate)); err == nil {
			iso = t.Format("2006-01-02")
		}
		out = append(out, simpleRSSItem{
			title:   it.Title,
			link:    it.Link,
			source:  src,
			dateISO: iso,
		})
	}
	return out, nil
}

func classifyThemeAndSectors(title string) (string, []string) {
	lower := strings.ToLower(title)
	switch {
	case containsAny(lower, "imf", "debt", "bond", "sovereign", "tranche", "treasury", "fiscal", "budget", "tax"):
		return "IMF & Sovereign", []string{"Banks", "Diversified Financials", "Capital Goods"}
	case containsAny(lower, "oil", "fuel", "power", "energy", "port", "shipping", "maritime", "red sea", "hormuz", "tanker"):
		return "Energy & Maritime", []string{"Energy", "Transportation", "Capital Goods"}
	case containsAny(lower, "rupee", "lkr", "fx", "dollar", "tariff", "export", "import", "trade", "remittance"):
		return "FX & Trade", []string{"Consumer Durables & Apparel", "Food, Beverage & Tobacco", "Materials"}
	case containsAny(lower, "flood", "cyclone", "drought", "monsoon", "disaster", "tea", "harvest", "agriculture"):
		return "Climate & Supply", []string{"Food, Beverage & Tobacco", "Insurance", "Materials"}
	case containsAny(lower, "touris", "hotel", "arrival", "airline", "casino", "resort"):
		return "Tourism & Services", []string{"Consumer Services", "Capital Goods", "Transportation"}
	default:
		return "Political & Policy", []string{"Banks", "Capital Goods", "Diversified Financials"}
	}
}

func scoreTone(title string) (string, float64) {
	lower := strings.ToLower(title)
	negWords := []string{
		"crisis", "protest", "strike", "drop", "falls", "slump", "warn", "risk",
		"deficit", "instability", "conflict", "delay", "flood", "shock", "pressure",
		"downgrade", "cut", "shortage", "hike", "tax", "tension", "drag",
	}
	posWords := []string{
		"growth", "surge", "jump", "reforms", "approve", "boost", "record", "rally",
		"upgrade", "recovery", "surplus", "expand", "invest", "deal", "tranche",
		"target", "strong", "gain", "rise", "inflow",
	}
	score := 0.0
	for _, w := range negWords {
		if strings.Contains(lower, w) {
			score -= 0.25
		}
	}
	for _, w := range posWords {
		if strings.Contains(lower, w) {
			score += 0.25
		}
	}
	score = math.Max(-1, math.Min(1, math.Round(score*100)/100))
	if score <= -0.2 {
		return "Risk-Off", score
	}
	if score >= 0.2 {
		return "Constructive", score
	}
	return "Neutral", score
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
