// Package worldmkt ingests world markets, FX, commodity, food price, tourism
// and trade-partner data for Sri Lanka from lawful, free, public sources and
// builds the read views served by the API (roadmap items 4.4: MA11, MA12,
// MA18).
//
// Sources, all fetched centrally by the Go backend on a daily, weekly or
// monthly schedule (never from the browser):
//
//   - CBSL telegraphic-transfer buying and selling rates of nine major
//     currencies against the rupee (cbsl.gov.lk exchange-rate lookup).
//   - FRED CSV downloads (Federal Reserve Bank of St. Louis): US and Japanese
//     equity indices, VIX, INR per USD (H.10) and the OECD monthly share price
//     index for India.
//   - World Bank Commodity Price Data ("Pink Sheet", CC BY 4.0): monthly
//     gold, tea (Colombo auction), rice, wheat, sugar, palm and coconut oil
//     and natural rubber prices.
//   - WFP food prices for Sri Lanka on HDX (CC BY-IGO): monthly retail prices
//     of staples in Colombo.
//   - The "Highlights of the Week" page of the CBSL Weekly Economic
//     Indicators: monthly tourist arrivals and CCPI food inflation.
//   - UN Comtrade public preview API: Sri Lanka's annual exports and imports
//     by partner and by HS chapter.
//
// Gaps are reported explicitly (see Gaps) where no lawful machine-readable
// source was found. No value is ever invented: a missing value is null with a
// reason.
package worldmkt
