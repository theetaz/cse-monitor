import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { ArrowLeftRight, GitCompareArrows } from "lucide-react";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { WatchlistPicker } from "@/components/watchlist/WatchlistPicker";
import type { StockQuote } from "@/lib/api";
import { researchApi, type CompareSide } from "@/lib/api/research";
import { fmtCompact, fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";

const COLOR_A = "#f59e0b";
const COLOR_B = "#38bdf8";

type Fmt = (v: number | null | undefined) => string;
const na = (v: unknown) => v === null || v === undefined || (typeof v === "number" && Number.isNaN(v));
const num: Fmt = (v) => (na(v) ? "n/a" : fmtNum(v as number, 2));
const pct: Fmt = (v) => (na(v) ? "n/a" : `${(v as number) > 0 ? "+" : ""}${fmtNum(v as number, 2)}%`);
const plainPct: Fmt = (v) => (na(v) ? "n/a" : `${fmtNum(v as number, 2)}%`);
const big: Fmt = (v) => (na(v) ? "n/a" : `LKR ${fmtCompact(v as number)}`);

interface Row {
  label: string;
  a: number | null | undefined;
  b: number | null | undefined;
  fmt: Fmt;
  /** Which value is "better" for highlighting: higher, lower or neither. */
  better?: "high" | "low";
  note?: string;
}

function SymbolInput({
  value,
  onChange,
  stocks,
  color,
}: {
  value: string;
  onChange: (s: string) => void;
  stocks: StockQuote[];
  color: string;
}) {
  const [draft, setDraft] = useState(value);
  const commit = () => {
    const raw = draft.trim().toUpperCase();
    if (!raw) return;
    const hit = stocks.find((s) => s.symbol === raw || s.shortSymbol === raw || s.symbol === `${raw}.N0000`);
    onChange(hit ? hit.symbol : raw.includes(".") ? raw : `${raw}.N0000`);
  };
  return (
    <div className="flex items-center gap-1.5">
      <span className="h-2.5 w-2.5 shrink-0" style={{ background: color }} />
      <input
        list="compare-stocks"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => e.key === "Enter" && commit()}
        className="h-7 w-40 border border-input bg-background px-2 font-mono text-xs uppercase outline-none focus:border-primary"
        aria-label="Stock symbol"
      />
    </div>
  );
}

export function CompareDesk({
  stocks,
  defaultSymbol,
  onInspectStock,
}: {
  stocks: StockQuote[];
  defaultSymbol: string;
  onInspectStock: (symbol: string) => void;
}) {
  const [a, setA] = useState(defaultSymbol || "JKH.N0000");
  const [b, setB] = useState(defaultSymbol === "COMB.N0000" ? "HNB.N0000" : "COMB.N0000");
  const q = useQuery({
    queryKey: ["compare", a, b],
    queryFn: () => researchApi.compare(a, b),
    enabled: Boolean(a && b && a !== b),
    staleTime: 60_000,
  });
  const d = q.data;

  const sections = useMemo((): { title: string; rows: Row[] }[] => {
    if (!d) return [];
    const A = d.a;
    const B = d.b;
    return [
      {
        title: "Price performance",
        rows: [
          { label: A.priceSource || B.priceSource ? "Price (LKR, latest stored close)" : "Last price (LKR)", a: A.price, b: B.price, fmt: num },
          { label: "Today", a: A.pct, b: B.pct, fmt: pct, better: "high" },
          { label: "1 month", a: A.returns["1M"], b: B.returns["1M"], fmt: pct, better: "high" },
          { label: "3 months", a: A.returns["3M"], b: B.returns["3M"], fmt: pct, better: "high" },
          { label: "6 months", a: A.returns["6M"], b: B.returns["6M"], fmt: pct, better: "high" },
          { label: "Year to date", a: A.returns.YTD, b: B.returns.YTD, fmt: pct, better: "high" },
          { label: "1 year", a: A.returns["1Y"], b: B.returns["1Y"], fmt: pct, better: "high" },
          { label: "52-week high", a: A.high52w, b: B.high52w, fmt: num },
          { label: "52-week low", a: A.low52w, b: B.low52w, fmt: num },
          { label: "Volatility (1Y, annualised)", a: A.volatility1y, b: B.volatility1y, fmt: plainPct, better: "low" },
        ],
      },
      {
        title: "Valuation",
        rows: [
          { label: "Market cap", a: A.marketCap, b: B.marketCap, fmt: big },
          { label: "P/E (TTM)", a: A.valuation.pe, b: B.valuation.pe, fmt: num, better: "low" },
          { label: "P/B", a: A.valuation.pb, b: B.valuation.pb, fmt: num, better: "low" },
          { label: "Dividend yield (TTM)", a: A.valuation.dividendYield, b: B.valuation.dividendYield, fmt: plainPct, better: "high" },
          { label: "Dividend per share (TTM)", a: A.valuation.dpsTtm, b: B.valuation.dpsTtm, fmt: num },
        ],
      },
      {
        title: "Fundamentals (parsed filings)",
        rows: [
          { label: "EPS (TTM, LKR)", a: A.fundamentals.epsTtm, b: B.fundamentals.epsTtm, fmt: num, better: "high" },
          { label: "Profit (TTM)", a: A.fundamentals.profitTtm, b: B.fundamentals.profitTtm, fmt: big, better: "high" },
          { label: "NAV per share (LKR)", a: A.fundamentals.navPerShare, b: B.fundamentals.navPerShare, fmt: num },
          { label: "ROE", a: A.fundamentals.roe, b: B.fundamentals.roe, fmt: plainPct, better: "high" },
        ],
      },
      {
        title: "Technicals",
        rows: [
          { label: "RSI (14)", a: A.technicals.rsi14, b: B.technicals.rsi14, fmt: num },
          { label: "vs 50-day average", a: A.technicals.sma50DiffPct, b: B.technicals.sma50DiffPct, fmt: pct },
        ],
      },
    ];
  }, [d]);

  const tone = (r: Row, side: "a" | "b") => {
    if (!r.better || na(r.a) || na(r.b) || r.a === r.b) return "";
    const aWins = r.better === "high" ? (r.a as number) > (r.b as number) : (r.a as number) < (r.b as number);
    return (side === "a") === aWins ? "font-semibold text-emerald-600 dark:text-emerald-400" : "";
  };

  const header = (s: CompareSide | undefined, sym: string, color: string) => (
    <div className="flex min-w-0 items-start justify-between gap-2">
      <div className="min-w-0">
        <button
          type="button"
          onClick={() => onInspectStock(sym)}
          className="font-mono text-sm font-bold hover:underline cursor-pointer"
          style={{ color }}
        >
          {sym.replace(/\.N0000$/, "")}
        </button>
        <div className="truncate text-[11px] text-muted-foreground">{s?.name || "—"}</div>
        <div className="truncate font-mono text-[10px] text-muted-foreground">
          {s?.sector || "Sector n/a"}
          {s?.sectorSource && s.sectorSource !== "cse_company_profile" ? " (unofficial)" : ""}
        </div>
      </div>
      <WatchlistPicker symbol={sym} compact />
    </div>
  );

  return (
    <div className="flex flex-col gap-2.5">
      <datalist id="compare-stocks">
        {stocks.map((s) => (
          <option key={s.symbol} value={s.symbol}>
            {s.name}
          </option>
        ))}
      </datalist>

      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <GitCompareArrows className="h-3.5 w-3.5 text-amber-500" />
            <CardTitle>Compare two stocks</CardTitle>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <SymbolInput key={`a-${a}`} value={a} onChange={setA} stocks={stocks} color={COLOR_A} />
            <button
              type="button"
              onClick={() => {
                setA(b);
                setB(a);
              }}
              className="border border-border p-1 text-muted-foreground hover:text-foreground cursor-pointer"
              aria-label="Swap"
            >
              <ArrowLeftRight className="h-3.5 w-3.5" />
            </button>
            <SymbolInput key={`b-${b}`} value={b} onChange={setB} stocks={stocks} color={COLOR_B} />
          </div>
        </CardHeader>
        {a === b && <div className="p-3 font-mono text-xs text-muted-foreground">Choose two different stocks.</div>}
      </Card>

      {q.isLoading ? (
        <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <Skeleton className="h-[320px] w-full" />
          <Skeleton className="h-[320px] w-full" />
        </div>
      ) : q.isError ? (
        <Card className="p-4 font-mono text-xs text-rose-500">{(q.error as Error).message}</Card>
      ) : d ? (
        <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <Card>
            <CardHeader>
              <CardTitle>Price, rebased to 100</CardTitle>
              <span className="font-mono text-[10px] text-muted-foreground">
                {d.commonDays} common sessions · correlation {d.correlation === null ? "n/a" : fmtNum(d.correlation, 2)}
              </span>
            </CardHeader>
            <div className="relative min-h-[300px] flex-1">
              {d.series.length < 2 ? (
                <div className="absolute inset-2 flex items-center justify-center border border-dashed border-border p-4 text-center font-mono text-xs text-muted-foreground">
                  No overlapping daily closes stored for these two stocks yet.
                </div>
              ) : (
                <div className="absolute inset-2">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart data={d.series} margin={{ top: 6, right: 10, left: 0, bottom: 0 }}>
                    <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                    <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                    <YAxis tick={{ fontSize: 10 }} domain={["auto", "auto"]} width={40} />
                    <Tooltip contentStyle={{ fontSize: 11 }} formatter={(v) => fmtNum(Number(v), 2)} />
                    <Legend wrapperStyle={{ fontSize: 11 }} />
                    <Line type="monotone" dataKey="a" name={a.replace(/\.N0000$/, "")} stroke={COLOR_A} dot={false} strokeWidth={1.6} connectNulls isAnimationActive={false} />
                    <Line type="monotone" dataKey="b" name={b.replace(/\.N0000$/, "")} stroke={COLOR_B} dot={false} strokeWidth={1.6} connectNulls isAnimationActive={false} />
                  </LineChart>
                </ResponsiveContainer>
                </div>
              )}
            </div>
            <div className="border-t border-border px-2.5 py-1.5 font-mono text-[10px] text-muted-foreground">{d.basis}</div>
          </Card>

          <Card>
            <div className="grid grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1fr)] gap-2 border-b border-border bg-secondary/70 px-2.5 py-2">
              <span className="font-mono text-[10px] uppercase text-muted-foreground">Metric</span>
              {header(d.a, a, COLOR_A)}
              {header(d.b, b, COLOR_B)}
            </div>
            <div className="flex-1 overflow-y-auto">
              {sections.map((s) => (
                <div key={s.title}>
                  <div className="bg-muted/40 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">
                    {s.title}
                  </div>
                  {s.rows.map((r) => (
                    <div key={r.label} className="grid grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1fr)] gap-2 border-b border-border/50 px-2.5 py-1 text-xs">
                      <span className="text-muted-foreground">{r.label}</span>
                      <span className={cn("tabular", na(r.a) && "text-muted-foreground/70", tone(r, "a"))}>{r.fmt(r.a)}</span>
                      <span className={cn("tabular", na(r.b) && "text-muted-foreground/70", tone(r, "b"))}>{r.fmt(r.b)}</span>
                    </div>
                  ))}
                </div>
              ))}
            </div>
            <div className="border-t border-border px-2.5 py-1.5 font-mono text-[10px] text-muted-foreground">
              Green marks the stronger figure where higher or lower is plainly better; it is a comparison, not advice.
              {(d.a.fundamentals.unverified || d.b.fundamentals.unverified) && " Some filing inputs are flagged for review."}
              {d.a.fundamentals.reason && ` ${a.replace(/\.N0000$/, "")}: ${d.a.fundamentals.reason}.`}
              {d.b.fundamentals.reason && ` ${b.replace(/\.N0000$/, "")}: ${d.b.fundamentals.reason}.`}
            </div>
          </Card>
        </div>
      ) : null}
    </div>
  );
}
