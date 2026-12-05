import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  ExternalLink,
  Globe2,
  ShieldAlert,
  TrendingDown,
  TrendingUp,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { SriLankaGeoMap } from "@/components/SriLankaGeoMap";
import { RiskModelPanel } from "@/components/news/RiskModelPanel";
import { api, type ImpactStock, type StockQuote } from "@/lib/api";
import { deltaBg, deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface GeopoliticsDeskProps {
  stocks?: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

export function GeopoliticsDesk({ stocks = [], onInspectStock }: GeopoliticsDeskProps) {
  const geoQuery = useQuery({
    queryKey: ["intel-geopolitics"],
    queryFn: api.geopolitics,
    staleTime: 5 * 60_000,
  });

  const [selectedScenarioId, setSelectedScenarioId] = useState<string>("");
  const [themeFilter, setThemeFilter] = useState<string>("All");

  const data = geoQuery.data;
  const scenarios = data?.scenarios || [];

  const activeScenario = useMemo(() => {
    // Default to the first engine scenario with a measured ASPI impact.
    return (
      scenarios.find((s) => s.id === selectedScenarioId) ||
      scenarios.find((s) => typeof s.aspiImpact === "number") ||
      scenarios[0]
    );
  }, [scenarios, selectedScenarioId]);

  const themes = useMemo(() => {
    const set = new Set<string>(["All"]);
    (data?.events || []).forEach((e) => set.add(e.theme));
    return Array.from(set);
  }, [data?.events]);

  const filteredEvents = useMemo(() => {
    const list = data?.events || [];
    if (themeFilter === "All") return list;
    return list.filter((e) => e.theme === themeFilter);
  }, [data?.events, themeFilter]);

  const dirBadge = (dir: ImpactStock["direction"]) => {
    if (dir === "positive") return <Badge variant="positive">TAILWIND</Badge>;
    if (dir === "negative") return <Badge variant="negative">HEADWIND</Badge>;
    if (dir === "unmeasured") return <Badge variant="outline">NOT MEASURED</Badge>;
    return <Badge variant="amber">MIXED</Badge>;
  };

  if (geoQuery.isLoading) {
    return (
      <div className="flex flex-col gap-2">
        <Skeleton className="h-[68px] w-full" />
        <div className="grid grid-cols-1 gap-2 xl:grid-cols-[260px_minmax(0,1fr)_350px]">
          <div className="space-y-1.5">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-[64px] w-full" />
            ))}
          </div>
          <Skeleton className="h-[520px] w-full" />
          <div className="space-y-1.5">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-[80px] w-full" />
            ))}
          </div>
        </div>
      </div>
    );
  }

  // With the stored model the index can be unavailable (too few stories): show n/a, not a guess.
  const modelIdx = data?.riskModel ? data.riskModel.index : undefined;
  const riskKnown = modelIdx !== null && data != null;
  const riskIdx = modelIdx != null ? Math.round(modelIdx) : (data?.riskIndex ?? 0);
  const riskColor =
    riskIdx >= 65
      ? "bg-rose-500"
      : riskIdx <= 35
      ? "bg-emerald-500"
      : "bg-amber-500";

  return (
    <div className="flex flex-col gap-2.5">
      {/* Top Sri Lanka Risk Pulse Strip */}
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-4 px-4 py-3">
          <div className="flex items-start gap-3 min-w-0">
            <div className="grid h-9 w-9 shrink-0 place-items-center rounded-lg border border-amber-500/35 bg-amber-500/12 text-amber-500">
              <Globe2 className="h-5 w-5" />
            </div>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-sm font-bold tracking-tight">
                  Sri Lanka Geopolitics &amp; Market Transmission Desk
                </h2>
                <Badge variant={riskIdx >= 65 ? "negative" : riskIdx <= 35 ? "positive" : "amber"}>
                  {data?.riskLabel || "n/a"}
                </Badge>
                <Badge variant="sky">{data?.activeTheme || "IMF & Sovereign"}</Badge>
              </div>
              <p className="mt-0.5 text-xs text-muted-foreground">{data?.headlineSummary}</p>
            </div>
          </div>

          <div className="w-full sm:w-64 shrink-0">
            <div className="flex items-center justify-between font-mono text-[10.5px]">
              <span className="text-muted-foreground uppercase">Policy &amp; Macro Stress</span>
              <span className="font-bold">{riskKnown ? `${riskIdx} / 100` : "n/a"}</span>
            </div>
            <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-muted">
              <div style={{ width: `${riskKnown ? riskIdx : 0}%` }} className={cn("h-full transition-all", riskColor)} />
            </div>
            <div className="mt-1 flex justify-between font-mono text-[9.5px] text-muted-foreground">
              <span>Calm</span>
              <span>Watch</span>
              <span>Risk-Off</span>
            </div>
          </div>
        </div>
        {data?.riskModel && <RiskModelPanel model={data.riskModel} />}
      </Card>

      {/* Interactive Sri Lanka Economic & Geopolitical Corridor Map */}
      <SriLankaGeoMap
        activeScenario={activeScenario}
        stocks={stocks}
        onInspectStock={onInspectStock}
      />

      {/* Main 3-Column Geopolitics & Impact Map Grid */}
      <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[260px_minmax(0,1fr)_350px]">
        {/* Column 1: Sri Lanka Shock Scenarios */}
        <Card className="h-fit">
          <CardHeader>
            <div className="flex items-center gap-2">
              <Badge variant="amber">SHOCKS</Badge>
              <CardTitle>Sri Lanka Scenarios</CardTitle>
            </div>
          </CardHeader>
          <div className="flex flex-col gap-1.5 p-2.5">
            {scenarios.map((sc) => {
              const isSelected = activeScenario?.id === sc.id;
              return (
                <button
                  key={sc.id}
                  type="button"
                  onClick={() => setSelectedScenarioId(sc.id)}
                  className={cn(
                    "rounded-md border p-2.5 text-left transition-colors cursor-pointer",
                    isSelected
                      ? "border-amber-500/45 bg-amber-500/10"
                      : "border-border bg-secondary/35 hover:bg-accent"
                  )}
                >
                  <div className="flex items-center justify-between gap-1.5">
                    <span className="font-mono text-[10px] uppercase text-muted-foreground">
                      {sc.category}
                    </span>
                    {sc.severity === "high" && (
                      <AlertTriangle className="h-3 w-3 text-amber-500 shrink-0" />
                    )}
                  </div>
                  <div className="mt-0.5 text-xs font-semibold leading-snug">{sc.title}</div>
                  <div className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                    ASPI{" "}
                    {typeof sc.aspiImpact === "number" ? (
                      <span className={cn("font-semibold", deltaTone(sc.aspiImpact))}>{fmtSign(sc.aspiImpact)}%</span>
                    ) : (
                      "not measured"
                    )}
                  </div>
                </button>
              );
            })}
          </div>
        </Card>

        {/* Column 2: Interactive Shock -> Channel -> CSE Sector -> Live Stock Map */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2 flex-wrap">
              <Badge variant="sky">IMPACT MAP</Badge>
              <CardTitle>How This Event Translates into CSE Stocks</CardTitle>
            </div>
            <span className="font-mono text-[10.5px] text-muted-foreground">
              Click any CSE stock to inspect its chart
            </span>
          </CardHeader>

          {activeScenario && (
            <div className="space-y-4 p-3.5">
              {/* Stage 1: Triggering Event & Plain-English Summary */}
              <div className="rounded-lg border border-amber-500/30 bg-amber-500/8 p-3">
                <div className="flex items-center gap-2 font-mono text-[10.5px] font-semibold uppercase text-amber-600 dark:text-amber-400">
                  <ShieldAlert className="h-3.5 w-3.5" />
                  1. Trigger Event · {activeScenario.category}
                </div>
                <div className="mt-1 text-sm font-bold">{activeScenario.title}</div>
                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {activeScenario.summary}
                </p>
                <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                  {activeScenario.macroChannels.map((ch, idx) => (
                    <span
                      key={idx}
                      className="inline-flex items-center gap-1 rounded border border-border bg-card px-2 py-0.5 font-mono text-[10.5px]"
                    >
                      <ArrowRight className="h-2.5 w-2.5 text-amber-500" />
                      {ch}
                    </span>
                  ))}
                </div>
                {(activeScenario.shocks?.length ?? 0) > 0 && (
                  <div className="mt-2 font-mono text-[10.5px] text-muted-foreground">
                    Shocks: <span className="font-semibold text-foreground">{activeScenario.shocks!.join(" · ")}</span>
                    {" · "}modelled ASPI{" "}
                    {typeof activeScenario.aspiImpact === "number" ? (
                      <span className={cn("font-semibold", deltaTone(activeScenario.aspiImpact))}>{fmtSign(activeScenario.aspiImpact)}%</span>
                    ) : (
                      "n/a"
                    )}
                  </div>
                )}
                {[activeScenario.note, ...(activeScenario.notes ?? [])].filter(Boolean).map((n) => (
                  <div key={n} className="mt-1.5 flex items-start gap-1.5 text-[11px] text-amber-700 dark:text-amber-400">
                    <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
                    <span>{n}</span>
                  </div>
                ))}
              </div>

              {/* Stage 2: Affected CSE GICS Sectors */}
              <div>
                <div className="mb-2 font-mono text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
                  2. Largest modelled sector moves (measured β · live session %)
                </div>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  {activeScenario.sectors.map((sec) => (
                    <div
                      key={sec.name}
                      className="rounded-md border border-border bg-secondary/35 p-2.5"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-semibold">{sec.name}</span>
                        <div className="flex items-center gap-1.5">
                          {typeof sec.impact === "number" && (
                            <span
                              className={cn("tabular text-[11px] font-bold", deltaTone(sec.impact))}
                              title={sec.lowConfidence ? "Modelled impact, low confidence" : "Modelled impact"}
                            >
                              {fmtSign(sec.impact)}%{sec.lowConfidence ? "*" : ""}
                            </span>
                          )}
                          <span className={cn("tabular text-[10px] text-muted-foreground")} title="Live session move">
                            {fmtSign(sec.livePct)}% today
                          </span>
                          {dirBadge(sec.direction)}
                        </div>
                      </div>
                      <p className="mt-1 text-[11px] text-muted-foreground">{sec.mechanism}</p>
                    </div>
                  ))}
                </div>
              </div>

              {/* Stage 3: Live Hydrated CSE Equities */}
              <div>
                <div className="mb-2 font-mono text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
                  3. Largest modelled moves among the 60 largest stocks (own β)
                </div>
                <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                  {activeScenario.stocks.map((st) => (
                    <button
                      key={st.symbol}
                      type="button"
                      onClick={() => onInspectStock(st.symbol)}
                      className="group rounded-md border border-border bg-card p-2.5 text-left transition-colors hover:border-amber-500/45 hover:bg-accent cursor-pointer"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2 min-w-0">
                          {st.direction === "positive" ? (
                            <TrendingUp className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                          ) : st.direction === "negative" ? (
                            <TrendingDown className="h-3.5 w-3.5 text-rose-500 shrink-0" />
                          ) : (
                            <ArrowRight className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                          )}
                          <span className="font-mono text-xs font-bold text-amber-600 dark:text-amber-400">
                            {st.short}
                          </span>
                          <span className="truncate text-[11px] text-muted-foreground">
                            {st.name}
                          </span>
                        </div>
                        {dirBadge(st.direction)}
                      </div>
                      <p className="mt-1.5 text-[11px] leading-snug text-muted-foreground">
                        {st.reason}
                      </p>
                      <div className="mt-2 flex items-center justify-between border-t border-border/60 pt-1.5 font-mono text-[11px]">
                        <span className="font-semibold">
                          {st.price > 0 ? `LKR ${fmtNum(st.price)}` : "Quote pending"}
                        </span>
                        {typeof st.impact === "number" && (
                          <span className={cn("font-bold", deltaTone(st.impact))} title={st.lowConfidence ? "Modelled impact, low confidence" : "Modelled impact"}>
                            model {fmtSign(st.impact)}%{st.lowConfidence ? "*" : ""}
                          </span>
                        )}
                        {st.price > 0 && (
                          <span
                            className={cn(
                              "rounded border px-1.5 py-0.2 text-[10.5px] font-semibold",
                              deltaBg(st.pct)
                            )}
                          >
                            {fmtSign(st.pct)}%
                          </span>
                        )}
                      </div>
                    </button>
                  ))}
                  {activeScenario.stocks.length === 0 && (
                    <div className="text-[11px] text-muted-foreground">
                      No large stock has its own measured sensitivity to this scenario&apos;s shocks.
                    </div>
                  )}
                </div>
              </div>

              <p className="border-t border-border/60 pt-2 text-[10.5px] leading-snug text-muted-foreground">
                {activeScenario.basis ||
                  "Impacts come from the scenario engine's measured sensitivities."}{" "}
                * low confidence (|t| below 2 or few observations). Build custom shocks and see the impact on a portfolio on the
                Research desk (Scenario Engine).
              </p>
            </div>
          )}
        </Card>

        {/* Column 3: Live Sri Lanka Political & Policy Signal Wire */}
        <Card>
          <CardHeader>
            <div className="flex items-center gap-2">
              <Badge variant="amber">SIGNALS</Badge>
              <CardTitle>Sri Lanka Policy &amp; Risk Wire</CardTitle>
            </div>
          </CardHeader>

          <div className="flex gap-1 overflow-x-auto border-b border-border bg-secondary/25 px-2.5 py-1.5">
            {themes.map((tx) => (
              <button
                key={tx}
                type="button"
                onClick={() => setThemeFilter(tx)}
                className={cn(
                  "rounded px-2 py-0.5 text-[10.5px] font-medium whitespace-nowrap cursor-pointer",
                  themeFilter === tx
                    ? "bg-card text-foreground border border-border"
                    : "text-muted-foreground hover:text-foreground"
                )}
              >
                {tx}
              </button>
            ))}
          </div>

          <div className="max-h-[590px] divide-y divide-border/60 overflow-y-auto">
            {filteredEvents.map((ev, idx) => (
              <a
                key={idx}
                href={ev.link}
                target="_blank"
                rel="noopener noreferrer"
                className="block px-3 py-2.5 hover:bg-accent/50"
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    <Badge
                      variant={
                        ev.tone === "Risk-Off"
                          ? "negative"
                          : ev.tone === "Constructive"
                          ? "positive"
                          : "outline"
                      }
                    >
                      {ev.tone}
                    </Badge>
                    <span className="font-mono text-[10px] text-muted-foreground">{ev.theme}</span>
                  </div>
                  <span className="font-mono text-[10px] text-muted-foreground">{ev.dateIso}</span>
                </div>
                <div className="mt-1 flex items-start justify-between gap-2 text-xs font-medium leading-snug">
                  <span>{ev.title}</span>
                  <ExternalLink className="mt-0.5 h-3 w-3 shrink-0 text-muted-foreground" />
                </div>
                <div className="mt-1.5 flex flex-wrap items-center gap-1">
                  <span className="font-mono text-[9.5px] text-muted-foreground">
                    {ev.source}
                    {ev.outlets && ev.outlets > 1 ? ` +${ev.outlets - 1} outlet${ev.outlets > 2 ? "s" : ""}` : ""}
                    {ev.toneMethod ? " · tone heuristic" : ""} ·
                  </span>
                  {ev.sectors.map((sec) => (
                    <span
                      key={sec}
                      className="rounded bg-secondary px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground"
                    >
                      {sec}
                    </span>
                  ))}
                </div>
              </a>
            ))}
          </div>
        </Card>
      </div>
    </div>
  );
}
