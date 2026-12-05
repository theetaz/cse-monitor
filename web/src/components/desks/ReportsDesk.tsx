import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CalendarRange, Download, FileText, RefreshCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type { StockQuote } from "@/lib/api";
import { downloadUrl, reportsApi, type ReportValue } from "@/lib/api/reports";
import { deltaTone, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface ReportsDeskProps {
  stocks: StockQuote[];
  selectedSymbol: string;
  onSelectStock: (symbol: string) => void;
}

function fmtValue(v: ReportValue): string {
  if (v.unit === "text") return v.text ?? "n/a";
  if (v.value == null) return "n/a";
  switch (v.unit) {
    case "lkrBig":
      return fmtCompact(v.value);
    case "pct":
      return `${fmtNum(v.value)}%`;
    case "spct":
      return `${fmtSign(v.value)}%`;
    case "x":
      return `${fmtNum(v.value)}x`;
    case "int":
      return fmtNum(v.value, 0);
    default:
      return fmtNum(v.value);
  }
}

function ValueGrid({ items }: { items: ReportValue[] }) {
  return (
    <div className="grid grid-cols-2 gap-1 sm:grid-cols-3 xl:grid-cols-4">
      {items.map((v) => (
        <div key={v.label} className="border border-border bg-background/60 px-2 py-1" title={v.value == null ? v.reason : v.basis}>
          <div className="truncate text-[10px] text-muted-foreground">{v.label}</div>
          <div className={cn("font-mono text-[12.5px] font-semibold tabular", v.value == null && v.unit !== "text" && "text-muted-foreground")}>{fmtValue(v)}</div>
        </div>
      ))}
    </div>
  );
}

function Sections({ list }: { list: string[] }) {
  return (
    <ol className="flex flex-wrap gap-1">
      {list.map((s, i) => (
        <li key={s} className="border border-border px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
          {i + 1}. {s}
        </li>
      ))}
    </ol>
  );
}

function TearSheetCard({ stocks, selectedSymbol, onSelectStock }: ReportsDeskProps) {
  const [symbol, setSymbol] = useState(selectedSymbol);
  const [input, setInput] = useState(selectedSymbol);
  const q = useQuery({
    queryKey: ["report-tearsheet", symbol],
    queryFn: () => reportsApi.tearSheet(symbol),
    enabled: Boolean(symbol),
    staleTime: 5 * 60_000,
    retry: false,
  });
  const options = useMemo(() => stocks.map((s) => s.symbol).sort(), [stocks]);
  const commit = () => {
    const raw = input.trim().toUpperCase();
    if (!raw) return;
    const hit = stocks.find((s) => s.symbol === raw || s.shortSymbol === raw);
    setSymbol(hit?.symbol ?? raw);
    setInput(hit?.symbol ?? raw);
  };
  const ts = q.data;
  return (
    <Card className="flex h-full min-h-[420px] flex-col">
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">TS</Badge>
          <CardTitle>Company tear-sheet</CardTitle>
        </div>
      </CardHeader>
      <div className="flex min-h-0 flex-1 flex-col gap-2 p-2.5">
        <p className="text-[11px] text-muted-foreground">
          A two-page PDF: price chart against the ASPI, key metrics, Graham, DCF base case and sector comparison, financial trends, dividends, ownership, recent announcements, with sources and as-of dates.
        </p>
        <form
          className="flex flex-wrap items-center gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            commit();
          }}
        >
          <input
            list="report-symbols"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            aria-label="Symbol"
            placeholder="Symbol, e.g. JKH"
            className="h-7 w-40 border border-input bg-background px-2 font-mono text-[12px] uppercase outline-none focus:border-primary"
          />
          <datalist id="report-symbols">
            {options.map((s) => (
              <option key={s} value={s} />
            ))}
          </datalist>
          <Button type="submit" variant="outline" size="xs" className="h-7 rounded-[2px] text-[11px]">
            Preview
          </Button>
          {selectedSymbol !== symbol && (
            <Button type="button" variant="ghost" size="xs" className="h-7 rounded-[2px] text-[11px]" onClick={() => { setSymbol(selectedSymbol); setInput(selectedSymbol); }}>
              Use {selectedSymbol}
            </Button>
          )}
          <Button type="button" size="xs" disabled={!symbol} onClick={() => downloadUrl(reportsApi.tearSheetPdfUrl(symbol))} className="ml-auto h-7 rounded-[2px] text-[11px]">
            <Download className="h-3 w-3" /> Download PDF
          </Button>
        </form>
        <div className="min-h-0 flex-1 overflow-y-auto">
          {q.isLoading ? (
            <div className="space-y-2">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-40 w-full" />
            </div>
          ) : q.isError ? (
            <p className="text-[11.5px] text-rose-500">Could not build the tear-sheet: {(q.error as Error).message.replace(/^API \d+: /, "")}</p>
          ) : ts ? (
            <div className="space-y-2">
              <div className="flex items-baseline justify-between gap-2">
                <button type="button" onClick={() => onSelectStock(ts.symbol)} className="text-left">
                  <div className="text-[14px] font-semibold text-foreground hover:text-primary">{ts.name}</div>
                  <div className="font-mono text-[10.5px] text-muted-foreground">
                    {ts.symbol}
                    {ts.sector && ` · ${ts.sector}`}
                  </div>
                </button>
                <div className="text-right font-mono">
                  <div className="text-[15px] font-bold tabular">{fmtValue(ts.price)}</div>
                  <div className={cn("text-[10.5px] tabular", deltaTone(ts.change.value))}>{ts.change.value == null ? "n/a" : `${fmtSign(ts.change.value)}%`}</div>
                </div>
              </div>
              <ValueGrid items={ts.keyMetrics} />
              {ts.valuation.available ? (
                <ValueGrid items={[...ts.valuation.graham.slice(0, 2), ...ts.valuation.dcf.slice(0, 2)]} />
              ) : (
                <p className="text-[11px] text-muted-foreground">Valuation: {(ts.valuation.reasons ?? []).join("; ")}</p>
              )}
              <div>
                <div className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">Sections</div>
                <Sections list={ts.sections} />
              </div>
              <ul className="space-y-0.5 text-[10.5px] text-muted-foreground">
                {ts.sources.map((s) => (
                  <li key={s.section + s.text}>
                    <span className="text-foreground">{s.section}:</span> {s.text}
                    {s.asOf && ` (as of ${s.asOf})`}
                  </li>
                ))}
              </ul>
              <p className="text-[10px] text-muted-foreground">{ts.disclaimer}</p>
            </div>
          ) : (
            <p className="text-[11.5px] text-muted-foreground">Choose a symbol to preview its tear-sheet.</p>
          )}
        </div>
      </div>
    </Card>
  );
}

function MarketWrapCard({ onSelectStock }: { onSelectStock: (s: string) => void }) {
  const weeks = useQuery({ queryKey: ["report-weeks"], queryFn: reportsApi.weeks, staleTime: 30 * 60_000 });
  const [week, setWeek] = useState<string | undefined>(undefined);
  const chosen = week ?? weeks.data?.weeks[0]?.weekStart;
  const q = useQuery({
    queryKey: ["report-wrap", chosen ?? "latest"],
    queryFn: () => reportsApi.marketWrap(chosen),
    staleTime: 10 * 60_000,
    retry: false,
  });
  const w = q.data;
  return (
    <Card className="flex h-full min-h-[420px] flex-col">
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">WRAP</Badge>
          <CardTitle>Weekly market wrap</CardTitle>
        </div>
      </CardHeader>
      <div className="flex min-h-0 flex-1 flex-col gap-2 p-2.5">
        <p className="text-[11px] text-muted-foreground">
          Index performance, breadth, sector rotation, top movers, net foreign flow, notable announcements and dividends, and the next two weeks' events.
        </p>
        <div className="flex flex-wrap items-center gap-1.5">
          <CalendarRange className="h-3.5 w-3.5 text-muted-foreground" />
          <select
            value={chosen ?? ""}
            onChange={(e) => setWeek(e.target.value)}
            aria-label="Week"
            className="h-7 border border-input bg-background px-1.5 text-[11.5px]"
            disabled={!weeks.data}
          >
            {(weeks.data?.weeks ?? []).map((wk) => (
              <option key={wk.weekStart} value={wk.weekStart}>
                Week of {wk.weekStart} · {wk.sessions} session{wk.sessions === 1 ? "" : "s"}
                {wk.complete ? "" : " (in progress)"}
              </option>
            ))}
          </select>
          <Button variant="ghost" size="xs" onClick={() => void q.refetch()} className="h-7 rounded-[2px] text-[11px]" aria-label="Refresh preview">
            <RefreshCw className={cn("h-3 w-3", q.isFetching && "animate-spin")} />
          </Button>
          <Button size="xs" onClick={() => downloadUrl(reportsApi.marketWrapPdfUrl(chosen))} className="ml-auto h-7 rounded-[2px] text-[11px]">
            <Download className="h-3 w-3" /> Download PDF
          </Button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">
          {q.isLoading ? (
            <div className="space-y-2">
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-40 w-full" />
            </div>
          ) : q.isError ? (
            <p className="text-[11.5px] text-rose-500">Could not build the market wrap: {(q.error as Error).message.replace(/^API \d+: /, "")}</p>
          ) : w ? (
            <div className="space-y-2">
              <div className="grid grid-cols-2 gap-1">
                {w.indices.map((ix) => (
                  <div key={ix.code} className="border border-border bg-background/60 px-2 py-1">
                    <div className="text-[10px] text-muted-foreground">{ix.name}</div>
                    <div className="font-mono text-[13px] font-semibold tabular">{ix.close == null ? "n/a" : fmtNum(ix.close)}</div>
                    <div className={cn("font-mono text-[10.5px] tabular", deltaTone(ix.weekPct))}>
                      {ix.weekPct == null ? ix.reason ?? "n/a" : `${fmtSign(ix.weekPct)}% week`}
                      {ix.ytdPct != null && <span className="text-muted-foreground"> · {fmtSign(ix.ytdPct)}% YTD</span>}
                    </div>
                  </div>
                ))}
              </div>
              <div className="grid grid-cols-2 gap-2 text-[11px] md:grid-cols-3">
                {([["Gainers", w.movers.gainers], ["Losers", w.movers.losers], ["Most traded", w.movers.active]] as const).map(([title, list]) => (
                  <div key={title} className="min-w-0 last:col-span-2 md:last:col-span-1">
                    <div className="mb-0.5 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{title}</div>
                    {list.length === 0 ? (
                      <p className="text-muted-foreground">none</p>
                    ) : (
                      <ul>
                        {list.slice(0, 5).map((m) => (
                          <li key={m.symbol} className="flex justify-between gap-1 font-mono">
                            <button type="button" onClick={() => onSelectStock(m.symbol)} className="truncate hover:text-primary">
                              {m.symbol}
                            </button>
                            <span className={cn("tabular", deltaTone(m.weekPct))}>{fmtSign(m.weekPct)}%</span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </div>
                ))}
              </div>
              <p className="text-[11px] text-muted-foreground">
                Breadth: {w.breadth.weekAdvancers} up, {w.breadth.weekDecliners} down of {w.breadth.traded} traded. Net foreign flow:{" "}
                {w.foreign.net == null ? w.foreign.reason ?? "n/a" : `LKR ${fmtCompact(w.foreign.net)}`}.
              </p>
              <div>
                <div className="mb-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">Sections</div>
                <Sections list={w.sections} />
              </div>
              {(w.notes ?? []).map((n) => (
                <p key={n} className="text-[10.5px] text-muted-foreground">
                  {n}
                </p>
              ))}
            </div>
          ) : null}
        </div>
      </div>
    </Card>
  );
}

/** Reports desk (row U15): tear-sheets and weekly wraps as PDF. */
export function ReportsDesk(props: ReportsDeskProps) {
  return (
    <div className="flex min-h-full flex-col gap-1.5">
      <div className="flex items-center gap-2 border border-border bg-card px-2.5 py-1.5 font-mono text-[10.5px]">
        <FileText className="h-3.5 w-3.5 text-primary" />
        <span className="font-bold uppercase tracking-wider text-primary">Reports</span>
        <span className="text-muted-foreground">PDFs are built on the server from stored data; each section names its source and as-of date.</span>
      </div>
      <div className="grid flex-1 grid-cols-1 items-stretch gap-1.5 lg:grid-cols-2">
        <TearSheetCard {...props} />
        <MarketWrapCard onSelectStock={props.onSelectStock} />
      </div>
    </div>
  );
}
