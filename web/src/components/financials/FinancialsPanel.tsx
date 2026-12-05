import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { financialsApi, type FinancialsView, type PeriodRow } from "@/lib/api/financials";
import { Badge } from "@/components/ui/badge";
import { DividendsSection } from "./DividendsSection";
import { DuPontSection } from "./DuPontSection";
import { RatiosSection } from "./RatiosSection";
import { presentSections, SeriesTable, type MetricSection, type SeriesMode } from "./SeriesTable";
import { EmptyBlock, ErrorBlock, LoadingBlock, Notes, SegmentedControl, type MetricDef } from "./shared";
import { t, useLang } from "@/lib/i18n";

type SubTab = "quarterly" | "annual" | "cashflow" | "ratios" | "dupont" | "dividends";

const MONTHS = ["", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

function incomeMetrics(v: FinancialsView): MetricDef[] {
  const s = v.statements;
  const out: MetricDef[] = [{ key: "revenue", label: s.revenueLabel || "Revenue", unit: "lkr", strong: true }];
  if (s.layout === "bank") {
    out.push(
      { key: "interestIncome", label: "Interest income", unit: "lkr" },
      { key: "interestExpense", label: "Interest expense", unit: "lkr" },
      { key: "netInterestIncome", label: "Net interest income", unit: "lkr", strong: true },
      { key: "totalOperatingIncome", label: "Total operating income", unit: "lkr" },
      { key: "operatingExpenses", label: "Operating expenses", unit: "lkr" },
    );
  }
  if (s.layout === "insurance") {
    if (s.revenueField !== "gross_written_premium") out.push({ key: "gwp", label: "Gross written premium", unit: "lkr" });
    out.push({ key: "netEarnedPremium", label: "Net earned premium", unit: "lkr" });
  }
  out.push(
    { key: "grossProfit", label: "Gross profit", unit: "lkr" },
    { key: "operatingProfit", label: "Operating profit", unit: "lkr" },
    { key: "financeCost", label: "Finance cost", unit: "lkr" },
    { key: "pbt", label: "Profit before tax", unit: "lkr" },
    { key: "pat", label: "Profit for the period", unit: "lkr" },
    { key: "patOwners", label: "Profit to owners", unit: "lkr", strong: true },
  );
  return out;
}

const PER_SHARE: MetricDef[] = [
  { key: "eps", label: "EPS (basic)", unit: "ps", strong: true },
  { key: "navps", label: "NAV per share", unit: "ps" },
];

const RETURNS: MetricDef[] = [
  { key: "grossMargin", label: "Gross margin", unit: "pct" },
  { key: "operatingMargin", label: "Operating margin", unit: "pct" },
  { key: "netMargin", label: "Net margin", unit: "pct" },
  { key: "roe", label: "ROE (TTM)", unit: "pct", strong: true },
  { key: "roa", label: "ROA (TTM)", unit: "pct" },
];

const CASH_FLOW: MetricDef[] = [
  { key: "cfo", label: "Operating cash flow", unit: "lkr", strong: true },
  { key: "cfi", label: "Investing cash flow", unit: "lkr" },
  { key: "cff", label: "Financing cash flow", unit: "lkr" },
  { key: "capex", label: "Capex (PPE + intangibles)", unit: "lkr" },
  { key: "fcf", label: "Free cash flow", unit: "lkr", strong: true },
];

const BALANCE: MetricDef[] = [
  { key: "totalAssets", label: "Total assets", unit: "lkr" },
  { key: "equity", label: "Owners' equity", unit: "lkr", strong: true },
  { key: "totalLiabilities", label: "Total liabilities", unit: "lkr" },
  { key: "currentAssets", label: "Current assets", unit: "lkr" },
  { key: "currentLiabilities", label: "Current liabilities", unit: "lkr" },
  { key: "inventories", label: "Inventories", unit: "lkr" },
  { key: "cash", label: "Cash & equivalents", unit: "lkr" },
  { key: "loans", label: "Loans to customers", unit: "lkr" },
  { key: "deposits", label: "Customer deposits", unit: "lkr" },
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
  if (q.isError) return <ErrorBlock error={q.error} what="financial statements" />;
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
              fye: MONTHS[s.fyeMonth] || "n/a",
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
                <span className="font-mono text-[10px] text-muted-foreground">
                  Discrete quarters (italic = derived from cumulative figures, * = input flagged for review). The
                  leading column is the trailing twelve months at the latest quarter.
                </span>
                <SegmentedControl<SeriesMode>
                  value={qMode}
                  onChange={setQMode}
                  options={[
                    { id: "value", label: "3M" },
                    { id: "ttm", label: "TTM", title: t("financials.mode.ttmTitle") },
                    { id: "yoy", label: "YoY %" },
                    { id: "qoq", label: "QoQ %" },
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
                <span className="font-mono text-[10px] text-muted-foreground">
                  Fiscal years covered: {cov.years.length > 0 ? cov.years.join(", ") : "none"} — from Q4 / year-end
                  filings or four aligned quarters; history grows as older filings are parsed.
                </span>
                <SegmentedControl<SeriesMode>
                  value={aMode}
                  onChange={setAMode}
                  options={[
                    { id: "value", label: t("financials.mode.values") },
                    { id: "yoy", label: "YoY %" },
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
          <summary className="cursor-pointer">Source filings ({s.sources.length})</summary>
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
        <span className="font-mono text-[10px] text-muted-foreground">
          From the statement of cash flows. Free cash flow = operating cash flow − purchases of property, plant &amp;
          equipment and intangibles. Quarters are differences of year-to-date figures.
        </span>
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
