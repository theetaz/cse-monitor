import { useQuery } from "@tanstack/react-query";
import {
  CartesianGrid,
  Line,
  LineChart,
  ReferenceArea,
  ReferenceLine,
  ResponsiveContainer,
  Scatter,
  ScatterChart,
  Tooltip,
  XAxis,
  YAxis,
  ZAxis,
} from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi, type RotationQuadrant, type SectorRotation } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, HeuristicBadge, PanelState, Stat, axisTick, dayLabel, isNum, lkr, num, signed, toneOf, tooltipStyle } from "./shared";
import { t } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

function useInternals() {
  return useQuery({ queryKey: ["market-internals"], queryFn: macroApi.internals, staleTime: 10 * 60_000 });
}

const QUAD: Record<Exclude<RotationQuadrant, "">, { label: string; cls: string; color: string }> = {
  leading: { get label() { return t("markets.int.ph.leading"); }, cls: "border-emerald-500/40 bg-emerald-500/12 text-emerald-600 dark:text-emerald-400", color: "#10b981" },
  weakening: { get label() { return t("markets.int.ph.weakening"); }, cls: "border-amber-500/40 bg-amber-500/12 text-amber-600 dark:text-amber-400", color: "#f59e0b" },
  lagging: { get label() { return t("markets.int.ph.lagging"); }, cls: "border-rose-500/40 bg-rose-500/12 text-rose-600 dark:text-rose-400", color: "#f43f5e" },
  improving: { get label() { return t("markets.int.ph.improving"); }, cls: "border-sky-500/40 bg-sky-500/12 text-sky-600 dark:text-sky-400", color: "#38bdf8" },
};

function QuadChip({ q }: { q?: RotationQuadrant }) {
  if (!q) return <span className="text-muted-foreground">n/a</span>;
  const m = QUAD[q];
  return <span className={cn("border px-1 py-px text-[9.5px] font-semibold", m.cls)}>{m.label}</span>;
}

/** MA8: realised volatility of ASPI and S&P SL20. */
export function VolatilityPanel({ className }: { className?: string }) {
  const q = useInternals();
  const v = q.data?.volatility;
  const hist = (v?.aspiVol20dHistory ?? []).map((p) => ({ ...p, label: dayLabel(p.date) }));
  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA8</Badge>
          <CardTitle>{t("chart.group.volatility")}</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">{v?.asOf ? t("markets.int.asOf", { date: shortDate(v.asOf) }) : ""}</span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!v || !isNum(v.aspiVol20d)} emptyText={q.data?.reason || t("markets.int.volNeeds")}>
        {v && (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="grid grid-cols-2 gap-1 p-2 @md:grid-cols-4">
              <Stat label="ASPI 20D" value={num(v.aspiVol20d, 1, "%")} sub="annualised" />
              <Stat label="ASPI 60D" value={num(v.aspiVol60d, 1, "%")} sub="annualised" />
              <Stat label="SL20 20D" value={num(v.sl20Vol20d, 1, "%")} sub="annualised" />
              <Stat label="SL20 60D" value={num(v.sl20Vol60d, 1, "%")} sub="annualised" />
            </div>
            <div className="min-h-[120px] w-full flex-1 px-1">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={hist} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                  <XAxis dataKey="label" tick={axisTick} tickLine={false} axisLine={false} minTickGap={24} />
                  <YAxis tick={axisTick} tickLine={false} axisLine={false} width={34} tickFormatter={(x) => `${x}%`} domain={["auto", "auto"]} />
                  <Tooltip contentStyle={tooltipStyle} formatter={(val) => [`${num(Number(val), 2)}%`, t("markets.int.aspiVol")]} />
                  <Line dataKey="value" stroke="#f59e0b" dot={false} strokeWidth={1.5} isAnimationActive={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </div>
        )}
      </PanelState>
      <Basis lines={[v?.basis]} />
    </Card>
  );
}

function RotationTooltip({ active, payload }: { active?: boolean; payload?: { payload: SectorRotation }[] }) {
  if (!active || !payload?.length) return null;
  const r = payload[0].payload;
  return (
    <div style={tooltipStyle} className="px-2 py-1">
      <div className="font-semibold">{sectorLabel(r.sector)}</div>
      <div>{t("markets.int.rsMom", { rs: signed(r.rs3M, 2, "pp"), mom: signed(r.rsMomentum, 2, "pp") })}</div>
      <div>3M {signed(r.return3M, 2, "%")} · 1M {signed(r.return1M, 2, "%")}</div>
    </div>
  );
}

/** MA8: relative-strength rotation of official industry group indices vs ASPI. */
export function RotationPanel({ className }: { className?: string }) {
  const q = useInternals();
  const rows = q.data?.rotation ?? [];
  const plotted = rows.filter((r) => isNum(r.rs3M) && isNum(r.rsMomentum) && r.quadrant);
  const asOf = rows.find((r) => r.asOf)?.asOf;
  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA8</Badge>
          <CardTitle>{t("markets.int.rotation")}</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">{asOf ? t("markets.int.asOf", { date: shortDate(asOf) }) : ""}</span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={t("markets.int.noGroupIdx")} rows={8}>
        <div className="grid min-h-0 flex-1 grid-cols-1 @3xl:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
          <div className="h-[260px] w-full px-1 @3xl:h-auto @3xl:min-h-[260px]">
            <ResponsiveContainer width="100%" height="100%">
              <ScatterChart margin={{ top: 8, right: 10, left: 0, bottom: 8 }}>
                <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                <ReferenceArea x1={0} y1={0} fill="#10b981" fillOpacity={0.04} ifOverflow="extendDomain" />
                <XAxis type="number" dataKey="rs3M" name="RS 3M" tick={axisTick} tickLine={false} axisLine={false} unit="pp" />
                <YAxis type="number" dataKey="rsMomentum" name="Momentum" tick={axisTick} tickLine={false} axisLine={false} width={40} unit="pp" />
                <ZAxis range={[40, 40]} />
                <ReferenceLine x={0} stroke="currentColor" opacity={0.3} />
                <ReferenceLine y={0} stroke="currentColor" opacity={0.3} />
                <Tooltip content={<RotationTooltip />} />
                {(Object.keys(QUAD) as Exclude<RotationQuadrant, "">[]).map((k) => (
                  <Scatter
                    key={k}
                    name={QUAD[k].label}
                    data={plotted.filter((r) => r.quadrant === k)}
                    fill={QUAD[k].color}
                    isAnimationActive={false}
                    label={{ dataKey: "code", position: "top", fontSize: 8.5, fill: "currentColor", opacity: 0.75 }}
                  />
                ))}
              </ScatterChart>
            </ResponsiveContainer>
          </div>
          <div className="min-h-0 overflow-auto border-t border-border @3xl:border-l @3xl:border-t-0">
            <table className="w-full text-left font-mono text-[10.5px] tabular">
              <thead className="sticky top-0 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
                <tr>
                  <th className="px-2 py-1">{t("markets.int.industryGroup")}</th>
                  <th className="px-1.5 py-1 text-right">1W</th>
                  <th className="px-1.5 py-1 text-right">1M</th>
                  <th className="px-1.5 py-1 text-right">3M</th>
                  <th className="px-1.5 py-1 text-right" title={t("markets.int.rsTitle")}>RS 3M</th>
                  <th className="px-1.5 py-1 text-right" title={t("markets.int.momTitle")}>{t("markets.int.mom")}</th>
                  <th className="px-1.5 py-1 text-right">{t("markets.int.vol20")}</th>
                  <th className="px-2 py-1">{t("markets.int.phase")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/40">
                {rows.map((r) => (
                  <tr key={r.code} className="hover:bg-muted/30">
                    <td className="max-w-[170px] truncate px-2 py-1" title={`${r.sector} (${r.code})`}>
                      <span className="mr-1 text-muted-foreground">{r.code}</span>
                      {sectorLabel(r.sector)}
                    </td>
                    <td className={cn("px-1.5 py-1 text-right", toneOf(r.return1W))}>{signed(r.return1W, 1)}</td>
                    <td className={cn("px-1.5 py-1 text-right", toneOf(r.return1M))}>{signed(r.return1M, 1)}</td>
                    <td className={cn("px-1.5 py-1 text-right", toneOf(r.return3M))}>{signed(r.return3M, 1)}</td>
                    <td className={cn("px-1.5 py-1 text-right font-semibold", toneOf(r.rs3M))}>{signed(r.rs3M, 1)}</td>
                    <td className={cn("px-1.5 py-1 text-right", toneOf(r.rsMomentum))}>{signed(r.rsMomentum, 1)}</td>
                    <td className="px-1.5 py-1 text-right">{num(r.vol20d, 1)}</td>
                    <td className="px-2 py-1">
                      <QuadChip q={r.quadrant} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </PanelState>
      <Basis lines={[q.data?.rotationBasis]} />
    </Card>
  );
}

/** MA8: turnover concentration, idle stocks, price impact and pressure days. */
export function LiquidityPanel({ className }: { className?: string }) {
  const q = useInternals();
  const l = q.data?.liquidity;
  const p = q.data?.pressure;
  const hist = (l?.history ?? []).map((c) => ({ ...c, label: dayLabel(c.date) }));
  const impact = (l?.impactBySector ?? []).filter((s) => isNum(s.medianImpactPerMn));
  const maxImpact = Math.max(0.0001, ...impact.map((s) => s.medianImpactPerMn ?? 0));
  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA8</Badge>
          <CardTitle>{t("screener.group.liquidity")}</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">{l?.today ? t("markets.int.session", { date: shortDate(l.today.date) }) : ""}</span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!l} emptyText={q.data?.reason} rows={6}>
        {l && (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="grid grid-cols-2 gap-1 p-2 @md:grid-cols-4">
              <Stat
                label={t("markets.int.top5top10")}
                value={`${num(l.today?.top5Pct, 0, "%")} / ${num(l.today?.top10Pct, 0, "%")}`}
                sub={l.today?.topSymbols?.slice(0, 3).join(" · ")}
                title={l.todaySource}
              />
              <Stat label="HHI" value={num(l.today?.hhi, 0)} sub={t("markets.int.tradedLkr", { n: l.today?.traded ?? "n/a", lkr: lkr(l.today?.total) })} />
              <Stat
                label={t("markets.int.noTrade")}
                value={isNum(l.zeroTurnoverToday) ? `${l.zeroTurnoverToday}` : "n/a"}
                sub={t("markets.int.idle5", { n: isNum(l.idle5Sessions) ? l.idle5Sessions : "n/a", total: l.listedOrdinary })}
              />
              <Stat label={t("markets.int.medImpact")} value={num(l.medianImpactPerMn, 3, "%")} sub={t("markets.int.perMn")} />
            </div>
            <div className="h-[120px] w-full px-1">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={hist} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
                  <XAxis dataKey="label" tick={axisTick} tickLine={false} axisLine={false} minTickGap={24} />
                  <YAxis domain={[0, 100]} tick={axisTick} tickLine={false} axisLine={false} width={34} tickFormatter={(x) => `${x}%`} />
                  <Tooltip contentStyle={tooltipStyle} formatter={(val, name) => [`${num(Number(val), 1)}%`, name]} />
                  <Line dataKey="top5Pct" name="Top 5 share" stroke="#f59e0b" dot={false} strokeWidth={1.5} isAnimationActive={false} />
                  <Line dataKey="top10Pct" name="Top 10 share" stroke="#38bdf8" dot={false} strokeWidth={1.25} isAnimationActive={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
            <div className="border-t border-border px-2.5 pt-1 font-mono text-[9px] uppercase tracking-wider text-muted-foreground">{t("markets.int.impactBySector")}</div>
            <div className="min-h-0 flex-1 overflow-auto px-2.5 py-1">
              {impact.length === 0 ? (
                <div className="text-[10.5px] text-muted-foreground">{t("markets.int.impactNa")}</div>
              ) : (
                impact.map((s) => (
                  <div key={s.sector} className="flex items-center gap-2 py-0.5 font-mono text-[10px]">
                    <span className="w-[42%] truncate" title={s.sector}>
                      {sectorLabel(s.sector)}
                    </span>
                    <span className="flex h-1.5 flex-1 bg-muted">
                      <span className="bg-amber-500/80" style={{ width: `${((s.medianImpactPerMn ?? 0) / maxImpact) * 100}%` }} />
                    </span>
                    <span className="w-[62px] text-right tabular">{num(s.medianImpactPerMn, 3, "%")}</span>
                  </div>
                ))
              )}
            </div>
            {p && (
              <div className="flex flex-wrap items-center gap-2 border-t border-border px-2.5 py-1.5 font-mono text-[10.5px]" title={p.basis}>
                <span className="text-muted-foreground">{t("markets.int.lastN", { windowSessions: p.windowSessions })}</span>
                <span className="text-rose-600 dark:text-rose-400">{p.distributionDays} distribution</span>
                <span className="text-emerald-600 dark:text-emerald-400">{p.accumulationDays} accumulation</span>
                {p.heuristic && <HeuristicBadge />}
              </div>
            )}
          </div>
        )}
      </PanelState>
      <Basis lines={[...(l?.basis ?? []), p?.basis]} />
    </Card>
  );
}
