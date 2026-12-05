package tools

// allTools is the tool catalogue. Descriptions are written for a model choosing a tool: what the
// data is, where it comes from and what it cannot answer.
func allTools() []Tool {
	return []Tool{
		{
			Name: "cse_market_overview", Title: "CSE market overview", Scope: ScopeRead,
			Description: "Current Colombo Stock Exchange session: market status, ASPI and S&P SL20 levels and changes, turnover, " +
				"trades, breadth, sector index moves, top gainers, losers and most active stocks, and the CBSL USD/LKR rate. " +
				"From the server's live feed snapshot (outside trading hours: the last session).",
			Input: obj(map[string]any{"movers": integer("how many gainers, losers and most active stocks to list (default 5)", 0, 20)}),
			Run:   marketOverview,
		},
		{
			Name: "cse_quote", Title: "Stock quotes", Scope: ScopeRead,
			Description: "Live quotes for up to 20 CSE stocks: price, change, high/low, volume, turnover, market cap, P/E, P/B, " +
				"dividend yield, RSI-14 and 1M/1Y returns.",
			Input: obj(map[string]any{"symbols": strList("CSE symbols or company names, e.g. [\"JKH\", \"COMB.N0000\"]")}, "symbols"),
			Run:   quotes,
		},
		{
			Name: "cse_search", Title: "Find a company", Scope: ScopeRead,
			Description: "Search listed CSE securities by symbol, company name or sector. Use it to turn a company name into a symbol.",
			Input:       obj(map[string]any{"query": str("symbol, name or sector text"), "limit": integer("max results (default 10)", 1, 50)}, "query"),
			Run:         search,
		},
		{
			Name: "cse_stock_profile", Title: "Stock profile", Scope: ScopeRead,
			Description: "One-stock snapshot: quote, technicals from stored candles (returns, RSI, moving-average gaps, 52-week " +
				"range, beta), fundamentals from parsed filings (TTM EPS, NAV per share, ROE) and the P/E, P/B and dividend " +
				"yield with their bases, the security master record, dividend metrics and official-sector peers with medians.",
			Input: obj(map[string]any{"symbol": str(symbolDesc)}, "symbol"),
			Run:   profile,
		},
		{
			Name: "cse_screener", Title: "Screen stocks", Scope: ScopeRead,
			Description: "Screen every CSE stock. Pick a preset (see cse_screener_presets) and/or filter by sectors, metric ranges " +
				"(metrics: pe, pb, roe, dividendYield, rsi14, return1M, return1Y, marketCap, turnover, beta1y, sma50GapPct, " +
				"foreignPct ...), signals and verdicts, then sort. Stocks without data for a filtered metric are excluded and counted.",
			Input: obj(map[string]any{
				"preset":   str("preset id, e.g. value, high-yield, momentum"),
				"sectors":  strList("official CSE industry groups"),
				"query":    str("free-text name/symbol filter or a list of tickers"),
				"ranges":   map[string]any{"type": "array", "description": "metric ranges", "items": obj(map[string]any{"metric": str("metric key"), "min": num("minimum"), "max": num("maximum")}, "metric")},
				"signals":  strList("signal codes (any)"),
				"verdicts": strList("valuation verdicts, e.g. pe:cheap, pb:cheap"),
				"sl20Only": boolean("only S&P SL20 constituents"),
				"sort":     str("metric key to sort by"),
				"dir":      enum("sort direction", "asc", "desc"),
				"limit":    integer("rows to return (default 20)", 1, 100),
			}),
			Run: screenerQuery,
		},
		{
			Name: "cse_screener_presets", Title: "Screener presets", Scope: ScopeRead,
			Description: "List the screener presets with their descriptions, availability and current match counts.",
			Input:       obj(map[string]any{}),
			Run:         screenerPresets,
		},
		{
			Name: "cse_financials", Title: "Financials and valuation", Scope: ScopeRead, NeedsDB: true,
			Description: "Financial statements and valuation for one stock from its parsed quarterly filings: quarterly, TTM and " +
				"fiscal-year series (revenue, profits, EPS, NAVPS, ROE, ROA, cash flow) with YoY/QoQ change, the ratio library " +
				"(corporate, bank or insurer set), DuPont, dividend history and, with section=valuation or all, sector medians, " +
				"Graham number, DCF scenarios on the CBSL risk-free rate and heuristic consistency metrics. Missing inputs are null with a reason.",
			Input: obj(map[string]any{"symbol": str(symbolDesc), "section": enum("financials, valuation or all (default all)", "all", "financials", "valuation")}, "symbol"),
			Run:   financials,
		},
		{
			Name: "cse_ownership", Title: "Shareholders", Scope: ScopeRead, NeedsDB: true,
			Description: "Top-20 shareholder matrix across reported periods with changes, concentration, foreign holding trend, " +
				"public holding, holder categories and recent director dealings for one stock (from parsed CSE filings).",
			Input: obj(map[string]any{"symbol": str(symbolDesc)}, "symbol"),
			Run:   ownership,
		},
		{
			Name: "cse_foreign_holding", Title: "Foreign holding and flows", Scope: ScopeRead, NeedsDB: true,
			Description: "True foreign holding per security from CSE's Daily Market Movements report (foreign shares over listed " +
				"shares) with net foreign flow (change in foreign shares, valued at each day's close) over 1, 5 and 20 report days. " +
				"With a symbol: that security's daily series. Without: the top net foreign buyers and sellers over the window. " +
				"History starts when this server began collecting; securities appear only on days they trade or traded recently.",
			Input: obj(map[string]any{
				"symbol": str("optional CSE symbol or company name for one security's series"),
				"window": enum("flow window for the market ranking (default 5d)", "1d", "5d", "20d"),
				"limit":  integer("max buyers and sellers (default 10)", 1, 50),
			}),
			Run: foreignHolding,
		},
		{
			Name: "cse_holder_search", Title: "Search shareholders", Scope: ScopeRead, NeedsDB: true,
			Description: "Find a shareholder (fund, company or person) across every company's top-20 table and list the current " +
				"positions with estimated values.",
			Input: obj(map[string]any{"query": str("holder name, at least 3 characters"), "limit": integer("max holders (default 10)", 1, 50)}, "query"),
			Run:   holderSearch,
		},
		{
			Name: "cse_director_dealings", Title: "Director dealings", Scope: ScopeRead, NeedsDB: true,
			Description: "Parsed 'Dealings by Directors' announcements: director, company, side, quantity, price and dates. " +
				"Filter by symbol, side and look-back days.",
			Input: obj(map[string]any{"symbol": str("optional " + symbolDesc), "side": enum("buy, sell or other", "buy", "sell", "other"),
				"days": integer("look-back on the announcement date (default 90, 0 = all)", 0, 3650), "limit": integer("max rows (default 30)", 1, 200)}),
			Run: dealings,
		},
		{
			Name: "cse_dividends", Title: "Dividend history", Scope: ScopeRead, NeedsDB: true,
			Description: "Dividend history of one stock (cash and scrip, per share, XD and payment dates) from CSE announcements, " +
				"with the trailing-twelve-month DPS metrics.",
			Input: obj(map[string]any{"symbol": str(symbolDesc), "limit": integer("max events (default 20)", 1, 100)}, "symbol"),
			Run:   dividends,
		},
		{
			Name: "cse_events_calendar", Title: "Corporate events calendar", Scope: ScopeRead, NeedsDB: true,
			Description: "Forward corporate events: dividend XD, record and payment dates, rights issues, sub-divisions, bonus " +
				"issues, AGMs and EGMs, listings and debenture issues from CSE announcements, plus estimated quarterly results dates " +
				"(estimated=true, from each company's filing lag; not company announcements). scope=portfolio|watchlist|mine needs " +
				"the portfolio:read scope.",
			Input: obj(map[string]any{
				"from": str("YYYY-MM-DD, default today (Asia/Colombo)"), "to": str("YYYY-MM-DD, default from + 90 days"),
				"types":   strList("dividend, rights, split, bonus, agm, egm, ipo, debenture, results (default all)"),
				"symbols": strList("only these companies"), "scope": enum("all (default) or the caller's own symbols", "all", "portfolio", "watchlist", "mine"),
				"limit": integer("max events (default 100)", 1, 1000),
			}),
			Run: calendar,
		},
		{
			Name: "cse_macro", Title: "Macro ticker", Scope: ScopeRead,
			Description: "Latest official Sri Lanka macro and market values with dates and sources: CBSL USD/LKR, policy rates, " +
				"T-bill yields, CCPI/NCPI inflation, reserves, Brent crude and the market P/E. Set yields=true for the yield curve.",
			Input: obj(map[string]any{"yields": boolean("include the CBSL T-bill and bond yield curve")}),
			Run:   macroTool,
		},
		{
			Name: "cse_market_internals", Title: "Market internals and foreign flow", Scope: ScopeRead,
			Description: "CSE daily market statistics (turnover, domestic and foreign purchases and sales, net foreign flow, " +
				"market P/E, P/BV and dividend yield), liquidity, volatility, sector rotation, buying/selling pressure and the " +
				"sentiment gauge (a heuristic).",
			Input: obj(map[string]any{"days": integer("days of daily statistics (default 5)", 1, 60)}),
			Run:   internals,
		},
		{
			Name: "cse_economics", Title: "Sri Lanka economy", Scope: ScopeRead,
			Description: "Multi-year Sri Lanka macroeconomic indicators (GDP growth, CPI inflation, reserves, remittances, exports, " +
				"unemployment) from the World Bank, with the CBSL exchange rate.",
			Input: obj(map[string]any{}),
			Run:   economics,
		},
		{
			Name: "cse_news", Title: "News", Scope: ScopeRead,
			Description: "Latest Sri Lanka business news tagged to listed companies by name. With symbol: stories naming that " +
				"company plus its CSE announcements on the wire. Without: the latest stories and the most mentioned companies.",
			Input: obj(map[string]any{"symbol": str("optional " + symbolDesc), "limit": integer("max stories (default 10)", 1, 40)}),
			Run:   news,
		},
		{
			Name: "cse_announcements", Title: "CSE announcements", Scope: ScopeRead,
			Description: "Latest CSE corporate announcements on the market wire and recent financial reports, optionally filtered by category text.",
			Input:       obj(map[string]any{"category": str("category text filter, e.g. dividend, rights, dealings"), "limit": integer("max rows (default 20)", 1, 100)}),
			Run:         announcements,
		},
		{
			Name: "cse_chart", Title: "Chart data and indicators", Scope: ScopeRead,
			Description: "Technical read of one stock's daily chart from stored candles: returns over 1W to 1Y, 52-week range, " +
				"volume vs its 20-day average, latest values of indicators (default SMA 20/50/200, RSI 14, MACD, Bollinger, ATR, " +
				"ADX; any of sma, ema, wma, bb, keltner, donchian, vwap, psar, ichimoku, rsi, macd, stoch, willr, cci, roc, mom, " +
				"adx, atr, stddev, obv, mfi with params like \"ema:21\"), heuristic signal readings, support and resistance " +
				"zones, recent dividend/filing/announcement events and the latest bars.",
			Input: obj(map[string]any{"symbol": str(symbolDesc), "indicators": strList("indicator specs such as sma:50, rsi:14, macd:12,26,9"),
				"recentBars": integer("latest daily bars to include (default 20)", 0, 120)}, "symbol"),
			Run: chart,
		},
		{
			Name: "my_portfolios", Title: "My portfolios", Scope: ScopePortfolio, User: true, NeedsDB: true,
			Description: "The caller's own portfolios, valued: holdings (shares, average cost, price, market value, unrealised " +
				"and total return, dividends) and totals. Read-only.",
			Input: obj(map[string]any{"portfolioId": integer("only this portfolio", 0, 1<<31-1)}),
			Run:   myPortfolios,
		},
		{
			Name: "my_watchlists", Title: "My watchlists", Scope: ScopePortfolio, User: true, NeedsDB: true,
			Description: "The caller's own watchlists with live quotes for each symbol. Read-only.",
			Input:       obj(map[string]any{"quotes": boolean("include quotes (default true)")}),
			Run:         myWatchlists,
		},
	}
}
