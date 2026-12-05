import { ExternalLink } from "lucide-react";
import type { SeriesPoint } from "@/lib/api/extras";
import { fmtDate, fmtNum } from "@/lib/format";
import { t } from "@/lib/i18n";

const UNIT_SUFFIX: Record<string, string> = {
  lkr: "LKR",
  pts: "",
  inr_per_usd: "INR",
  index_2015: "(2015=100)",
  usd_oz: "$/oz",
  usd_bbl: "$/bbl",
  usd_kg: "$/kg",
  usd_mt: "$/t",
  get lkr_per_kg() { return t("world.unit.lkrPerKg"); },
  get lkr_each() { return t("world.unit.lkrEach"); },
  lkr_per_l: "LKR/l",
  persons: "",
  pct: "%",
};

export function unitLabel(unit: string): string {
  return UNIT_SUFFIX[unit] ?? unit.replace(/_/g, " ");
}

/** Decimals that keep small rates (JPY/LKR, INR/LKR) readable. */
export function valueDecimals(v: number, unit: string): number {
  if (unit === "persons") return 0;
  if (Math.abs(v) < 10) return 4;
  if (Math.abs(v) >= 10_000) return 0;
  return 2;
}

export function fmtValue(v: number | null | undefined, unit: string): string {
  if (v == null || !Number.isFinite(v)) return "n/a";
  return fmtNum(v, valueDecimals(v, unit));
}

export function fmtUSDCompact(v: number | null | undefined): string {
  if (v == null || !Number.isFinite(v)) return "n/a";
  const a = Math.abs(v);
  if (a >= 1e9) return `$${fmtNum(v / 1e9, 2)} bn`;
  if (a >= 1e6) return `$${fmtNum(v / 1e6, 1)} mn`;
  return `$${fmtNum(v, 0)}`;
}

export function fmtMonth(date?: string): string {
  if (!date) return "n/a";
  const d = new Date(`${date}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return date;
  return fmtDate(d, { month: "short", year: "numeric", timeZone: "UTC" });
}

/** Small inline line chart of a series (oldest first). */
export function MiniLine({ points, width = 72, height = 18 }: { points?: SeriesPoint[]; width?: number; height?: number }) {
  if (!points || points.length < 3) return <span className="font-mono text-[10px] text-muted-foreground/50">·</span>;
  const vals = points.map((p) => p.value);
  const min = Math.min(...vals);
  const max = Math.max(...vals);
  const span = max - min || 1;
  const pts = vals
    .map((v, i) => `${((i / (vals.length - 1)) * width).toFixed(1)},${(height - 2 - ((v - min) / span) * (height - 4)).toFixed(1)}`)
    .join(" ");
  const up = vals[vals.length - 1] >= vals[0];
  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} className="inline-block align-middle" aria-hidden>
      <polyline fill="none" stroke={up ? "#10b981" : "#f43f5e"} strokeWidth="1.3" points={pts} />
    </svg>
  );
}

/** Source line: name, link and optional as-of. */
export function SourceLine({ source, url, asOf, className }: { source: string; url?: string; asOf?: string; className?: string }) {
  return (
    <div className={`flex flex-wrap items-center gap-1 text-[10px] text-muted-foreground ${className ?? ""}`}>
      <span>{t("chart.source", { source: source })}</span>
      {url && (
        <a href={url} target="_blank" rel="noopener noreferrer" className="inline-flex items-center hover:text-foreground" aria-label={t("world.openSource")}>
          <ExternalLink className="h-2.5 w-2.5" />
        </a>
      )}
      {asOf && <span>{t("world.asOfSuffix", { asOf: asOf })}</span>}
    </div>
  );
}
