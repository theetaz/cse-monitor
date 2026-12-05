package api

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Public per-company summary pages (A8): server-rendered, read-only HTML at
// /c/{symbol} with meta tags, a sitemap and robots.txt. They show only
// market data already served by the public read API, never user data, and
// are built from stored data only (no upstream request per page view).
//
// PUBLIC_PAGES=off (or false, 0, no) turns them off for a private deployment:
// the pages answer 404 and robots.txt disallows everything.
// PUBLIC_BASE_URL sets the absolute origin used in canonical links and the
// sitemap (default FRONTEND_URL, else the request's host).

const publicPageTTL = 10 * time.Minute

func publicPagesEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PUBLIC_PAGES"))) {
	case "off", "false", "0", "no", "disabled":
		return false
	}
	return true
}

type publicCacheEntry struct {
	body    []byte
	expires time.Time
}

var publicCache = struct {
	sync.Mutex
	m map[string]publicCacheEntry
}{m: map[string]publicCacheEntry{}}

func publicCacheGet(key string) ([]byte, bool) {
	publicCache.Lock()
	defer publicCache.Unlock()
	e, ok := publicCache.m[key]
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.body, true
}

func publicCachePut(key string, body []byte) {
	publicCache.Lock()
	defer publicCache.Unlock()
	if len(publicCache.m) > 2000 {
		publicCache.m = map[string]publicCacheEntry{}
	}
	publicCache.m[key] = publicCacheEntry{body: body, expires: time.Now().Add(publicPageTTL)}
}

func (s *Server) registerPublicPages() {
	s.mux.HandleFunc("GET /c/{symbol}", s.handlePublicCompany)
	s.mux.HandleFunc("GET /c/{$}", s.handlePublicIndex)
	s.mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)
	s.mux.HandleFunc("GET /robots.txt", s.handleRobots)
}

// publicSiteURL is the public site origin (PUBLIC_BASE_URL, then FRONTEND_URL, else the request host).
func publicSiteURL(r *http.Request) string {
	for _, k := range []string{"PUBLIC_BASE_URL", "FRONTEND_URL"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return strings.TrimRight(v, "/")
		}
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return scheme + "://" + host
}

// publicCompany is everything one public page shows.
type publicCompany struct {
	Base, Canonical, Symbol, Name, Sector, ShareClass string
	Description                                       string
	Price, Change, Pct                                float64
	HasPrice                                          bool
	AsOf                                              string
	MarketCap, Turnover                               float64
	Volume                                            int64
	High52, Low52                                     float64
	Has52                                             bool
	Metrics                                           []publicMetric
	Chart                                             template.HTML
	ChartFrom, ChartTo                                string
	Filings                                           []publicFiling
	Dividends                                         []publicDividend
	JSONLD                                            template.JS
	Generated                                         string
}

type publicMetric struct{ Label, Value, Basis string }

type publicFiling struct{ Title, Date, URL string }

type publicDividend struct{ XD, Kind, DPS, Payment string }

func fmtNum(v float64, dp int) string {
	neg := v < 0
	s := strconv.FormatFloat(math.Abs(v), 'f', dp, 64)
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if frac != "" {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

func fmtLKRCompact(v float64) string {
	switch {
	case v >= 1e12:
		return "LKR " + fmtNum(v/1e12, 2) + " tn"
	case v >= 1e9:
		return "LKR " + fmtNum(v/1e9, 2) + " bn"
	case v >= 1e6:
		return "LKR " + fmtNum(v/1e6, 2) + " mn"
	}
	return "LKR " + fmtNum(v, 0)
}

// svgPriceChart draws a closing-price line as an inline SVG, or "" with
// fewer than two points.
func svgPriceChart(closes []float64, w, h int) template.HTML {
	if len(closes) < 2 {
		return ""
	}
	lo, hi := closes[0], closes[0]
	for _, c := range closes {
		lo, hi = math.Min(lo, c), math.Max(hi, c)
	}
	span := hi - lo
	if span == 0 {
		span = 1
	}
	pad := 6.0
	var path strings.Builder
	for i, c := range closes {
		x := pad + float64(i)/float64(len(closes)-1)*(float64(w)-2*pad)
		y := pad + (hi-c)/span*(float64(h)-2*pad)
		if i == 0 {
			fmt.Fprintf(&path, "M%.1f %.1f", x, y)
		} else {
			fmt.Fprintf(&path, " L%.1f %.1f", x, y)
		}
	}
	stroke := "#16a34a"
	if closes[len(closes)-1] < closes[0] {
		stroke = "#dc2626"
	}
	svg := fmt.Sprintf(`<svg viewBox="0 0 %d %d" width="100%%" height="%d" preserveAspectRatio="none" role="img" aria-label="Closing price, one year: low %s, high %s" xmlns="http://www.w3.org/2000/svg">`+
		`<path d="%s" fill="none" stroke="%s" stroke-width="1.6" stroke-linejoin="round" vector-effect="non-scaling-stroke"/></svg>`,
		w, h, h, fmtNum(lo, 2), fmtNum(hi, 2), path.String(), stroke)
	return template.HTML(svg) //nolint:gosec // built from numbers only
}

func (s *Server) buildPublicCompany(ctx context.Context, r *http.Request, q cse.StockQuote) publicCompany {
	base := publicSiteURL(r)
	p := publicCompany{Base: base, Symbol: q.Symbol, Name: q.Name, Sector: q.Sector,
		Canonical: base + "/c/" + q.Symbol, Generated: time.Now().UTC().Format("2006-01-02 15:04 UTC")}
	ref := s.store.RefData()
	shareClassCode := ""
	if sec, ok := ref.Security(q.Symbol); ok {
		if sec.CompanyName != "" {
			p.Name = sec.CompanyName
		}
		if sec.Sector != "" {
			p.Sector = sec.Sector
		}
		p.ShareClass, shareClassCode = sec.ShareClassLabel, sec.ShareClass
	}
	price := q.Price
	if price <= 0 {
		price = q.PrevClose
	}
	if price > 0 {
		p.HasPrice, p.Price, p.Change, p.Pct = true, price, q.Change, q.Pct
	}
	if q.LastTradedTime > 0 {
		p.AsOf = time.UnixMilli(q.LastTradedTime).In(colomboLoc()).Format("2006-01-02 15:04") + " Colombo"
	}
	p.MarketCap, p.Turnover, p.Volume = q.MarketCap, q.Turnover, q.Volume

	if repo := s.store.Repo(); repo != nil {
		if candles, err := repo.GetCandles(ctx, q.Symbol, 260); err == nil && len(candles) > 1 {
			closes := make([]float64, 0, len(candles))
			p.High52, p.Low52 = candles[0].High, candles[0].Low
			for _, c := range candles {
				closes = append(closes, c.Price)
				if c.High > 0 {
					p.High52 = math.Max(p.High52, c.High)
				}
				if c.Low > 0 && (p.Low52 == 0 || c.Low < p.Low52) {
					p.Low52 = c.Low
				}
			}
			p.Has52 = p.High52 > 0 && p.Low52 > 0
			p.Chart = svgPriceChart(closes, 640, 160)
			p.ChartFrom, p.ChartTo = candles[0].Date, candles[len(candles)-1].Date
		}
		if docs, err := repo.ListFilingDocuments(ctx, q.Symbol); err == nil {
			sort.Slice(docs, func(i, j int) bool { return docs[i].UploadedDate > docs[j].UploadedDate })
			for _, d := range docs {
				if len(p.Filings) == 5 {
					break
				}
				p.Filings = append(p.Filings, publicFiling{Title: d.Title, Date: d.UploadedDate, URL: d.PDFURL})
			}
		}
	}
	var hist []cse.DividendEvent
	if ref != nil {
		hist, _ = ref.DividendHistory(ctx, q.Symbol)
	}
	{
		sort.Slice(hist, func(i, j int) bool { return hist[i].XDDate > hist[j].XDDate })
		voting := !strings.Contains(q.Symbol, ".X")
		for _, d := range hist {
			if len(p.Dividends) == 5 {
				break
			}
			dps := d.VotingDPS
			if !voting {
				dps = d.NonVotingDPS
			}
			v := "n/a"
			if dps != nil {
				v = "LKR " + fmtNum(*dps, 2)
			}
			p.Dividends = append(p.Dividends, publicDividend{XD: d.XDDate, Kind: d.Kind, DPS: v, Payment: d.PaymentDate})
		}
	}

	if val := s.store.Valuation(q.Symbol).ForQuote(q.Symbol, shareClassCode, price); val != nil && p.HasPrice {
		if pe, basis := val.PE(price); pe != nil {
			p.Metrics = append(p.Metrics, publicMetric{"P/E (TTM)", fmtNum(*pe, 2), basis})
		}
		if pb, basis := val.PB(price); pb != nil {
			p.Metrics = append(p.Metrics, publicMetric{"P/B", fmtNum(*pb, 2), basis})
		}
		if val.EPSTTM != nil {
			p.Metrics = append(p.Metrics, publicMetric{"EPS (TTM)", "LKR " + fmtNum(*val.EPSTTM, 2), val.EPSBasis})
		}
		if val.NAVPS != nil {
			p.Metrics = append(p.Metrics, publicMetric{"NAV per share", "LKR " + fmtNum(*val.NAVPS, 2), val.NAVBasis})
		}
		if val.ROE != nil {
			p.Metrics = append(p.Metrics, publicMetric{"ROE", fmtNum(*val.ROE, 1) + "%", val.ROEBasis})
		}
	}
	if m, ok := ref.DividendMetrics(q.Symbol); ok && m.DPSTTM > 0 && p.HasPrice {
		p.Metrics = append(p.Metrics, publicMetric{"Dividend yield (TTM)", fmtNum(m.DPSTTM/price*100, 2) + "%", cse.DividendYieldBasis})
	}

	desc := p.Name + " (" + p.Symbol + ")"
	if p.Sector != "" {
		desc += ", " + p.Sector
	}
	if p.HasPrice {
		desc += fmt.Sprintf(": last price LKR %s (%+.2f%%)", fmtNum(p.Price, 2), p.Pct)
	}
	p.Description = desc + ". Price chart, key ratios, latest filings and dividends on the Colombo Stock Exchange."
	ld := map[string]any{
		"@context": "https://schema.org", "@type": "Corporation", "name": p.Name,
		"tickerSymbol": "CSE:" + p.Symbol, "url": p.Canonical,
	}
	if raw, err := json.Marshal(ld); err == nil {
		p.JSONLD = template.JS(raw) //nolint:gosec // marshalled JSON
	}
	return p
}

func colomboLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("IST", 5*3600+1800)
}

func (s *Server) handlePublicCompany(w http.ResponseWriter, r *http.Request) {
	if !publicPagesEnabled() {
		http.NotFound(w, r)
		return
	}
	raw := strings.ToUpper(strings.TrimSpace(r.PathValue("symbol")))
	q, ok := s.store.FindStock(raw)
	if !ok && !strings.Contains(raw, ".") {
		q, ok = s.store.FindStock(raw + ".N0000")
	}
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = publicTmpl.ExecuteTemplate(w, "notfound", map[string]string{"Symbol": raw})
		return
	}
	if q.Symbol != raw {
		http.Redirect(w, r, "/c/"+q.Symbol, http.StatusMovedPermanently)
		return
	}
	key := "c:" + publicSiteURL(r) + ":" + q.Symbol
	body, hit := publicCacheGet(key)
	if !hit {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		var buf bytes.Buffer
		if err := publicTmpl.ExecuteTemplate(&buf, "company", s.buildPublicCompany(ctx, r, q)); err != nil {
			http.Error(w, "render failed", http.StatusInternalServerError)
			return
		}
		body = buf.Bytes()
		publicCachePut(key, body)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

type publicIndexGroup struct {
	Sector string
	Stocks []cse.StockQuote
}

func (s *Server) handlePublicIndex(w http.ResponseWriter, r *http.Request) {
	if !publicPagesEnabled() {
		http.NotFound(w, r)
		return
	}
	ref := s.store.RefData()
	bySector := map[string][]cse.StockQuote{}
	for _, q := range s.store.Stocks() {
		sector := q.Sector
		if sec, ok := ref.Security(q.Symbol); ok && sec.Sector != "" {
			sector = sec.Sector
		}
		if sector == "" {
			sector = "Other"
		}
		bySector[sector] = append(bySector[sector], q)
	}
	groups := make([]publicIndexGroup, 0, len(bySector))
	for sec, list := range bySector {
		sort.Slice(list, func(i, j int) bool { return list[i].Symbol < list[j].Symbol })
		groups = append(groups, publicIndexGroup{Sector: sec, Stocks: list})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Sector < groups[j].Sector })
	base := publicSiteURL(r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	_ = publicTmpl.ExecuteTemplate(w, "index", map[string]any{"Base": base, "Canonical": base + "/c/", "Groups": groups})
}

type sitemapURL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
}

type sitemapSet struct {
	XMLName xml.Name     `xml:"urlset"`
	NS      string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	if !publicPagesEnabled() {
		http.NotFound(w, r)
		return
	}
	base := publicSiteURL(r)
	today := time.Now().In(colomboLoc()).Format("2006-01-02")
	set := sitemapSet{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	set.URLs = append(set.URLs, sitemapURL{Loc: base + "/c/", LastMod: today, ChangeFreq: "daily"})
	stocks := s.store.Stocks()
	sort.Slice(stocks, func(i, j int) bool { return stocks[i].Symbol < stocks[j].Symbol })
	for _, q := range stocks {
		set.URLs = append(set.URLs, sitemapURL{Loc: base + "/c/" + q.Symbol, LastMod: today, ChangeFreq: "daily"})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", " ")
	_ = enc.Encode(set)
}

func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if !publicPagesEnabled() {
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
		return
	}
	fmt.Fprintf(w, "User-agent: *\nAllow: /c/\nDisallow: /api/\nDisallow: /?\n\nSitemap: %s/sitemap.xml\n", publicSiteURL(r))
}

var publicTmpl = template.Must(template.New("public").Funcs(template.FuncMap{
	"num":  fmtNum,
	"lkr":  fmtLKRCompact,
	"sign": func(v float64) template.HTML { return template.HTML(fmt.Sprintf("%+.2f", v)) }, //nolint:gosec // number only
	"tone": func(v float64) string {
		if v > 0 {
			return "up"
		} else if v < 0 {
			return "down"
		}
		return ""
	},
	"intnum": func(v int64) string { return fmtNum(float64(v), 0) },
}).Parse(publicTemplates))

const publicHead = `{{define "head"}}<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light">
<style>
:root{--bg:#0b0f14;--fg:#e6edf3;--mut:#8b97a6;--line:#1f2a36;--card:#111821;--acc:#38bdf8}
@media (prefers-color-scheme:light){:root{--bg:#f7f9fb;--fg:#0f172a;--mut:#5b6777;--line:#dde3ea;--card:#fff;--acc:#0369a1}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:960px;margin:0 auto;padding:20px 16px 40px}a{color:var(--acc)}
h1{font-size:22px;margin:0}h2{font-size:13px;text-transform:uppercase;letter-spacing:.06em;color:var(--mut);margin:0 0 8px}
.sub{color:var(--mut);font-size:13px}.px{font:600 28px/1.1 ui-monospace,SFMono-Regular,Menlo,monospace}.up{color:#16a34a}.down{color:#dc2626}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:8px;margin:14px 0}
.card{background:var(--card);border:1px solid var(--line);border-radius:8px;padding:12px}
.k{color:var(--mut);font-size:11px;text-transform:uppercase;letter-spacing:.05em}.v{font:600 15px ui-monospace,Menlo,monospace}
.two{display:grid;grid-template-columns:1fr 1fr;gap:8px;align-items:stretch}@media(max-width:700px){.two{grid-template-columns:1fr}}
table{width:100%;border-collapse:collapse;font-size:13px}td,th{text-align:left;padding:5px 4px;border-bottom:1px solid var(--line)}th{color:var(--mut);font-weight:500}
.mono{font-family:ui-monospace,Menlo,monospace}.foot{margin-top:24px;color:var(--mut);font-size:12px}
.btn{display:inline-block;margin-top:10px;padding:6px 12px;border:1px solid var(--line);border-radius:6px;text-decoration:none}
ul.cols{columns:3 220px;padding-left:18px}
</style>{{end}}`

const publicTemplates = publicHead + `
{{define "company"}}<!doctype html><html lang="en"><head>{{template "head"}}
<title>{{.Name}} ({{.Symbol}}) share price and summary | CSE Monitor</title>
<meta name="description" content="{{.Description}}">
<link rel="canonical" href="{{.Canonical}}">
<meta property="og:type" content="website"><meta property="og:title" content="{{.Name}} ({{.Symbol}})">
<meta property="og:description" content="{{.Description}}"><meta property="og:url" content="{{.Canonical}}">
<meta name="twitter:card" content="summary"><meta name="twitter:title" content="{{.Name}} ({{.Symbol}})">
<meta name="twitter:description" content="{{.Description}}">
<script type="application/ld+json">{{.JSONLD}}</script>
</head><body><main>
<div class="sub"><a href="/c/">All companies</a> · Colombo Stock Exchange</div>
<h1>{{.Name}}</h1>
<div class="sub mono">{{.Symbol}}{{if .Sector}} · {{.Sector}}{{end}}{{if .ShareClass}} · {{.ShareClass}}{{end}}</div>
{{if .HasPrice}}<div style="margin-top:10px"><span class="px">LKR {{num .Price 2}}</span>
<span class="mono {{tone .Change}}"> {{sign .Change}} ({{sign .Pct}}%)</span></div>
<div class="sub">{{if .AsOf}}Last trade {{.AsOf}}{{else}}Last close{{end}}. Delayed; not a live quote.</div>
{{else}}<div class="sub" style="margin-top:10px">Price n/a: no trade in the latest snapshot.</div>{{end}}
<div class="grid">
<div class="card"><div class="k">Market cap</div><div class="v">{{if gt .MarketCap 0.0}}{{lkr .MarketCap}}{{else}}n/a{{end}}</div></div>
<div class="card"><div class="k">Volume (session)</div><div class="v">{{intnum .Volume}}</div></div>
<div class="card"><div class="k">Turnover (session)</div><div class="v">{{if gt .Turnover 0.0}}{{lkr .Turnover}}{{else}}n/a{{end}}</div></div>
<div class="card"><div class="k">52-week range</div><div class="v">{{if .Has52}}{{num .Low52 2}} – {{num .High52 2}}{{else}}n/a{{end}}</div></div>
</div>
<div class="card"><h2>Price, one year</h2>{{if .Chart}}{{.Chart}}<div class="sub mono">{{.ChartFrom}} to {{.ChartTo}}, daily closes{{if .Has52}} · range {{num .Low52 2}} – {{num .High52 2}}{{end}}</div>{{else}}<div class="sub">No stored price history.</div>{{end}}</div>
<div class="two" style="margin-top:8px">
<div class="card"><h2>Key metrics</h2>{{if .Metrics}}<table>{{range .Metrics}}<tr><td>{{.Label}}</td><td class="mono" title="{{.Basis}}">{{.Value}}</td></tr>{{end}}</table>
<div class="sub" style="margin-top:6px">From parsed company filings; hover a value for its basis.</div>{{else}}<div class="sub">n/a: no parsed filings yet.</div>{{end}}</div>
<div class="card"><h2>Dividends</h2>{{if .Dividends}}<table><tr><th>XD date</th><th>Type</th><th>Per share</th></tr>{{range .Dividends}}<tr><td class="mono">{{if .XD}}{{.XD}}{{else}}n/a{{end}}</td><td>{{.Kind}}</td><td class="mono">{{.DPS}}</td></tr>{{end}}</table>
<div class="sub" style="margin-top:6px">Latest five, per share of this line, from CSE announcements.</div>{{else}}<div class="sub">No dividends on record.</div>{{end}}</div>
</div>
<div class="card" style="margin-top:8px"><h2>Latest filings</h2>{{if .Filings}}<table>{{range .Filings}}<tr><td class="mono" style="white-space:nowrap">{{.Date}}</td><td><a href="{{.URL}}" rel="nofollow noopener" target="_blank">{{.Title}}</a></td></tr>{{end}}</table>{{else}}<div class="sub">No filings stored.</div>{{end}}</div>
<a class="btn" href="/?stock={{.Symbol}}">Open in the terminal</a>
<p class="foot">Data from Colombo Stock Exchange public disclosures and company filings, processed by CSE Monitor. Figures may be delayed or incomplete and are not investment advice. Generated {{.Generated}}.</p>
</main></body></html>{{end}}
{{define "index"}}<!doctype html><html lang="en"><head>{{template "head"}}
<title>Colombo Stock Exchange listed companies | CSE Monitor</title>
<meta name="description" content="Summary pages for every company listed on the Colombo Stock Exchange: price, chart, key metrics, filings and dividends.">
<link rel="canonical" href="{{.Canonical}}">
</head><body><main><h1>Listed companies</h1><div class="sub">Colombo Stock Exchange, by industry group</div>
{{range .Groups}}<h2 style="margin-top:18px">{{.Sector}}</h2><ul class="cols">{{range .Stocks}}<li><a href="/c/{{.Symbol}}">{{.Name}}</a> <span class="sub mono">{{.Symbol}}</span></li>{{end}}</ul>{{else}}<p class="sub">No market snapshot loaded yet.</p>{{end}}
<p class="foot">Not investment advice.</p></main></body></html>{{end}}
{{define "notfound"}}<!doctype html><html lang="en"><head>{{template "head"}}<title>Not found | CSE Monitor</title><meta name="robots" content="noindex"></head>
<body><main><h1>Unknown symbol</h1><p class="sub mono">{{.Symbol}}</p><p><a href="/c/">All companies</a></p></main></body></html>{{end}}`
