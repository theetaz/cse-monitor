// Central glossary of every metric the terminal shows. Plain definitions, the
// formula as computed here, and how to read it. Surfaced as popovers next to
// column headers and KPI cards (components/help/MetricInfo) and as a
// searchable list in the help panel. Educational, not advice.

export type GlossaryGroup =
  | "Price & trading"
  | "Valuation"
  | "Per share"
  | "Profitability"
  | "Balance sheet"
  | "Cash flow"
  | "Growth"
  | "Dividends"
  | "Technical"
  | "Risk"
  | "Intrinsic value"
  | "Ownership"
  | "Market";

export interface GlossaryEntry {
  key: string;
  term: string;
  /** Short name used in tables, when it differs from the term. */
  short?: string;
  group: GlossaryGroup;
  definition: string;
  formula?: string;
  /** How to read the number, caveats and CSE-specific notes. */
  read?: string;
  /** Further reading (Investopedia unless noted). */
  link?: string;
  aliases?: string[];
}

import { glossaryOverlay, t } from "@/lib/i18n";

const inv = (slug: string) => `https://www.investopedia.com/terms/${slug}.asp`;

export const GLOSSARY: GlossaryEntry[] = [
  // ---- Price & trading ----
  {
    key: "price", term: "Last traded price", short: "Price", group: "Price & trading",
    definition: "The price of the most recent trade on the CSE, in LKR.",
    read: "During the session it updates with every poll (about every 15 seconds). After the close it is the last trade of the day, which may differ from the official closing price.",
  },
  {
    key: "change", term: "Change and change %", short: "Chg %", group: "Price & trading", aliases: ["pct", "change %"],
    definition: "How far the price has moved today from the previous session's close.",
    formula: "Change = price − previous close;  Change % = change ÷ previous close × 100",
  },
  {
    key: "volume", term: "Volume", group: "Price & trading",
    definition: "The number of shares traded today.",
    read: "Compare with the stock's usual volume: a large move on thin volume is less meaningful than the same move on heavy volume.",
    link: inv("v/volume"),
  },
  {
    key: "turnover", term: "Turnover", short: "T/O", group: "Price & trading",
    definition: "The LKR value of shares traded today (the sum of price × quantity over all trades).",
    read: "Turnover shows how much money is changing hands, so it compares liquidity across stocks with very different prices better than volume does.",
  },
  {
    key: "trades", term: "Trades", group: "Price & trading",
    definition: "The number of separate trades (executions) today.",
    read: "Many small trades suggest broad retail interest; few large trades suggest institutional or negotiated activity.",
  },
  {
    key: "marketCap", term: "Market capitalisation", short: "Mkt cap", group: "Price & trading", aliases: ["market cap"],
    definition: "The market value of all of a company's issued shares of this class.",
    formula: "Market cap = price × shares in issue",
    link: inv("m/marketcapitalization"),
  },
  {
    key: "vwap", term: "VWAP (volume-weighted average price)", short: "VWAP", group: "Price & trading",
    definition: "The average price paid per share today, weighting each trade by its size.",
    formula: "VWAP = today's turnover ÷ today's volume",
    read: "A price above VWAP means recent trades are dearer than the day's average.",
    link: inv("v/vwap"),
  },
  {
    key: "vwap20", term: "20-session VWAP", short: "VWAP20", group: "Technical",
    definition: "The volume-weighted average price over the last 20 stored sessions.",
    formula: "Σ (typical price × volume) ÷ Σ volume over 20 sessions; typical price = (high + low + close) ÷ 3",
    read: "The gap to VWAP20 shows whether the price is above or below where most recent volume traded.",
  },
  {
    key: "crossing", term: "Crossing (negotiated trade)", short: "Crossing", group: "Price & trading", aliases: ["crossings", "crossingValue"],
    definition: "A trade where the same broker arranges both the buyer and the seller, usually a large block negotiated off the order book and reported to the CSE.",
    read: "Crossings often signal block transfers between institutions or insiders. The value shown is from the CSE per-price breakdown when available, otherwise quantity × last price (an estimate).",
  },
  {
    key: "turnoverSurge", term: "Turnover surge (volume spike)", short: "T/O surge", group: "Technical", aliases: ["volume spike", "turnoverMedian20"],
    definition: "Today's turnover as a multiple of the stock's typical daily turnover.",
    formula: "Today's turnover ÷ median turnover (close × volume) of the previous 20 stored sessions",
    read: "3× or more is unusual activity worth a look; it says nothing about direction.",
  },
  {
    key: "volumeZ", term: "Volume z-score", short: "Vol z", group: "Technical",
    definition: "How many standard deviations the last session's volume was from its 20-session average.",
    formula: "(volume − mean volume) ÷ standard deviation of volume, over 20 sessions",
    read: "Above 2 is unusually heavy volume.",
    link: inv("z/zscore"),
  },

  // ---- Valuation ----
  {
    key: "pe", term: "Price-to-earnings ratio", short: "P/E", group: "Valuation",
    definition: "How many years of the company's current earnings you pay for at today's price.",
    formula: "P/E = price ÷ EPS (trailing twelve months, from the last four quarterly filings)",
    read: "Lower can mean cheaper, or that the market expects earnings to fall. Loss-makers have no meaningful P/E and show n/a. Compare within a sector: banks, plantations and hotels trade on very different multiples.",
    link: inv("p/price-earningsratio"),
  },
  {
    key: "pb", term: "Price-to-book ratio", short: "P/B", group: "Valuation",
    definition: "The price relative to the accounting net assets (book value) behind each share.",
    formula: "P/B = price ÷ NAV per share (latest filing)",
    read: "Below 1 means the market values the company at less than its book equity. Most useful for banks, finance and asset-heavy companies.",
    link: inv("p/price-to-bookratio"),
  },
  {
    key: "ps", term: "Price-to-sales ratio", short: "P/S", group: "Valuation",
    definition: "Market value relative to trailing twelve-month revenue.",
    formula: "P/S = market cap ÷ TTM revenue",
    link: inv("p/price-to-salesratio"),
  },
  {
    key: "pcf", term: "Price to operating cash flow", short: "P/CF", group: "Valuation",
    definition: "Market value relative to the cash the business generated from operations.",
    formula: "Market cap ÷ TTM operating cash flow",
    link: inv("p/price-to-cash-flowratio"),
  },
  {
    key: "earningsYield", term: "Earnings yield", group: "Valuation",
    definition: "The inverse of P/E: earnings per LKR 100 of share price.",
    formula: "EPS ÷ price × 100",
    read: "Useful to compare with Treasury yields: an earnings yield below the risk-free rate leaves little margin for risk.",
    link: inv("e/earningsyield"),
  },
  {
    key: "evToEbit", term: "EV / EBIT (proxy)", group: "Valuation", aliases: ["evToSales"],
    definition: "Enterprise value relative to operating profit. Enterprise value adds debt and subtracts cash, so it values the whole business rather than only the equity.",
    formula: "(market cap + borrowings − cash) ÷ TTM EBIT",
    read: "Marked as a proxy because CSE filings do not always split debt and cash cleanly.",
    link: inv("e/ev-ebit"),
  },
  {
    key: "sectorVerdict", term: "Sector verdict chips", short: "vs sector", group: "Valuation", aliases: ["verdict", "cheap", "fair", "high"],
    definition: "Compares a stock's P/E, P/B or dividend yield with the median of its official CSE sector.",
    formula: "Cheap ≤ 0.8 × sector median;  high ≥ 1.25 × sector median;  fair in between. Medians use one share line per issuer and need at least 5 issuers.",
    read: "Relative valuation only. A stock can be cheap against a sector that is itself expensive. Not a recommendation.",
  },

  // ---- Per share ----
  {
    key: "eps", term: "Earnings per share (TTM)", short: "EPS", group: "Per share", aliases: ["epsTtm"],
    definition: "Profit attributable to ordinary shareholders over the last twelve months, per share.",
    formula: "Sum of the last four quarters' profit to owners ÷ weighted shares in issue",
    read: "TTM smooths out seasonality. A one-off gain in any of the four quarters inflates it.",
    link: inv("e/eps"),
  },
  {
    key: "nav", term: "Net asset value per share", short: "NAV / BVPS", group: "Per share", aliases: ["navps", "bvps", "book value"],
    definition: "Shareholders' equity (assets minus liabilities) per share, from the latest balance sheet.",
    formula: "Equity attributable to owners ÷ shares in issue",
    link: inv("b/bookvaluepershare"),
  },
  {
    key: "dps", term: "Dividends per share (TTM)", short: "DPS", group: "Dividends", aliases: ["dpsTtm"],
    definition: "Cash dividends per share with an ex-date in the last twelve months, adjusted for splits.",
    read: "From CSE dividend announcements (XD dates), not from the financial statements.",
  },
  {
    key: "cfoPerShare", term: "Operating cash flow per share", group: "Per share", aliases: ["fcfPerShare"],
    definition: "Cash generated by operations (or free cash flow after capital spending) per share.",
    formula: "TTM operating cash flow ÷ shares in issue;  free cash flow = operating cash flow − capex",
  },

  // ---- Profitability ----
  {
    key: "roe", term: "Return on equity", short: "ROE", group: "Profitability",
    definition: "Profit generated for each LKR of shareholders' equity.",
    formula: "TTM profit to owners ÷ average equity × 100",
    read: "Above 15% is strong for most CSE companies; very high ROE with little equity may reflect heavy borrowing.",
    link: inv("r/returnonequity"),
  },
  {
    key: "roa", term: "Return on assets", short: "ROA", group: "Profitability",
    definition: "Profit generated per LKR of total assets.",
    formula: "TTM profit ÷ average total assets × 100",
    read: "Banks typically show 1–2%; asset-light businesses much more.",
    link: inv("r/returnonassets"),
  },
  {
    key: "roce", term: "Return on capital employed", short: "ROCE", group: "Profitability",
    definition: "Operating profit relative to the long-term capital (equity plus long-term debt) the business uses.",
    formula: "TTM EBIT ÷ (total assets − current liabilities) × 100",
    link: inv("r/roce"),
  },
  {
    key: "grossMargin", term: "Gross margin", group: "Profitability",
    definition: "Share of revenue left after the direct cost of sales.",
    formula: "(revenue − cost of sales) ÷ revenue × 100",
    link: inv("g/grossmargin"),
  },
  {
    key: "operatingMargin", term: "Operating margin", group: "Profitability",
    definition: "Share of revenue left after operating costs, before interest and tax.",
    formula: "Operating profit ÷ revenue × 100",
    link: inv("o/operatingmargin"),
  },
  {
    key: "netMargin", term: "Net margin", group: "Profitability", aliases: ["pbtMargin", "netMarginPremium"],
    definition: "Share of revenue that ends as profit for shareholders.",
    formula: "TTM profit ÷ TTM revenue × 100 (insurers: ÷ premium; banks: ÷ gross income)",
    link: inv("n/net_margin"),
  },
  {
    key: "costToIncome", term: "Cost-to-income ratio", group: "Profitability",
    definition: "For banks and finance companies: operating expenses as a share of operating income.",
    formula: "Operating expenses ÷ total operating income × 100",
    read: "Lower is more efficient; well-run Sri Lankan banks are often below 40%.",
  },
  {
    key: "nimProxy", term: "Net interest margin (proxy)", short: "NIM", group: "Profitability", aliases: ["niiShare"],
    definition: "For lenders: net interest income relative to interest-earning assets.",
    formula: "TTM net interest income ÷ average total assets × 100 (a proxy: filings do not separate earning assets)",
    link: inv("n/netinterestmargin"),
  },
  {
    key: "dupont", term: "DuPont analysis", short: "DuPont", group: "Profitability", aliases: ["equityMultiplier", "assetTurnover"],
    definition: "Splits ROE into three drivers: how profitable sales are, how hard assets work, and how much leverage is used.",
    formula: "ROE = net margin × asset turnover × equity multiplier = (profit ÷ revenue) × (revenue ÷ assets) × (assets ÷ equity)",
    link: inv("d/dupontanalysis"),
  },

  // ---- Balance sheet ----
  {
    key: "currentRatio", term: "Current ratio", group: "Balance sheet", aliases: ["quickRatio", "cashRatio"],
    definition: "Short-term assets available to cover short-term liabilities.",
    formula: "Current assets ÷ current liabilities;  quick ratio excludes inventory;  cash ratio uses cash only",
    read: "Below 1 can signal pressure to meet near-term obligations.",
    link: inv("c/currentratio"),
  },
  {
    key: "liabilitiesToEquity", term: "Liabilities to equity (leverage)", short: "D/E", group: "Balance sheet", aliases: ["debtToEquity", "equityToAssets"],
    definition: "How much the company owes relative to what shareholders own.",
    formula: "Total liabilities ÷ equity",
    read: "Banks and finance companies are naturally highly leveraged; compare within the sector.",
    link: inv("d/debtequityratio"),
  },
  {
    key: "interestCover", term: "Interest cover", group: "Balance sheet",
    definition: "How many times operating profit covers interest expense.",
    formula: "EBIT ÷ finance cost",
    read: "Below about 2× leaves little room if profits fall or rates rise.",
    link: inv("i/interestcoverageratio"),
  },
  {
    key: "loansToDeposits", term: "Loans to deposits", group: "Balance sheet", aliases: ["loansToAssets"],
    definition: "For banks: how much of the deposit base is lent out.",
    formula: "Loans and advances ÷ customer deposits × 100",
  },
  {
    key: "inventoryDays", term: "Inventory turnover and days", group: "Balance sheet", aliases: ["inventoryTurnover"],
    definition: "How quickly stock is sold.",
    formula: "Inventory turnover = cost of sales ÷ average inventory;  days = 365 ÷ turnover",
  },

  // ---- Cash flow ----
  {
    key: "fcfYield", term: "Free cash flow yield", group: "Cash flow", aliases: ["fcfMargin"],
    definition: "Free cash flow relative to market value (yield) or to revenue (margin).",
    formula: "Free cash flow = operating cash flow − capital expenditure;  yield = FCF ÷ market cap × 100",
    link: inv("f/freecashflowyield"),
  },
  {
    key: "cashConversion", term: "Cash conversion", group: "Cash flow",
    definition: "How much of reported profit turns into operating cash.",
    formula: "Operating cash flow ÷ profit",
    read: "Persistently below 1 deserves a look at receivables and inventory.",
  },
  {
    key: "capexToCfo", term: "Capex to operating cash flow", group: "Cash flow", aliases: ["capexToRevenue"],
    definition: "Share of operating cash reinvested in fixed assets.",
    formula: "Capital expenditure ÷ operating cash flow × 100",
  },

  // ---- Growth ----
  {
    key: "epsGrowth", term: "EPS growth (YoY)", short: "EPS YoY", group: "Growth", aliases: ["epsYoy", "epsYoyPct", "profitGrowth"],
    definition: "Change in trailing twelve-month EPS against the same measure a year earlier.",
    formula: "(TTM EPS ÷ TTM EPS a year ago − 1) × 100",
    read: "Shown as n/a when the earlier figure is negative or missing, since a percentage change is then meaningless.",
  },
  {
    key: "revenueGrowth", term: "Revenue growth (YoY)", group: "Growth", aliases: ["cfoGrowth"],
    definition: "Change in trailing twelve-month revenue against a year earlier.",
    formula: "(TTM revenue ÷ TTM revenue a year ago − 1) × 100",
  },
  {
    key: "navGrowth", term: "NAV per share growth", short: "NAV YoY", group: "Growth", aliases: ["navYoy", "navYoyPct"],
    definition: "Change in book value per share over a year: a measure of value compounding for shareholders.",
    formula: "(NAV per share ÷ NAV per share a year ago − 1) × 100",
  },
  {
    key: "returns", term: "Price returns (1W to 1Y)", short: "Return", group: "Technical", aliases: ["return1W", "return1M", "return3M", "return6M", "return1Y"],
    definition: "Percentage change in the price over the period, from stored daily closes.",
    formula: "(last close ÷ close at the start of the period − 1) × 100",
    read: "Price only: dividends are not added back.",
  },

  // ---- Dividends ----
  {
    key: "dividendYield", term: "Dividend yield", short: "DY", group: "Dividends", aliases: ["dy"],
    definition: "Cash dividends received over the last year as a percentage of today's price.",
    formula: "DPS (trailing twelve months) ÷ price × 100",
    read: "A very high yield may mean the price has fallen on doubts about future dividends. Check payout ratio and dividend consistency.",
    link: inv("d/dividendyield"),
  },
  {
    key: "payout", term: "Payout ratio", group: "Dividends", aliases: ["retention"],
    definition: "Share of earnings paid out as dividends.",
    formula: "DPS ÷ EPS × 100",
    read: "Above 100% means dividends exceed earnings, which is not sustainable for long.",
    link: inv("p/payoutratio"),
  },
  {
    key: "dividendConsistency", term: "Dividend consistency", group: "Dividends", aliases: ["dividendStreak"],
    definition: "How many of the recent financial years paid a dividend, and the current unbroken streak.",
  },

  // ---- Technical ----
  {
    key: "rsi", term: "Relative Strength Index (14)", short: "RSI", group: "Technical", aliases: ["rsi14"],
    definition: "A 0–100 momentum gauge comparing the size of recent up-days with recent down-days.",
    formula: "RSI = 100 − 100 ÷ (1 + RS);  RS = average gain ÷ average loss over 14 sessions (Wilder smoothing)",
    read: "Above 70 is conventionally 'overbought', below 30 'oversold'. In strong trends RSI can stay extreme for weeks; treat it as context, not a signal.",
    link: inv("r/rsi"),
  },
  {
    key: "sma", term: "Simple moving average (50 / 200)", short: "SMA", group: "Technical", aliases: ["sma50", "sma200", "sma50Gap", "sma200Gap"],
    definition: "The average closing price over the last 50 or 200 sessions.",
    formula: "SMA(n) = sum of the last n closes ÷ n;  gap % = (price ÷ SMA − 1) × 100",
    read: "Price above a rising 200-day average is the classic definition of a long-term uptrend.",
    link: inv("s/sma"),
  },
  {
    key: "goldenCross", term: "Golden cross and death cross", short: "MA cross", group: "Technical", aliases: ["crossState", "deathCross", "cross"],
    definition: "A golden cross is when the 50-day average rises above the 200-day average; a death cross is the reverse.",
    read: "Lagging by construction: it confirms a trend that has already run. Shown for crosses in the last 20 sessions.",
    link: inv("g/goldencross"),
  },
  {
    key: "macd", term: "MACD", group: "Technical", aliases: ["macdHist"],
    definition: "Moving Average Convergence Divergence: the gap between a fast and a slow exponential average, compared with its own signal line.",
    formula: "MACD = EMA(12) − EMA(26);  signal = EMA(9) of MACD;  histogram = MACD − signal",
    read: "A rising histogram means momentum is improving.",
    link: inv("m/macd"),
  },
  {
    key: "atr", term: "Average true range (14) %", short: "ATR %", group: "Technical", aliases: ["atr14Pct"],
    definition: "Typical daily price range, as a percentage of price: a volatility measure.",
    formula: "ATR = 14-session average of max(high − low, |high − previous close|, |low − previous close|);  ATR % = ATR ÷ price × 100",
    link: inv("a/atr"),
  },
  {
    key: "bollinger", term: "Bollinger %B", short: "%B", group: "Technical", aliases: ["bollingerPctB"],
    definition: "Where the price sits within its Bollinger bands (20-day average ± 2 standard deviations).",
    formula: "%B = (price − lower band) ÷ (upper band − lower band) × 100",
    read: "0 is at the lower band, 100 at the upper band; values outside 0–100 are outside the bands.",
    link: inv("b/bollingerbands"),
  },
  {
    key: "range52w", term: "52-week high, low and position", short: "52W", group: "Technical", aliases: ["high52w", "low52w", "pos52w"],
    definition: "The highest and lowest prices over the last year, and where the last close sits between them.",
    formula: "Position = (close − 52W low) ÷ (52W high − 52W low) × 100",
    read: "From stored daily highs and lows (closes when a session has none).",
    link: inv("1/52weekhighlow"),
  },
  {
    key: "supportResistance", term: "Support and resistance", group: "Technical", aliases: ["support", "resistance", "round level"],
    definition: "Price levels where buying (support) or selling (resistance) has repeatedly appeared. Round numbers such as LKR 100 often act as psychological levels.",
    read: "Level alerts in the Alerts desk fire when the price breaks a level you choose.",
    link: inv("s/support"),
  },

  // ---- Risk ----
  {
    key: "beta", term: "Beta (1 year vs ASPI)", short: "Beta", group: "Risk", aliases: ["beta1y"],
    definition: "How much the stock has tended to move when the All Share Price Index moves.",
    formula: "Covariance(stock returns, ASPI returns) ÷ variance(ASPI returns), daily returns over a year",
    read: "1 moves with the market; above 1 amplifies it; below 1 is more defensive. Thinly traded stocks often show a low beta simply because they rarely trade.",
    link: inv("b/beta"),
  },
  {
    key: "riskFree", term: "Risk-free rate", group: "Risk", aliases: ["treasury yield"],
    definition: "The return on Sri Lankan government Treasury securities, used as the baseline return an investment must beat.",
    read: "Taken from the CBSL secondary-market yield of the Treasury bond closest to five years (or the 12-month bill).",
    link: inv("r/risk-freerate"),
  },
  {
    key: "costOfEquity", term: "Cost of equity", group: "Risk", aliases: ["equity risk premium", "discount rate"],
    definition: "The return shareholders demand for owning the shares, used to discount future cash flows.",
    formula: "Risk-free rate + equity risk premium (a fixed assumption, shown with the DCF)",
    link: inv("c/costofequity"),
  },

  // ---- Intrinsic value ----
  {
    key: "graham", term: "Graham number", group: "Intrinsic value", aliases: ["grahamNumber"],
    definition: "Benjamin Graham's ceiling for a defensive investor: the most to pay given current earnings and book value.",
    formula: "√(22.5 × EPS × NAV per share)  (22.5 = a P/E of 15 × a P/B of 1.5)",
    read: "Only defined for profitable companies with positive book value. A heuristic, not a fair-value estimate.",
    link: inv("g/graham-number"),
  },
  {
    key: "grahamIntrinsic", term: "Graham intrinsic value (revised formula)", group: "Intrinsic value",
    definition: "Graham's growth formula, rescaled to Sri Lankan interest rates.",
    formula: "V = EPS × (8.5 + 2g) × 4.4 ÷ Y;  g = expected growth % a year, Y = current CBSL bond yield %",
    read: "Very sensitive to the growth estimate g.",
    link: inv("b/benjamingraham"),
  },
  {
    key: "marginOfSafety", term: "Margin of safety", short: "MOS", group: "Intrinsic value",
    definition: "How far the price is below an estimate of value.",
    formula: "(value − price) ÷ value × 100",
    read: "Positive means the price is below the estimate. The estimate itself can be wrong; that is why a margin is wanted.",
    link: inv("m/marginofsafety"),
  },
  {
    key: "dcf", term: "Discounted cash flow (DCF)", short: "DCF", group: "Intrinsic value",
    definition: "Values a company as the present value of the cash it is expected to generate.",
    formula: "Value = Σ FCFₜ ÷ (1 + r)ᵗ + terminal value ÷ (1 + r)ⁿ;  terminal value = FCFₙ × (1 + g) ÷ (r − g)",
    read: "The scenarios show how much the answer moves with growth and discount-rate assumptions.",
    link: inv("d/dcf"),
  },
  {
    key: "earningsPower", term: "Earnings power value", group: "Intrinsic value", aliases: ["earningsPowerValue"],
    definition: "The value of current, sustainable earnings with no growth assumed.",
    formula: "Average annual EPS ÷ cost of equity",
    link: inv("e/earnings-power-value"),
  },

  // ---- Ownership ----
  {
    key: "foreignHolding", term: "Foreign holding", short: "Foreign %", group: "Ownership", aliases: ["foreignPct"],
    definition: "Share of the issued shares held by foreign investors.",
  },
  {
    key: "freeFloat", term: "Free float", short: "Float %", group: "Ownership", aliases: ["floatPct"],
    definition: "Share of the issued shares available for public trading (not held by directors, parents or strategic holders).",
    read: "Here a proxy from the top-20 shareholder list. A low float makes prices easier to move.",
    link: inv("f/floating-stock"),
  },
  {
    key: "directorDealing", term: "Director dealings", group: "Ownership",
    definition: "Purchases or sales of shares by company directors, disclosed to the CSE.",
    read: "Clusters of director buying are often read as confidence, but directors sell for many personal reasons.",
  },

  // ---- Market ----
  {
    key: "aspi", term: "All Share Price Index (ASPI)", short: "ASPI", group: "Market",
    definition: "The CSE's broad index of every listed share, weighted by market capitalisation.",
  },
  {
    key: "sl20", term: "S&P Sri Lanka 20", short: "S&P SL20", group: "Market",
    definition: "An index of 20 large, liquid CSE companies maintained by S&P Dow Jones Indices; the basket is reviewed twice a year.",
  },
  {
    key: "breadth", term: "Market breadth", group: "Market", aliases: ["advancers", "decliners"],
    definition: "The number of stocks rising against the number falling today.",
    read: "An index rising while most stocks fall means a few large companies are carrying it.",
    link: inv("b/breadthindicator"),
  },
  {
    key: "ttm", term: "Trailing twelve months (TTM)", short: "TTM", group: "Market",
    definition: "The sum (for flows such as profit) of the last four reported quarters.",
    read: "CSE companies file quarterly interim statements; TTM figures update as each new quarter is parsed.",
    link: inv("t/ttm"),
  },
];

const byKey = new Map<string, GlossaryEntry>();
for (const e of GLOSSARY) {
  byKey.set(e.key.toLowerCase(), e);
  for (const a of e.aliases ?? []) byKey.set(a.toLowerCase(), e);
}

/** Looks up an entry by key or alias (case-insensitive). */
export function glossaryEntry(key: string | undefined): GlossaryEntry | undefined {
  if (!key) return undefined;
  return byKey.get(key.toLowerCase());
}

/**
 * The entry in the UI language: translated term, definition, formula and
 * reading notes from src/locales/<lang>/glossary.json, English otherwise.
 * Keys, groups, links and aliases are unchanged. Call from a component that
 * uses useT() so it re-renders on a language change.
 */
export function localizeEntry(e: GlossaryEntry): GlossaryEntry {
  const tr = glossaryOverlay()[e.key];
  if (!tr) return e;
  return {
    ...e,
    term: tr.term ?? e.term,
    short: tr.short ?? e.short,
    definition: tr.definition ?? e.definition,
    formula: e.formula === undefined ? undefined : (tr.formula ?? e.formula),
    read: e.read === undefined ? undefined : (tr.read ?? e.read),
  };
}

/** The group name in the UI language. */
export function glossaryGroupLabel(group: GlossaryGroup): string {
  return t(`help.groups.${group}`);
}

/**
 * Case-insensitive search over terms, short names, aliases and definitions,
 * in English and in the UI language.
 */
export function searchGlossary(query: string): GlossaryEntry[] {
  const q = query.trim().toLowerCase();
  if (!q) return GLOSSARY;
  const score = (e: GlossaryEntry) => {
    const l = localizeEntry(e);
    const names = [e.term, l.term, e.short ?? "", l.short ?? "", e.key, ...(e.aliases ?? [])].map((s) => s.toLowerCase());
    if (names.some((n) => n === q)) return 0;
    if (names.some((n) => n.startsWith(q))) return 1;
    if (names.some((n) => n.includes(q))) return 2;
    const texts = [e.definition, l.definition, e.formula ?? "", l.formula ?? ""].map((s) => s.toLowerCase());
    if (texts.some((s) => s.includes(q))) return 3;
    return 9;
  };
  return GLOSSARY.map((e) => [e, score(e)] as const)
    .filter(([, s]) => s < 9)
    .sort((a, b) => a[1] - b[1])
    .map(([e]) => e);
}
