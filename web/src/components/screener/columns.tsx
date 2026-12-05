import type { ReactNode } from "react";
import type { ScreenerRow, ViewMode } from "@/lib/api/screener";
import { NA } from "@/lib/coverage";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { currentLang, t, tDynamic } from "@/lib/i18n";
import { RangeBar, SignalChips, Sparkline, VerdictChip } from "./cells";
import { sectorLabel } from "@/lib/i18n/serverLabels";

export type ColumnGroup = "market" | "technical" | "fundamental" | "dividend" | "liquidity" | "events";

export interface ScreenerColumn {
  id: string;
  label: string;
  title: string;
  group: ColumnGroup;
  /** Server sort key (a metric key or one of symbol/name/sector/crossDate/...). */
  sortKey?: string;
  align?: "left" | "right";
  cell: (r: ScreenerRow) => ReactNode;
  /** Plain value for CSV export; undefined is written as an empty cell. */
  csv: (r: ScreenerRow) => string | number | undefined;
}

const na = <span className="text-muted-foreground/50">{NA}</span>;

function num(v: number | undefined, dec = 2, suffix = ""): ReactNode {
  return v == null ? na : `${fmtNum(v, dec)}${suffix}`;
}

function signed(v: number | undefined, dec = 1, suffix = "%"): ReactNode {
  if (v == null) return na;
  return <span className={deltaTone(v)}>{`${fmtSign(v, dec)}${suffix}`}</span>;
}

function compact(v: number | undefined): ReactNode {
  return v == null || v === 0 ? na : fmtCompact(v);
}

function compactSigned(v: number | undefined): ReactNode {
  if (v == null) return na;
  return <span className={deltaTone(v)}>{`${v > 0 ? "+" : ""}${fmtCompact(v)}`}</span>;
}

const round = (v: number | undefined, dec = 4) => (v == null ? undefined : Number(v.toFixed(dec)));

function pctColumn(id: keyof ScreenerRow & string, label: string, title: string, group: ColumnGroup = "technical"): ScreenerColumn {
  return {
    id,
    label,
    title,
    group,
    sortKey: id,
    cell: (r) => signed(r[id] as number | undefined),
    csv: (r) => round(r[id] as number | undefined),
  };
}

const crossLabel = (state: string) => tDynamic(`screener.cross.${state}`, state);

/** Localised column name and tooltip (the English text above is the fallback). */
export const columnLabel = (c: ScreenerColumn) => tDynamic(`screener.col.${c.id}`, c.label);
export const columnTitle = (c: ScreenerColumn) => tDynamic(`screener.colTitle.${c.id}`, c.title);
/** Server metric label; keeps the server's English wording in English. */
export const metricLabel = (key: string, fallback: string) =>
  currentLang() === "en" ? fallback : tDynamic(`screener.col.${key}`, fallback);
export const viewLabel = (v: ViewMode) => t(`screener.view.${v}`);
export const groupLabel = (g: string) => tDynamic(`screener.group.${g}`, g);

/** Every column the screener can show. Symbol is always first and is not listed here. */
export const COLUMNS: ScreenerColumn[] = [
  {
    id: "sector",
    label: "Sector",
    title: "Official CSE industry group (from the company profile). Unofficial or ambiguous labels show the raw label in grey.",
    group: "market",
    sortKey: "sector",
    align: "left",
    cell: (r) =>
      r.officialSector ? (
        <span className="block max-w-[130px] truncate font-sans text-[10px]" title={r.sectorLabel ?? r.sector}>
          {sectorLabel(r.sector)}
        </span>
      ) : (
        <span
          className="block max-w-[130px] truncate font-sans text-[10px] text-muted-foreground/60"
          title={t("screener.notOfficialSector")}
        >
          {r.sectorLabel || r.sector || NA}
        </span>
      ),
    csv: (r) => (r.officialSector ? r.sector : r.sectorLabel || r.sector),
  },
  {
    id: "sparkline",
    label: "90D",
    title: "Closing prices over the last 90 sessions (stored daily bars)",
    group: "market",
    align: "left",
    cell: (r) => <Sparkline data={r.sparkline90d} />,
    csv: () => undefined,
  },
  {
    id: "price",
    label: "Price",
    title: "Last traded price (LKR)",
    group: "market",
    sortKey: "price",
    cell: (r) => <span className="font-semibold text-foreground">{num(r.price || undefined)}</span>,
    csv: (r) => r.price || undefined,
  },
  {
    id: "pct",
    label: "Chg %",
    title: "Change today",
    group: "market",
    sortKey: "pct",
    cell: (r) => signed(r.pct, 2),
    csv: (r) => round(r.pct),
  },
  {
    id: "marketCap",
    label: "Mkt cap",
    title: "Market capitalisation (LKR)",
    group: "market",
    sortKey: "marketCap",
    cell: (r) => compact(r.marketCap),
    csv: (r) => r.marketCap || undefined,
  },
  {
    id: "turnover",
    label: "Turnover",
    title: "Turnover today (LKR)",
    group: "liquidity",
    sortKey: "turnover",
    cell: (r) => compact(r.turnover),
    csv: (r) => r.turnover,
  },
  {
    id: "volume",
    label: "Volume",
    title: "Shares traded today",
    group: "liquidity",
    sortKey: "volume",
    cell: (r) => compact(r.volume),
    csv: (r) => r.volume,
  },
  {
    id: "trades",
    label: "Trades",
    title: "Number of trades today",
    group: "liquidity",
    sortKey: "trades",
    cell: (r) => (r.trades ? fmtNum(r.trades, 0) : na),
    csv: (r) => r.trades,
  },
  {
    id: "crossingValue",
    label: "Crossing",
    title: "Crossing (negotiated block) value today, LKR",
    group: "liquidity",
    sortKey: "crossingValue",
    cell: (r) => (r.crossingVolume > 0 ? compact(r.crossingValue) : <span className="text-muted-foreground/50">—</span>),
    csv: (r) => round(r.crossingValue, 0),
  },
  {
    id: "vwap",
    label: "VWAP",
    title: "Session VWAP = turnover ÷ volume today",
    group: "liquidity",
    sortKey: "vwap",
    cell: (r) => num(r.vwap),
    csv: (r) => round(r.vwap),
  },
  {
    id: "turnoverMedian20",
    label: "Med T/O 20D",
    title: "Median daily turnover over the prior 20 sessions (stored candles)",
    group: "liquidity",
    sortKey: "turnoverMedian20",
    cell: (r) => compact(r.turnoverMedian20),
    csv: (r) => round(r.turnoverMedian20, 0),
  },
  {
    id: "turnoverSurge",
    label: "T/O surge",
    title: "Turnover ÷ 20-session median turnover. ≥ 3× with ≥ LKR 1M flags a surge.",
    group: "liquidity",
    sortKey: "turnoverSurge",
    cell: (r) =>
      r.turnoverSurge == null ? (
        na
      ) : (
        <span
          title={r.turnoverSurgeNote}
          className={cn(r.turnoverSurge >= 3 && "font-semibold text-amber-600 dark:text-amber-400")}
        >
          {fmtNum(r.turnoverSurge, 1)}×
        </span>
      ),
    csv: (r) => round(r.turnoverSurge, 2),
  },
  {
    id: "volumeZ",
    label: "Vol z",
    title: "Volume z-score against the prior 20 sessions",
    group: "liquidity",
    sortKey: "volumeZ",
    cell: (r) => num(r.volumeZ, 1),
    csv: (r) => round(r.volumeZ, 2),
  },
  {
    id: "rsi14",
    label: "RSI",
    title: "RSI-14 (Wilder) on daily closes",
    group: "technical",
    sortKey: "rsi14",
    cell: (r) =>
      r.rsi14 == null ? (
        na
      ) : (
        <span className={cn(r.rsi14 >= 70 && "text-rose-500", r.rsi14 <= 30 && "text-emerald-500")}>
          {fmtNum(r.rsi14, 0)}
        </span>
      ),
    csv: (r) => round(r.rsi14, 1),
  },
  pctColumn("return1W", "1W", "Return over 1 week"),
  pctColumn("return1M", "1M", "Return over 1 month"),
  pctColumn("return3M", "3M", "Return over 3 months"),
  pctColumn("return6M", "6M", "Return over 6 months"),
  pctColumn("return1Y", "1Y", "Return over 1 year"),
  pctColumn("sma50GapPct", "vs SMA50", "Price above (+) or below (−) the 50-session simple moving average"),
  pctColumn("sma200GapPct", "vs SMA200", "Price above (+) or below (−) the 200-session simple moving average"),
  {
    id: "cross",
    label: "50/200",
    title: "SMA-50 vs SMA-200: a golden or death cross within the last 20 sessions, otherwise above/below",
    group: "technical",
    sortKey: "crossDate",
    align: "left",
    cell: (r) =>
      r.crossState ? (
        <span
          title={r.crossDate ? t("screener.crossedOn", { date: r.crossDate }) : undefined}
          className={cn(
            "font-sans text-[10px]",
            r.crossState === "golden_cross" && "font-semibold text-emerald-600 dark:text-emerald-400",
            r.crossState === "death_cross" && "font-semibold text-rose-600 dark:text-rose-400",
            (r.crossState === "above" || r.crossState === "below") && "text-muted-foreground"
          )}
        >
          {crossLabel(r.crossState)}
        </span>
      ) : (
        na
      ),
    csv: (r) => (r.crossState ? `${r.crossState}${r.crossDate ? ` ${r.crossDate}` : ""}` : undefined),
  },
  {
    id: "atr14Pct",
    label: "ATR %",
    title: "ATR-14 as a percent of price (volatility)",
    group: "technical",
    sortKey: "atr14Pct",
    cell: (r) => num(r.atr14Pct, 1, "%"),
    csv: (r) => round(r.atr14Pct),
  },
  {
    id: "beta1y",
    label: "Beta",
    title: "Beta of daily returns against the ASPI over the last year (≥ 60 paired sessions)",
    group: "technical",
    sortKey: "beta1y",
    cell: (r) => num(r.beta1y, 2),
    csv: (r) => round(r.beta1y),
  },
  {
    id: "macdHist",
    label: "MACD h",
    title: "MACD (12,26,9) histogram",
    group: "technical",
    sortKey: "macdHist",
    cell: (r) => (r.macdHist == null ? na : <span className={deltaTone(r.macdHist)}>{fmtSign(r.macdHist, 2)}</span>),
    csv: (r) => round(r.macdHist),
  },
  {
    id: "bollingerPctB",
    label: "%B",
    title: "Bollinger %B (20, 2σ): 0 = lower band, 100 = upper band",
    group: "technical",
    sortKey: "bollingerPctB",
    cell: (r) => num(r.bollingerPctB, 0),
    csv: (r) => round(r.bollingerPctB, 1),
  },
  {
    id: "pos52w",
    label: "52W pos",
    title: "Where the price sits in its 52-week range (0 = low, 100 = high)",
    group: "technical",
    sortKey: "pos52w",
    align: "left",
    cell: (r) => <RangeBar row={r} />,
    csv: (r) => round(r.pos52w, 1),
  },
  pctColumn("vwap20GapPct", "vs VWAP20", "Price against the 20-session volume-weighted average price"),
  {
    id: "epsTtm",
    label: "EPS",
    title: "Earnings per share, trailing twelve months (from filings)",
    group: "fundamental",
    sortKey: "epsTtm",
    cell: (r) => num(r.epsTtm),
    csv: (r) => round(r.epsTtm),
  },
  {
    id: "epsYoyPct",
    label: "EPS YoY",
    title: "TTM EPS against the TTM EPS twelve months earlier",
    group: "fundamental",
    sortKey: "epsYoyPct",
    cell: (r) => <span title={r.epsYoyBasis}>{signed(r.epsYoyPct)}</span>,
    csv: (r) => round(r.epsYoyPct),
  },
  {
    id: "navps",
    label: "NAV",
    title: "Net asset value per share (latest balance sheet)",
    group: "fundamental",
    sortKey: "navps",
    cell: (r) => num(r.navps),
    csv: (r) => round(r.navps),
  },
  {
    id: "navYoyPct",
    label: "NAV YoY",
    title: "NAV per share against the balance sheet twelve months earlier",
    group: "fundamental",
    sortKey: "navYoyPct",
    cell: (r) => <span title={r.navYoyBasis}>{signed(r.navYoyPct)}</span>,
    csv: (r) => round(r.navYoyPct),
  },
  {
    id: "pe",
    label: "P/E",
    title: "Price ÷ TTM EPS, with a relative-valuation verdict against the official sector median",
    group: "fundamental",
    sortKey: "pe",
    cell: (r) => (
      <span className="whitespace-nowrap" title={r.peBasis}>
        {num(r.pe, 1)}
        <VerdictChip verdict={r.peVerdict} metric="P/E" />
      </span>
    ),
    csv: (r) => round(r.pe, 2),
  },
  {
    id: "pb",
    label: "P/B",
    title: "Price ÷ NAV per share, with a relative-valuation verdict against the official sector median",
    group: "fundamental",
    sortKey: "pb",
    cell: (r) => (
      <span className="whitespace-nowrap" title={r.pbBasis}>
        {num(r.pb, 2)}
        <VerdictChip verdict={r.pbVerdict} metric="P/B" />
      </span>
    ),
    csv: (r) => round(r.pb, 2),
  },
  {
    id: "roe",
    label: "ROE",
    title: "Return on equity (TTM profit ÷ equity)",
    group: "fundamental",
    sortKey: "roe",
    cell: (r) => <span title={r.roeBasis}>{num(r.roe, 1, "%")}</span>,
    csv: (r) => round(r.roe),
  },
  {
    id: "dividendYield",
    label: "DY",
    title: "Dividend yield on TTM dividends per share, with a verdict against the sector median (higher yield = cheaper)",
    group: "dividend",
    sortKey: "dividendYield",
    cell: (r) => (
      <span className="whitespace-nowrap" title={r.dividendYieldBasis}>
        {num(r.dividendYield, 2, "%")}
        <VerdictChip verdict={r.dyVerdict} metric="Dividend yield" />
      </span>
    ),
    csv: (r) => round(r.dividendYield),
  },
  {
    id: "dpsTtm",
    label: "DPS",
    title: "Dividends per share declared over the last twelve months (LKR)",
    group: "dividend",
    sortKey: "dpsTtm",
    cell: (r) => <span title={r.dividendYieldAsOf ? t("screener.latestAsOf", { date: r.dividendYieldAsOf }) : undefined}>{num(r.dpsTtm)}</span>,
    csv: (r) => round(r.dpsTtm),
  },
  {
    id: "foreignPct",
    label: "Foreign %",
    title: "Foreign holding: CSE daily report (foreign shares ÷ listed shares) when recent, else a lower-bound estimate from the top-20 table",
    group: "fundamental",
    sortKey: "foreignPct",
    cell: (r) => (
      <span
        title={r.foreignSource === "cse_daily" ? `CSE daily report · ${r.foreignAsOf ?? ""}` : r.ownershipBasis}
        className={r.foreignSource === "top20_estimate" ? "text-muted-foreground" : undefined}
      >
        {num(r.foreignPct, 1, "%")}
      </span>
    ),
    csv: (r) => round(r.foreignPct),
  },
  {
    id: "netForeign5dLkr",
    label: "Net for. 5D",
    title: "Net foreign flow over the latest 5 CSE daily reports: change in foreign shares × close (LKR)",
    group: "fundamental",
    sortKey: "netForeign5dLkr",
    cell: (r) => compactSigned(r.netForeign5dLkr),
    csv: (r) => round(r.netForeign5dLkr),
  },
  {
    id: "netForeign20dLkr",
    label: "Net for. 20D",
    title: "Net foreign flow over the latest 20 CSE daily reports: change in foreign shares × close (LKR)",
    group: "fundamental",
    sortKey: "netForeign20dLkr",
    cell: (r) => compactSigned(r.netForeign20dLkr),
    csv: (r) => round(r.netForeign20dLkr),
  },
  {
    id: "floatPct",
    label: "Float %",
    title: "Free-float proxy (n/a until an ownership source is connected)",
    group: "fundamental",
    sortKey: "floatPct",
    cell: (r) => <span title={r.ownershipBasis}>{num(r.floatPct, 1, "%")}</span>,
    csv: (r) => round(r.floatPct),
  },
  {
    id: "signals",
    label: "Signals",
    title: "Rule-based activity and technical flags (not recommendations)",
    group: "liquidity",
    align: "left",
    cell: (r) => <SignalChips signals={r.signals} />,
    csv: (r) => r.signals?.map((s) => s.label).join("; "),
  },
  {
    id: "lastAnnouncement",
    label: "Last ann.",
    title: "Date of the latest CSE announcement for the issuer",
    group: "events",
    sortKey: "lastAnnouncement",
    align: "left",
    cell: (r) =>
      r.lastAnnouncement ? (
        <span className="font-sans text-[10px]" title={r.lastAnnouncementCategory}>
          {r.lastAnnouncement.slice(0, 10)}
        </span>
      ) : (
        na
      ),
    csv: (r) => r.lastAnnouncement?.slice(0, 10),
  },
  {
    id: "lastFinancial",
    label: "Last fin.",
    title: "Date of the latest financial statement filing for the issuer",
    group: "events",
    sortKey: "lastFinancial",
    align: "left",
    cell: (r) => (r.lastFinancial ? <span className="font-sans text-[10px]">{r.lastFinancial.slice(0, 10)}</span> : na),
    csv: (r) => r.lastFinancial?.slice(0, 10),
  },
];

export const SCORE_COLUMN: ScreenerColumn = {
  id: "score",
  label: "Score",
  title: "Smart Sort heuristic score (0–100): weighted average of percentile ranks over the metrics the stock has",
  group: "market",
  sortKey: "score",
  cell: (r) =>
    r.score == null ? (
      na
    ) : (
      <span className="font-semibold text-amber-600 dark:text-amber-400" title={t("screener.scoreCoverage", { count: r.scoreCoverage ?? 0 })}>
        {fmtNum(r.score, 0)}
      </span>
    ),
  csv: (r) => round(r.score, 1),
};

export const COLUMN_BY_ID: Record<string, ScreenerColumn> = Object.fromEntries(
  [...COLUMNS, SCORE_COLUMN].map((c) => [c.id, c])
);

export const VIEW_PACKS: Record<Exclude<ViewMode, "custom">, { label: string; columns: string[] }> = {
  overview: {
    label: "Overview",
    columns: ["sector", "sparkline", "price", "pct", "marketCap", "turnover", "pe", "pb", "dividendYield", "return1Y", "signals"],
  },
  technical: {
    label: "Technical",
    columns: [
      "sparkline", "price", "pct", "rsi14", "return1W", "return1M", "return3M", "return6M", "return1Y",
      "sma50GapPct", "sma200GapPct", "cross", "atr14Pct", "beta1y", "macdHist", "bollingerPctB", "pos52w", "vwap20GapPct",
    ],
  },
  fundamental: {
    label: "Fundamental",
    columns: [
      "sector", "price", "marketCap", "epsTtm", "epsYoyPct", "navps", "navYoyPct", "pe", "pb", "roe",
      "dividendYield", "foreignPct", "netForeign5dLkr", "floatPct", "lastFinancial",
    ],
  },
  dividend: {
    label: "Dividend",
    columns: ["sector", "price", "dividendYield", "dpsTtm", "pe", "epsTtm", "epsYoyPct", "roe", "return1Y", "lastAnnouncement"],
  },
  liquidity: {
    label: "Liquidity",
    columns: ["price", "pct", "turnover", "turnoverMedian20", "turnoverSurge", "volume", "volumeZ", "trades", "crossingValue", "vwap", "signals"],
  },
};

export const DEFAULT_CUSTOM_COLUMNS = VIEW_PACKS.overview.columns;

/** Column ids for a view, dropping unknown ids saved by an older client. */
export function columnsFor(view: ViewMode, custom: string[] | undefined): ScreenerColumn[] {
  const ids = view === "custom" ? (custom && custom.length > 0 ? custom : DEFAULT_CUSTOM_COLUMNS) : VIEW_PACKS[view].columns;
  return ids.map((id) => COLUMN_BY_ID[id]).filter((c): c is ScreenerColumn => Boolean(c));
}
