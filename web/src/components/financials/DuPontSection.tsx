import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { DuPontRow } from "@/lib/api/financials";
import { EmptyBlock, NA, Panel, fmtValue, tooltipStyle } from "./shared";

const COLS: { key: keyof DuPontRow; label: string; unit: string; title: string }[] = [
  { key: "netMargin", label: "Net margin", unit: "%", title: "profit to owners ÷ revenue" },
  { key: "assetTurnover", label: "Asset turnover", unit: "x", title: "revenue ÷ average total assets" },
  { key: "equityMultiplier", label: "Equity multiplier", unit: "x", title: "average total assets ÷ average owners' equity" },
  { key: "roe", label: "ROE", unit: "%", title: "net margin × asset turnover × equity multiplier" },
  { key: "taxBurden", label: "Tax & NCI burden", unit: "x", title: "profit to owners ÷ profit before tax" },
  { key: "interestBurden", label: "Interest burden", unit: "x", title: "profit before tax ÷ operating profit" },
  { key: "ebitMargin", label: "EBIT margin", unit: "%", title: "operating profit ÷ revenue" },
];

export function DuPontSection({ rows, basis }: { rows: DuPontRow[]; basis: string }) {
  if (rows.length === 0) {
    return <EmptyBlock>No period with revenue, profit, assets and equity parsed: DuPont is unavailable.</EmptyBlock>;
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
      <Panel title="ROE decomposition" className="@5xl:col-span-3">
        <div className="overflow-x-auto">
          <table className="w-full min-w-max text-right font-mono text-[11px] tabular">
            <thead className="border-b border-border text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="py-1 pr-2 text-left">Period</th>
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
                  <td className="py-1 pr-2 text-left font-sans text-foreground" title={`period end ${r.periodEnd}`}>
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
      <Panel title="ROE drivers over time" className="@5xl:col-span-2">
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
