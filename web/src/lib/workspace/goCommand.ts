// Symbol and command entry (row U10): Bloomberg-style "TICKER FUNCTION"
// commands typed from anywhere. "JKH" opens the stock, "JKH FA" its
// financials, "ECST" the economics desk.
import { DESKS, type DeskId } from "@/components/DeskRail";
import type { StockQuote } from "@/lib/api";
import type { ProfileTab } from "@/lib/workspace/state";

export type GoFunction = ProfileTab | "tearsheet" | "alert" | "compare" | "backtest";

export type GoCommand =
  | { kind: "desk"; desk: DeskId; label: string }
  | { kind: "stock"; symbol: string; fn: GoFunction; label: string };

/** Desk codes: the rail codes plus common aliases. */
export const DESK_CODES: Record<string, DeskId> = {
  ...Object.fromEntries(DESKS.map((d) => [d.code, d.id])),
  ...Object.fromEntries(DESKS.map((d) => [d.short, d.id])),
  CAL: "calendar",
  REPORT: "reports",
  REPORTS: "reports",
  DASHBOARD: "dashboard",
  HOME: "dashboard",
};

/** Functions after a ticker. */
export const FUNCTION_CODES: Record<string, { fn: GoFunction; label: string }> = {
  DES: { fn: "summary", label: "profile" },
  PROF: { fn: "summary", label: "profile" },
  GP: { fn: "charts", label: "chart" },
  CHART: { fn: "charts", label: "chart" },
  FA: { fn: "financials", label: "financials" },
  FIN: { fn: "financials", label: "financials" },
  VAL: { fn: "valuation", label: "valuation" },
  DCF: { fn: "valuation", label: "valuation" },
  OWN: { fn: "shareholders", label: "ownership" },
  HDS: { fn: "shareholders", label: "ownership" },
  PEER: { fn: "peers", label: "peers" },
  RV: { fn: "peers", label: "peers" },
  SIG: { fn: "signals", label: "signals" },
  TECH: { fn: "signals", label: "signals" },
  STUD: { fn: "studies", label: "studies" },
  SEAS: { fn: "studies", label: "studies" },
  TS: { fn: "tearsheet", label: "tear-sheet PDF" },
  PDF: { fn: "tearsheet", label: "tear-sheet PDF" },
  ALRT: { fn: "alert", label: "alerts" },
  ALERT: { fn: "alert", label: "alerts" },
  COMP: { fn: "compare", label: "compare" },
  BT: { fn: "backtest", label: "backtest" },
};

/** Resolves a typed ticker to a listed symbol. */
export function resolveTicker(raw: string, stocks: StockQuote[]): StockQuote | undefined {
  const t = raw.trim().toUpperCase();
  if (!t) return undefined;
  return (
    stocks.find((s) => s.symbol === t) ??
    stocks.find((s) => s.shortSymbol === t && s.symbol.endsWith(".N0000")) ??
    stocks.find((s) => s.shortSymbol === t)
  );
}

/** Parses a typed command. Returns null when it names nothing known. */
export function parseGoCommand(input: string, stocks: StockQuote[]): GoCommand | null {
  const parts = input.trim().toUpperCase().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return null;
  const [first, second] = parts;
  const stock = resolveTicker(first, stocks);
  if (stock) {
    const f = second ? FUNCTION_CODES[second] : undefined;
    if (second && !f) return null;
    return { kind: "stock", symbol: stock.symbol, fn: f?.fn ?? "summary", label: `${stock.symbol} ${f?.label ?? "profile"}` };
  }
  if (parts.length === 1 && DESK_CODES[first]) {
    const d = DESKS.find((x) => x.id === DESK_CODES[first])!;
    return { kind: "desk", desk: d.id, label: `${d.label} desk` };
  }
  return null;
}

/** Suggestions for a partial command (at most limit). */
export function suggestGo(input: string, stocks: StockQuote[], limit = 8): GoCommand[] {
  const q = input.trim().toUpperCase();
  if (!q) return [];
  const [first, second] = q.split(/\s+/);
  const out: GoCommand[] = [];
  const exact = parseGoCommand(q, stocks);
  if (exact) out.push(exact);
  const stock = resolveTicker(first, stocks);
  if (stock && second !== undefined) {
    for (const [code, f] of Object.entries(FUNCTION_CODES)) {
      if (code.startsWith(second) && !out.some((c) => c.kind === "stock" && c.fn === f.fn)) {
        out.push({ kind: "stock", symbol: stock.symbol, fn: f.fn, label: `${stock.symbol} ${code} · ${f.label}` });
      }
    }
    return out.slice(0, limit);
  }
  for (const [code, desk] of Object.entries(DESK_CODES)) {
    if (code.startsWith(first) && !out.some((c) => c.kind === "desk" && c.desk === desk)) {
      const d = DESKS.find((x) => x.id === desk)!;
      out.push({ kind: "desk", desk, label: `${code} · ${d.label} desk` });
    }
  }
  for (const s of stocks) {
    if (out.length >= limit) break;
    if ((s.shortSymbol.startsWith(first) || s.name.toUpperCase().includes(q)) && !out.some((c) => c.kind === "stock" && c.symbol === s.symbol)) {
      out.push({ kind: "stock", symbol: s.symbol, fn: "summary", label: `${s.symbol} · ${s.name}` });
    }
  }
  return out.slice(0, limit);
}
