import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { CartesianGrid, Label, ReferenceLine, ResponsiveContainer, Scatter, ScatterChart, Tooltip, XAxis, YAxis, ZAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Basis, HeuristicBadge, PanelState, axisTick, isNum, lkr, num, signed, toneOf, tooltipStyle } from "@/components/internals/shared";
import { studiesApi, type SectorRegime } from "@/lib/api/studies";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

export const REGIME_COLORS: Record<string, string> = {
  "Growth at reasonable price": "#10b981",
  Value: "#06b6d4",
  "In line with market": "#94a3b8",
  Expensive: "#f59e0b",
  "Earnings decline": "#f43f5e",
  "Insufficient data": "#64748b",
};

/** Growth axis is clipped so one low-base sector does not flatten the rest. */
const GROWTH_CLIP = 150;
const PE_MAX = 100;

interface Point {
  x: number;
  y: number;
  z: number;
  clipped: boolean;
  r: SectorRegime;
}

function RegimeTooltip({ active, payload }: { active?: boolean; payload?: { payload: Point }[] }) {
  const p = active ? payload?.[0]?.payload : undefined;
  if (!p) return null;
  const r = p.r;
  return (
    <div style={tooltipStyle} className="max-w-[280px] px-2 py-1.5">
      <div className="font-semibold">{sectorLabel(r.sector)}</div>
      <div style={{ color: REGIME_COLORS[r.regime] }}>{r.regime}</div>
      <div>{t("research.reg.peGrowth", { pe: num(r.pe, 1), growth: signed(r.growth.growthPct, 1, "%") })}{p.clipped ? t("research.reg.clipped") : ""}</div>
      <div>{t("research.reg.peg", { peg: num(r.peg, 2), rel: num(r.relPe, 2) })}</div>
      <div className="opacity-75">{r.reason}</div>
    </div>
  );
}

/**
 * MA7: industry P/E against TTM earnings growth by official sector, with the
 * heuristic regime label and its rule.
 */
export function SectorRegimesPanel({ className }: { className?: string }) {
  const q = useQuery({ queryKey: ["sector-regimes"], queryFn: studiesApi.sectorRegimes, staleTime: 10 * 60_000 });
  const v = q.data;
  const { points, off } = useMemo(() => {
    const pts: Point[] = [];
    const offChart: SectorRegime[] = [];
    for (const r of v?.sectors ?? []) {
      const g = r.growth.growthPct;
      if (!isNum(r.pe) || r.pe <= 0 || r.pe > PE_MAX || !isNum(g)) {
        offChart.push(r);
        continue;
      }
      const clipped = Math.abs(g) > GROWTH_CLIP;
      pts.push({ x: Math.max(-GROWTH_CLIP, Math.min(GROWTH_CLIP, g)), y: r.pe, z: r.marketCap, clipped, r });
    }
    return { points: pts, off: offChart };
  }, [v]);
  const groups = useMemo(() => {
    const by = new Map<string, Point[]>();
    for (const p of points) by.set(p.r.regime, [...(by.get(p.r.regime) ?? []), p]);
    return [...by.entries()];
  }, [points]);

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA7</Badge>
          <CardTitle>{t("research.reg.title")}</CardTitle>
          <HeuristicBadge />
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">{t("research.reg.meta", { pe: num(v?.marketPe, 2), count: v?.sectors.length ?? 0 })}</span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!!v && v.sectors.length === 0} emptyText={t("markets.int.sf.noQuotes")} rows={8}>
        <div className="grid grid-cols-1 @4xl:grid-cols-[minmax(0,6fr)_minmax(0,5fr)]">
          <div className="min-w-0 border-b border-border p-2 @4xl:border-b-0 @4xl:border-r">
            <div className="h-[340px] w-full">
              <ResponsiveContainer width="100%" height="100%">
                <ScatterChart margin={{ top: 10, right: 16, bottom: 18, left: 0 }}>
                  <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.6} />
                  <XAxis type="number" dataKey="x" tick={axisTick} domain={["auto", "auto"]} tickFormatter={(x: number) => `${x}%`}>
                    <Label value="TTM earnings growth (YoY)" position="insideBottom" offset={-10} style={{ fontSize: 9.5, fill: "var(--muted-foreground)" }} />
                  </XAxis>
                  <YAxis type="number" dataKey="y" tick={axisTick} width={40} domain={[0, "auto"]}>
                    <Label value="Aggregate P/E" angle={-90} position="insideLeft" offset={12} style={{ fontSize: 9.5, fill: "var(--muted-foreground)" }} />
                  </YAxis>
                  <ZAxis type="number" dataKey="z" range={[40, 600]} />
                  {isNum(v?.marketPe) && <ReferenceLine y={v.marketPe} stroke="var(--primary)" strokeDasharray="4 3" label={{ value: `mkt ${v.marketPe.toFixed(1)}`, position: "right", fontSize: 9, fill: "var(--primary)" }} />}
                  <ReferenceLine x={0} stroke="var(--muted-foreground)" opacity={0.6} />
                  {v && <ReferenceLine x={v.thresholds.garpMinGrowth} stroke="#10b981" strokeDasharray="2 4" opacity={0.6} />}
                  <Tooltip content={<RegimeTooltip />} cursor={{ strokeDasharray: "3 3" }} />
                  {groups.map(([regime, pts]) => (
                    <Scatter key={regime} name={regime} data={pts} fill={REGIME_COLORS[regime] ?? "#94a3b8"} fillOpacity={0.75} stroke="var(--background)" isAnimationActive={false} />
                  ))}
                </ScatterChart>
              </ResponsiveContainer>
            </div>
            <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1 font-mono text-[9.5px] text-muted-foreground">
              {Object.entries(REGIME_COLORS).map(([k, c]) => (
                <span key={k} className="inline-flex items-center gap-1">
                  <span className="h-2 w-2 rounded-full" style={{ backgroundColor: c }} />
                  {k}
                </span>
              ))}
              <span>{t("research.reg.bubble", { clip: GROWTH_CLIP })}</span>
            </div>
            {off.length > 0 && (
              <div className="mt-1 font-mono text-[9.5px] text-muted-foreground">{t("research.reg.notPlotted", { sectors: off.map((r) => r.sector).join(", ") })}</div>
            )}
          </div>
          <div className="max-h-[420px] min-h-0 overflow-auto">
            <table className="w-full text-left font-mono text-[10.5px] tabular">
              <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
                <tr>
                  <th className="px-2 py-1.5">{t("common.sector")}</th>
                  <th className="px-2 py-1.5 text-right">P/E</th>
                  <th className="px-2 py-1.5 text-right" title={t("research.reg.growthTitle")}>{t("help.groups.Growth")}</th>
                  <th className="px-2 py-1.5 text-right" title={t("research.reg.pegTitle")}>PEG</th>
                  <th className="px-2 py-1.5">{t("research.reg.regime")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/40">
                {v?.sectors.map((r) => (
                  <tr key={r.sector} className="align-top hover:bg-muted/30" title={r.reason}>
                    <td className="max-w-[170px] px-2 py-1">
                      <div className="truncate font-semibold text-foreground">
                        {r.indexCode && <span className="mr-1 text-muted-foreground">{r.indexCode}</span>}
                        {sectorLabel(r.sector)}
                      </div>
                      <div className="text-[9.5px] text-muted-foreground">{lkr(r.marketCap)}</div>
                    </td>
                    <td className="px-2 py-1 text-right">
                      {isNum(r.pe) && r.pe > PE_MAX ? <span className="text-muted-foreground" title={t("research.reg.aggregate", { value: num(r.pe, 1) })}>n.m.</span> : num(r.pe, 1)}
                    </td>
                    <td className="px-2 py-1 text-right">
                      <div className={toneOf(r.growth.growthPct)}>{signed(r.growth.growthPct, 1, "%")}</div>
                      <div className={cn("text-[9.5px]", isNum(r.growth.coveragePct) && r.growth.coveragePct < (v?.thresholds.minCoverage ?? 50) ? "text-amber-600 dark:text-amber-400" : "text-muted-foreground")}>
                        cov {num(r.growth.coveragePct, 0, "%")}
                      </div>
                    </td>
                    <td className="px-2 py-1 text-right">{num(r.peg, 2)}</td>
                    <td className="px-2 py-1">
                      <span className="inline-flex items-center gap-1 font-semibold" style={{ color: REGIME_COLORS[r.regime] }}>
                        <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: REGIME_COLORS[r.regime] }} />
                        {r.regime}
                      </span>
                      <div className="max-w-[220px] text-[9.5px] text-muted-foreground">{r.reason}</div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
        <Basis lines={[v?.rule, v?.basis]} />
      </PanelState>
    </Card>
  );
}
