import { fetchJSON, type StockQuote } from "@/lib/api";
import { currentLocale } from "@/lib/i18n";

/** Per-column coverage reported by GET /api/v1/market/coverage. */
export interface FieldCoverage {
  field: string;
  label: string;
  count: number;
  total: number;
  oldestAsOf?: string;
  newestAsOf?: string;
  note?: string;
}

export interface CoveragePayload {
  total: number;
  pricesAsOf: string;
  tradeDateMs: number;
  fields: FieldCoverage[];
}

export const coverageApi = {
  coverage: () => fetchJSON<CoveragePayload>("/api/v1/market/coverage"),
};

/** Text shown wherever a value is missing. */
export const NA = "n/a";

type NumericField = "pe" | "pb" | "dividendYield" | "rsi14" | "return1Y" | "return1M";

/** Count how many stocks have a value for a field. */
export function countWith(stocks: StockQuote[], field: NumericField): number {
  let n = 0;
  for (const s of stocks) {
    const v = s[field];
    if (v !== undefined && v !== null && !Number.isNaN(v)) n++;
  }
  return n;
}

/** "P/E 22/288" style label. */
export function coverageLabel(label: string, have: number, total: number): string {
  return `${label} ${have}/${total}`;
}

/** Format a YYYY-MM-DD or ISO timestamp as a short date. */
export function shortDate(iso?: string | null): string {
  if (!iso) return NA;
  const d = new Date(iso.length === 10 ? `${iso}T00:00:00Z` : iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(currentLocale(), { day: "2-digit", month: "short", year: "numeric", timeZone: "Asia/Colombo" });
}
