import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { DividendView } from "@/lib/api/financials";
import { fmtNum } from "@/lib/format";
import { Badge } from "@/components/ui/badge";
import { EmptyBlock, NA, Notes, Panel, fmtValue, tooltipStyle } from "./shared";

const PERIOD_LABEL: Record<string, string> = {
  first_interim: "1st interim",
  second_interim: "2nd interim",
  third_interim: "3rd interim",
  fourth_interim: "4th interim",
  interim: "interim",
  final: "final",
  first_and_final: "first & final",
  special: "special",
};

export function DividendsSection({ view }: { view: DividendView }) {
  if (view.years.length === 0 && view.events.length === 0) {
    return (
      <div className="space-y-2">
        <EmptyBlock>No dividends in the synced CSE announcement history for this company.</EmptyBlock>
        <Notes notes={view.notes} />
      </div>
    );
  }
  const chart = [...view.years].reverse().map((y) => ({
    fy: y.fiscalYear,
    cash: y.cashDps || null,
    scrip: y.scripDps || null,
    payout: y.payoutPct,
    yield: y.yieldPct,
  }));
  return (
    <div className="space-y-2">
      <div className="grid grid-cols-1 gap-2 @5xl:grid-cols-5">
        <Panel title="Dividend per share by financial year (LKR)" className="@5xl:col-span-2">
          <div className="h-[230px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={chart} margin={{ top: 8, right: 4, left: 0, bottom: 0 }}>
                <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
                <XAxis dataKey="fy" tick={{ fontSize: 9.5, fill: "var(--muted-foreground)" }} />
                <YAxis yAxisId="dps" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} width={40} />
                <YAxis
                  yAxisId="pct"
                  orientation="right"
                  tickFormatter={(v) => `${v}%`}
                  tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                  width={38}
                />
                <Tooltip contentStyle={tooltipStyle} />
                <Bar yAxisId="dps" dataKey="cash" stackId="d" name="Cash DPS" fill="#10b981" />
                <Bar yAxisId="dps" dataKey="scrip" stackId="d" name="Scrip DPS" fill="#a855f7" radius={[2, 2, 0, 0]} />
                <Line yAxisId="pct" dataKey="payout" name="Payout %" stroke="#f59e0b" strokeWidth={2} dot={{ r: 3 }} connectNulls />
                <Line yAxisId="pct" dataKey="yield" name="FY-end yield %" stroke="#38bdf8" strokeWidth={2} dot={{ r: 3 }} connectNulls />
              </ComposedChart>
            </ResponsiveContainer>
          </div>
        </Panel>
        <Panel title="By financial year" className="@5xl:col-span-3">
          <div className="max-h-[260px] overflow-auto">
            <table className="w-full text-right font-mono text-[11px] tabular">
              <thead className="sticky top-0 border-b border-border bg-background text-[9.5px] uppercase text-muted-foreground">
                <tr>
                  <th className="py-1 pr-2 text-left">FY</th>
                  <th className="px-2 py-1">DPS</th>
                  <th className="px-2 py-1">Cash / scrip</th>
                  <th className="px-2 py-1">EPS</th>
                  <th className="px-2 py-1" title="DPS ÷ fiscal-year EPS">
                    Payout
                  </th>
                  <th className="px-2 py-1" title="DPS ÷ close at the fiscal year end">
                    Yield
                  </th>
                </tr>
              </thead>
              <tbody>
                {view.years.map((y) => (
                  <tr key={y.fiscalYear} className="border-b border-border/30 hover:bg-muted/30">
                    <td className="py-1 pr-2 text-left font-sans text-foreground">
                      {y.fiscalYear}
                      {y.partial && (
                        <Badge variant="outline" className="ml-1.5" title={y.note}>
                          partial
                        </Badge>
                      )}
                      {y.special && (
                        <Badge variant="sky" className="ml-1">
                          special
                        </Badge>
                      )}
                    </td>
                    <td className="px-2 py-1 font-semibold text-foreground">{fmtNum(y.dps, 2)}</td>
                    <td className="px-2 py-1 text-muted-foreground">
                      {fmtNum(y.cashDps, 2)} / {fmtNum(y.scripDps, 2)}
                    </td>
                    <td className="px-2 py-1">{y.eps === null ? <NA reason="no fiscal-year EPS parsed" /> : fmtNum(y.eps, 2)}</td>
                    <td className="px-2 py-1">
                      {y.payoutPct === null ? <NA reason="needs positive fiscal-year EPS" /> : fmtValue(y.payoutPct, "%", 1)}
                    </td>
                    <td className="px-2 py-1" title={y.priceDate ? `close ${y.price} on ${y.priceDate}` : undefined}>
                      {y.yieldPct === null ? <NA reason="no stored close in that fiscal year, or no dividend" /> : fmtValue(y.yieldPct, "%", 2)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Panel>
      </div>

      <Panel title={`Dividend events (${view.events.length})`}>
        <div className="max-h-[280px] overflow-auto">
          <table className="w-full min-w-max text-right font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-background text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="py-1 pr-2 text-left">FY</th>
                <th className="px-2 py-1 text-left">Type</th>
                <th className="px-2 py-1">DPS</th>
                <th className="px-2 py-1">Announced</th>
                <th className="px-2 py-1">XD</th>
                <th className="px-2 py-1">Payment</th>
                <th className="px-2 py-1" title="close on the last session before XD">
                  Price pre-XD
                </th>
                <th className="px-2 py-1">Yield</th>
              </tr>
            </thead>
            <tbody>
              {view.events.map((e, i) => (
                <tr key={`${e.xdDate}-${e.periodType}-${i}`} className="border-b border-border/30 hover:bg-muted/30">
                  <td className="py-1 pr-2 text-left">{e.fiscalYear || "n/a"}</td>
                  <td className="px-2 py-1 text-left text-muted-foreground" title={e.remarks}>
                    {PERIOD_LABEL[e.periodType] ?? e.periodType} · {e.kind}
                  </td>
                  <td
                    className="px-2 py-1 text-foreground"
                    title={e.declaredDps !== undefined ? `declared ${e.declaredDps}, adjusted for a later share split` : undefined}
                  >
                    {e.dps === null ? <NA reason="no per-share amount for this share class" /> : fmtNum(e.dps, 2)}
                    {e.declaredDps !== undefined && <span className="ml-0.5 text-amber-500">*</span>}
                  </td>
                  <td className="px-2 py-1 text-muted-foreground">{e.announcedOn || "—"}</td>
                  <td className="px-2 py-1">{e.xdDate || "—"}</td>
                  <td className="px-2 py-1 text-muted-foreground">{e.paymentDate || "—"}</td>
                  <td className="px-2 py-1">{e.priceBeforeXd === null ? <NA reason="no stored close before XD" /> : fmtNum(e.priceBeforeXd, 2)}</td>
                  <td className="px-2 py-1">{e.yieldPct === null ? <NA reason="no stored close before XD" /> : fmtValue(e.yieldPct, "%", 2)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Panel>
      <p className="font-mono text-[10px] text-muted-foreground">{view.basis}</p>
      <Notes notes={view.notes} />
    </div>
  );
}
