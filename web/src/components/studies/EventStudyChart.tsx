import { CartesianGrid, Legend, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { axisTick, tooltipStyle } from "@/components/internals/shared";
import type { AveragePath, PathPoint } from "@/lib/api/studies";
import { t } from "@/lib/i18n";

export interface StudySeries {
  key: string;
  label: string;
  color: string;
  points: (AveragePath | PathPoint)[];
  dashed?: boolean;
}

/**
 * Cumulative abnormal return (stock minus ASPI) from day −5 to +20 around
 * an event, one line per series. Day 0 is the first session on or after the
 * announcement.
 */
export function EventStudyChart({ series, height = 200 }: { series: StudySeries[]; height?: number }) {
  const offsets = new Map<number, Record<string, number | string>>();
  for (const s of series) {
    for (const p of s.points) {
      const row = offsets.get(p.offset) ?? { offset: p.offset };
      row[s.key] = p.car;
      if ("n" in p) row[`${s.key}_n`] = p.n;
      offsets.set(p.offset, row);
    }
  }
  const data = [...offsets.values()].sort((a, b) => (a.offset as number) - (b.offset as number));
  if (data.length === 0) return null;
  return (
    <div style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={data} margin={{ top: 6, right: 10, bottom: 0, left: -12 }}>
          <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.6} />
          <XAxis dataKey="offset" tick={axisTick} tickFormatter={(v: number) => (v === 0 ? "D0" : v > 0 ? `+${v}` : String(v))} interval={4} />
          <YAxis tick={axisTick} tickFormatter={(v: number) => `${v.toFixed(1)}%`} width={46} />
          <ReferenceLine x={0} stroke="var(--primary)" strokeDasharray="3 3" />
          <ReferenceLine y={0} stroke="var(--muted-foreground)" opacity={0.5} />
          <Tooltip
            contentStyle={tooltipStyle}
            labelFormatter={(v) => t("research.fr.dayN", { v: `${Number(v) > 0 ? "+" : ""}${v}` })}
            formatter={(value, name, item) => {
              const s = series.find((x) => x.key === name);
              const n = (item?.payload as Record<string, number> | undefined)?.[`${String(name)}_n`];
              return [`${Number(value).toFixed(2)}%${n ? ` (n ${n})` : ""}`, s?.label ?? String(name)];
            }}
          />
          <Legend wrapperStyle={{ fontSize: 10, fontFamily: "var(--font-mono)" }} formatter={(v) => series.find((s) => s.key === v)?.label ?? v} />
          {series.map((s) => (
            <Line
              key={s.key}
              dataKey={s.key}
              stroke={s.color}
              strokeWidth={1.6}
              strokeDasharray={s.dashed ? "4 3" : undefined}
              dot={false}
              connectNulls
              isAnimationActive={false}
            />
          ))}
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
}
