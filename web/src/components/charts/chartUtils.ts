import { useEffect, useState } from "react";
import type { Time, UTCTimestamp } from "lightweight-charts";
import type { ChartBar, ChartEvent } from "@/lib/api/charts";

/**
 * Converts a server bar time to a chart time. Daily bars use "YYYY-MM-DD"; 1D bars use Colombo
 * wall-clock minutes "YYYY-MM-DDTHH:MM", drawn as if UTC so the axis shows Colombo time.
 */
export function toChartTime(t: string): Time {
  if (t.length <= 10) return t as Time;
  const [d, hm] = t.split("T");
  const [y, mo, da] = d.split("-").map(Number);
  const [h, mi] = hm.split(":").map(Number);
  return (Date.UTC(y, mo - 1, da, h, mi) / 1000) as UTCTimestamp;
}

/** Tracks the app's dark-mode class on <html>. */
export function useIsDark(): boolean {
  const [dark, setDark] = useState(() =>
    typeof document !== "undefined" ? document.documentElement.classList.contains("dark") : true
  );
  useEffect(() => {
    if (typeof document === "undefined") return;
    const obs = new MutationObserver(() => setDark(document.documentElement.classList.contains("dark")));
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  }, []);
  return dark;
}

export interface ChartTheme {
  bg: string;
  text: string;
  grid: string;
  border: string;
  crosshair: string;
  up: string;
  down: string;
  upFill: string;
  downFill: string;
  upVol: string;
  downVol: string;
  level: string;
}

export function chartTheme(dark: boolean): ChartTheme {
  return dark
    ? {
        bg: "#0d1117",
        text: "#8b949e",
        grid: "rgba(48, 54, 61, 0.45)",
        border: "#21262d",
        crosshair: "#484f58",
        up: "#10b981",
        down: "#f43f5e",
        upFill: "rgba(16, 185, 129, 0.22)",
        downFill: "rgba(244, 63, 94, 0.22)",
        upVol: "rgba(16, 185, 129, 0.28)",
        downVol: "rgba(244, 63, 94, 0.28)",
        level: "rgba(148, 163, 184, 0.55)",
      }
    : {
        bg: "#ffffff",
        text: "#4b5563",
        grid: "rgba(226, 232, 240, 0.8)",
        border: "#e2e8f0",
        crosshair: "#94a3b8",
        up: "#059669",
        down: "#e11d48",
        upFill: "rgba(5, 150, 105, 0.16)",
        downFill: "rgba(225, 29, 72, 0.14)",
        upVol: "rgba(5, 150, 105, 0.22)",
        downVol: "rgba(225, 29, 72, 0.22)",
        level: "rgba(100, 116, 139, 0.55)",
      };
}

/** Distinct series colours for indicators and comparison lines. */
export const PALETTE = ["#38bdf8", "#f59e0b", "#a78bfa", "#f472b6", "#22d3ee", "#84cc16", "#fb923c", "#e879f9", "#2dd4bf", "#facc15"];

/** Colours of the comparison series (index 0 is the chart's own symbol). */
export const COMPARE_COLORS = ["#f59e0b", "#38bdf8", "#a78bfa", "#f472b6", "#84cc16", "#22d3ee"];

export const EVENT_STYLE: Record<string, { color: string; label: string; position: "aboveBar" | "belowBar" }> = {
  dividend_xd: { color: "#f59e0b", label: "Dividend XD", position: "aboveBar" },
  dividend_pay: { color: "#d97706", label: "Dividend paid", position: "aboveBar" },
  scrip_xd: { color: "#eab308", label: "Scrip dividend XD", position: "aboveBar" },
  split: { color: "#a78bfa", label: "Share split", position: "aboveBar" },
  rights: { color: "#38bdf8", label: "Rights issue", position: "aboveBar" },
  bonus: { color: "#10b981", label: "Bonus issue", position: "aboveBar" },
  filing: { color: "#94a3b8", label: "Quarterly filing", position: "belowBar" },
  agm: { color: "#f472b6", label: "AGM", position: "belowBar" },
  egm: { color: "#e879f9", label: "EGM", position: "belowBar" },
};

/** Index of the last bar whose time is <= t (binary search), or -1. */
export function barIndexAtOrBefore(bars: ChartBar[], t: string): number {
  let lo = 0;
  let hi = bars.length - 1;
  let ans = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (bars[mid].t <= t) {
      ans = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return ans;
}

function dayNumber(t: string): number {
  return Date.parse(t + "T00:00:00Z") / 86_400_000;
}

/**
 * Converts a date to a fractional logical bar index, interpolating between
 * bars, so drawings anchored on daily dates land correctly on weekly or
 * monthly bars too. Dates before the first bar return a negative index.
 */
export function dateToLogical(bars: ChartBar[], t: string): number | null {
  if (bars.length === 0) return null;
  const i = barIndexAtOrBefore(bars, t);
  if (i < 0) {
    const span = bars.length > 1 ? dayNumber(bars[1].t) - dayNumber(bars[0].t) : 1;
    return -(dayNumber(bars[0].t) - dayNumber(t)) / Math.max(span, 1);
  }
  if (i === bars.length - 1) {
    const span = bars.length > 1 ? (dayNumber(bars[i].t) - dayNumber(bars[0].t)) / (bars.length - 1) : 1;
    return i + (dayNumber(t) - dayNumber(bars[i].t)) / Math.max(span, 1);
  }
  const a = dayNumber(bars[i].t);
  const b = dayNumber(bars[i + 1].t);
  return i + (dayNumber(t) - a) / Math.max(b - a, 1);
}

/** Converts a logical index back to the date of the nearest bar (clamped). */
export function logicalToDate(bars: ChartBar[], logical: number): string | null {
  if (bars.length === 0) return null;
  const i = Math.max(0, Math.min(bars.length - 1, Math.round(logical)));
  return bars[i].t;
}

/** Groups events by the bar they fall on (first bar on or after the date). */
export function eventsByBar(bars: ChartBar[], events: ChartEvent[]): Map<string, ChartEvent[]> {
  const out = new Map<string, ChartEvent[]>();
  if (bars.length === 0) return out;
  const last = bars[bars.length - 1].t;
  for (const ev of events) {
    if (ev.date > last) continue; // future dates (an announced payment) have no bar yet
    let i = barIndexAtOrBefore(bars, ev.date);
    if (i < 0) continue;
    // A date between two daily bars (a weekend payment) sits on the next bar;
    // for W/M bars the containing bar is the one at or before the date.
    if (bars[i].t !== ev.date && i + 1 < bars.length && isDailySpacing(bars)) {
      i += 1;
    }
    const key = bars[i].t;
    const list = out.get(key) ?? [];
    list.push(ev);
    out.set(key, list);
  }
  return out;
}

function isDailySpacing(bars: ChartBar[]): boolean {
  if (bars.length < 3) return true;
  const n = bars.length - 1;
  return (dayNumber(bars[n].t) - dayNumber(bars[0].t)) / n < 4;
}

export function formatNum(v: number | null | undefined, digits = 2): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return "n/a";
  return v.toLocaleString("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
}
