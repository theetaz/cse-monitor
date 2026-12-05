// Display formatting for numbers, money, percentages and dates. Everything
// goes through Intl with the UI locale (lib/i18n currentLocale), so month and
// weekday names follow the selected language, while the values themselves never
// change:
// - digits stay Western (-u-nu-latn) in every language, as on the CSE and in
//   CBSL Sinhala and Tamil publications;
// - Tamil uses the Sri Lankan thousands grouping (1,234,567) rather than
//   CLDR's Indian lakh grouping for "ta" (12,34,567);
// - compact suffixes (K, M, B, T) stay in Latin script, like P/E and EPS;
// - the percent sign follows the number in all three locales.
import { currentLang, currentLocale } from "@/lib/i18n";

const numberCache = new Map<string, Intl.NumberFormat>();
const dateCache = new Map<string, Intl.DateTimeFormat>();

/** Locale for digits and grouping (see the note above about Tamil). */
function numberLocale(): string {
  return currentLang() === "ta" ? "en-LK" : currentLocale();
}

function numberFormat(dec: number): Intl.NumberFormat {
  const loc = numberLocale();
  const key = `${loc}|${dec}`;
  let f = numberCache.get(key);
  if (!f) {
    f = new Intl.NumberFormat(`${loc}-u-nu-latn`, { minimumFractionDigits: dec, maximumFractionDigits: dec });
    numberCache.set(key, f);
  }
  return f;
}

/** Formats a date or timestamp with Intl in the UI locale. */
export function fmtDate(
  value: Date | number | string | null | undefined,
  opts: Intl.DateTimeFormatOptions = { day: "2-digit", month: "short", year: "numeric" }
): string {
  if (value === null || value === undefined || value === "") return "—";
  const d = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(d.getTime())) return "—";
  const loc = `${currentLocale()}-u-nu-latn`;
  const key = `${loc}|${JSON.stringify(opts)}`;
  let f = dateCache.get(key);
  if (!f) {
    f = new Intl.DateTimeFormat(loc, opts);
    dateCache.set(key, f);
  }
  return f.format(d);
}

/** The LKR symbol for the UI locale: "LKR", "රු." or "Rs.". */
export function lkrSymbol(): string {
  const loc = currentLocale();
  const key = `${loc}|LKR`;
  let f = numberCache.get(key);
  if (!f) {
    f = new Intl.NumberFormat(`${loc}-u-nu-latn`, { style: "currency", currency: "LKR", currencyDisplay: "symbol" });
    numberCache.set(key, f);
  }
  return f.formatToParts(0).find((p) => p.type === "currency")?.value ?? "LKR";
}

export function fmtNum(n: number | null | undefined, dec = 2): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  return numberFormat(dec).format(n);
}

export function fmtCompact(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  const abs = Math.abs(n);
  if (abs >= 1e12) return numberFormat(2).format(n / 1e12) + "T";
  if (abs >= 1e9) return numberFormat(2).format(n / 1e9) + "B";
  if (abs >= 1e6) return numberFormat(2).format(n / 1e6) + "M";
  if (abs >= 1e3) return numberFormat(1).format(n / 1e3) + "K";
  return numberFormat(0).format(Math.round(n));
}

export function fmtSign(n: number | null | undefined, dec = 2): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  return `${n > 0 ? "+" : ""}${fmtNum(n, dec)}`;
}

export function deltaTone(n: number | null | undefined): string {
  if (!n) return "text-muted-foreground";
  return n > 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400";
}

export function deltaBg(n: number | null | undefined): string {
  if (!n) return "bg-muted text-muted-foreground";
  return n > 0
    ? "bg-emerald-500/12 text-emerald-700 dark:text-emerald-400 border-emerald-500/25"
    : "bg-rose-500/12 text-rose-700 dark:text-rose-400 border-rose-500/25";
}

export function fmtChartLabel(ms: number, period: string): string {
  if (!ms) return "";
  const d = new Date(ms);
  if (period === "1D") {
    return fmtDate(d, { timeZone: "Asia/Colombo", hour: "2-digit", minute: "2-digit", hour12: false });
  }
  return fmtDate(d, { timeZone: "Asia/Colombo", month: "short", day: "numeric" });
}

export function rangePct(val: number, lo: number, hi: number): number {
  if (!hi || hi <= lo) return 50;
  return Math.max(2, Math.min(98, ((val - lo) / (hi - lo)) * 100));
}

export const formatPrice = (n: number | null | undefined) => fmtNum(n, 2);
export const formatCompact = fmtCompact;
export const formatLKR = (n: number | null | undefined) =>
  n === null || n === undefined || Number.isNaN(n) ? "—" : `${lkrSymbol()} ${fmtCompact(n)}`;
export const formatPct = (n: number | null | undefined) =>
  n === null || n === undefined || Number.isNaN(n) ? "—" : `${fmtSign(n, 2)}%`;
