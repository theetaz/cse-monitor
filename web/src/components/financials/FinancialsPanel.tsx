import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { financialsApi, type FinancialsView, type PeriodRow } from "@/lib/api/financials";
import { Badge } from "@/components/ui/badge";
import { DividendsSection } from "./DividendsSection";
import { DuPontSection } from "./DuPontSection";
import { RatiosSection } from "./RatiosSection";
import { presentSections, SeriesTable, type MetricSection, type SeriesMode } from "./SeriesTable";
import { EmptyBlock, ErrorBlock, LoadingBlock, Notes, SegmentedControl, type MetricDef } from "./shared";
import { t, useLang, currentLocale } from "@/lib/i18n";

type SubTab = "quarterly" | "annual" | "cashflow" | "ratios" | "dupont" | "dividends";

/** Short month name (1–12) in the interface language. */
function monthName(m: number): string {
  if (!(m >= 1 && m <= 12)) return "";
  return new Date(Date.UTC(2000, m - 1, 1)).toLocaleDateString(currentLocale(), { month: "short", timeZone: "UTC" });
}

function incomeMetrics(v: FinancialsView): MetricDef[] {
  const s = v.statements;
  const out: MetricDef[] = [{ key: "revenue", label: s.revenueLabel || t("profile.col.revenue"), unit: "lkr", strong: true }];
  if (s.layout === "bank") {
    out.push(
      { key: "interestIncome", label: t("financials.metric.interestIncome"), unit: "lkr" },
      { key: "interestExpense", label: t("financials.metric.interestExpense"), unit: "lkr" },
      { key: "netInterestIncome", label: t("financials.metric.netInterestIncome"), unit: "lkr", strong: true },
      { key: "totalOperatingIncome", label: t("financials.metric.totalOperatingIncome"), unit: "lkr" },
      { key: "operatingExpenses", label: t("financials.metric.operatingExpenses"), unit: "lkr" },
    );
  }
  if (s.layout === "insurance") {
    if (s.revenueField !== "gross_written_premium") out.push({ key: "gwp", label: t("financials.metric.gwp"), unit: "lkr" });
    out.push({ key: "netEarnedPremium", label: t("financials.metric.netEarnedPremium"), unit: "lkr" });
  }
  out.push(
    { key: "grossProfit", label: t("financials.metric.grossProfit"), unit: "lkr" },
    { key: "operatingProfit", label: t("financials.metric.operatingProfit"), unit: "lkr" },
    { key: "financeCost", label: t("financials.metric.financeCost"), unit: "lkr" },
    { key: "pbt", label: t("financials.metric.pbt"), unit: "lkr" },
    { key: "pat", label: t("financials.metric.pat"), unit: "lkr" },
    { key: "patOwners", label: t("financials.metric.patOwners"), unit: "lkr", strong: true },
  );
  return out;
}

const PER_SHARE: MetricDef[] = [
  { key: "eps", get label() { return t("financials.metric.eps"); }, unit: "ps", strong: true },
  { key: "navps", get label() { return t("financials.metric.navps"); }, unit: "ps" },
];

const RETURNS: MetricDef[] = [
  { key: "grossMargin", get label() { return t("financials.metric.grossMargin"); }, unit: "pct" },
  { key: "operatingMargin", get label() { return t("financials.metric.operatingMargin"); }, unit: "pct" },
  { key: "netMargin", get label() { return t("financials.metric.netMargin"); }, unit: "pct" },
  { key: "roe", label: "ROE (TTM)", unit: "pct", strong: true },
  { key: "roa", label: "ROA (TTM)", unit: "pct" },
];

const CASH_FLOW: MetricDef[] = [
  { key: "cfo", get label() { return t("financials.metric.cfo"); }, unit: "lkr", strong: true },
  { key: "cfi", get label() { return t("financials.metric.cfi"); }, unit: "lkr" },
  { key: "cff", get label() { return t("financials.metric.cff"); }, unit: "lkr" },
  { key: "capex", get label() { return t("financials.metric.capex"); }, unit: "lkr" },
  { key: "fcf", get label() { return t("financials.metric.fcf"); }, unit: "lkr", strong: true },
];

const BALANCE: MetricDef[] = [
  { key: "totalAssets", get label() { return t("financials.metric.totalAssets"); }, unit: "lkr" },
  { key: "equity", get label() { return t("financials.metric.equity"); }, unit: "lkr", strong: true },
  { key: "totalLiabilities", get label() { return t("financials.metric.totalLiabilities"); }, unit: "lkr" },
  { key: "currentAssets", get label() { return t("financials.metric.currentAssets"); }, unit: "lkr" },
  { key: "currentLiabilities", get label() { return t("financials.metric.currentLiabilities"); }, unit: "lkr" },
  { key: "inventories", get label() { return t("financials.metric.inventories"); }, unit: "lkr" },
  { key: "cash", get label() { return t("financials.metric.cash"); }, unit: "lkr" },
  { key: "loans", get label() { return t("financials.metric.loans"); }, unit: "lkr" },
  { key: "deposits", get label() { return t("financials.metric.deposits"); }, unit: "lkr" },
];

export function FinancialsPanel({ symbol }: { symbol: string }) {
  const [sub, setSub] = useState<SubTab>("quarterly");
  const [qMode, setQMode] = useState<SeriesMode>("value");
  const [aMode, setAMode] = useState<SeriesMode>("value");
  const q = useQuery({
    queryKey: ["financials-view", symbol],
    queryFn: () => financialsApi.financials(symbol),
    staleTime: 5 * 60_000,
    enabled: !!symbol,
  });

  const v = q.data;
  const lang = useLang();
  const sections = useMemo(() => {
    if (!v) return { income: [] as MetricSection[], cash: [] as MetricSection[] };
    return {
      income: [
        { title: t("financials.section.income"), metrics: incomeMetrics(v) },
        { title: t("financials.section.perShare"), metrics: PER_SHARE },
        { title: t("financials.section.margins"), metrics: RETURNS },
        { title: t("financials.section.balance"), metrics: BALANCE },
      ],
      cash: [{ title: t("financials.section.cash"), metrics: CASH_FLOW }],
    };
  }, [v, lang]);

  if (q.isLoading) return <LoadingBlock />;
  if (q.isError) return <ErrorBlock error={q.error} what={t("financials.fp.statements")} />;
  if (!v) return null;

  const s = v.statements;
  const cov = s.coverage;
  const noData = s.quarters.length === 0 && s.annual.length === 0;
  const cashRows = [...(s.ttm ? [s.ttm] : []), ...s.annual];

  return (
    <div className="@container space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-muted/20 px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-muted-foreground">
          <Badge variant="amber">{t("financials.figures", { entity: s.entity })}</Badge>
          <Badge variant="outline">{t("financials.layout", { layout: s.layout || "corporate" })}</Badge>
          <span>
            {t("financials.coverage", {
              fye: monthName(s.fyeMonth) || "n/a",
              quarters: cov.quarters,
              first: cov.firstPeriod ?? "n/a",
              last: cov.lastPeriod ?? "n/a",
              years: cov.years.length > 0 ? cov.years.join(", ") : t("financials.none"),
              cashYears: cov.cashFlowYears,
              docs: cov.documents,
            })}
          </span>
        </div>
        <SegmentedControl<SubTab>
          value={sub}
          onChange={setSub}
          options={[
            { id: "quarterly", label: t("financials.sub.quarterly") },
            { id: "annual", label: t("financials.sub.annual") },
            { id: "cashflow", label: t("financials.section.cash") },
            { id: "ratios", label: t("financials.sub.ratios") },
            { id: "dupont", label: t("financials.sub.dupont") },
            { id: "dividends", label: t("financials.sub.dividends") },
          ]}
        />
      </div>

      <Notes notes={[...(s.notes ?? []), ...(v.notes ?? [])]} />

      {noData && sub !== "dividends" ? (
        <EmptyBlock>
          {t("financials.emptyAll", { symbol })}
        </EmptyBlock>
      ) : (
        <>
          {sub === "quarterly" && (
            <div className="space-y-1.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-mono text-[10px] text-muted-foreground">{t("financials.fp.discreteHint")}</span>
                <SegmentedControl<SeriesMode>
                  value={qMode}
                  onChange={setQMode}
                  options={[
                    { id: "value", label: "3M" },
                    { id: "ttm", label: t("financials.fp.ttm"), title: t("financials.mode.ttmTitle") },
                    { id: "yoy", label: t("financials.fp.yoy") },
                    { id: "qoq", label: t("investors.sort.qoqPct") },
                  ]}
                />
              </div>
              {s.quarters.length === 0 ? (
                <EmptyBlock>{t("financials.emptyQuarters")}</EmptyBlock>
              ) : (
                <SeriesTable
                  rows={s.quarters}
                  lead={s.ttm}
                  mode={qMode}
                  sections={presentSections([...sections.income, ...sections.cash], [...s.quarters, ...(s.ttm ? [s.ttm] : [])])}
                />
              )}
            </div>
          )}

          {sub === "annual" && (
            <div className="space-y-1.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-mono text-[10px] text-muted-foreground">{t("financials.fp.fyCovered", { years: cov.years.length > 0 ? cov.years.join(", ") : t("common.none") })}</span>
                <SegmentedControl<SeriesMode>
                  value={aMode}
                  onChange={setAMode}
                  options={[
                    { id: "value", label: t("financials.mode.values") },
                    { id: "yoy", label: t("financials.fp.yoy") },
                  ]}
                />
              </div>
              {s.annual.length === 0 ? (
                <EmptyBlock>{t("financials.emptyYears")}</EmptyBlock>
              ) : (
                <SeriesTable
                  rows={s.annual}
                  mode={aMode}
                  sections={presentSections([...sections.income, ...sections.cash], s.annual)}
                />
              )}
            </div>
          )}

          {sub === "cashflow" && <CashFlowView rows={cashRows} quarters={s.quarters} sections={sections.cash} />}
          {sub === "ratios" && <RatiosSection view={v} />}
          {sub === "dupont" && <DuPontSection rows={v.dupont} basis={v.dupontBasis} />}
        </>
      )}
      {sub === "dividends" && <DividendsSection view={v.dividends} />}

      {s.sources && s.sources.length > 0 && (
        <details className="font-mono text-[10px] text-muted-foreground">
          <summary className="cursor-pointer">{t("financials.fp.sources", { count: s.sources.length })}</summary>
          <ul className="mt-1 space-y-0.5">
            {s.sources.map((u) => (
              <li key={u}>
                <a href={u} target="_blank" rel="noreferrer" className="hover:text-amber-500">
                  {u}
                </a>
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

function CashFlowView({
  rows,
  quarters,
  sections,
}: {
  rows: PeriodRow[];
  quarters: PeriodRow[];
  sections: MetricSection[];
}) {
  const [mode, setMode] = useState<"annual" | "quarterly">("annual");
  const list = mode === "annual" ? rows : quarters;
  const present = presentSections(sections, list);
  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-mono text-[10px] text-muted-foreground">{t("financials.fp.cfHint")}</span>
        <SegmentedControl<"annual" | "quarterly">
          value={mode}
          onChange={setMode}
          options={[
            { id: "annual", label: t("financials.mode.ttmYears") },
            { id: "quarterly", label: t("financials.mode.quarters") },
          ]}
        />
      </div>
      {present.length === 0 ? (
        <EmptyBlock>
          {t("financials.emptyCash")}
        </EmptyBlock>
      ) : (
        <SeriesTable rows={list} mode="value" sections={present} />
      )}
    </div>
  );
}
