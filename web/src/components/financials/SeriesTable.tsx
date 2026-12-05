import type { PeriodRow } from "@/lib/api/financials";
import { changeTone, fmtChange, fmtValue, type MetricDef } from "./shared";
import { t, tDynamic } from "@/lib/i18n";

export type SeriesMode = "value" | "ttm" | "yoy" | "qoq";

export interface MetricSection {
  title: string;
  metrics: MetricDef[];
}

const MARGINS: Record<string, string> = {
  grossMargin: "grossProfit",
  operatingMargin: "operatingProfit",
  netMargin: "patOwners",
};

const FLOW_UNITS = new Set(["lkr"]);

/** The value shown for one metric and period in the chosen mode. */
export function cellValue(row: PeriodRow, key: string, unit: string, mode: SeriesMode): number | undefined {
  if (mode === "yoy") return row.yoy?.[key];
  if (mode === "qoq") return row.qoq?.[key];
  if (mode === "ttm") {
    if (key in MARGINS) {
      const num = row.ttm?.[MARGINS[key]];
      const den = row.ttm?.revenue;
      return num !== undefined && den ? (num / den) * 100 : undefined;
    }
    if (key === "eps" || FLOW_UNITS.has(unit)) {
      const v = row.ttm?.[key];
      // Balances (assets, equity…) have no TTM: show the period-end value.
      return v !== undefined ? v : isBalance(key) ? row.values[key] : undefined;
    }
  }
  return row.values[key];
}

const BALANCE_KEYS = new Set([
  "totalAssets",
  "equity",
  "totalLiabilities",
  "currentAssets",
  "currentLiabilities",
  "inventories",
  "cash",
  "loans",
  "deposits",
]);

export function isBalance(key: string): boolean {
  return BALANCE_KEYS.has(key);
}

/** Drops metrics with no value in any period, and sections left empty. */
export function presentSections(sections: MetricSection[], rows: PeriodRow[]): MetricSection[] {
  return sections
    .map((s) => ({
      ...s,
      metrics: s.metrics.filter((m) => rows.some((r) => r.values[m.key] !== undefined || r.ttm?.[m.key] !== undefined)),
    }))
    .filter((s) => s.metrics.length > 0);
}

/**
 * Metrics down, periods across (newest left), Bloomberg-style. Derived values (from cumulative
 * figures) are italic; values with an input flagged for review carry an asterisk.
 */
export function SeriesTable({
  rows,
  sections,
  mode,
  lead,
}: {
  rows: PeriodRow[];
  sections: MetricSection[];
  mode: SeriesMode;
  lead?: PeriodRow; // an extra leading column (the TTM point)
}) {
  const cols = lead ? [lead, ...rows] : rows;
  return (
    <div className="overflow-x-auto border border-border">
      <table className="w-full min-w-max text-right font-mono text-[11px] tabular">
        <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
          <tr>
            <th className="sticky left-0 z-10 bg-muted px-2.5 py-1.5 text-left">{t("financials.metricCol")}</th>
            {cols.map((r, i) => (
              <th
                key={`${r.label}-${i}`}
                className={`px-2.5 py-1.5 ${lead && i === 0 ? "bg-amber-500/10 text-amber-600 dark:text-amber-400" : ""}`}
                title={t("financials.periodTitle", { date: r.periodEnd, months: r.months })}
              >
                <div>{r.label}</div>
                <div className="text-[8.5px] font-normal normal-case opacity-70">{r.periodEnd}</div>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {sections.map((s) => (
            <SectionRows key={s.title} section={s} cols={cols} mode={mode} leadIsTTM={!!lead} />
          ))}
        </tbody>
      </table>
    </div>
  );
}

function SectionRows({
  section,
  cols,
  mode,
  leadIsTTM,
}: {
  section: MetricSection;
  cols: PeriodRow[];
  mode: SeriesMode;
  leadIsTTM: boolean;
}) {
  return (
    <>
      <tr className="border-b border-border/60 bg-muted/20">
        <td
          colSpan={cols.length + 1}
          className="sticky left-0 px-2.5 py-1 text-left text-[9.5px] font-semibold uppercase tracking-wide text-amber-600 dark:text-amber-400"
        >
          {section.title}
        </td>
      </tr>
      {section.metrics.map((m) => (
        <tr key={m.key} className="border-b border-border/40 hover:bg-muted/30">
          <td
            className={`sticky left-0 z-10 bg-background px-2.5 py-1 text-left font-sans text-[11px] ${
              m.strong ? "font-semibold text-foreground" : "text-muted-foreground"
            }`}
          >
            {tDynamic(`financials.metric.${m.key}`, m.label)}
          </td>
          {cols.map((r, i) => {
            // The TTM column always shows TTM values (its own values are already twelve months).
            const colMode: SeriesMode = leadIsTTM && i === 0 ? (mode === "yoy" || mode === "qoq" ? mode : "value") : mode;
            const v = cellValue(r, m.key, m.unit, colMode);
            const change = colMode === "yoy" || colMode === "qoq";
            const derived = r.derived?.includes(m.key);
            const flagged = r.flagged?.includes(m.key);
            const basis = r.basis?.[m.key];
            const title = [basis, derived ? "derived from cumulative figures" : "", flagged ? "an input is flagged for review" : ""]
              .filter(Boolean)
              .join("\n");
            return (
              <td
                key={`${m.key}-${r.label}-${i}`}
                title={title || undefined}
                className={`px-2.5 py-1 ${change ? changeTone(v) : m.strong ? "text-foreground" : ""} ${derived ? "italic" : ""}`}
              >
                {v === undefined ? (
                  <span className="text-muted-foreground/50">—</span>
                ) : change ? (
                  fmtChange(v)
                ) : (
                  fmtValue(v, m.unit)
                )}
                {flagged && <span className="ml-0.5 text-amber-500">*</span>}
              </td>
            );
          })}
        </tr>
      ))}
    </>
  );
}
