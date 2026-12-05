# Data spot check: parsed filings against the PDFs

Checked on 2026-12-05 against the September 2026 interim filings and the year-end filings that
the trailing figures use. Prices are the stored closes of Friday 2026-12-04. App values come from
`filings.Derive` on the stored facts after the fixes on `feature/p2-quality` (parser version 7,
offline recheck); filing values were read from the PDFs on the pages given.

## Method

- 20 companies: JKH, COMB, HNB, DIAL, LOLC, CTC, HAYL, SAMP and 12 smaller or differently laid out
  companies (two banks, finance companies, an insurer, plantations, a tobacco and a distillery
  company, a lender with an insurance arm, and an OCR'd filing).
- For each: the latest quarter's revenue (gross or interest income for lenders) and profit
  attributable to owners, the TTM EPS with each printed component, NAV per share, and the three
  multiples. TTM EPS = year-to-date EPS + last full-year EPS − the prior year's year-to-date EPS.
- P/E, P/B and dividend yield are arithmetic on the stored price, the derived EPS and NAV, and
  the dividends declared in the last 12 months (DPS); they were recomputed by hand.
- Pages are 1-based PDF pages: the income statement page for the flow figures and the balance
  sheet or per-share note page for NAV.

## Systematic errors found and fixed

| Problem | Companies seen | Fix (commit) |
|---|---|---|
| Period headers wrapped over two lines read as quarters | BFL | `eec6818` |
| "Annualised EPS" read as EPS | JXG | `eec6818` |
| Per-share figures printed before a share split | UML, GREG, YORK, PEG, BFL, CDB | `30947aa` |
| 1,000× unit jumps between filings ("Rs." over Rs '000, or no unit) | DOCK, KGAL, MGT; facts needing review for reasons other than OCR fell from 934 to 587 in the test database | `efdbd4d` |
| "Other comprehensive income" heading ended the income statement early | WATA | `18b79ee` |
| Gross turnover incl. excise preferred over IFRS revenue | CTC, DIST, RCL and 12 others | `18b79ee` |
| Lender with an insurance arm read as an insurer | PLC | `18b79ee` |
| A quarter-old reported NAV preferred over newer equity | HAYL | `c160931` |
| Re-checks dropped the OCR flag and promoted OCR facts to verified | all OCR'd filings | `b8645d7` |
| Dividend dated by the notice's last edit, not its publication | COMB | `059c01f` |
| Comparative EPS misprint preferred over the first report | RENU | `84d25c1` |
| Undated "Year ended" column dated at the interim period end | MGT and 15 others | `4fd79ff` |
| P/E of 200+ from near-zero earnings shown as a number | MSL (742), KGAL (202) | `84d25c1` (withheld with reason) |

## Results

| Company | Field | App value | Filing value | Page | Verdict |
|---|---|---|---|---|---|
| JKH | revenue, Jul–Sep 2026 (group) | 142,089m | 142,089m | p9 | match |
|  | profit to owners, Jul–Sep 2026 | 5,170m | 5,170m | p9 | match |
|  | EPS TTM | 1.02 | 0.3 + 0.77 − 0.05 = 1.02 | p9, FY p5 | match |
|  | NAV per share | 23.60 | 23.60 | p11 | match |
|  | P/E | 18.24 | 18.60 ÷ 1.02 | derived | arithmetic checked |
|  | P/B | 0.79 | 18.60 ÷ 23.60 | derived | arithmetic checked |
|  | DY % | 1.61 | DPS 0.30 ÷ 18.60 | dividend notices | arithmetic checked |
| COMB | gross income, Jul–Sep 2026 (group) | 109,627m | 109,627m | p6 | match |
|  | profit to owners, Jul–Sep 2026 | 16,441m | 16,441m | p6 | match |
|  | EPS TTM | 38.89 | 31.08 + 36.86 − 29.05 = 38.89 | p6, FY p5 | match |
|  | NAV per share | 224.63 | 224.63 | p11 | match |
|  | P/E | 5.43 | 211.00 ÷ 38.89 | derived | arithmetic checked |
|  | P/B | 0.94 | 211.00 ÷ 224.63 | derived | arithmetic checked |
|  | DY % | 4.98 | DPS 10.50 ÷ 211.00 | dividend notices | arithmetic checked |
| HNB | gross income, Jul–Sep 2026 (group) | 92,203m | 92,203m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 10,531m | 10,531m | p3 | match |
|  | EPS TTM | 81.35 | 56.11 + 83.23 − 57.99 = 81.35 | p3, FY p4 | match |
|  | NAV per share | 554.63 | 554.63 | p6 | match |
|  | P/E | 4.92 | 400.25 ÷ 81.35 | derived | arithmetic checked |
|  | P/B | 0.72 | 400.25 ÷ 554.63 | derived | arithmetic checked |
|  | DY % | 3.75 | DPS 15.00 ÷ 400.25 | dividend notices | arithmetic checked |
| DIAL | revenue, Jul–Sep 2026 (group) | 48,537m | 48,537m | p5 | match |
|  | profit to owners, Jul–Sep 2026 | 9,243m | 9,243m | p5 | match |
|  | EPS TTM | 3.74 | 3.1 + 2.26 − 1.62 = 3.74 | p4, FY p4 | match |
|  | NAV per share | 9.99 | 9.99 | p3 | match |
|  | P/E | 12.62 | 47.20 ÷ 3.74 | derived | arithmetic checked |
|  | P/B | 4.72 | 47.20 ÷ 9.99 | derived | arithmetic checked |
|  | DY % | 7.63 | DPS 3.60 ÷ 47.20 | dividend notices | arithmetic checked |
| LOLC | revenue, Jul–Sep 2026 (group) | 127,460m | 127,460m | p4 | match |
|  | profit to owners, Jul–Sep 2026 | 8,884m | 8,884m | p4 | match |
|  | EPS TTM | 70.01 | 31.7 + 65.02 − 26.71 = 70.01 | p4, FY p4 | match |
|  | NAV per share | 886.62 | 886.62 | p3 | match |
|  | P/E | 5.77 | 404.25 ÷ 70.01 | derived | arithmetic checked |
|  | P/B | 0.46 | 404.25 ÷ 886.62 | derived | arithmetic checked |
|  | DY % | - | no dividends in 12 months | dividend notices | arithmetic checked |
| CTC | revenue, Jul–Sep 2026 (company) | 17,546m | 17,546m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 7,576m | 7,576m | p3 | match |
|  | EPS TTM | 161.08 | 117.28 + 155.54 − 111.74 = 161.08 | p3, FY p3 | match |
|  | NAV per share | 57.10 | 57.10 | p4 | match |
|  | P/E | 11.36 | 1830.25 ÷ 161.08 | derived | arithmetic checked |
|  | P/B | 32.05 | 1830.25 ÷ 57.10 | derived | arithmetic checked |
|  | DY % | 8.83 | DPS 161.54 ÷ 1830.25 | dividend notices | arithmetic checked |
| | *note* | | Revenue is now the IFRS revenue line (17,546m), not gross turnover including excise (56,623m). | | |
| HAYL | revenue, Jul–Sep 2026 (group) | 178,688m | 178,688m | p2 | match |
|  | profit to owners, Jul–Sep 2026 | 3,963m | 3,963m | p2 | match |
|  | EPS TTM | 23.07 | 9.55 + 18.71 − 5.19 = 23.07 | p2, FY p2 | match |
|  | NAV per share | 153.11 | 153.11 | p19 | match |
|  | P/E | 9.95 | 229.50 ÷ 23.07 | derived | arithmetic checked |
|  | P/B | 1.50 | 229.50 ÷ 153.11 | derived | arithmetic checked |
|  | DY % | 2.61 | DPS 6.00 ÷ 229.50 | dividend notices | arithmetic checked |
| | *note* | | NAV is now owners' equity at 30 Sep ÷ shares (153.11); it used the June reported NAV (148.27). | | |
| SAMP | gross income, Jul–Sep 2026 (group) | 67,550m | 67,550m | p5 | match |
|  | profit to owners, Jul–Sep 2026 | 8,677m | 8,677m | p5 | match |
|  | EPS TTM | 30.66 | 22.63 + 27.77 − 19.74 = 30.66 | p5, FY p6 | match |
|  | NAV per share | 173.18 | 173.18 | p8 | match |
|  | P/E | 4.83 | 148.00 ÷ 30.66 | derived | arithmetic checked |
|  | P/B | 0.85 | 148.00 ÷ 173.18 | derived | arithmetic checked |
|  | DY % | 6.96 | DPS 10.30 ÷ 148.00 | dividend notices | arithmetic checked |
| ACL | revenue, Jul–Sep 2026 (group) | 14,304m | 14,304m | p2 | match |
|  | profit to owners, Jul–Sep 2026 | 1,469m | 1,469m | p2 | match |
|  | EPS TTM | 9.44 | 4.61 + 9.13 − 4.3 = 9.44 | p2, FY p2 | match |
|  | NAV per share | 55.46 | 55.46 | p5 | match |
|  | P/E | 10.33 | 97.50 ÷ 9.44 | derived | arithmetic checked |
|  | P/B | 1.76 | 97.50 ÷ 55.46 | derived | arithmetic checked |
|  | DY % | 0.62 | DPS 0.60 ÷ 97.50 | dividend notices | arithmetic checked |
| AEL | revenue, Jul–Sep 2026 (group) | 20,387m | 20,387m | p2 | match |
|  | profit to owners, Jul–Sep 2026 | 4,077m | 4,077m | p2 | match |
|  | EPS TTM | 10.34 | 5.79 + 7.09 − 2.54 = 10.34 | p2, FY p2 | match |
|  | NAV per share | 46.70 | 46.70 | p4 | match |
|  | P/E | 8.00 | 82.70 ÷ 10.34 | derived | arithmetic checked |
|  | P/B | 1.77 | 82.70 ÷ 46.70 | derived | arithmetic checked |
|  | DY % | 2.42 | DPS 2.00 ÷ 82.70 | dividend notices | arithmetic checked |
| CARG | revenue, Jul–Sep 2026 (group) | 76,289m | 76,289m | p4 | match |
|  | profit to owners, Jul–Sep 2026 | 3,042m | 3,042m | p4 | match |
|  | EPS TTM | 43.28 | 21.73 + 41.18 − 19.63 = 43.28 | p4, FY p4 | match |
|  | NAV per share | 168.97 | 168.97 | p6 | match |
|  | P/E | 15.04 | 650.75 ÷ 43.28 | derived | arithmetic checked |
|  | P/B | 3.85 | 650.75 ÷ 168.97 | derived | arithmetic checked |
|  | DY % | 3.03 | DPS 19.75 ÷ 650.75 | dividend notices | arithmetic checked |
| CFIN | interest income, Jul–Sep 2026 (group) | 5,949m | 5,949m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 3,734m | 3,734m | p3 | match |
|  | EPS TTM | 49.32 | 28.73 + 45.09 − 24.5 = 49.32 | p2, FY p2 | match |
|  | NAV per share | 395.47 | 395.47 | p4 | match |
|  | P/E | 4.29 | 211.50 ÷ 49.32 | derived | arithmetic checked |
|  | P/B | 0.53 | 211.50 ÷ 395.47 | derived | arithmetic checked |
|  | DY % | 1.77 | DPS 3.75 ÷ 211.50 | dividend notices | arithmetic checked |
| DIST | revenue, Jul–Sep 2026 (group) | 15,257m | 15,257m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 3,836m | 3,836m | p3 | match |
|  | EPS TTM | 3.49 | 1.7 + 3.64 − 1.85 = 3.49 | p2, FY p2 | match |
|  | NAV per share | 4.73 | 4.73 | p4 | match |
|  | P/E | 16.59 | 57.90 ÷ 3.49 | derived | arithmetic checked |
|  | P/B | 12.24 | 57.90 ÷ 4.73 | derived | arithmetic checked |
|  | DY % | 5.18 | DPS 3.00 ÷ 57.90 | dividend notices | arithmetic checked |
| | *note* | | Profit for the period is labelled "Profit after Tax from continued operations…" and is not read; owners' profit is. | | |
| HASU | revenue, Jul–Sep 2026 (group) | 10,105m | 10,105m | p7 | match |
|  | profit to owners, Jul–Sep 2026 | 178m | 178m | p7 | match |
|  | EPS TTM | 15.73 | 5.14 + 15.9 − 5.31 = 15.73 | p3, FY p3 | match |
|  | NAV per share | 88.20 | 88.20 | p22 | match |
|  | P/E | 8.39 | 132.00 ÷ 15.73 | derived | arithmetic checked |
|  | P/B | 1.50 | 132.00 ÷ 88.20 | derived | arithmetic checked |
|  | DY % | 3.79 | DPS 5.00 ÷ 132.00 | dividend notices | arithmetic checked |
| HHL | revenue, Jul–Sep 2026 (group) | 37,792m | 37,792m | p9 | match |
|  | profit to owners, Jul–Sep 2026 | 2,000m | 2,000m | p9 | match |
|  | EPS TTM | 2.87 | 0.98 + 2.98 − 1.09 = 2.87 | p9, FY p9 | match |
|  | NAV per share | 19.22 | 19.22 | p11 | match |
|  | P/E | 11.05 | 31.70 ÷ 2.87 | derived | arithmetic checked |
|  | P/B | 1.65 | 31.70 ÷ 19.22 | derived | arithmetic checked |
|  | DY % | 3.15 | DPS 1.00 ÷ 31.70 | dividend notices | arithmetic checked |
| LIOC | revenue, Jul–Sep 2026 (company) | 97,312m | 97,312m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 963m | 963m | p3 | match |
|  | EPS TTM | 19.08 | 13.96 + 20.94 − 15.82 = 19.08 | p3, FY p3 | stale |
|  | NAV per share | 172.53 | 172.53 | p6 | match |
|  | P/E | 6.60 | 126.00 ÷ 19.08 | derived | arithmetic checked |
|  | P/B | 0.73 | 126.00 ÷ 172.53 | derived | arithmetic checked |
|  | DY % | 3.97 | DPS 5.00 ÷ 126.00 | dividend notices | arithmetic checked |
| | *note* | | The March 2026 filing is a scanned page whose OCR lost the "2025-26" headers, so only comparatives were stored and TTM stops at Dec 2025. From the filing: 4.68 + 19.84 − 9.92 = 14.60 (P/E about 8.6). The app shows the basis date. | | |
| PLC | interest income, Jul–Sep 2026 (group) | 16,006m | 16,006m | p5 | match |
|  | profit to owners, Jul–Sep 2026 | 1,415m | 1,415m | p5 | match |
|  | EPS TTM | 2.61 | 1.21 + 2.6 − 1.2 = 2.61 | p5, FY p5 | match |
|  | NAV per share | 24.65 | 24.65 | p3 | match |
|  | P/E | 6.86 | 17.90 ÷ 2.61 | derived | arithmetic checked |
|  | P/B | 0.73 | 17.90 ÷ 24.65 | derived | arithmetic checked |
|  | DY % | 3.91 | DPS 0.70 ÷ 17.90 | dividend notices | arithmetic checked |
| | *note* | | Revenue is now interest income (lender with an insurance arm read as a bank). | | |
| RCL | revenue, Jul–Sep 2026 (group) | 16,931m | 16,931m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 1,525m | 1,525m | p3 | match |
|  | EPS TTM | 6.88 | 3 + 6.29 − 2.41 = 6.88 | p3, FY p3 | match |
|  | NAV per share | 51.91 | 51.91 | p2 | match |
|  | P/E | 6.42 | 44.20 ÷ 6.88 | derived | arithmetic checked |
|  | P/B | 0.85 | 44.20 ÷ 51.91 | derived | arithmetic checked |
|  | DY % | 4.52 | DPS 2.00 ÷ 44.20 | dividend notices | arithmetic checked |
| TKYO | revenue, Jul–Sep 2026 (group) | 20,944m | 20,944m | p4 | match |
|  | profit to owners, Jul–Sep 2026 | 866m | 866m | p4 | match |
|  | EPS TTM | 5.45 | 3.41 + 5.83 − 3.79 = 5.45 | p4, FY p4 | match (OCR) |
|  | NAV per share | 72.51 | 72.51 | p6 | match |
|  | P/E | 15.28 | 83.30 ÷ 5.45 | derived | arithmetic checked |
|  | P/B | 1.15 | 83.30 ÷ 72.51 | derived | arithmetic checked |
|  | DY % | 3.00 | DPS 2.50 ÷ 83.30 | dividend notices | arithmetic checked |
| | *note* | | Read by OCR; the app marks it unverified. | | |
| WATA | revenue, Jul–Sep 2026 (group) | 2,754m | 2,754m | p3 | match |
|  | profit to owners, Jul–Sep 2026 | 868m | 868m | p3 | match |
|  | EPS TTM | 2.36 | 1.73 + 2.34 − 1.71 = 2.36 | p3, FY p3 | match |
|  | NAV per share | 3.39 | 3.39 | p5 | match |
|  | P/E | 18.90 | 44.60 ÷ 2.36 | derived | arithmetic checked |
|  | P/B | 13.16 | 44.60 ÷ 3.39 | derived | arithmetic checked |
|  | DY % | 3.59 | DPS 1.60 ÷ 44.60 | dividend notices | arithmetic checked |
| | *note* | | Was a FY fallback (2.34) before the OCI-heading fix. | | |

## Open items

- **LIOC**: TTM EPS is stale (see the note above); the fix needs a better OCR of the March 2026
  filing, not a parser change.
- **DIST**: profit for the period is not read ("Profit after Tax from continued operations…");
  owners' profit and EPS are, so the valuation is unaffected.
- **CFIN**: the "Income" line (9,071m) is not recognised as gross income; revenue shows interest
  income (5,949m).
- **HNB**: stores a cash and cash equivalents value of −5,640 (not one of the checked fields).
- **Share counts**: the app uses market cap ÷ price for issued shares. COMB gives 1,655,151,809
  against 1,654,456,460 summed from the voting and non-voting lines; JKH differs similarly. The
  effect on per-share values is under 0.1%.
