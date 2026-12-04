package store

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// ProfileKPIs holds the 6 headline valuation & profitability ratios shown on a ticker profile.
type ProfileKPIs struct {
	EPS  *float64 `json:"eps,omitempty"`
	PE   *float64 `json:"pe,omitempty"`
	NAV  *float64 `json:"nav,omitempty"`
	PB   *float64 `json:"pb,omitempty"`
	ROE  *float64 `json:"roe,omitempty"`
	DY   *float64 `json:"dy,omitempty"`
	Note string   `json:"note"`
}

// ProfileDocument combines a CSE filing entry with parsed YoY financial badges if available.
type ProfileDocument struct {
	ID             int64    `json:"id"`
	DocType        string   `json:"docType"` // "quarterly" | "annual" | "other"
	Title          string   `json:"title"`
	FilingDate     string   `json:"filingDate"`
	UploadedDate   string   `json:"uploadedDate"`
	PDFURL         string   `json:"pdfUrl"`
	Parsed         bool     `json:"parsed"`
	RevenueLKR     *float64 `json:"revenueLkr,omitempty"`
	GrossProfitLKR *float64 `json:"grossProfitLkr,omitempty"`
	PBTLKR         *float64 `json:"pbtLkr,omitempty"`
	NetProfitLKR   *float64 `json:"netProfitLkr,omitempty"`
	GPMarginPct    *float64 `json:"gpMarginPct,omitempty"`
	NPMarginPct    *float64 `json:"npMarginPct,omitempty"`
	EPS            *float64 `json:"eps,omitempty"`
	NAV            *float64 `json:"nav,omitempty"`
	ROEPct         *float64 `json:"roePct,omitempty"`
	RevYoYPct      *float64 `json:"revYoyPct,omitempty"`
	PBTYoYPct      *float64 `json:"pbtYoyPct,omitempty"`
	NPYoYPct       *float64 `json:"npYoyPct,omitempty"`
	EPSYoYPct      *float64 `json:"epsYoyPct,omitempty"`
}

// StockSignal represents a single technical, fundamental, or liquidity signal card.
type StockSignal struct {
	Category string `json:"category"` // "TECHNICAL" | "VALUATION" | "LIQUIDITY" | "CATALYST"
	Name     string `json:"name"`
	Value    string `json:"value"`
	Status   string `json:"status"` // "BULLISH" | "NEUTRAL" | "BEARISH"
	Detail   string `json:"detail"`
}

// EnrichedAnnouncement wraps a CSE announcement with a semantic pill tag and 1-3 bar impact rating.
type EnrichedAnnouncement struct {
	cse.Announcement
	Tag        string `json:"tag"`
	Tone       string `json:"tone"`       // "emerald" | "amber" | "sky" | "rose" | "slate"
	Importance int    `json:"importance"` // 1..3
}

// PeerComparison compares the active stock against its GICS sector peers and medians.
type PeerComparison struct {
	Sector          string           `json:"sector"`
	PeerCount       int              `json:"peerCount"`
	SectorMedianPE  *float64         `json:"sectorMedianPe,omitempty"`
	SectorMedianPB  *float64         `json:"sectorMedianPb,omitempty"`
	SectorMedianDY  *float64         `json:"sectorMedianDy,omitempty"`
	SectorMedian1Y  *float64         `json:"sectorMedian1Y,omitempty"`
	Peers           []cse.StockQuote `json:"peers"`
}

// ExecutiveBrief holds the structured multi-section AI / deterministic research brief.
type ExecutiveBrief struct {
	Headline      string   `json:"headline"`
	Overview      string   `json:"overview"`
	Financials    string   `json:"financials"`
	Valuation     string   `json:"valuation"`
	Catalysts     []string `json:"catalysts"`
	Risks         []string `json:"risks"`
	UsedLLM       bool     `json:"usedLlm"`
	GeneratedAt   string   `json:"generatedAt"`
}

// StockProfilePayload powers the 3-pane deep Stock Profile Workstation.
type StockProfilePayload struct {
	Symbol        string                 `json:"symbol"`
	Quote         cse.StockQuote         `json:"quote"`
	Company       *cse.CompanyDetail     `json:"company,omitempty"`
	Technicals    *cse.TechnicalSummary  `json:"technicals,omitempty"`
	KPIs          ProfileKPIs            `json:"kpis"`
	SmartScore    int                    `json:"smartScore"`
	SmartLabel    string                 `json:"smartLabel"`
	TurnoverSurge *float64               `json:"turnoverSurge,omitempty"`
	Brief         ExecutiveBrief         `json:"brief"`
	Documents     []ProfileDocument      `json:"documents"`
	Financials    []db.QuarterlyFinancial `json:"financials"`
	Signals       []StockSignal          `json:"signals"`
	Shareholders  []db.ShareholderRecord `json:"shareholders"`
	Peers         PeerComparison         `json:"peers"`
	Announcements []EnrichedAnnouncement `json:"announcements"`
	News          []ScoredNewsItem       `json:"news"`
	Events        []cse.CorrelatedEvent  `json:"events"`
	Chart         []cse.ChartPoint       `json:"chart"`
	// ChartMeta and Benchmark are passed through from the explorer payload.
	ChartMeta      *cse.ChartMeta   `json:"chartMeta,omitempty"`
	Benchmark      []cse.ChartPoint `json:"benchmark,omitempty"`
	BenchmarkLabel string           `json:"benchmarkLabel,omitempty"`
}

// ScoredNewsItem adds deterministic sentiment scoring to a Sri Lanka press item.
type ScoredNewsItem struct {
	cse.NewsItem
	Sentiment      string   `json:"sentiment"`      // "POSITIVE" | "NEUTRAL" | "NEGATIVE"
	SentimentScore float64  `json:"sentimentScore"` // -1.0 .. +1.0
	MatchedSymbols []string `json:"matchedSymbols,omitempty"`
}

// TurnoverSurgeItem ranks stocks experiencing abnormal daily turnover relative to their 20D average.
type TurnoverSurgeItem struct {
	Symbol        string  `json:"symbol"`
	ShortSymbol   string  `json:"shortSymbol"`
	Name          string  `json:"name"`
	Sector        string  `json:"sector,omitempty"`
	Price         float64 `json:"price"`
	Pct           float64 `json:"pct"`
	Turnover      float64 `json:"turnover"`
	AvgTurnover20 float64 `json:"avgTurnover20"`
	SurgeRatio    float64 `json:"surgeRatio"`
}

// SmartRankedStock ranks equities by a composite momentum + value + liquidity score.
type SmartRankedStock struct {
	cse.StockQuote
	SmartScore    int      `json:"smartScore"`
	SmartLabel    string   `json:"smartLabel"`
	TurnoverSurge *float64 `json:"turnoverSurge,omitempty"`
	Factors       []string `json:"factors"`
}

// MarketInsightsPayload bundles Crossings History, Turnover Surge, Media Sentiment, and Smart Sort.
type MarketInsightsPayload struct {
	UpdatedAt     string              `json:"updatedAt"`
	Crossings     []db.CrossingRecord `json:"crossings"`
	TurnoverSurge []TurnoverSurgeItem `json:"turnoverSurge"`
	SmartLeaders  []SmartRankedStock  `json:"smartLeaders"`
	MediaFeed     []ScoredNewsItem    `json:"mediaFeed"`
	SentimentDist struct {
		Positive int `json:"positive"`
		Neutral  int `json:"neutral"`
		Negative int `json:"negative"`
	} `json:"sentimentDist"`
}

// StockBySymbol returns the latest enriched StockQuote for a symbol.
func (s *MarketStore) StockBySymbol(symbol string) (cse.StockQuote, bool) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	for _, st := range s.Stocks() {
		if strings.EqualFold(st.Symbol, sym) || strings.EqualFold(st.ShortSymbol, sym) {
			return st, true
		}
	}
	return cse.StockQuote{}, false
}

// StockProfile builds a comprehensive 3-pane ticker profile combining live CSE quotes,
// parsed quarterly PDFs, Top 20 shareholders, GICS peers, signals, and categorized disclosures.
func (s *MarketStore) StockProfile(ctx context.Context, symbol, period string) (*StockProfilePayload, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		sym = "JKH.N0000"
	}
	if period == "" {
		period = "1Y"
	}

	exp, err := s.StockExplorer(ctx, sym, period)
	if err != nil {
		return nil, err
	}

	quote, ok := s.StockBySymbol(sym)
	if !ok && exp.Detail != nil {
		quote = cse.StockQuote{
			Symbol:      sym,
			ShortSymbol: strings.Split(sym, ".")[0],
			Name:        exp.Detail.Name,
			Price:       exp.Detail.Price,
			Change:      exp.Detail.Change,
			Pct:         exp.Detail.Pct,
			MarketCap:   exp.Detail.MarketCap,
			Turnover:    exp.Detail.TodayTurnover,
			Volume:      exp.Detail.TodayVolume,
		}
	}

	// Load already-parsed quarterly financials and shareholders from PostgreSQL.
	var parsedFins []db.QuarterlyFinancial
	var shareholders []db.ShareholderRecord
	if s.repo != nil {
		parsedFins, _ = s.repo.ListQuarterlyFinancials(ctx, sym)
		shareholders, _ = s.repo.ListShareholders(ctx, sym)
	}

	// If no parsed quarterly financials or shareholders exist yet, parse the latest 1 interim PDF inline
	// (bounded to 12s) so the profile immediately shows real extracted metrics & Top 20 shareholders.
	if len(parsedFins) == 0 && len(exp.Financials) > 0 {
		for i := 0; i < len(exp.Financials) && i < 2; i++ {
			f := exp.Financials[i]
			if !strings.HasPrefix(f.PDFURL, "https://cdn.cse.lk/") {
				continue
			}
			pCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			res, pErr := pdf.DeepParseCSEPDF(pCtx, sym, f.Title, f.DateISO, f.UploadedDate, f.PDFURL)
			cancel()
			if pErr == nil && res != nil {
				parsedFins = append(parsedFins, res.Financial)
				if s.repo != nil {
					_ = s.repo.UpsertQuarterlyFinancial(ctx, res.Financial)
				}
				if len(res.Shareholders) > 0 && len(shareholders) == 0 {
					shareholders = res.Shareholders
					if s.repo != nil {
						_ = s.repo.ReplaceShareholders(ctx, sym, res.Shareholders)
					}
				}
				// Also update headline fundamentals cache if EPS/NAV extracted.
				if res.Financial.EPS != nil || res.Financial.NAV != nil {
					s.RecordFundamental(ctx, db.FundamentalRecord{
						Symbol:       sym,
						PeriodLabel:  res.Financial.Title,
						RevenueLKR:   res.Financial.RevenueLKR,
						NetProfitLKR: res.Financial.NetProfitLKR,
						EPSTTM:       res.Financial.EPS,
						NAVPerShare:  res.Financial.NAV,
						ROEPct:       res.Financial.ROEPct,
						Summary:      res.Financial.SummaryText,
						SourcePDFURL: res.Financial.PDFURL,
						UpdatedAt:    time.Now().UTC(),
					})
				}
				break
			}
		}
	}

	// Map parsed financials by PDF URL for fast merge with live CSE document list.
	parsedByURL := make(map[string]db.QuarterlyFinancial, len(parsedFins))
	for _, pf := range parsedFins {
		parsedByURL[pf.PDFURL] = pf
	}

	var docs []ProfileDocument
	for _, f := range exp.Financials {
		doc := ProfileDocument{
			ID:           f.ID,
			DocType:      pdf.ClassifyDocType(f.Title),
			Title:        f.Title,
			FilingDate:   f.DateISO,
			UploadedDate: f.UploadedDate,
			PDFURL:       f.PDFURL,
		}
		if pf, ok := parsedByURL[f.PDFURL]; ok {
			doc.Parsed = true
			doc.RevenueLKR = pf.RevenueLKR
			doc.GrossProfitLKR = pf.GrossProfitLKR
			doc.PBTLKR = pf.PBTLKR
			doc.NetProfitLKR = pf.NetProfitLKR
			doc.GPMarginPct = pf.GPMarginPct
			doc.NPMarginPct = pf.NPMarginPct
			doc.EPS = pf.EPS
			doc.NAV = pf.NAV
			doc.ROEPct = pf.ROEPct
			doc.RevYoYPct = pf.RevYoYPct
			doc.PBTYoYPct = pf.PBTYoYPct
			doc.NPYoYPct = pf.NPYoYPct
			doc.EPSYoYPct = pf.EPSYoYPct
		}
		docs = append(docs, doc)
	}

	// Refresh quote after possible new fundamentals parse.
	if fresh, ok := s.StockBySymbol(sym); ok {
		quote = fresh
	}

	kpis := computeProfileKPIs(quote, parsedFins)
	surge := s.computeTurnoverSurgeForSymbol(ctx, sym, quote.Turnover)
	enrichedAnnc := enrichAnnouncements(exp.Announcements)
	scoredNews := scoreNewsItems(exp.News, []cse.StockQuote{quote})
	peers := s.computePeers(quote)
	signals, smartScore, smartLabel := buildStockSignals(quote, exp.Detail, exp.Technicals, kpis, surge, enrichedAnnc)
	brief := buildExecutiveBrief(quote, exp.Detail, exp.Technicals, kpis, parsedFins, enrichedAnnc, peers)

	if parsedFins == nil {
		parsedFins = []db.QuarterlyFinancial{}
	}
	if shareholders == nil {
		shareholders = []db.ShareholderRecord{}
	}
	if docs == nil {
		docs = []ProfileDocument{}
	}
	if signals == nil {
		signals = []StockSignal{}
	}
	if peers.Peers == nil {
		peers.Peers = []cse.StockQuote{}
	}
	events := exp.Events
	if events == nil {
		events = []cse.CorrelatedEvent{}
	}
	chart := exp.Chart
	if chart == nil {
		chart = []cse.ChartPoint{}
	}
	if enrichedAnnc == nil {
		enrichedAnnc = []EnrichedAnnouncement{}
	}
	if scoredNews == nil {
		scoredNews = []ScoredNewsItem{}
	}

	return &StockProfilePayload{
		Symbol:        sym,
		Quote:         quote,
		Company:       exp.Detail,
		Technicals:    exp.Technicals,
		KPIs:          kpis,
		SmartScore:    smartScore,
		SmartLabel:    smartLabel,
		TurnoverSurge: surge,
		Brief:         brief,
		Documents:     docs,
		Financials:    parsedFins,
		Signals:       signals,
		Shareholders:  shareholders,
		Peers:         peers,
		Announcements: enrichedAnnc,
		News:          scoredNews,
		Events:        events,
		Chart:         chart,

		ChartMeta:      exp.ChartMeta,
		Benchmark:      exp.Benchmark,
		BenchmarkLabel: exp.BenchmarkLabel,
	}, nil
}

// ParseCompanyFilings parses up to maxDocs historical CSE quarterly/annual PDFs for a symbol
// and persists extracted financials + Top 20 shareholders to PostgreSQL.
func (s *MarketStore) ParseCompanyFilings(ctx context.Context, symbol string, maxDocs int) (int, int, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if maxDocs <= 0 || maxDocs > 8 {
		maxDocs = 4
	}
	fins, err := s.cseClient.CompanyFinancials(ctx, sym)
	if err != nil {
		return 0, 0, err
	}
	parsedCount := 0
	shCount := 0
	for i := 0; i < len(fins) && parsedCount < maxDocs; i++ {
		f := fins[i]
		if !strings.HasPrefix(f.PDFURL, "https://cdn.cse.lk/") {
			continue
		}
		pCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
		res, pErr := pdf.DeepParseCSEPDF(pCtx, sym, f.Title, f.DateISO, f.UploadedDate, f.PDFURL)
		cancel()
		if pErr != nil || res == nil {
			continue
		}
		parsedCount++
		if s.repo != nil {
			_ = s.repo.UpsertQuarterlyFinancial(ctx, res.Financial)
		}
		if len(res.Shareholders) > 0 && shCount == 0 {
			shCount = len(res.Shareholders)
			if s.repo != nil {
				_ = s.repo.ReplaceShareholders(ctx, sym, res.Shareholders)
			}
		}
		if parsedCount == 1 && (res.Financial.EPS != nil || res.Financial.NAV != nil) {
			s.RecordFundamental(ctx, db.FundamentalRecord{
				Symbol:       sym,
				PeriodLabel:  res.Financial.Title,
				RevenueLKR:   res.Financial.RevenueLKR,
				NetProfitLKR: res.Financial.NetProfitLKR,
				EPSTTM:       res.Financial.EPS,
				NAVPerShare:  res.Financial.NAV,
				ROEPct:       res.Financial.ROEPct,
				Summary:      res.Financial.SummaryText,
				SourcePDFURL: res.Financial.PDFURL,
				UpdatedAt:    time.Now().UTC(),
			})
		}
	}
	return parsedCount, shCount, nil
}

// GenerateStockSummary produces an LLM-enhanced (or rich deterministic) executive brief for a ticker.
func (s *MarketStore) GenerateStockSummary(ctx context.Context, symbol string, cfg llm.Config) (*ExecutiveBrief, error) {
	prof, err := s.StockProfile(ctx, symbol, "1Y")
	if err != nil {
		return nil, err
	}
	resolved := llm.ResolveConfig(cfg)
	if !resolved.Enabled() {
		return &prof.Brief, nil
	}

	var contextLines []string
	contextLines = append(contextLines, fmt.Sprintf("Ticker: %s (%s) | Sector: %s | Price: LKR %.2f (%+.2f%%) | Market Cap: LKR %.2fB",
		prof.Symbol, prof.Quote.Name, prof.Quote.Sector, prof.Quote.Price, prof.Quote.Pct, prof.Quote.MarketCap/1e9))
	if prof.KPIs.EPS != nil {
		contextLines = append(contextLines, fmt.Sprintf("EPS: %.2f", *prof.KPIs.EPS))
	}
	if prof.KPIs.PE != nil {
		contextLines = append(contextLines, fmt.Sprintf("P/E: %.2f", *prof.KPIs.PE))
	}
	if prof.KPIs.NAV != nil {
		contextLines = append(contextLines, fmt.Sprintf("NAV: %.2f", *prof.KPIs.NAV))
	}
	if prof.KPIs.PB != nil {
		contextLines = append(contextLines, fmt.Sprintf("P/B: %.2f", *prof.KPIs.PB))
	}
	if prof.KPIs.ROE != nil {
		contextLines = append(contextLines, fmt.Sprintf("ROE: %.2f%%", *prof.KPIs.ROE))
	}
	if prof.KPIs.DY != nil {
		contextLines = append(contextLines, fmt.Sprintf("Dividend Yield: %.2f%%", *prof.KPIs.DY))
	}
	for i, f := range prof.Financials {
		if i >= 4 {
			break
		}
		contextLines = append(contextLines, fmt.Sprintf("Filing %s (%s): EPS=%v, NAV=%v, RevYoY=%v%%, NPYoY=%v%%",
			f.Title, f.FilingDate, fmtOpt(f.EPS), fmtOpt(f.NAV), fmtOpt(f.RevYoYPct), fmtOpt(f.NPYoYPct)))
	}
	for i, a := range prof.Announcements {
		if i >= 6 {
			break
		}
		contextLines = append(contextLines, fmt.Sprintf("Disclosure [%s] %s: %s", a.Date, a.Tag, a.Category))
	}

	reply, err := llm.Complete(ctx, resolved, []llm.Message{
		{
			Role:    "system",
			Content: "You are a senior Colombo Stock Exchange (CSE) equity research analyst. Write a concise, institutional-grade executive overview of this Sri Lankan listed company using ONLY the verified numbers and disclosures supplied. Include business positioning, financial trajectory, valuation posture, and key risks. Keep it under 280 words. End with an informational-only disclaimer.",
		},
		{
			Role:    "user",
			Content: strings.Join(contextLines, "\n"),
		},
	})
	if err != nil || strings.TrimSpace(reply) == "" {
		return &prof.Brief, nil
	}

	out := prof.Brief
	out.Overview = reply
	out.UsedLLM = true
	out.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	return &out, nil
}

// MarketInsights computes Crossings History, Turnover Surge, Smart Sort leaders, and Media Sentiment.
func (s *MarketStore) MarketInsights(ctx context.Context) *MarketInsightsPayload {
	out := &MarketInsightsPayload{
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
		Crossings:     []db.CrossingRecord{},
		TurnoverSurge: []TurnoverSurgeItem{},
		SmartLeaders:  []SmartRankedStock{},
		MediaFeed:     []ScoredNewsItem{},
	}

	stocks := s.Stocks()
	stockMap := make(map[string]cse.StockQuote, len(stocks))
	for _, st := range stocks {
		stockMap[st.Symbol] = st
	}

	// 1. Crossings history (PostgreSQL + live fallback).
	if s.repo != nil {
		if rows, err := s.repo.ListMarketCrossings(ctx, 100); err == nil {
			out.Crossings = rows
		}
	}
	if len(out.Crossings) == 0 {
		today := time.Now().Format("2006-01-02")
		for _, st := range stocks {
			if st.CrossingVolume > 0 {
				val, src := st.CrossingValue, st.CrossingValueSource
				if src == "" {
					val, src = float64(st.CrossingVolume)*st.Price, "lastPriceEstimate"
				}
				out.Crossings = append(out.Crossings, db.CrossingRecord{
					TradeDate:      today,
					Symbol:         st.Symbol,
					Name:           st.Name,
					Sector:         st.Sector,
					Price:          st.Price,
					CrossingVolume: st.CrossingVolume,
					CrossingTrades: st.CrossingTrades,
					CrossingValue:  val,
					ValueSource:    src,
					CapturedAt:     time.Now().UTC(),
				})
			}
		}
		sort.Slice(out.Crossings, func(i, j int) bool {
			return out.Crossings[i].CrossingValue > out.Crossings[j].CrossingValue
		})
	}

	// 2. Turnover Surge & Smart Sort.
	avgTurnoverMap := s.averageTurnoverMap(ctx, stocks)
	for _, st := range stocks {
		var surgePtr *float64
		if avg, ok := avgTurnoverMap[st.Symbol]; ok && avg >= 100_000 && st.Turnover >= 500_000 {
			ratio := math.Round((st.Turnover/avg)*100) / 100
			surgePtr = &ratio
			if ratio >= 1.5 {
				out.TurnoverSurge = append(out.TurnoverSurge, TurnoverSurgeItem{
					Symbol:        st.Symbol,
					ShortSymbol:   st.ShortSymbol,
					Name:          st.Name,
					Sector:        st.Sector,
					Price:         st.Price,
					Pct:           st.Pct,
					Turnover:      st.Turnover,
					AvgTurnover20: math.Round(avg),
					SurgeRatio:    ratio,
				})
			}
		}

		score, label, factors := computeSmartScore(st, surgePtr)
		out.SmartLeaders = append(out.SmartLeaders, SmartRankedStock{
			StockQuote:    st,
			SmartScore:    score,
			SmartLabel:    label,
			TurnoverSurge: surgePtr,
			Factors:       factors,
		})
	}

	sort.Slice(out.TurnoverSurge, func(i, j int) bool {
		return out.TurnoverSurge[i].SurgeRatio > out.TurnoverSurge[j].SurgeRatio
	})
	if len(out.TurnoverSurge) > 30 {
		out.TurnoverSurge = out.TurnoverSurge[:30]
	}

	sort.Slice(out.SmartLeaders, func(i, j int) bool {
		if out.SmartLeaders[i].SmartScore != out.SmartLeaders[j].SmartScore {
			return out.SmartLeaders[i].SmartScore > out.SmartLeaders[j].SmartScore
		}
		return out.SmartLeaders[i].Turnover > out.SmartLeaders[j].Turnover
	})
	if len(out.SmartLeaders) > 50 {
		out.SmartLeaders = out.SmartLeaders[:50]
	}

	// 3. Media Sentiment across live Sri Lanka business news.
	news := s.News()
	out.MediaFeed = scoreNewsItems(news, stocks)
	for _, n := range out.MediaFeed {
		switch n.Sentiment {
		case "POSITIVE":
			out.SentimentDist.Positive++
		case "NEGATIVE":
			out.SentimentDist.Negative++
		default:
			out.SentimentDist.Neutral++
		}
	}

	return out
}

func (s *MarketStore) averageTurnoverMap(ctx context.Context, stocks []cse.StockQuote) map[string]float64 {
	res := make(map[string]float64)
	if s.repo == nil {
		return res
	}
	// Compute 20-day avg turnover from stored daily_candles for top liquid symbols.
	sorted := append([]cse.StockQuote(nil), stocks...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Turnover > sorted[j].Turnover })
	if len(sorted) > 80 {
		sorted = sorted[:80]
	}
	for _, st := range sorted {
		if st.Turnover < 250_000 {
			continue
		}
		candles, err := s.repo.GetCandles(ctx, st.Symbol, 25)
		if err != nil || len(candles) < 3 {
			continue
		}
		sum := 0.0
		cnt := 0
		for _, c := range candles {
			t := float64(c.Volume) * c.Price
			if t > 0 {
				sum += t
				cnt++
			}
		}
		if cnt > 0 {
			res[st.Symbol] = sum / float64(cnt)
		}
	}
	return res
}

func (s *MarketStore) computeTurnoverSurgeForSymbol(ctx context.Context, symbol string, todayTurnover float64) *float64 {
	if s.repo == nil || todayTurnover <= 0 {
		return nil
	}
	candles, err := s.repo.GetCandles(ctx, symbol, 25)
	if err != nil || len(candles) < 3 {
		return nil
	}
	sum := 0.0
	cnt := 0
	for _, c := range candles {
		t := float64(c.Volume) * c.Price
		if t > 0 {
			sum += t
			cnt++
		}
	}
	if cnt == 0 || sum <= 0 {
		return nil
	}
	avg := sum / float64(cnt)
	if avg < 10_000 {
		return nil
	}
	ratio := math.Round((todayTurnover/avg)*100) / 100
	return &ratio
}

func computeProfileKPIs(q cse.StockQuote, fins []db.QuarterlyFinancial) ProfileKPIs {
	k := ProfileKPIs{
		EPS:  q.EPSTTM,
		PE:   q.PE,
		NAV:  q.NAVPerShare,
		PB:   q.PB,
		DY:   q.DividendYield,
		Note: "Based on parsed CSE filings & TTM dividends",
	}

	if k.EPS == nil && len(fins) > 0 && fins[0].EPS != nil {
		k.EPS = fins[0].EPS
	}
	if k.NAV == nil && len(fins) > 0 && fins[0].NAV != nil {
		k.NAV = fins[0].NAV
	}
	if k.PE == nil && k.EPS != nil && *k.EPS > 0 && q.Price > 0 {
		v := math.Round((q.Price / *k.EPS)*100) / 100
		k.PE = &v
	}
	if k.PB == nil && k.NAV != nil && *k.NAV > 0 && q.Price > 0 {
		v := math.Round((q.Price / *k.NAV)*100) / 100
		k.PB = &v
	}
	if len(fins) > 0 && fins[0].ROEPct != nil {
		k.ROE = fins[0].ROEPct
	} else if k.EPS != nil && k.NAV != nil && *k.NAV > 0 {
		v := math.Round((*k.EPS / *k.NAV * 100)*100) / 100
		k.ROE = &v
	}
	return k
}

func (s *MarketStore) computePeers(q cse.StockQuote) PeerComparison {
	all := s.Stocks()
	sec := q.Sector
	var peers []cse.StockQuote
	for _, st := range all {
		if sec != "" && strings.EqualFold(st.Sector, sec) {
			peers = append(peers, st)
		}
	}
	sort.Slice(peers, func(i, j int) bool {
		return peers[i].MarketCap > peers[j].MarketCap
	})
	if len(peers) > 15 {
		peers = peers[:15]
	}

	var pes, pbs, dys, ret1ys []float64
	for _, p := range peers {
		if p.PE != nil && *p.PE > 0 && *p.PE < 200 {
			pes = append(pes, *p.PE)
		}
		if p.PB != nil && *p.PB > 0 && *p.PB < 50 {
			pbs = append(pbs, *p.PB)
		}
		if p.DividendYield != nil && *p.DividendYield > 0 {
			dys = append(dys, *p.DividendYield)
		}
		if p.Return1Y != nil {
			ret1ys = append(ret1ys, *p.Return1Y)
		}
	}

	return PeerComparison{
		Sector:         sec,
		PeerCount:      len(peers),
		SectorMedianPE: medianPtr(pes),
		SectorMedianPB: medianPtr(pbs),
		SectorMedianDY: medianPtr(dys),
		SectorMedian1Y: medianPtr(ret1ys),
		Peers:          peers,
	}
}

func medianPtr(vals []float64) *float64 {
	if len(vals) == 0 {
		return nil
	}
	sort.Float64s(vals)
	mid := len(vals) / 2
	var m float64
	if len(vals)%2 == 0 {
		m = (vals[mid-1] + vals[mid]) / 2
	} else {
		m = vals[mid]
	}
	m = math.Round(m*100) / 100
	return &m
}

func enrichAnnouncements(items []cse.Announcement) []EnrichedAnnouncement {
	out := make([]EnrichedAnnouncement, 0, len(items))
	for _, a := range items {
		up := strings.ToUpper(a.Category)
		tag := "Corporate Disclosure"
		tone := "slate"
		imp := 1

		switch {
		case strings.Contains(up, "DIVIDEND"):
			tag = "Cash Dividend"
			tone = "emerald"
			imp = 3
		case strings.Contains(up, "RIGHTS") || strings.Contains(up, "SCRIP") || strings.Contains(up, "SUB-DIVISION") || strings.Contains(up, "SPLIT"):
			tag = "Capital Action"
			tone = "amber"
			imp = 3
		case strings.Contains(up, "ACQUISITION") || strings.Contains(up, "MERGER") || strings.Contains(up, "TAKEOVER") || strings.Contains(up, "DISPOSAL"):
			tag = "M&A / Strategic"
			tone = "amber"
			imp = 3
		case strings.Contains(up, "FINANCIAL") || strings.Contains(up, "INTERIM") || strings.Contains(up, "ANNUAL REPORT"):
			tag = "Financial Results"
			tone = "sky"
			imp = 3
		case strings.Contains(up, "AGM") || strings.Contains(up, "EGM") || strings.Contains(up, "MEETING"):
			tag = "AGM / Governance"
			tone = "sky"
			imp = 2
		case strings.Contains(up, "DEALINGS BY DIRECTORS") || strings.Contains(up, "DIRECTOR"):
			tag = "Director Dealing"
			tone = "amber"
			imp = 2
		case strings.Contains(up, "CIRCULAR"):
			tag = "Circular To Shareholders"
			tone = "sky"
			imp = 2
		case strings.Contains(up, "RELATED PARTY"):
			tag = "Related Party"
			tone = "amber"
			imp = 2
		case strings.Contains(up, "WATCH LIST") || strings.Contains(up, "ERRATA") || strings.Contains(up, "NON-COMPLIANCE"):
			tag = "Regulatory Alert"
			tone = "rose"
			imp = 3
		}

		out = append(out, EnrichedAnnouncement{
			Announcement: a,
			Tag:          tag,
			Tone:         tone,
			Importance:   imp,
		})
	}
	return out
}

func scoreNewsItems(news []cse.NewsItem, stocks []cse.StockQuote) []ScoredNewsItem {
	posWords := []string{"profit", "surge", "rally", "growth", "dividend", "record", "upgrade", "strong", "gain", "rise", "rises", "expansion", "beats", "rebound", "bullish", "imf", "approval", "boost"}
	negWords := []string{"loss", "drop", "slump", "fall", "falls", "decline", "cut", "risk", "crisis", "default", "downgrade", "weak", "warning", "impairment", "inflation", "tax hike", "strike", "flood", "cyclone"}

	out := make([]ScoredNewsItem, 0, len(news))
	for _, n := range news {
		text := strings.ToLower(n.Title + " " + n.Summary)
		score := 0.0
		for _, w := range posWords {
			if strings.Contains(text, w) {
				score += 0.25
			}
		}
		for _, w := range negWords {
			if strings.Contains(text, w) {
				score -= 0.25
			}
		}
		if score > 1 {
			score = 1
		}
		if score < -1 {
			score = -1
		}
		sent := "NEUTRAL"
		if score >= 0.2 {
			sent = "POSITIVE"
		} else if score <= -0.2 {
			sent = "NEGATIVE"
		}

		var matched []string
		for _, st := range stocks {
			short := strings.ToLower(st.ShortSymbol)
			if len(short) >= 3 && strings.Contains(text, " "+short+" ") {
				matched = append(matched, st.Symbol)
			}
			if len(matched) >= 3 {
				break
			}
		}

		out = append(out, ScoredNewsItem{
			NewsItem:       n,
			Sentiment:      sent,
			SentimentScore: math.Round(score*100) / 100,
			MatchedSymbols: matched,
		})
	}
	return out
}

func computeSmartScore(q cse.StockQuote, surge *float64) (int, string, []string) {
	score := 50
	var factors []string

	if q.Pct >= 2 {
		score += 8
		factors = append(factors, "Intraday momentum")
	} else if q.Pct <= -2 {
		score -= 8
	}
	if q.Return1Y != nil {
		if *q.Return1Y >= 20 {
			score += 12
			factors = append(factors, "Strong 1Y trend")
		} else if *q.Return1Y <= -15 {
			score -= 10
		}
	}
	if q.RSI14 != nil {
		if *q.RSI14 >= 45 && *q.RSI14 <= 68 {
			score += 8
			factors = append(factors, "Healthy RSI")
		} else if *q.RSI14 > 75 {
			score -= 6
			factors = append(factors, "Overbought RSI")
		} else if *q.RSI14 < 30 {
			score += 4
			factors = append(factors, "Oversold bounce zone")
		}
	}
	if q.PE != nil && *q.PE > 0 && *q.PE <= 10 {
		score += 10
		factors = append(factors, "Attractive P/E")
	}
	if q.PB != nil && *q.PB > 0 && *q.PB <= 1.2 {
		score += 8
		factors = append(factors, "Discount to NAV")
	}
	if q.DividendYield != nil && *q.DividendYield >= 4 {
		score += 8
		factors = append(factors, "High Dividend Yield")
	}
	if surge != nil && *surge >= 2.0 {
		score += 8
		factors = append(factors, fmt.Sprintf("%.1fx turnover surge", *surge))
	}
	// Crossings are reported as a fact, not scored: a negotiated block trade
	// says nothing about direction.
	if q.CrossingVolume > 0 {
		factors = append(factors, "Negotiated crossing today")
	}

	if score > 98 {
		score = 98
	}
	if score < 5 {
		score = 5
	}
	// The score is an additive rule-of-thumb tally, not a model or a
	// recommendation, so the labels say so.
	label := "HEURISTIC: MIXED"
	if score >= 70 {
		label = "HEURISTIC: MANY POSITIVE FACTORS"
	} else if score >= 58 {
		label = "HEURISTIC: SOME POSITIVE FACTORS"
	} else if score <= 35 {
		label = "HEURISTIC: MANY NEGATIVE FACTORS"
	}
	return score, label, factors
}

func buildStockSignals(
	q cse.StockQuote,
	comp *cse.CompanyDetail,
	tech *cse.TechnicalSummary,
	kpis ProfileKPIs,
	surge *float64,
	annc []EnrichedAnnouncement,
) ([]StockSignal, int, string) {
	score, label, _ := computeSmartScore(q, surge)
	var sigs []StockSignal

	if tech != nil {
		rsiStatus := "NEUTRAL"
		rsiDetail := "Balanced momentum inside the 30–70 RSI band."
		if tech.RSI14 >= 70 {
			rsiStatus = "BEARISH"
			rsiDetail = "RSI above 70 signals stretched short-term buying pressure."
		} else if tech.RSI14 <= 30 {
			rsiStatus = "BULLISH"
			rsiDetail = "RSI below 30 indicates oversold mean-reversion conditions."
		} else if tech.RSI14 >= 52 {
			rsiStatus = "BULLISH"
			rsiDetail = "RSI above 52 reflects constructive upward trend participation."
		}
		sigs = append(sigs, StockSignal{
			Category: "TECHNICAL",
			Name:     "RSI (14-Day)",
			Value:    fmt.Sprintf("%.1f", tech.RSI14),
			Status:   rsiStatus,
			Detail:   rsiDetail,
		})

		smaStatus := "NEUTRAL"
		if tech.SMA50DiffPct > 1.5 {
			smaStatus = "BULLISH"
		} else if tech.SMA50DiffPct < -1.5 {
			smaStatus = "BEARISH"
		}
		sigs = append(sigs, StockSignal{
			Category: "TECHNICAL",
			Name:     "SMA-50 Trend",
			Value:    fmt.Sprintf("%+.1f%% vs SMA50", tech.SMA50DiffPct),
			Status:   smaStatus,
			Detail:   fmt.Sprintf("Price LKR %.2f vs 50-day moving average LKR %.2f (20D SMA %.2f).", q.Price, tech.SMA50, tech.SMA20),
		})
	}

	if comp != nil && comp.P12High > comp.P12Low && q.Price > 0 {
		pos := (q.Price - comp.P12Low) / (comp.P12High - comp.P12Low) * 100
		status := "NEUTRAL"
		if pos >= 75 {
			status = "BULLISH"
		} else if pos <= 25 {
			status = "BEARISH"
		}
		sigs = append(sigs, StockSignal{
			Category: "TECHNICAL",
			Name:     "52-Week Range Position",
			Value:    fmt.Sprintf("%.0f%% of range", pos),
			Status:   status,
			Detail:   fmt.Sprintf("Trading between 52W Low LKR %.2f and 52W High LKR %.2f.", comp.P12Low, comp.P12High),
		})
	}

	if kpis.PE != nil {
		st := "NEUTRAL"
		det := "In line with typical CSE equity earnings multiples."
		if *kpis.PE <= 10 {
			st = "BULLISH"
			det = "Single-digit P/E implies value support if earnings hold."
		} else if *kpis.PE >= 25 {
			st = "BEARISH"
			det = "Elevated P/E prices in aggressive earnings growth."
		}
		sigs = append(sigs, StockSignal{
			Category: "VALUATION",
			Name:     "Price / Earnings (P/E)",
			Value:    fmt.Sprintf("%.2fx", *kpis.PE),
			Status:   st,
			Detail:   det,
		})
	}
	if kpis.PB != nil {
		st := "NEUTRAL"
		det := "Trading near Net Asset Value per share."
		if *kpis.PB < 1.0 {
			st = "BULLISH"
			det = "Trading at a discount to reported Net Asset Value per share."
		} else if *kpis.PB > 2.5 {
			st = "BEARISH"
			det = "Premium multiple over book value requires sustained high ROE."
		}
		sigs = append(sigs, StockSignal{
			Category: "VALUATION",
			Name:     "Price / Book (P/B)",
			Value:    fmt.Sprintf("%.2fx", *kpis.PB),
			Status:   st,
			Detail:   det,
		})
	}
	if kpis.DY != nil {
		st := "NEUTRAL"
		if *kpis.DY >= 5.0 {
			st = "BULLISH"
		}
		sigs = append(sigs, StockSignal{
			Category: "VALUATION",
			Name:     "Dividend Yield (TTM)",
			Value:    fmt.Sprintf("%.2f%%", *kpis.DY),
			Status:   st,
			Detail:   "Trailing 12-month cash dividends declared per share divided by spot price.",
		})
	}
	if surge != nil {
		st := "NEUTRAL"
		if *surge >= 1.8 {
			st = "BULLISH"
		}
		sigs = append(sigs, StockSignal{
			Category: "LIQUIDITY",
			Name:     "Turnover Surge vs 20D Avg",
			Value:    fmt.Sprintf("%.2fx", *surge),
			Status:   st,
			Detail:   fmt.Sprintf("Today's turnover LKR %.2fM compared against 20-day baseline.", q.Turnover/1e6),
		})
	}

	highImp := 0
	for i, a := range annc {
		if i >= 10 {
			break
		}
		if a.Importance >= 3 {
			highImp++
		}
	}
	if highImp > 0 {
		sigs = append(sigs, StockSignal{
			Category: "CATALYST",
			Name:     "Recent Material Disclosures",
			Value:    fmt.Sprintf("%d high-impact filings", highImp),
			Status:   "NEUTRAL",
			Detail:   "Recent dividends, financial releases, or capital actions detected in the CSE wire. Direction is not assessed; read the filings.",
		})
	}

	return sigs, score, label
}

func buildExecutiveBrief(
	q cse.StockQuote,
	comp *cse.CompanyDetail,
	tech *cse.TechnicalSummary,
	kpis ProfileKPIs,
	fins []db.QuarterlyFinancial,
	annc []EnrichedAnnouncement,
	peers PeerComparison,
) ExecutiveBrief {
	sector := q.Sector
	if sector == "" {
		sector = "Colombo Stock Exchange Listed Equities"
	}

	overview := fmt.Sprintf(
		"%s (%s) is a listed Sri Lankan equity in the %s industry group on the Colombo Stock Exchange (CSE), carrying a market capitalization of LKR %.2fB at LKR %.2f per share (%+.2f%% session change).",
		q.Name, q.Symbol, sector, q.MarketCap/1e9, q.Price, q.Pct,
	)
	if comp != nil && comp.MarketCapPct > 0 {
		overview += fmt.Sprintf(" It represents %.2f%% of total CSE market capitalization.", comp.MarketCapPct)
	}

	finText := "No interim PDF financial statements have been parsed for this ticker yet. Click 'Parse Latest Filings' to extract Revenue, PBT, Net Profit, EPS, NAV, and Top 20 Shareholders directly from official CSE PDFs."
	if len(fins) > 0 {
		latest := fins[0]
		parts := []string{fmt.Sprintf("Latest parsed filing: %s (%s).", latest.Title, latest.FilingDate)}
		if latest.RevenueLKR != nil {
			parts = append(parts, fmt.Sprintf("Reported Revenue: LKR %.2fM.", *latest.RevenueLKR/1e6))
		}
		if latest.NetProfitLKR != nil {
			parts = append(parts, fmt.Sprintf("Net Profit: LKR %.2fM.", *latest.NetProfitLKR/1e6))
		}
		if latest.EPS != nil {
			epsLine := fmt.Sprintf("EPS: LKR %.2f", *latest.EPS)
			if latest.EPSYoYPct != nil {
				epsLine += fmt.Sprintf(" (%+.1f%% YoY)", *latest.EPSYoYPct)
			}
			parts = append(parts, epsLine+".")
		}
		if latest.NAV != nil {
			parts = append(parts, fmt.Sprintf("Net Asset Value per share: LKR %.2f.", *latest.NAV))
		}
		finText = strings.Join(parts, " ")
	}

	var valParts []string
	if kpis.PE != nil {
		line := fmt.Sprintf("P/E %.2fx", *kpis.PE)
		if peers.SectorMedianPE != nil {
			line += fmt.Sprintf(" vs %s sector median %.2fx", sector, *peers.SectorMedianPE)
		}
		valParts = append(valParts, line)
	}
	if kpis.PB != nil {
		line := fmt.Sprintf("P/B %.2fx", *kpis.PB)
		if peers.SectorMedianPB != nil {
			line += fmt.Sprintf(" (sector median %.2fx)", *peers.SectorMedianPB)
		}
		valParts = append(valParts, line)
	}
	if kpis.DY != nil {
		valParts = append(valParts, fmt.Sprintf("TTM Dividend Yield %.2f%%", *kpis.DY))
	}
	if tech != nil {
		valParts = append(valParts, fmt.Sprintf("RSI-14 at %.1f (%s) with 1Y return %+.1f%%", tech.RSI14, tech.RSILabel, tech.Return1Y))
	}
	valText := "Valuation multiples will populate automatically as quarterly PDFs and dividends are indexed."
	if len(valParts) > 0 {
		valText = strings.Join(valParts, " · ") + "."
	}

	var catalysts, risks []string
	for i, a := range annc {
		if i >= 8 {
			break
		}
		if a.Tone == "emerald" || a.Tag == "Financial Results" {
			catalysts = append(catalysts, fmt.Sprintf("%s — %s (%s)", a.Date, a.Category, a.Tag))
		}
		if a.Tone == "rose" {
			risks = append(risks, fmt.Sprintf("%s — %s", a.Date, a.Category))
		}
		if len(catalysts) >= 3 && len(risks) >= 2 {
			break
		}
	}
	if len(catalysts) == 0 {
		catalysts = append(catalysts, "Monitor upcoming quarterly interim financial statements and dividend declarations on the CSE wire.")
	}
	if len(risks) == 0 {
		risks = append(risks, "Exposed to Sri Lanka macro interest rate shifts (CBSL policy/T-Bill yields), FX liquidity, and CSE sector turnover cycles.")
	}

	return ExecutiveBrief{
		Headline:    fmt.Sprintf("%s (%s) — Executive Research Brief", q.Name, q.Symbol),
		Overview:    overview,
		Financials:  finText,
		Valuation:   valText,
		Catalysts:   catalysts,
		Risks:       risks,
		UsedLLM:     false,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func fmtOpt(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *v)
}
