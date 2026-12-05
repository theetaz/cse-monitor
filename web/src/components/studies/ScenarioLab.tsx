import { useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { AlertTriangle, Play, Plus, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Basis, PanelState, Stat, isNum, lkr, num, signed, toneOf } from "@/components/internals/shared";
import { portfolioApi } from "@/lib/api/portfolio";
import { studiesApi, type FactorId, type Impact, type ScenarioView, type Shock } from "@/lib/api/studies";
import { NA, shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";

const FACTOR_LABEL: Record<FactorId, string> = {
  aspi: "ASPI move",
  usdlkr: "USD/LKR move",
  brent: "Brent move",
  opr: "Policy rate change",
  sector: "Sector index move",
};

const FACTOR_UNIT: Record<FactorId, string> = { aspi: "%", usdlkr: "%", brent: "%", opr: "bp", sector: "%" };

const inputCls = "h-6 border border-border bg-background px-1.5 font-mono text-[10.5px] text-foreground outline-none focus:border-primary";

function ImpactBar({ v, max }: { v: number | null; max: number }) {
  if (!isNum(v)) return <div className="h-2 w-full bg-muted/30" />;
  return (
    <div className="relative h-2 w-full bg-muted/30">
      <div className={cn("absolute top-0 h-2", v >= 0 ? "left-1/2 bg-emerald-500/70" : "right-1/2 bg-rose-500/70")} style={{ width: `${Math.min(50, (Math.abs(v) / max) * 50)}%` }} />
    </div>
  );
}

function confidence(x: Impact) {
  if (!isNum(x.impact)) return <span className="text-muted-foreground">not measured</span>;
  const tags: string[] = [];
  if (x.sectorLevel) tags.push("sector-level");
  if (x.lowConfidence) tags.push("low confidence");
  if (x.unmeasured > 0) tags.push(`${x.unmeasured} factor${x.unmeasured > 1 ? "s" : ""} unmeasured`);
  return tags.length ? <span className="text-amber-600 dark:text-amber-400">{tags.join(" · ")}</span> : <span className="text-muted-foreground">measured</span>;
}

function sensText(x: Impact, labels: string[]) {
  return x.components
    .map((c) => {
      const s = c.sensitivity;
      const head = labels[c.shock] ?? "";
      if (!isNum(s.beta)) return `${head}: ${s.reason || "not measured"}`;
      return `${head}: β ${s.beta.toFixed(2)}${isNum(s.tStat) ? `, t ${s.tStat.toFixed(1)}` : ""}, n ${s.n}, ${s.basis}${c.path ? ` (${c.path})` : ""}`;
    })
    .join("\n");
}

function FactorStrip({ v }: { v: ScenarioView }) {
  return (
    <div className="grid grid-cols-2 gap-1.5 border-b border-border p-2 @3xl:grid-cols-5">
      {v.factors.map((f) => (
        <div key={f.id} className="min-w-0 border border-border/60 bg-background/60 px-2 py-1" title={f.reason || `${f.source}${f.from ? ` · ${f.from} to ${f.to}` : ""}`}>
          <div className="flex items-center justify-between gap-1">
            <span className="truncate font-mono text-[9px] uppercase tracking-wider text-muted-foreground">{f.label}</span>
            <span className={cn("font-mono text-[8.5px] font-semibold uppercase", f.measured ? "text-emerald-600 dark:text-emerald-400" : "text-amber-600 dark:text-amber-400")}>
              {f.measured ? "measured" : "not measured"}
            </span>
          </div>
          <div className="truncate font-mono text-[9.5px] text-muted-foreground">
            {f.obs} {f.id === "opr" ? "changes" : "weeks"}
            {isNum(f.maxMove) ? ` · max ${f.maxMove}${f.unit === "bp" ? " bp" : "%"}` : ""}
          </div>
          <div className="truncate font-mono text-[9px] text-muted-foreground">
            {f.sourceUrl ? (
              <a href={f.sourceUrl} target="_blank" rel="noreferrer" className="hover:text-foreground">
                {f.source}
              </a>
            ) : (
              f.source
            )}
          </div>
        </div>
      ))}
    </div>
  );
}

/**
 * MA16: scenario engine. Shocks (policy rate, USD/LKR, Brent, ASPI drawdown,
 * sector index) are mapped to sector and stock moves with sensitivities
 * measured from stored weekly returns, a sector-level fallback, and the
 * impact on a saved portfolio.
 */
export function ScenarioLab({ onInspectStock, className, initialPreset = "market-drawdown" }: { onInspectStock?: (symbol: string) => void; className?: string; initialPreset?: string }) {
  const [presetId, setPresetId] = useState(initialPreset);
  const [draft, setDraft] = useState<Shock[] | null>(null);
  const [applied, setApplied] = useState<Shock[] | null>(null);
  const [portfolio, setPortfolio] = useState<number | undefined>(undefined);
  const [stockFilter, setStockFilter] = useState<"measured" | "all">("measured");

  const portfolios = useQuery({ queryKey: ["portfolios"], queryFn: portfolioApi.list, staleTime: 60_000 });
  const q = useQuery({
    queryKey: ["scenario", applied ? applied : presetId, portfolio],
    queryFn: () => studiesApi.scenario({ preset: presetId, shocks: applied ?? undefined, portfolio }),
    staleTime: 10 * 60_000,
    placeholderData: keepPreviousData,
    retry: false,
  });
  const v = q.data;
  const shocks = draft ?? v?.shocks ?? [];
  const sectorOptions = v?.sectorOptions ?? [];

  const editShock = (i: number, patch: Partial<Shock>) => setDraft(shocks.map((s, j) => (j === i ? { ...s, ...patch } : s)));
  const addShock = () => setDraft([...shocks, { factor: "usdlkr", size: 5 }]);
  const removeShock = (i: number) => setDraft(shocks.filter((_, j) => j !== i));
  const run = () => {
    if (shocks.length === 0) return;
    setApplied(shocks);
    setDraft(null);
  };
  const choosePreset = (id: string) => {
    setPresetId(id);
    setApplied(null);
    setDraft(null);
  };

  const sectorMax = useMemo(() => Math.max(1, ...(v?.sectors ?? []).map((s) => (isNum(s.impact) ? Math.abs(s.impact) : 0))), [v]);
  const sectors = useMemo(() => [...(v?.sectors ?? [])].sort((a, b) => (b.impact ?? -Infinity) - (a.impact ?? -Infinity)), [v]);
  const stocks = useMemo(() => {
    const list = (v?.stocks ?? []).filter((s) => (stockFilter === "all" ? true : isNum(s.impact) && !s.sectorLevel));
    return list.slice(0, 120);
  }, [v, stockFilter]);
  const personal = portfolios.data?.personal && (portfolios.data?.portfolios.length ?? 0) > 0;

  return (
    <Card className={cn("@container", className)}>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">MA16</Badge>
          <CardTitle>Scenario Engine</CardTitle>
          <span className="font-mono text-[10px] text-muted-foreground">measured sensitivities · not a forecast</span>
        </div>
        <div className="flex flex-wrap items-center gap-1 font-mono text-[10px]">
          {(v?.presets ?? []).map((p) => (
            <button
              key={p.id}
              type="button"
              title={p.summary}
              onClick={() => choosePreset(p.id)}
              className={cn(
                "cursor-pointer border px-1.5 py-0.5 tracking-wide",
                !applied && presetId === p.id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400" : "border-border text-muted-foreground hover:text-foreground",
              )}
            >
              {p.title}
            </button>
          ))}
        </div>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} rows={8}>
        {v && (
          <div className={cn(q.isFetching && "opacity-60")}>
            <FactorStrip v={v} />
            {/* Builder */}
            <div className="flex flex-wrap items-end gap-2 border-b border-border p-2">
              {shocks.map((s, i) => (
                <div key={i} className="flex items-center gap-1 border border-border/60 bg-background/60 px-1.5 py-1">
                  <select className={inputCls} value={s.factor} onChange={(e) => editShock(i, { factor: e.target.value as FactorId, sector: e.target.value === "sector" ? sectorOptions[0]?.code : undefined })}>
                    {(Object.keys(FACTOR_LABEL) as FactorId[]).map((f) => (
                      <option key={f} value={f}>
                        {FACTOR_LABEL[f]}
                      </option>
                    ))}
                  </select>
                  {s.factor === "sector" && (
                    <select className={cn(inputCls, "max-w-[160px]")} value={s.sector ?? ""} onChange={(e) => editShock(i, { sector: e.target.value })}>
                      {sectorOptions.map((o) => (
                        <option key={o.code} value={o.code}>
                          {o.name}
                        </option>
                      ))}
                    </select>
                  )}
                  <input
                    type="number"
                    className={cn(inputCls, "w-16 text-right")}
                    value={Number.isFinite(s.size) ? s.size : ""}
                    step={s.factor === "opr" ? 25 : 1}
                    onChange={(e) => editShock(i, { size: Number(e.target.value) })}
                  />
                  <span className="font-mono text-[10px] text-muted-foreground">{FACTOR_UNIT[s.factor]}</span>
                  <button type="button" onClick={() => removeShock(i)} className="text-muted-foreground hover:text-rose-500" title="Remove shock">
                    <X className="h-3 w-3" />
                  </button>
                </div>
              ))}
              {shocks.length < 8 && (
                <button type="button" onClick={addShock} className="inline-flex h-7 items-center gap-1 border border-dashed border-border px-2 font-mono text-[10px] text-muted-foreground hover:text-foreground">
                  <Plus className="h-3 w-3" /> Shock
                </button>
              )}
              <button
                type="button"
                onClick={run}
                disabled={shocks.length === 0}
                className="inline-flex h-7 items-center gap-1 border border-amber-500/60 bg-amber-500/15 px-2.5 font-mono text-[10.5px] font-semibold text-amber-600 hover:bg-amber-500/25 disabled:opacity-50 dark:text-amber-400"
              >
                <Play className="h-3 w-3" /> Run
              </button>
              <div className="ml-auto flex items-center gap-1 font-mono text-[10px]">
                <span className="uppercase text-muted-foreground">Portfolio</span>
                <select className={inputCls} value={portfolio ?? ""} onChange={(e) => setPortfolio(e.target.value ? Number(e.target.value) : undefined)} disabled={!personal}>
                  <option value="">{personal ? "None" : "No saved portfolio"}</option>
                  {(portfolios.data?.portfolios ?? []).map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </select>
              </div>
            </div>
            {draft && <div className="border-b border-border px-2 py-1 font-mono text-[10px] text-amber-600 dark:text-amber-400">Edited, press Run to apply.</div>}
            {(v.notes?.length ?? 0) > 0 && (
              <div className="space-y-0.5 border-b border-border bg-amber-500/5 px-2 py-1.5">
                {v.notes!.map((n) => (
                  <div key={n} className="flex items-start gap-1.5 text-[10.5px] text-amber-700 dark:text-amber-400">
                    <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
                    <span>{n}</span>
                  </div>
                ))}
              </div>
            )}

            {/* Headline */}
            <div className="grid grid-cols-2 gap-1.5 border-b border-border p-2 @3xl:grid-cols-4">
              <Stat label="Scenario" value={<span className="text-[11px]">{v.labels.join(" · ") || NA}</span>} sub={v.preset?.category ?? "custom"} />
              <Stat label="ASPI impact" value={signed(v.aspi.impact, 2, "%")} tone={toneOf(v.aspi.impact)} sub={v.aspi.lowConfidence ? "low confidence" : v.aspi.unmeasured > 0 ? "partly unmeasured" : "measured"} title={sensText(v.aspi, v.labels)} />
              <Stat
                label="Sectors measured"
                value={`${v.sectors.filter((s) => isNum(s.impact)).length}/${v.sectors.length}`}
                sub={`${v.sectors.filter((s) => s.lowConfidence).length} low confidence`}
              />
              <Stat
                label="Stocks measured"
                value={`${v.stocks.filter((s) => isNum(s.impact) && !s.sectorLevel).length}/${v.stocks.length}`}
                sub={`${v.stocks.filter((s) => s.sectorLevel).length} via sector fallback`}
              />
            </div>

            {v.portfolio && (
              <div className="border-b border-border">
                <div className="grid grid-cols-2 gap-1.5 p-2 @3xl:grid-cols-4">
                  <Stat label={`Portfolio · ${v.portfolioName ?? ""}`} value={lkr(v.portfolio.marketValue)} sub={`${v.portfolio.positions.length} positions`} />
                  <Stat label="Estimated impact" value={signed(v.portfolio.impactPct, 2, "%")} tone={toneOf(v.portfolio.impactPct)} sub={lkr(v.portfolio.impactLkr)} />
                  <Stat label="Value covered" value={num(v.portfolio.coveredPct, 1, "%")} sub="with an estimate" tone={v.portfolio.coveredPct < 80 ? "text-amber-600 dark:text-amber-400" : undefined} />
                  <Stat label="Via sector fallback" value={num(v.portfolio.sectorLevelPct, 1, "%")} sub="of value" />
                </div>
                <div className="max-h-[220px] overflow-auto">
                  <table className="w-full text-left font-mono text-[10.5px] tabular">
                    <thead className="sticky top-0 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
                      <tr>
                        <th className="px-2 py-1">Holding</th>
                        <th className="px-2 py-1 text-right">Weight</th>
                        <th className="px-2 py-1 text-right">Impact</th>
                        <th className="px-2 py-1 text-right">LKR</th>
                        <th className="px-2 py-1">Basis</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border/40">
                      {v.portfolio.positions.map((p) => (
                        <tr key={p.symbol} className="hover:bg-muted/30">
                          <td className="px-2 py-1 font-semibold">{p.symbol}</td>
                          <td className="px-2 py-1 text-right">{num(p.weight, 1, "%")}</td>
                          <td className={cn("px-2 py-1 text-right", toneOf(p.impact))}>{signed(p.impact, 2, "%")}</td>
                          <td className={cn("px-2 py-1 text-right", toneOf(p.impactLkr))}>{lkr(p.impactLkr, false)}</td>
                          <td className="px-2 py-1 text-[9.5px] text-muted-foreground">{p.reason || (p.sectorLevel ? "sector-level" : p.lowConfidence ? "low confidence" : "measured")}</td>
                        </tr>
                      ))}
                      {v.portfolio.positions.length === 0 && (
                        <tr>
                          <td colSpan={5} className="px-2 py-2 text-center text-muted-foreground">
                            This portfolio has no open holdings.
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            <div className="grid grid-cols-1 @4xl:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
              <div className="min-w-0 border-b border-border @4xl:border-b-0 @4xl:border-r">
                <div className="border-b border-border/60 px-2 py-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">Sector indices</div>
                <div className="max-h-[440px] overflow-auto">
                  {sectors.map((s) => (
                    <div key={s.code} className="grid grid-cols-[minmax(0,1fr)_90px_58px] items-center gap-2 border-b border-border/30 px-2 py-1 font-mono text-[10.5px]" title={sensText(s, v.labels)}>
                      <div className="min-w-0">
                        <div className="truncate font-semibold">
                          <span className="mr-1 text-muted-foreground">{s.code}</span>
                          {s.name}
                        </div>
                        <div className="text-[9px]">{confidence(s)}</div>
                      </div>
                      <ImpactBar v={s.impact} max={sectorMax} />
                      <div className={cn("text-right font-semibold tabular", toneOf(s.impact))}>{signed(s.impact, 2, "%")}</div>
                    </div>
                  ))}
                </div>
              </div>
              <div className="min-w-0">
                <div className="flex items-center justify-between border-b border-border/60 px-2 py-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
                  <span>Stocks by market cap</span>
                  <span className="flex gap-1">
                    {(["measured", "all"] as const).map((f) => (
                      <button
                        key={f}
                        type="button"
                        onClick={() => setStockFilter(f)}
                        className={cn("border px-1 py-px uppercase", stockFilter === f ? "border-primary/50 text-primary" : "border-border hover:text-foreground")}
                      >
                        {f === "measured" ? "Own β only" : "All"}
                      </button>
                    ))}
                  </span>
                </div>
                <div className="max-h-[440px] overflow-auto">
                  <table className="w-full text-left font-mono text-[10.5px] tabular">
                    <thead className="sticky top-0 border-b border-border bg-card text-[9px] uppercase text-muted-foreground">
                      <tr>
                        <th className="px-2 py-1">Stock</th>
                        <th className="px-2 py-1 text-right">Mkt cap</th>
                        <th className="px-2 py-1 text-right">Impact</th>
                        <th className="px-2 py-1">Confidence</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border/40">
                      {stocks.map((s) => (
                        <tr
                          key={s.code}
                          className={cn("hover:bg-muted/30", onInspectStock && "cursor-pointer")}
                          onClick={onInspectStock ? () => onInspectStock(s.code) : undefined}
                          title={sensText(s, v.labels)}
                        >
                          <td className="max-w-[220px] px-2 py-1">
                            <div className="font-semibold">{s.code}</div>
                            <div className="truncate text-[9.5px] text-muted-foreground">{s.name}</div>
                          </td>
                          <td className="px-2 py-1 text-right">{lkr(s.marketCap, false)}</td>
                          <td className={cn("px-2 py-1 text-right font-semibold", toneOf(s.impact))}>{signed(s.impact, 2, "%")}</td>
                          <td className="px-2 py-1 text-[9.5px]">{confidence(s)}</td>
                        </tr>
                      ))}
                      {stocks.length === 0 && (
                        <tr>
                          <td colSpan={4} className="px-2 py-3 text-center text-muted-foreground">
                            No stock has its own measured sensitivity to these shocks.
                          </td>
                        </tr>
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
            <Basis
              lines={[
                v.basis,
                v.factors[0]?.from ? `Price sample ${shortDate(v.factors[0].from)} to ${shortDate(v.factors[0].to)}. Hover a row for its betas, t-statistics and sample sizes.` : undefined,
              ]}
            />
          </div>
        )}
      </PanelState>
    </Card>
  );
}
