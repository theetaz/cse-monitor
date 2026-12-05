# Phase 4 data sources and findings (items 4.1, 4.4, 4.6)

Investigation date: 5 December 2026. This note records what was checked,
what the terms say, and what was built or deliberately left out for matrix
rows C11, MA11, MA12, MA18, X8 and O3 of `FEATURE_GAP_ANALYSIS.md`.

## C11 Order-book depth and buy/sell volume: not built

### What the public site does

Seven requests were used (front page, company profile page, three page
scripts, one `orderBook` call, the disclaimer page).

- The company profile page of www.cse.lk calls `POST /api/orderBook` with
  form field `symbol`. The response has `reqOrderBookTotal`
  (`totalBids`, `totalAsks`: total quantity on each side) and
  `reqOrderBook`, a list of price levels with `buySell` (1 bid, 2 ask),
  `priceLevel`, `price`, `quantity` and `splits` (order count).
- The page only requests and renders the order book for **signed-in users**:
  the component checks a stored login before calling `loadOrderBookData`,
  and anonymous visitors never see the depth tables.
- Called without a login, the endpoint answered with the two side totals and
  a single bid level (one request, symbol JKH.N0000, market closed). The full
  ladder is evidently reserved for registered users.
- No other endpoint in the profile page scripts returns depth or buy/sell
  volume. `daysTrade` and `historicalTrades` are trade prints, not orders.

### What the terms say

The site's Terms and Conditions of Use (https://www.cse.lk/disclaimer) state:

- Content may be viewed and one copy printed "for your own personal,
  noncommercial use"; it may not be copied, stored "in an electronic
  retrieval system", republished or redistributed.
- "CSE prohibits caching ... of Content available through its site."
- Data may not be "exploited ... through the use of any artificial
  intelligence systems" for commercial purposes.

### Decision

Not built. The full depth ladder is a signed-in feature; collecting it
centrally would mean either using one person's CSE login on behalf of every
user of this deployment or relying on an anonymous response that the site's
own page never shows. Both go against the intent of the gate, and storing a
time series of the book is the kind of electronic retrieval the terms rule
out. Polling every symbol during the session would also add several hundred
requests a sweep to cse.lk.

What would make it buildable: a licensed market-data feed (CSE sells
real-time data to vendors) or written permission from CSE. If the owner
decides that the anonymous side totals are acceptable for a personal,
single-user deployment, the smallest version is an on-demand, per-symbol
"bid quantity versus ask quantity" readout for watchlist symbols during
market hours through `cse.SharedLimiter()`, without storing history.

## MA11 World markets and FX board: built

| Item | Source | Licence / terms | Frequency |
|---|---|---|---|
| USD, EUR, GBP, JPY, CNY, AUD, CAD, CHF, SGD against LKR | CBSL telegraphic transfer buying and selling rates (`/cbsl_custom/exratestt/exrates_resultstt.php`), mid shown | Official public statistics | Daily, 1 request |
| INR/LKR | Derived: CBSL TT USD mid ÷ FRED `DEXINUS` on the same date, labelled "derived" | Public domain (Federal Reserve H.10) | Weekly release |
| S&P 500, Nasdaq Composite, DJIA, Nikkei 225, VIX | FRED CSV (`SP500`, `NASDAQCOM`, `DJIA`, `NIKKEI225`, `VIXCLS`) | Shown with attribution as FRED permits; index owners hold copyright | Daily |
| India share prices | FRED `SPASTT01INM661N` (OECD MEI, 2015=100) | OECD data, attribution | Monthly |
| Gold, silver, Brent (monthly) | World Bank Pink Sheet | CC BY 4.0 | Monthly |
| Brent (daily) | Existing `fred.brent_usd_bbl` series (macro-external job) | Public domain (EIA) | Daily |

Gaps, listed in the UI with the reason: Pakistan KSE-100, Bangladesh DSEX,
Vietnam VN-Index, daily Nifty/Sensex (exchange terms forbid automated
extraction), PKR/BDT/VND against LKR (not in the CBSL TT list or FRED H.10),
daily gold (LBMA prices are licensed), FTSE 100, DAX, Hang Seng and Shanghai
(not on FRED).

## MA12 Food prices and tourism: built

| Item | Source | Notes |
|---|---|---|
| Tourist arrivals, monthly | CBSL Weekly Economic Indicators, "Highlights of the Week" sentence "Tourist arrivals recorded N in Month YYYY, compared to ..." | Each mention yields the month, the previous month and the same month a year earlier. Months never stated stay missing. |
| CCPI food and non-food inflation | Same page, "Food and Non-Food inflation recorded X per cent and Y per cent", dated by the CCPI headline sentence | |
| Retail food prices, Colombo City | WFP food prices for Sri Lanka on HDX (CC BY-IGO) | The dataset currently ends in September 2025; the UI marks it stale with the as-of date. |
| World prices of tea (Colombo auction), rubber, coconut oil, palm oil, rice, wheat, sugar | World Bank Pink Sheet (CC BY 4.0) | Monthly averages in US dollars. |

Not machine-readable, so not shown: the WEI food price tables (Pettah,
Dambulla, Narahenpita wholesale and retail prices; the PDF text layer splits
labels from numbers), the CBSL daily price report and HARTI bulletins (PDF),
SLTDA arrivals by country (PDF), DCS weekly retail prices (PDF).

## MA18 Trade partners: built

UN Comtrade public preview API (no key), reporter Sri Lanka (M49 144):
annual exports and imports by partner (`cmdCode=TOTAL`) and by HS chapter
(`cmdCode=AG2`), for the newest reported year and the year before. The API
rate-limits bursts (HTTP 429 "try again in 2 seconds"); the client waits
2 s between requests and retries a 429 after the server's hint.

Product-to-company links are editorial: an HS chapter links only to listed
companies whose core business is that product (tea plantations for chapter
09, apparel makers for 61 and 62, rubber growers and glove makers for 40,
Lanka IOC for 27, vehicle dealers for 87, and so on), filtered to symbols
listed today and ordered by market capitalisation. Chapters without a clear
listed producer (machinery, electronics, pharmaceuticals) have no link. The
UI labels the mapping as editorial and not measured exposure.

## X8 Broker ratings: manual private notes

Sri Lankan stockbrokers distribute equity research to their clients (for
example Capital Alliance's research platform is for CAL investors). No
public, structured and licensed feed of ratings or target prices was found;
the third-party sites that publish "buy" labels are not licensed brokers or
investment advisers. Ingesting broker PDFs would also mean redistributing
client research.

Built instead: each user can record broker calls they receive (broker,
rating, target, price at call, date, horizon, source link, note). The calls
are private to the user (table `broker_calls`, scoped by user id), shown on
the stock profile with upside to target and the move since the call, and
labelled "not verified and not advice".

## O3 Per-stock foreign holding: built (daily, from collection start)

| Item | Detail |
|---|---|
| Source | CSE "Daily Market Movements" report, listed by `POST https://www.cse.lk/api/cseDailyNew` and downloaded from `cdn.cse.lk/upload_report_file/…pdf` |
| What is read | Section 02 (per-security trading summary: board, close, turnover, last traded date, CDS quantity and **Foreign Holding** in shares) and section 05 (listed shares per company) |
| Published | Each trading day after the close; the six reports checked were uploaded between 16:27 and 17:12 Asia/Colombo |
| Retention | `cseDailyNew` lists only the latest six reports and CSE keeps no public archive, so history exists only from the day collection started (first stored report: 27 November 2026) |
| Size | About 25 MB and 290 security rows per report; downloads are capped at 80 MB |
| Requests | `foreign-holdings` runs every 30 minutes from 17:00 to 20:59 on trading days and `foreign-holdings-catchup` at 08:45 and on start; each run makes at most one list request plus one PDF per report not yet stored, through `cse.SharedLimiter()`, and none once the day's report is stored |

How the figure is built:

- The PDF is converted with `pdftotext -layout` and sections 02 and 05 are
  parsed. Rows wrapped over several lines and rows with missing columns are
  handled; a report with fewer than 100 rows is rejected as truncated.
- Rows carry only a short name, so each is mapped to a symbol: a manual
  override, then same-day turnover and close against the trade summary,
  then the symbol used for that name in earlier reports, then name plus
  listed shares against the security master, then a unique listed-share
  count, then name alone. Unmatched rows are stored with the reason. On
  the six reports collected, 1,745 of 1,746 rows were mapped.
- Foreign % = foreign shares ÷ listed shares (section 05), not ÷ CDS
  quantity. Quality flags: `negative` (CSE prints a negative holding; the %
  is withheld), `exceeds_listed`, `no_listed`, and `above_cds` (foreign
  shares above the CDS quantity, which happens for stocks with large
  holdings outside the CDS; the % is still shown).
- Net foreign flow = day-over-day change in foreign shares × that day's
  close, summed over 1, 5 or 20 stored reports. A change in listed shares
  (split, bonus, rights) is treated as a corporate action and left out.
  Holdings move when trades settle and with off-market transfers, so the
  sum does not equal the foreign purchases minus sales in CSE's market
  summary (on 4 December 2026: −LKR 56.8 million against +LKR 11.1 million).
- The stock profile, screener and capital line use this figure when the
  latest row is at most 10 days old and fall back to the quarterly top-20
  lower bound otherwise; every value carries its source (`cse_daily` or
  `top20_estimate`) and as-of date.

Terms: the same Terms and Conditions of Use apply (see C11 above). They
allow personal, non-commercial viewing and forbid storing CSE content "in
an electronic retrieval system", caching it, and republishing or
redistributing it. Collecting and storing these figures is therefore
suitable only for a private, self-hosted deployment. Republishing them
publicly, through a deployment open to others or the API, needs written
permission from CSE. The public company pages (`/c/{symbol}`) do not show
them.
