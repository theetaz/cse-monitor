package newsintel

import "strings"

// Topic categories used for the sentiment trend and for picking policy stories. The classifier
// is a transparent keyword vote: each topic lists stems and phrases, the topic with the most
// matches wins and ties go to the earlier topic in TopicOrder.
const (
	TopicMonetary  = "Monetary policy & rates"
	TopicFiscal    = "Fiscal & IMF"
	TopicFX        = "FX & external"
	TopicMarkets   = "Capital markets"
	TopicBanking   = "Banking & finance"
	TopicCorporate = "Corporate"
	TopicEnergy    = "Energy & infrastructure"
	TopicTrade     = "Trade & industry"
	TopicTourism   = "Tourism"
	TopicAgri      = "Agriculture & plantations"
	TopicPolitics  = "Politics & governance"
	TopicClimate   = "Climate & disasters"
	TopicGeneral   = "General"
)

// TopicOrder lists topics in tie-break order.
var TopicOrder = []string{TopicMonetary, TopicFiscal, TopicFX, TopicMarkets, TopicBanking, TopicEnergy,
	TopicTrade, TopicTourism, TopicAgri, TopicClimate, TopicPolitics, TopicCorporate, TopicGeneral}

type topicRule struct {
	words   map[string]bool // raw tokens or stems
	phrases []string        // lowercase phrases matched on the joined token string
}

var topicRules = map[string]topicRule{
	TopicMonetary: {words: setOf(`cbsl monetary inflation ccpi ncpi opr sdfr slfr srr deflation t-bill tbill bills
		treasury yield yields interest`),
		phrases: []string{"central bank", "policy rate", "interest rate", "bond yield", "treasury bill", "t bill", "rate hike", "rate cut", "key rate"}},
	TopicFiscal: {words: setOf(`imf budget tax taxes vat fiscal debt eff bailout sovereign austerity revenue expenditure
		supplementary estimate estimates borrowing restructuring tranche paye`),
		phrases: []string{"article iv", "staff level", "extended fund", "public finance", "government revenue"}},
	TopicFX: {words: setOf(`rupee lkr dollar exchange remittance remittances reserves forex fx appreciates depreciates
		inflow inflows outflow outflows`),
		phrases: []string{"current account", "balance of payments", "exchange rate", "official reserves", "foreign reserves"}},
	TopicMarkets: {words: setOf(`cse aspi sl20 bourse debenture debentures listing ipo bourses equities equity stocks
		shares turnover`),
		phrases: []string{"stock exchange", "rights issue", "watch list", "s p sl20", "foreign investors", "foreign buying", "market capitalisation"}},
	TopicBanking: {words: setOf(`bank banks banking npl npls credit lending loans loan deposit deposits leasing insurance
		insurer microfinance fintech`),
		phrases: []string{"finance company", "finance companies", "non performing", "deposit insurance"}},
	TopicEnergy: {words: setOf(`fuel oil petrol diesel electricity power ceb energy solar wind lpg gas coal port ports
		shipping maritime water tariff renewable cpc grid hydro`),
		phrases: []string{"power cut", "load shedding", "red sea", "hambantota port", "port city"}},
	TopicTrade: {words: setOf(`export exports import imports apparel garment garments manufacturing industrial industry
		factory factories trade fdi bpo`),
		phrases: []string{"trade policy", "free trade", "gsp plus"}},
	TopicTourism: {words: setOf(`tourism tourist tourists hotel hotels arrivals airline airlines leisure resort casino`),
		phrases: []string{"tourist arrivals"}},
	TopicAgri: {words: setOf(`tea rubber coconut paddy rice fertiliser fertilizer plantation plantations harvest
		agriculture agricultural farmers spice cinnamon`),
		phrases: []string{"tea auction"}},
	TopicClimate: {words: setOf(`flood floods flooding cyclone drought landslide landslides monsoon weather disaster
		storm rainfall`),
		phrases: []string{"low pressure", "climate change"}},
	TopicPolitics: {words: setOf(`parliament president minister ministers government govt election elections protest
		protests strike strikes union unions court police opposition cabinet npp jvp slpp sjb sickout curfew corruption`),
		phrases: []string{"public sector", "prime minister", "state of emergency"}},
	TopicCorporate: {words: setOf(`profit profits earnings quarter quarterly acquire acquires acquisition stake merger agm
		ceo chairman appoints appointed launches unveils subsidiary dividend plc holdings`),
		phrases: []string{"net profit", "interim dividend", "annual report"}},
}

// ClassifyTopic returns the topic of a headline (and optional summary, weighted half). Ties go to
// the topic matched earliest in the headline, then to TopicOrder.
func ClassifyTopic(headline, summary string) string {
	scores := map[string]float64{}
	first := map[string]int{}
	add := func(text string, w float64, offset int) {
		toks := Tokens(text)
		joined := " " + strings.Join(toks, " ") + " "
		for topic, rule := range topicRules {
			for pos, t := range toks {
				if rule.words[t] || rule.words[Stem(t)] {
					scores[topic] += w
					if _, ok := first[topic]; !ok || offset+pos < first[topic] {
						first[topic] = offset + pos
					}
				}
			}
			for _, p := range rule.phrases {
				if i := strings.Index(joined, " "+p+" "); i >= 0 {
					scores[topic] += 1.5 * w
					pos := offset + len(strings.Fields(joined[:i]))
					if f, ok := first[topic]; !ok || pos < f {
						first[topic] = pos
					}
				}
			}
		}
	}
	add(headline, 1, 0)
	add(summary, 0.5, 1000)
	best, bestScore := TopicGeneral, 0.0
	for _, topic := range TopicOrder {
		s := scores[topic]
		if s > bestScore || (s == bestScore && s > 0 && first[topic] < first[best]) {
			best, bestScore = topic, s
		}
	}
	return best
}

// Policy themes shown on the geopolitics desk. The names match the earlier feed so saved
// filters keep working, with "Monetary & Rates" added.
const (
	ThemeSovereign = "IMF & Sovereign"
	ThemeMonetary  = "Monetary & Rates"
	ThemeFXTrade   = "FX & Trade"
	ThemeEnergy    = "Energy & Maritime"
	ThemeClimate   = "Climate & Supply"
	ThemeTourism   = "Tourism & Services"
	ThemePolitical = "Political & Policy"
)

// PolicyThemes lists the themes in display order.
var PolicyThemes = []string{ThemeSovereign, ThemeMonetary, ThemeFXTrade, ThemeEnergy, ThemeClimate, ThemeTourism, ThemePolitical}

var topicTheme = map[string]string{
	TopicFiscal: ThemeSovereign, TopicMonetary: ThemeMonetary, TopicFX: ThemeFXTrade, TopicTrade: ThemeFXTrade,
	TopicEnergy: ThemeEnergy, TopicClimate: ThemeClimate, TopicAgri: ThemeClimate, TopicTourism: ThemeTourism,
	TopicPolitics: ThemePolitical,
}

// ThemeFor maps a topic to its policy theme; ok is false for market and company topics.
func ThemeFor(topic string) (string, bool) {
	t, ok := topicTheme[topic]
	return t, ok
}

// ThemeSectors lists the official CSE sectors (GICS industry groups) each theme reaches first.
// They describe transmission channels, not measured sensitivities.
var ThemeSectors = map[string][]string{
	ThemeSovereign: {"Banks", "Diversified Financials", "Capital Goods"},
	ThemeMonetary:  {"Banks", "Diversified Financials", "Real Estate"},
	ThemeFXTrade:   {"Consumer Durables & Apparel", "Food, Beverage & Tobacco", "Materials"},
	ThemeEnergy:    {"Energy", "Transportation", "Utilities"},
	ThemeClimate:   {"Food, Beverage & Tobacco", "Insurance", "Materials"},
	ThemeTourism:   {"Consumer Services", "Transportation", "Capital Goods"},
	ThemePolitical: {"Banks", "Capital Goods", "Diversified Financials"},
}
