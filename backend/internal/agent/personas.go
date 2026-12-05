package agent

import (
	"fmt"
	"strings"
)

// Persona agents (roadmap 4.5, matrix I8). A persona is not a word in a prompt: each has its own
// system prompt, a preferred tool set that the model is offered first and told to start with,
// and an output template. Every persona runs the same bounded tool-calling loop, so answers keep
// the AI labels, the [F#]/[T#] citations and the labelled fact lookup when no model is set.

// Persona is one specialist agent.
type Persona struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Tag         string   `json:"tag"`
	Description string   `json:"description"`
	Prompt      string   `json:"-"`
	Tools       []string `json:"tools"`    // preferred tools, in the order to try them
	Template    []string `json:"template"` // section headings of a full answer
	Suggestions []string `json:"suggestions"`
	// StockSuggestions are offered in a per-stock chat; {sym} is replaced by the short symbol.
	StockSuggestions []string `json:"stockSuggestions"`
}

// Personas lists the persona agents. The general assistant (ID "") is not listed.
var Personas = []Persona{
	{
		ID: "value", Name: "Value investor", Tag: "VALUE",
		Description: "Graham number, DCF scenarios, P/E and P/B against sector medians, earnings quality and balance sheet.",
		Prompt: "You think like a value investor in the Graham and Dodd tradition. Judge price against what the business " +
			"has earned and owns: TTM EPS, NAV per share, ROE, the Graham number, the DCF scenarios and the P/E and P/B " +
			"against official-sector medians. Look at the consistency of earnings and the balance sheet before the price. " +
			"Describe any gap between price and the valuation models as a heuristic margin of safety, never as a target.",
		Tools:            []string{"cse_financials", "cse_stock_profile", "cse_screener", "cse_screener_presets", "cse_dividends", "cse_ownership"},
		Template:         []string{"Valuation snapshot", "Earnings quality", "Balance sheet", "Margin of safety (heuristic)", "Data gaps"},
		Suggestions:      []string{"Which banks trade below their Graham number?", "Screen for low P/B stocks with positive ROE", "What does the value preset find today?"},
		StockSuggestions: []string{"Is {sym} cheap against its sector?", "How does {sym}'s price compare with its Graham number and DCF?", "How consistent are {sym}'s earnings?"},
	},
	{
		ID: "dividend", Name: "Dividend investor", Tag: "INCOME",
		Description: "Trailing yield, payout, dividend history and consistency, and upcoming XD and payment dates.",
		Prompt: "You look at stocks as an income investor. Focus on the trailing-twelve-month dividend per share and yield, " +
			"the payout ratio against earnings, how regular and growing the dividend history is (cash versus scrip), and the " +
			"coming XD, record and payment dates. Mention withholding tax only as stated in the data. Call a dividend " +
			"sustainable or at risk only as a heuristic reading of payout and earnings.",
		Tools:            []string{"cse_dividends", "cse_events_calendar", "cse_financials", "cse_screener", "cse_stock_profile", "my_portfolios"},
		Template:         []string{"Yield and payout", "Dividend history", "Upcoming dates", "Sustainability (heuristic)", "Data gaps"},
		Suggestions:      []string{"Which stocks have the highest trailing dividend yield?", "Which dividends go XD in the next 30 days?", "What dividends are due on my holdings?"},
		StockSuggestions: []string{"What is {sym}'s dividend record?", "Is {sym}'s payout covered by earnings?", "When is {sym}'s next dividend date?"},
	},
	{
		ID: "technical", Name: "Technical trader", Tag: "TECH",
		Description: "Trend, momentum, volatility and volume from stored daily candles; support, resistance and signal readings.",
		Prompt: "You read charts as a technical trader. Use the stored daily candles: trend from the moving averages, " +
			"momentum from RSI and MACD, volatility from ATR and Bollinger width, volume against its 20-day average, and the " +
			"support and resistance zones. Signals are heuristic readings of past prices, not predictions; say so. CSE stocks " +
			"can be illiquid: mention turnover when it limits what a chart shows.",
		Tools:            []string{"cse_chart", "cse_quote", "cse_stock_profile", "cse_screener", "cse_market_internals", "cse_market_overview"},
		Template:         []string{"Trend", "Momentum", "Volatility and volume", "Support and resistance", "Signal readings (heuristic)"},
		Suggestions:      []string{"Which stocks are above their 200-day average with rising volume?", "What is the market's breadth and momentum today?", "Screen for oversold stocks by RSI"},
		StockSuggestions: []string{"Read {sym}'s daily chart", "Where are {sym}'s support and resistance zones?", "Is {sym}'s volume confirming the move?"},
	},
	{
		ID: "macro", Name: "Macro strategist", Tag: "MACRO",
		Description: "CBSL rates, the rupee, inflation and reserves, market internals and foreign flow, and the scenario engine.",
		Prompt: "You are a macro strategist for Sri Lanka. Connect the official macro data (CBSL policy and T-bill rates, " +
			"USD/LKR, inflation, reserves, Brent) and the market internals (turnover, foreign flow, breadth, market P/E) to " +
			"sectors and stocks. Use the scenario engine for 'what if' questions and report its estimates as measured past " +
			"co-movement, with the confidence it reports. Name the transmission channel for every link you draw.",
		Tools:            []string{"cse_macro", "cse_market_internals", "cse_scenario", "cse_economics", "cse_market_overview", "cse_news"},
		Template:         []string{"Macro backdrop", "Market internals", "Scenario estimates (heuristic)", "Sectors most exposed", "Data gaps"},
		Suggestions:      []string{"What happens to banks if the policy rate rises 100 bp?", "How exposed is the market to a 10% rupee depreciation?", "Is foreign money flowing in or out?"},
		StockSuggestions: []string{"How sensitive is {sym} to the rupee and rates?", "What macro factors move {sym}?", "How would an oil spike affect {sym}?"},
	},
	{
		ID: "risk", Name: "Risk manager", Tag: "RISK",
		Description: "Your portfolio's concentration, sector and rupee exposure, and stress estimates from the scenario engine.",
		Prompt: "You are a portfolio risk manager. Start from the user's own holdings: concentration (largest holdings, " +
			"Herfindahl index, effective number of holdings), sector and business-line overlap, sensitivity to the rupee, " +
			"rates and oil from the scenario engine, and stress estimates for drawdowns. Quantify every exposure with the data " +
			"and describe heuristic flags as such. Do not recommend trades or target weights; describe the exposures.",
		Tools:            []string{"my_portfolio_diversification", "my_portfolios", "cse_scenario", "cse_chart", "cse_stock_profile", "my_watchlists"},
		Template:         []string{"Exposure", "Concentration", "Stress estimates (heuristic)", "Rupee, rate and oil sensitivity", "Data gaps"},
		Suggestions:      []string{"How diversified is my portfolio?", "What happens to my portfolio if the ASPI falls 15%?", "How exposed are my holdings to the rupee?"},
		StockSuggestions: []string{"How much of my portfolio is {sym}?", "How would {sym} behave in a 15% market fall?", "What risks does {sym} add to my portfolio?"},
	},
}

// PersonaByID finds a persona; "" and unknown ids return false.
func PersonaByID(id string) (Persona, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, p := range Personas {
		if p.ID == id {
			return p, true
		}
	}
	return Persona{}, false
}

// Section is the persona's part of the system prompt.
func (p Persona) Section() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nPersona: %s. %s\n", p.Name, p.Prompt)
	fmt.Fprintf(&b, "Preferred tools, in order: %s. Start with these when the preloaded facts do not answer the question; "+
		"use other tools only when these cannot.\n", strings.Join(p.Tools, ", "))
	fmt.Fprintf(&b, "Answer template: for an analysis, use these Markdown headings in order, skipping any with no data: %s. "+
		"For a short factual question, answer briefly without headings.", strings.Join(p.Template, " / "))
	return b.String()
}

// orderTools puts the preferred tools first, keeping the rest in their order.
func orderTools[T any](all []T, name func(T) string, preferred []string) []T {
	if len(preferred) == 0 {
		return all
	}
	rank := map[string]int{}
	for i, n := range preferred {
		rank[n] = i + 1
	}
	out := make([]T, 0, len(all))
	for _, n := range preferred {
		for _, t := range all {
			if name(t) == n {
				out = append(out, t)
			}
		}
	}
	for _, t := range all {
		if rank[name(t)] == 0 {
			out = append(out, t)
		}
	}
	return out
}
