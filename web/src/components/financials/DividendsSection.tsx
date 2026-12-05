import { Bar, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { DividendView } from "@/lib/api/financials";
import { fmtNum } from "@/lib/format";
import { Badge } from "@/components/ui/badge";
import { EmptyBlock, NA, Notes, Panel, fmtValue, tooltipStyle } from "./shared";
import { t } from "@/lib/i18n";

const PERIOD_LABEL: Record<string, string> = {
  get first_interim() { return t("financials.div.p.first"); },
  get second_interim() { return t("financials.div.p.second"); },
  get third_interim() { return t("financials.div.p.third"); },
  get fourth_interim() { return t("financials.div.p.fourth"); },
  interim: "interim",
  final: "final",
  get first_and_final() { return t("financials.div.p.firstFinal"); },
  special: "special",
};

export function DividendsSection({ view }: { view: DividendView }) {
  if (view.years.length === 0 && view.events.length === 0) {
    return (
      <div className="space-y-2">
        <EmptyBlock>{t("financials.div.none")}</EmptyBlock>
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
        <Panel title={t("financials.div.dpsTitle")} className="@5xl:col-span-2">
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
        <Panel title={t("financials.div.byFy")} className="@5xl:col-span-3">
          <div className="max-h-[260px] overflow-auto">
            <table className="w-full text-right font-mono text-[11px] tabular">
              <thead className="sticky top-0 border-b border-border bg-background text-[9.5px] uppercase text-muted-foreground">
                <tr>
                  <th className="py-1 pr-2 text-left">{t("financials.div.fy")}</th>
                  <th className="px-2 py-1">{t("screener.col.dpsTtm")}</th>
                  <th className="px-2 py-1">{t("financials.div.cashScrip")}</th>
                  <th className="px-2 py-1">{t("screener.col.epsTtm")}</th>
                  <th className="px-2 py-1" title={t("financials.div.payoutTitle")}>{t("financials.div.payout")}</th>
                  <th className="px-2 py-1" title={t("financials.div.yieldTitle")}>{t("financials.div.yield")}</th>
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
                    <td className="px-2 py-1">{y.eps === null ? <NA reason={t("financials.div.r.noEps")} /> : fmtNum(y.eps, 2)}</td>
                    <td className="px-2 py-1">
                      {y.payoutPct === null ? <NA reason={t("financials.div.r.needEps")} /> : fmtValue(y.payoutPct, "%", 1)}
                    </td>
                    <td className="px-2 py-1" title={y.priceDate ? t("financials.div.closeOn", { price: y.price, date: y.priceDate }) : undefined}>
                      {y.yieldPct === null ? <NA reason={t("financials.div.r.noClose")} /> : fmtValue(y.yieldPct, "%", 2)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Panel>
      </div>

      <Panel title={t("financials.div.events", { count: view.events.length })}>
        <div className="max-h-[280px] overflow-auto">
          <table className="w-full min-w-max text-right font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-background text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="py-1 pr-2 text-left">{t("financials.div.fy")}</th>
                <th className="px-2 py-1 text-left">{t("common.type")}</th>
                <th className="px-2 py-1">{t("screener.col.dpsTtm")}</th>
                <th className="px-2 py-1">{t("calendar.announced")}</th>
                <th className="px-2 py-1">{t("financials.div.xd")}</th>
                <th className="px-2 py-1">{t("financials.div.payment")}</th>
                <th className="px-2 py-1" title={t("financials.div.preXdTitle")}>{t("financials.div.preXd")}</th>
                <th className="px-2 py-1">{t("financials.div.yield")}</th>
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
                    title={e.declaredDps !== undefined ? t("financials.div.declared", { dps: e.declaredDps }) : undefined}
                  >
                    {e.dps === null ? <NA reason={t("financials.div.r.noPerShare")} /> : fmtNum(e.dps, 2)}
                    {e.declaredDps !== undefined && <span className="ml-0.5 text-amber-500">*</span>}
                  </td>
                  <td className="px-2 py-1 text-muted-foreground">{e.announcedOn || "—"}</td>
                  <td className="px-2 py-1">{e.xdDate || "—"}</td>
                  <td className="px-2 py-1 text-muted-foreground">{e.paymentDate || "—"}</td>
                  <td className="px-2 py-1">{e.priceBeforeXd === null ? <NA reason={t("financials.div.r.noPreXd")} /> : fmtNum(e.priceBeforeXd, 2)}</td>
                  <td className="px-2 py-1">{e.yieldPct === null ? <NA reason={t("financials.div.r.noPreXd")} /> : fmtValue(e.yieldPct, "%", 2)}</td>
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
