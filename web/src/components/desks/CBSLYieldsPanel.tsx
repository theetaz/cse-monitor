import { useMemo, useState } from "react";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { AlertTriangle, ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { TickerLink } from "@/components/TickerLink";
import type { CBSLYieldsPayload, MacroObservation } from "@/lib/api";
import { fmtNum } from "@/lib/format";
import { NA, shortDate } from "@/lib/coverage";
import { t } from "@/lib/i18n";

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
      title={`${obs.label}: ${obs.value}${obs.unit === "%" ? "%" : " " + obs.unit}. ${obs.asOfBasis} ${obs.asOf}. ${t("economics.cal.source", { url: obs.source })}`}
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
  return (
    <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-2">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="positive">{t("economics.curve.badge")}</Badge>
            <CardTitle>{t("economics.curve.title")}</CardTitle>
          </div>
          <div className="flex flex-wrap gap-1.5 font-mono text-[10px] tabular">
            {data.policyRates.observations.length === 0 ? (
              <span className="text-muted-foreground">{t("economics.curve.noPolicy", { na: NA })}</span>
            ) : (
              data.policyRates.observations.map((o) => <RateChip key={o.seriesId} obs={o} />)
            )}
          </div>
        </CardHeader>
        {!data.available || data.curve.length === 0 ? (
          <div className="flex items-start gap-2 p-4 text-xs text-muted-foreground">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
            <span>
              {t("economics.curve.unavailable")} {data.reason || t("economics.curve.noData")}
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
                    formatter={(val) => [`${Number(val).toFixed(2)}%`, t("economics.curve.midYield")]}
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
                  title={t("economics.curve.pointTitle", { series: pt.series, maturity: pt.maturityDate ? t("economics.curve.matures", { date: pt.maturityDate }) : "", buy: pt.buyYieldPct, sell: pt.sellYieldPct })}
                >
                  <div className="text-[9px] text-muted-foreground">{pt.tenor.replace(" T-", " ")}</div>
                  <div className="font-bold text-foreground tabular">{pt.yieldPct.toFixed(2)}%</div>
                  <div className="text-[9px] text-muted-foreground tabular">
                    {pt.changeBps === null ? t("economics.curve.chg", { na: NA }) : `${pt.changeBps > 0 ? "+" : ""}${pt.changeBps} bp`}
                  </div>
                </div>
              ))}
            </div>
            <div className="border-t border-border px-3 py-2 text-[10.5px] text-muted-foreground">
              {t("economics.curve.asOf", { date: shortDate(data.asOf) })}
              {data.prevAsOf ? t("economics.curve.changeVs", { date: shortDate(data.prevAsOf) }) : t("economics.curve.noPrev")}. {data.basis}{" "}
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

      <DividendSpreadCard data={data} onInspectStock={onInspectStock} />
    </div>
  );
}

type SpreadSort = "spread" | "dy" | "symbol" | "sector";

/**
 * MA14: every dividend payer's trailing dividend yield against the live CBSL
 * 12M T-bill yield, with sector, DPS and the yield's as-of date.
 */
function DividendSpreadCard({
  data,
  onInspectStock,
}: {
  data: CBSLYieldsPayload;
  onInspectStock?: (sym: string) => void;
}) {
  const rf = data.riskFree364DPct;
  const [sort, setSort] = useState<SpreadSort>("spread");
  const [filter, setFilter] = useState("");
  const rows = useMemo(() => {
    const f = filter.trim().toLowerCase();
    const list = data.equitySpreads.filter(
      (sp) => !f || sp.symbol.toLowerCase().includes(f) || sp.name.toLowerCase().includes(f) || (sp.sector || "").toLowerCase().includes(f)
    );
    list.sort((a, b) => {
      switch (sort) {
        case "symbol":
          return a.symbol.localeCompare(b.symbol);
        case "sector":
          return (a.sector || "~").localeCompare(b.sector || "~") || b.dividendYield - a.dividendYield;
        case "dy":
          return b.dividendYield - a.dividendYield;
        default:
          return (b.spreadPct ?? b.dividendYield - 1e6) - (a.spreadPct ?? a.dividendYield - 1e6);
      }
    });
    return list;
  }, [data.equitySpreads, sort, filter]);
  const above = rf === null ? null : data.equitySpreads.filter((sp) => sp.dividendYield > rf).length;

  const th = (key: SpreadSort, label: string, cls = "") => (
    <th
      className={`cursor-pointer select-none px-2 py-1.5 hover:text-foreground ${cls} ${sort === key ? "text-foreground" : ""}`}
      onClick={() => setSort(key)}
    >
      {label}
      {sort === key ? " ▾" : ""}
    </th>
  );

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">{t("economics.spread.badge")}</Badge>
          <CardTitle>{t("economics.spread.title", { rate: pct(rf) })}</CardTitle>
        </div>
        <div className="flex items-center gap-2">
          <span className="font-mono text-[10px] text-muted-foreground">
            {t("economics.spread.payers", { count: data.equitySpreads.length })}
            {above !== null ? t("economics.spread.above", { count: above }) : ""} · DY {data.spreadCoverage.withDividendYield}/{data.spreadCoverage.total}
          </span>
          <input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={t("economics.spread.filter")}
            className="h-5 w-24 border border-border bg-background px-1.5 font-mono text-[10px] outline-none focus:border-amber-500/60"
          />
        </div>
      </CardHeader>
      {/* At xl the yield curve card sets the row height and the list scrolls inside it. */}
      <div className="relative min-h-0 flex-1 xl:min-h-[260px]">
        <div className="max-h-[340px] overflow-auto xl:absolute xl:inset-0 xl:max-h-none">
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                {th("symbol", t("economics.spread.equity"), "px-3")}
                {th("sector", t("economics.spread.sector"))}
                <th className="px-2 py-1.5 text-right">{t("economics.spread.price")}</th>
                <th className="px-2 py-1.5 text-right">DPS TTM</th>
                {th("dy", "DY %", "text-right")}
                {th("spread", t("economics.spread.spread"), "px-3 text-right")}
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-3 py-6 text-center text-xs text-muted-foreground">
                    {data.equitySpreads.length === 0
                      ? t("economics.spread.noYield", { with: data.spreadCoverage.withDividendYield, total: data.spreadCoverage.total })
                      : t("economics.spread.noMatch")}
                  </td>
                </tr>
              ) : (
                rows.map((sp) => (
                  <tr key={sp.symbol} className="hover:bg-muted/30">
                    <td className="px-3 py-1">
                      <TickerLink symbol={sp.symbol} onNavigate={onInspectStock} className="font-semibold text-amber-600 dark:text-amber-400">
                        {sp.symbol}
                      </TickerLink>
                      <div className="max-w-[170px] truncate font-sans text-[10px] text-muted-foreground">{sp.name}</div>
                    </td>
                    <td className="max-w-[130px] truncate px-2 py-1 font-sans text-[10px] text-muted-foreground" title={sp.sector}>
                      {sp.sector || NA}
                    </td>
                    <td className="px-2 py-1 text-right">{fmtNum(sp.price)}</td>
                    <td className="px-2 py-1 text-right">{sp.dpsTtm === undefined ? NA : fmtNum(sp.dpsTtm)}</td>
                    <td
                      className="px-2 py-1 text-right font-semibold text-emerald-500"
                      title={[sp.yieldBasis, sp.yieldAsOf ? t("economics.spread.asOf", { date: shortDate(sp.yieldAsOf) }) : ""].filter(Boolean).join(" · ") || undefined}
                    >
                      {sp.dividendYield.toFixed(2)}%
                    </td>
                    <td
                      className={`px-3 py-1 text-right font-semibold ${
                        sp.spreadPct === null ? "text-muted-foreground" : sp.spreadPct >= 0 ? "text-emerald-500" : "text-amber-500"
                      }`}
                    >
                      {sp.spreadPct === null ? NA : `${sp.spreadPct >= 0 ? "+" : ""}${sp.spreadPct.toFixed(2)}pp`}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
      <div className="border-t border-border px-3 py-1.5 text-[10px] text-muted-foreground">
        {t("economics.spread.note", {
          basis: data.riskFreeBasis ? ` (${data.riskFreeBasis})` : data.asOf ? ` (CBSL, ${shortDate(data.asOf)})` : "",
        })}
      </div>
    </Card>
  );
}
