import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { DuPontRow } from "@/lib/api/financials";
import { EmptyBlock, NA, Panel, fmtValue, tooltipStyle } from "./shared";
import { t } from "@/lib/i18n";

const COLS: { key: keyof DuPontRow; label: string; unit: string; title: string }[] = [
  { key: "netMargin", get label() { return t("financials.metric.netMargin"); }, unit: "%", get title() { return t("financials.dp.f.netMargin"); } },
  { key: "assetTurnover", get label() { return t("financials.dp.assetTurnover"); }, unit: "x", get title() { return t("financials.dp.f.assetTurnover"); } },
  { key: "equityMultiplier", get label() { return t("financials.dp.equityMult"); }, unit: "x", get title() { return t("financials.dp.f.equityMult"); } },
  { key: "roe", get label() { return t("screener.col.roe"); }, unit: "%", get title() { return t("financials.dp.f.roe"); } },
  { key: "taxBurden", get label() { return t("financials.dp.tax"); }, unit: "x", get title() { return t("financials.dp.f.tax"); } },
  { key: "interestBurden", get label() { return t("financials.dp.interest"); }, unit: "x", get title() { return t("financials.dp.f.interest"); } },
  { key: "ebitMargin", get label() { return t("financials.dp.ebit"); }, unit: "%", get title() { return t("financials.dp.f.ebit"); } },
];

export function DuPontSection({ rows, basis }: { rows: DuPontRow[]; basis: string }) {
  if (rows.length === 0) {
    return <EmptyBlock>{t("financials.dp.none")}</EmptyBlock>;
  }
  const chart = [...rows].reverse().map((r) => ({
    label: r.label,
    netMargin: r.netMargin,
    assetTurnover: r.assetTurnover,
    equityMultiplier: r.equityMultiplier,
    roe: r.roe,
  }));
  return (
    <div className="grid grid-cols-1 gap-2 @5xl:grid-cols-5">
      <Panel title={t("financials.dp.title")} className="@5xl:col-span-3">
        <div className="overflow-x-auto">
          <table className="w-full min-w-max text-right font-mono text-[11px] tabular">
            <thead className="border-b border-border text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="py-1 pr-2 text-left">{t("common.period")}</th>
                {COLS.map((c) => (
                  <th key={c.key} className="px-2 py-1" title={c.title}>
                    {c.label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.label} className="border-b border-border/30 hover:bg-muted/30">
                  <td className="py-1 pr-2 text-left font-sans text-foreground" title={t("financials.dp.periodEnd", { date: r.periodEnd })}>
                    {r.label}
                  </td>
                  {COLS.map((c) => {
                    const v = r[c.key] as number | null;
                    return (
                      <td key={c.key} className={`px-2 py-1 ${c.key === "roe" ? "font-semibold text-foreground" : ""}`}>
                        {v === null ? <NA reason={r.reason} /> : fmtValue(v, c.unit, c.unit === "x" ? 3 : 2)}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="mt-2 font-mono text-[10px] text-muted-foreground">{basis}</p>
      </Panel>
      <Panel title={t("financials.dp.drivers")} className="@5xl:col-span-2">
        <div className="h-[220px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={chart} margin={{ top: 8, right: 4, left: 0, bottom: 0 }}>
              <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
              <XAxis dataKey="label" tick={{ fontSize: 9.5, fill: "var(--muted-foreground)" }} />
              <YAxis yAxisId="pct" tickFormatter={(v) => `${v}%`} tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} width={40} />
              <YAxis yAxisId="x" orientation="right" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} width={32} />
              <Tooltip contentStyle={tooltipStyle} />
              <Bar yAxisId="pct" dataKey="roe" name="ROE %" fill="#f59e0b" radius={[2, 2, 0, 0]} />
              <Bar yAxisId="pct" dataKey="netMargin" name="Net margin %" fill="#38bdf8" radius={[2, 2, 0, 0]} />
              <Line yAxisId="x" dataKey="equityMultiplier" name="Equity multiplier (x)" stroke="#a855f7" strokeWidth={2} dot={{ r: 3 }} />
              <Line yAxisId="x" dataKey="assetTurnover" name="Asset turnover (x)" stroke="#10b981" strokeWidth={2} dot={{ r: 3 }} />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      </Panel>
    </div>
  );
}
