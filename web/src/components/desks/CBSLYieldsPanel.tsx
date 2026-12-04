import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { AlertTriangle, ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { TickerLink } from "@/components/TickerLink";
import type { CBSLYieldsPayload, MacroObservation } from "@/lib/api";
import { fmtNum } from "@/lib/format";
import { NA, shortDate } from "@/lib/coverage";

function pct(v: number | null | undefined, digits = 2): string {
  return v === null || v === undefined || Number.isNaN(v) ? NA : `${v.toFixed(digits)}%`;
}

function RateChip({ obs }: { obs: MacroObservation }) {
  const short = obs.label.replace(/\s*\(.*\)$/, "");
  return (
    <a
      href={obs.sourceUrl}
      target="_blank"
      rel="noreferrer"
      title={`${obs.label}: ${obs.value}${obs.unit === "%" ? "%" : " " + obs.unit}. ${obs.asOfBasis} ${obs.asOf}. Source: ${obs.source}`}
      className="rounded border border-border/60 bg-background/60 px-1.5 py-0.5 hover:bg-accent/60"
    >
      <span className="text-muted-foreground">{short}</span>{" "}
      <span className="font-semibold text-foreground">{obs.value.toFixed(2)}%</span>{" "}
      <span className="text-[9px] text-muted-foreground">({shortDate(obs.asOf)})</span>
    </a>
  );
}

/**
 * Treasury yield curve, policy rates and dividend-yield spreads, all read from
 * CBSL publications by the backend. Missing values are shown as "n/a".
 */
export function CBSLYieldsPanel({
  data,
  onInspectStock,
}: {
  data: CBSLYieldsPayload;
  onInspectStock?: (sym: string) => void;
}) {
  const rf = data.riskFree364DPct;
  return (
    <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-2">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="positive">CBSL CURVE</Badge>
            <CardTitle>Sri Lanka Treasury Yield Curve &amp; Policy Rates</CardTitle>
          </div>
          <div className="flex flex-wrap gap-1.5 font-mono text-[10px] tabular">
            {data.policyRates.observations.length === 0 ? (
              <span className="text-muted-foreground">Policy rates: {NA} (CBSL not synced)</span>
            ) : (
              data.policyRates.observations.map((o) => <RateChip key={o.seriesId} obs={o} />)
            )}
          </div>
        </CardHeader>
        {!data.available || data.curve.length === 0 ? (
          <div className="flex items-start gap-2 p-4 text-xs text-muted-foreground">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
            <span>
              Yield curve unavailable. {data.reason || "No CBSL yield data has been stored yet."}
              {data.errors && data.errors.length > 0 && (
                <span className="mt-1 block font-mono text-[10px]">{data.errors.join(" · ")}</span>
              )}
            </span>
          </div>
        ) : (
          <>
            <div className="h-[220px] w-full px-3 pt-3">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={data.curve} margin={{ top: 8, right: 12, left: 0, bottom: 0 }}>
                  <defs>
                    <linearGradient id="yieldGrad" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#10b981" stopOpacity={0.28} />
                      <stop offset="100%" stopColor="#10b981" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                  <XAxis
                    dataKey="tenor"
                    tick={{ fontSize: 10, fill: "currentColor", opacity: 0.7 }}
                    tickLine={false}
                    axisLine={false}
                  />
                  <YAxis
                    orientation="right"
                    domain={["auto", "auto"]}
                    tickFormatter={(v) => `${v}%`}
                    tick={{ fontSize: 10, fill: "currentColor", opacity: 0.7 }}
                    tickLine={false}
                    axisLine={false}
                    width={44}
                  />
                  <Tooltip
                    contentStyle={{
                      background: "var(--popover)",
                      border: "1px solid var(--border)",
                      borderRadius: "6px",
                      fontSize: "11px",
                      fontFamily: "var(--font-mono)",
                    }}
                    formatter={(val) => [`${Number(val).toFixed(2)}%`, "Mid yield"]}
                  />
                  <Area type="monotone" dataKey="yieldPct" stroke="#10b981" strokeWidth={2} fill="url(#yieldGrad)" />
                </AreaChart>
              </ResponsiveContainer>
            </div>
            <div className="grid grid-cols-4 gap-1 border-t border-border p-2 font-mono text-[10px] sm:grid-cols-7">
              {data.curve.map((pt) => (
                <div
                  key={pt.tenor}
                  className="border border-border/60 bg-background/60 p-1.5 text-center"
                  title={`${pt.series}${pt.maturityDate ? ` matures ${pt.maturityDate}` : ""} · buy ${pt.buyYieldPct}% / sell ${pt.sellYieldPct}%`}
                >
                  <div className="text-[9px] text-muted-foreground">{pt.tenor.replace(" T-", " ")}</div>
                  <div className="font-bold text-foreground tabular">{pt.yieldPct.toFixed(2)}%</div>
                  <div className="text-[9px] text-muted-foreground tabular">
                    {pt.changeBps === null ? `${NA} chg` : `${pt.changeBps > 0 ? "+" : ""}${pt.changeBps} bps`}
                  </div>
                </div>
              ))}
            </div>
            <div className="border-t border-border px-3 py-2 text-[10.5px] text-muted-foreground">
              Quotes as of {shortDate(data.asOf)}
              {data.prevAsOf ? `, change vs ${shortDate(data.prevAsOf)}` : ", no earlier quote stored for change"}. {data.basis}{" "}
              {data.sourceUrl ? (
                <a href={data.sourceUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-0.5 underline">
                  {data.source} <ExternalLink className="h-2.5 w-2.5" />
                </a>
              ) : (
                data.source
              )}
            </div>
          </>
        )}
      </Card>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="amber">EQUITY SPREAD</Badge>
            <CardTitle>CSE Dividend Yields vs 12M T-Bill ({pct(rf)})</CardTitle>
          </div>
          <span className="font-mono text-[10px] text-muted-foreground">
            DY {data.spreadCoverage.withDividendYield}/{data.spreadCoverage.total}
            {data.riskFreeBasis ? ` · ${data.riskFreeBasis}` : ""}
          </span>
        </CardHeader>
        <div className="max-h-[285px] overflow-auto">
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-3 py-1.5">CSE Equity</th>
                <th className="px-2 py-1.5 text-right">Price</th>
                <th className="px-2 py-1.5 text-right">DY %</th>
                <th className="px-3 py-1.5 text-right">Spread vs 12M T-Bill</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {data.equitySpreads.length === 0 ? (
                <tr>
                  <td colSpan={4} className="px-3 py-6 text-center text-xs text-muted-foreground">
                    No stock has a dividend yield yet ({data.spreadCoverage.withDividendYield}/{data.spreadCoverage.total}).
                    Dividend yields appear once dividend history has been loaded (the dividends backfill).
                  </td>
                </tr>
              ) : (
                data.equitySpreads.map((sp) => (
                  <tr key={sp.symbol} className="hover:bg-muted/30">
                    <td className="px-3 py-1.5">
                      <TickerLink
                        symbol={sp.symbol}
                        onNavigate={onInspectStock}
                        className="font-semibold text-amber-600 dark:text-amber-400"
                      >
                        {sp.symbol}
                      </TickerLink>
                      <div className="max-w-[180px] truncate font-sans text-[10px] text-muted-foreground">{sp.name}</div>
                    </td>
                    <td className="px-2 py-1.5 text-right">{fmtNum(sp.price)}</td>
                    <td className="px-2 py-1.5 text-right font-semibold text-emerald-500">{sp.dividendYield.toFixed(2)}%</td>
                    <td
                      className={`px-3 py-1.5 text-right font-semibold ${
                        sp.spreadPct === null
                          ? "text-muted-foreground"
                          : sp.spreadPct >= 0
                            ? "text-emerald-500"
                            : "text-amber-500"
                      }`}
                    >
                      {sp.spreadPct === null ? NA : `${sp.spreadPct >= 0 ? "+" : ""}${sp.spreadPct.toFixed(2)}%`}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
