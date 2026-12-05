import { useQuery } from "@tanstack/react-query";
import { Area, AreaChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { Basis, HeuristicBadge, PanelState, axisTick, dayLabel, isNum, num, tooltipStyle } from "./shared";
import { t } from "@/lib/i18n";
import { sentimentBandLabel, sentimentComponentLabel, sentimentComponentValueLabel } from "@/lib/i18n/serverLabels";

function scoreColor(s: number | null | undefined): string {
  if (!isNum(s)) return "#71717a";
  if (s < 25) return "#e11d48";
  if (s < 45) return "#f97316";
  if (s <= 55) return "#a3a3a3";
  if (s <= 75) return "#22c55e";
  return "#059669";
}

/** Semicircle dial from 0 (fear) to 100 (greed). */
function Dial({ score }: { score: number | null }) {
  const r = 70;
  const cx = 90;
  const cy = 84;
  const arc = (from: number, to: number) => {
    const a0 = Math.PI * (1 - from / 100);
    const a1 = Math.PI * (1 - to / 100);
    const x0 = cx + r * Math.cos(a0);
    const y0 = cy - r * Math.sin(a0);
    const x1 = cx + r * Math.cos(a1);
    const y1 = cy - r * Math.sin(a1);
    return `M ${x0} ${y0} A ${r} ${r} 0 0 1 ${x1} ${y1}`;
  };
  const bands: [number, number, string][] = [
    [0, 25, "#e11d48"],
    [25, 45, "#f97316"],
    [45, 55, "#a3a3a3"],
    [55, 75, "#22c55e"],
    [75, 100, "#059669"],
  ];
  const a = isNum(score) ? Math.PI * (1 - score / 100) : null;
  return (
    <svg viewBox="0 0 180 96" className="h-[96px] w-[180px]" role="img" aria-label={t("markets.int.sg.aria", { score: isNum(score) ? score : "n/a" })}>
      {bands.map(([f, tx, c]) => (
        <path key={f} d={arc(f + 0.6, tx - 0.6)} stroke={c} strokeOpacity={0.85} strokeWidth={12} fill="none" />
      ))}
      {a !== null && (
        <>
          <line x1={cx} y1={cy} x2={cx + (r - 16) * Math.cos(a)} y2={cy - (r - 16) * Math.sin(a)} stroke="currentColor" strokeWidth={2.5} strokeLinecap="round" />
          <circle cx={cx} cy={cy} r={4} fill="currentColor" />
        </>
      )}
      <text x={cx - r} y={cy + 11} fontSize={8} fill="currentColor" opacity={0.6} textAnchor="middle">0</text>
      <text x={cx + r} y={cy + 11} fontSize={8} fill="currentColor" opacity={0.6} textAnchor="middle">100</text>
    </svg>
  );
}

/** MA5: heuristic sentiment gauge with every component shown. */
export function SentimentGaugePanel({ className }: { className?: string }) {
  const q = useQuery({ queryKey: ["market-sentiment"], queryFn: macroApi.sentiment, staleTime: 10 * 60_000 });
  const g = q.data;
  const history = (g?.history ?? []).map((p) => ({ ...p, label: dayLabel(p.date) }));

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA5</Badge>
          <CardTitle>{t("markets.int.sg.title")}</CardTitle>
          <HeuristicBadge />
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {g?.asOf ? t("markets.int.asOf", { date: shortDate(g.asOf) }) : ""}
        </span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={!g} rows={6}>
        {g && (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="flex flex-wrap items-center gap-3 px-2.5 pt-2">
              <Dial score={g.score} />
              <div className="min-w-0">
                <div className="font-mono text-[28px] font-bold leading-none tabular" style={{ color: scoreColor(g.score) }}>
                  {isNum(g.score) ? g.score.toFixed(0) : "n/a"}
                </div>
                <div className="mt-1 font-mono text-[12px] font-semibold uppercase tracking-wider" style={{ color: scoreColor(g.score) }}>
                  {sentimentBandLabel(g.band) || t("markets.int.sg.notEnough")}
                </div>
                <div className="mt-0.5 font-mono text-[9.5px] text-muted-foreground">{t("markets.int.sg.components", { available: g.componentsAvailable, count: g.components.length })}</div>
              </div>
              <div className="h-[80px] min-w-[140px] flex-1">
                {history.length > 1 ? (
                  <ResponsiveContainer width="100%" height="100%">
                    <AreaChart data={history} margin={{ top: 4, right: 4, left: 0, bottom: 0 }}>
                      <XAxis dataKey="label" hide />
                      <YAxis domain={[0, 100]} tick={axisTick} tickLine={false} axisLine={false} width={22} ticks={[0, 50, 100]} />
                      <ReferenceLine y={50} stroke="currentColor" opacity={0.25} strokeDasharray="3 3" />
                      <Tooltip contentStyle={tooltipStyle} formatter={(val) => [num(Number(val), 1), t("markets.int.sg.gauge")]} />
                      <Area dataKey="value" stroke="#f59e0b" fill="#f59e0b" fillOpacity={0.12} strokeWidth={1.25} isAnimationActive={false} />
                    </AreaChart>
                  </ResponsiveContainer>
                ) : (
                  <div className="pt-6 text-center font-mono text-[10px] text-muted-foreground">{t("markets.int.sg.historyNa")}</div>
                )}
              </div>
            </div>
            <div className="min-h-0 flex-1 divide-y divide-border/40 overflow-auto border-t border-border mt-2">
              {g.components.map((c) => (
                <div key={c.id} className="px-2.5 py-1.5" title={c.basis}>
                  <div className="flex items-center justify-between gap-2 font-mono text-[10.5px]">
                    <span className="font-semibold text-foreground">{sentimentComponentLabel(c)}</span>
                    <span className="tabular font-bold" style={{ color: scoreColor(c.score) }}>
                      {isNum(c.score) ? c.score.toFixed(0) : "n/a"}
                    </span>
                  </div>
                  <div className="mt-0.5 flex h-1.5 w-full bg-muted">
                    {isNum(c.score) && <span style={{ width: `${c.score}%`, background: scoreColor(c.score) }} />}
                  </div>
                  <div className={cn("mt-0.5 font-mono text-[9.5px]", c.score === null ? "text-amber-600 dark:text-amber-400" : "text-muted-foreground")}>
                    {c.score === null ? c.reason || t("markets.int.sg.na") : `${sentimentComponentValueLabel(c)}: ${num(c.value, 2)}${c.asOf ? ` · ${shortDate(c.asOf)}` : ""}`}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </PanelState>
      <Basis lines={[g?.note]} />
    </Card>
  );
}
