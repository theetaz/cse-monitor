import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bar, Cell, ComposedChart, Line, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { chartsApi, type SignalReading } from "@/lib/api/charts";
import { Skeleton } from "@/components/ui/skeleton";
import { PALETTE, formatNum, useIsDark } from "./chartUtils";
import { t } from "@/lib/i18n";

const TONE_STYLE: Record<SignalReading["tone"], string> = {
  positive: "border-emerald-500/40 bg-emerald-500/15 text-emerald-500",
  negative: "border-rose-500/40 bg-rose-500/15 text-rose-500",
  neutral: "border-border bg-muted text-muted-foreground",
  "n/a": "border-border bg-muted/40 text-muted-foreground",
};
const TONE_LABEL: Record<SignalReading["tone"], string> = {
  get positive() { return t("chart.sig.up"); },
  get negative() { return t("chart.sig.down"); },
  get neutral() { return t("chart.sig.neutral"); },
  "n/a": "N/A",
};

/**
 * Plain-language technical readings (RSI, MACD, Bollinger, moving averages)
 * and swing-point support/resistance, all computed on the server from
 * stored daily closes and labelled as heuristics.
 */
export function TechnicalSignalsPanel({ symbol }: { symbol: string }) {
  const q = useQuery({
    queryKey: ["chart-signals", symbol],
    queryFn: () => chartsApi.signals(symbol),
    enabled: !!symbol,
    staleTime: 5 * 60_000,
  });

  if (q.isLoading) {
    return (
      <div className="grid grid-cols-1 gap-2.5 lg:grid-cols-2">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-[210px] w-full" />
        ))}
      </div>
    );
  }
  if (q.isError || !q.data) {
    return (
      <div className="border border-rose-500/40 bg-rose-500/10 px-3 py-2 font-mono text-xs text-rose-500">
        {q.error ? t("chart.sig.loadErrorMsg", { message: (q.error as Error).message }) : t("chart.sig.loadError")}
      </div>
    );
  }
  const s = q.data;
  const support = s.levels.filter((l) => l.kind === "support");
  const resistance = s.levels.filter((l) => l.kind === "resistance");

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-baseline justify-between gap-2 border border-amber-500/35 bg-amber-500/8 px-3 py-1.5">
        <span className="font-mono text-[10.5px] font-semibold uppercase tracking-wider text-amber-600 dark:text-amber-400">{t("chart.sig.title")}</span>
        <span className="font-mono text-[10px] text-muted-foreground">
          {t("chart.sig.bars", { count: s.bars })}{s.asOf ? ` · ${t("chart.sig.asOf", { date: s.asOf })}` : ""}
          {s.close ? ` · ${t("chart.sig.close", { value: formatNum(s.close) })}` : ""}
        </span>
        <p className="basis-full text-[11px] text-muted-foreground">{s.heuristic}</p>
      </div>

      {s.readings.length === 0 ? (
        <div className="border border-border px-3 py-3 font-mono text-xs text-muted-foreground">{t("chart.sig.notEnough")}</div>
      ) : (
        <div className="grid grid-cols-1 gap-2.5 lg:grid-cols-2">
          {s.readings.map((r) => (
            <ReadingCard key={r.id} r={r} />
          ))}
        </div>
      )}

      <div className="border border-border bg-background/50">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-1.5">
          <span className="font-mono text-[10.5px] font-semibold uppercase tracking-wider">{t("chart.sig.sr")}</span>
          <span className="font-mono text-[10px] text-muted-foreground">heuristic</span>
        </div>
        {s.levels.length === 0 ? (
          <div className="px-3 py-3 font-mono text-xs text-muted-foreground">{t("chart.sig.noLevels")}</div>
        ) : (
          <div className="grid grid-cols-1 divide-y divide-border md:grid-cols-2 md:divide-x md:divide-y-0">
            <LevelTable title={t("chart.sig.resistance")} rows={resistance} tone="text-rose-500" />
            <LevelTable title={t("chart.sig.support")} rows={support} tone="text-emerald-500" />
          </div>
        )}
        <div className="border-t border-border px-3 py-1 text-[10.5px] text-muted-foreground">{s.levelsNote}</div>
      </div>
    </div>
  );
}

function LevelTable({ title, rows, tone }: { title: string; rows: { price: number; low: number; high: number; touches: number; lastTouch: string; distancePct: number }[]; tone: string }) {
  return (
    <div>
      <div className="px-3 pt-1.5 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">{title}</div>
      {rows.length === 0 ? (
        <div className="px-3 py-2 font-mono text-[11px] text-muted-foreground">{t("chart.sig.noneFound")}</div>
      ) : (
        <table className="w-full font-mono text-[11px] tabular-nums">
          <thead>
            <tr className="text-[9.5px] uppercase text-muted-foreground">
              <th className="px-3 py-1 text-left font-normal">{t("chart.sig.level")}</th>
              <th className="px-2 py-1 text-left font-normal">{t("chart.sig.zone")}</th>
              <th className="px-2 py-1 text-right font-normal">{t("chart.sig.touches")}</th>
              <th className="px-2 py-1 text-right font-normal">{t("portfolio.col.last")}</th>
              <th className="px-3 py-1 text-right font-normal">{t("chart.sig.dist")}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((l) => (
              <tr key={`${l.price}-${l.lastTouch}`} className="border-t border-border/40">
                <td className={`px-3 py-1 font-semibold ${tone}`}>{formatNum(l.price)}</td>
                <td className="px-2 py-1 text-muted-foreground">
                  {formatNum(l.low)}–{formatNum(l.high)}
                </td>
                <td className="px-2 py-1 text-right">{l.touches}</td>
                <td className="px-2 py-1 text-right text-muted-foreground">{l.lastTouch}</td>
                <td className="px-3 py-1 text-right">
                  {l.distancePct >= 0 ? "+" : ""}
                  {l.distancePct.toFixed(1)}%
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

function ReadingCard({ r }: { r: SignalReading }) {
  const dark = useIsDark();
  const rows = useMemo(() => {
    const byT = new Map<string, Record<string, number | string>>();
    for (const l of r.lines ?? []) {
      for (const p of l.points) {
        const row = byT.get(p.t) ?? { t: p.t };
        row[l.key] = p.v;
        byT.set(p.t, row);
      }
    }
    return Array.from(byT.values()).sort((a, b) => String(a.t).localeCompare(String(b.t)));
  }, [r.lines]);
  const axis = dark ? "#8b949e" : "#64748b";
  const grid = dark ? "rgba(148,163,184,0.45)" : "rgba(100,116,139,0.5)";

  return (
    <div className="border border-border bg-background/60 p-2.5">
      <div className="flex items-center justify-between gap-2">
        <span className="font-mono text-[10.5px] font-semibold uppercase tracking-wider text-foreground">{r.title}</span>
        <div className="flex items-center gap-2">
          <span className="font-mono text-sm font-bold tabular-nums text-foreground">{r.value}</span>
          <span className={`border px-1.5 py-0.5 font-mono text-[9.5px] font-semibold ${TONE_STYLE[r.tone]}`}>{TONE_LABEL[r.tone]}</span>
        </div>
      </div>
      <p className="mt-1 text-[11.5px] leading-snug text-muted-foreground">{r.summary}</p>
      {rows.length > 1 && (
        <div className="mt-1.5 h-[110px]">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={rows} margin={{ top: 4, right: 4, bottom: 0, left: 0 }}>
              <XAxis dataKey="t" hide />
              <YAxis
                width={42}
                tick={{ fontSize: 9, fill: axis, fontFamily: "monospace" }}
                domain={["auto", "auto"]}
                tickFormatter={(v: number) => (Math.abs(v) >= 1000 ? v.toFixed(0) : v.toFixed(Math.abs(v) < 10 ? 2 : 1))}
              />
              <Tooltip
                contentStyle={{ fontSize: 10.5, fontFamily: "monospace", background: dark ? "#0d1117" : "#fff", border: "1px solid rgba(148,163,184,0.4)" }}
                formatter={(v) => (typeof v === "number" ? v.toFixed(2) : String(v))}
              />
              {(r.levels ?? []).map((lv) => (
                <ReferenceLine key={lv} y={lv} stroke={grid} strokeDasharray="3 3" />
              ))}
              {(r.lines ?? []).map((l, i) =>
                l.style === "histogram" ? (
                  <Bar key={l.key} dataKey={l.key} name={l.label} isAnimationActive={false}>
                    {rows.map((row) => (
                      <Cell key={String(row.t)} fill={Number(row[l.key] ?? 0) >= 0 ? "rgba(16,185,129,0.55)" : "rgba(244,63,94,0.55)"} />
                    ))}
                  </Bar>
                ) : (
                  <Line
                    key={l.key}
                    dataKey={l.key}
                    name={l.label}
                    stroke={i === 0 ? (dark ? "#e2e8f0" : "#0f172a") : PALETTE[(i - 1) % PALETTE.length]}
                    strokeWidth={i === 0 ? 1.5 : 1}
                    strokeDasharray={l.style === "dashed" ? "4 3" : undefined}
                    dot={false}
                    connectNulls
                    isAnimationActive={false}
                  />
                )
              )}
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      )}
      {r.facts && r.facts.length > 0 && (
        <dl className="mt-1.5 grid grid-cols-1 gap-x-4 font-mono text-[10.5px] 2xl:grid-cols-2">
          {r.facts.map((f) => (
            <div key={f.label} className="flex items-baseline justify-between gap-3 border-b border-border/30 py-0.5">
              <dt className="shrink-0 whitespace-nowrap text-muted-foreground">{f.label}</dt>
              <dd className="text-right tabular-nums text-foreground">{f.value}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  );
}
