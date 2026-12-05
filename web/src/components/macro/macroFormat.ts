import type { MacroTickerItem } from "@/lib/api/macro";
import { NA, shortDate } from "@/lib/coverage";

/** Formats a macro ticker value with its unit, or n/a. */
export function macroValue(it: MacroTickerItem): string {
  const v = it.value;
  if (v === null || v === undefined || !Number.isFinite(v)) return NA;
  switch (it.unit) {
    case "pct":
      return `${v.toFixed(2)}%`;
    case "lkr_per_usd":
      return v.toFixed(2);
    case "usd_mn":
      return v >= 1000 ? `$${(v / 1000).toFixed(2)}B` : `$${v.toFixed(0)}M`;
    case "usd_bbl":
      return `$${v.toFixed(2)}`;
    case "lkr": {
      const a = Math.abs(v);
      const s = a >= 1e9 ? `${(v / 1e9).toFixed(2)}B` : a >= 1e6 ? `${(v / 1e6).toFixed(1)}M` : `${(v / 1e3).toFixed(0)}K`;
      return `${v > 0 ? "+" : ""}LKR ${s}`;
    }
    case "x":
      return `${v.toFixed(1)}x`;
    default:
      return v.toFixed(2);
  }
}

/** Formats the change since the previous observation, or "". */
export function macroChange(it: MacroTickerItem): string {
  const c = it.change;
  if (c === null || c === undefined || !Number.isFinite(c) || c === 0) return "";
  const sign = c > 0 ? "+" : "";
  if (it.changeUnit === "bps") return `${sign}${c.toFixed(0)}bp`;
  return `${sign}${Math.abs(c) >= 10 ? c.toFixed(1) : c.toFixed(2)}`;
}

/** Hover text with source, as-of date and basis, or the reason a value is missing. */
export function macroTitle(it: MacroTickerItem): string {
  const parts = [`${it.label}: ${macroValue(it)}`];
  if (it.value === null) {
    parts.push(it.reason || "Not available.");
  } else {
    parts.push(`As of ${shortDate(it.asOf)}${it.asOfBasis ? ` (${it.asOfBasis})` : ""}`);
  }
  parts.push(`Source: ${it.source}`);
  return parts.join("\n");
}
