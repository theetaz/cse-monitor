import { useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { quantApi, type Shock, type StressReport, type StressResult } from "@/lib/api/quant";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { EmptyState, ErrorLine, Kpi, lkr, short } from "@/components/portfolio/common";
import { Assumptions, Field, NumberInput, signed, tone } from "./shared";
import { t, useLang } from "@/lib/i18n";

/** Parses "Banks: -15" / "JKH -30" lines into a map; returns an error for bad lines. */
function parseShocks(text: string, upper: boolean): { map: Record<string, number>; error?: string } {
  const map: Record<string, number> = {};
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (!line) continue;
    const m = line.match(/^(.+?)[\s:=]+(-?\d+(?:\.\d+)?)\s*%?$/);
    if (!m) return { map, error: t("quant.st.parseError", { line: line }) };
    const key = m[1].trim();
    map[upper ? key.toUpperCase() : key] = Number(m[2]);
  }
  return { map };
}

/** Historical and hypothetical stress tests of the active portfolio. */
export function StressPanel({ portfolioId }: { portfolioId: number }) {
  const scenarios = useQuery({ queryKey: ["quant-scenarios"], queryFn: quantApi.scenarios, staleTime: 10 * 60_000 });
  const [windows, setWindows] = useState<number | "">(3);
  const [picked, setPicked] = useState<string[] | null>(null);
  const [market, setMarket] = useState<number | "">("");
  const [sectorText, setSectorText] = useState("");
  const [stockText, setStockText] = useState("");
  const [name, setName] = useState("");
  const sector = parseShocks(sectorText, false);
  const stock = parseShocks(stockText, true);
  const hasCustom = market !== "" || Object.keys(sector.map).length > 0 || Object.keys(stock.map).length > 0;

  const run = useMutation({
    mutationFn: () => {
      const custom: Shock | undefined = hasCustom
        ? {
            marketPct: market === "" ? 0 : market,
            sectorPct: Object.keys(sector.map).length ? sector.map : undefined,
            stockPct: Object.keys(stock.map).length
              ? Object.fromEntries(Object.entries(stock.map).map(([k, v]) => [k.includes(".") ? k : `${k}.N0000`, v]))
              : undefined,
          }
        : undefined;
      return quantApi.stress(portfolioId, {
        windows: windows === "" ? undefined : windows,
        scenarioIds: picked ?? undefined,
        custom,
        customName: name || undefined,
      });
    },
  });
  const all = scenarios.data?.scenarios ?? [];
  const chosen = picked ?? all.map((s) => s.id);
  const parseError = sector.error ?? stock.error;

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[340px_minmax(0,1fr)]">
      <div className="flex min-w-0 flex-col gap-2.5">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.st.historical")}</CardTitle>
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <Field label={t("quant.st.worstToReplay")}>
              <NumberInput value={windows} onChange={setWindows} min={1} max={10} />
            </Field>
            <p className="font-mono text-[10px] text-muted-foreground">{t("quant.st.historicalNote")}</p>
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.st.scenarios")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{t("quant.st.hypothetical")}</span>
          </CardHeader>
          <div className="space-y-1 p-2.5">
            {scenarios.isLoading && <Skeleton className="h-16 w-full" />}
            <ErrorLine error={scenarios.error} />
            {all.map((s) => (
              <label key={s.id} className="flex items-start gap-2 font-mono text-[10.5px]" title={s.description}>
                <input
                  type="checkbox"
                  className="mt-0.5"
                  checked={chosen.includes(s.id)}
                  onChange={(e) => setPicked(e.target.checked ? [...chosen, s.id] : chosen.filter((x) => x !== s.id))}
                />
                <span>
                  {s.name}
                  <span className="block text-[10px] text-muted-foreground">{s.description}</span>
                </span>
              </label>
            ))}
          </div>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>{t("quant.st.own")}</CardTitle>
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <div className="grid grid-cols-2 gap-2">
              <Field label={t("common.name")}>
                <Input className="h-7 text-xs" value={name} onChange={(e) => setName(e.target.value)} placeholder={t("quant.st.customShock")} />
              </Field>
              <Field label={t("quant.st.market")}>
                <NumberInput value={market} onChange={setMarket} min={-99} max={200} placeholder="-10" />
              </Field>
            </div>
            <Field label={t("quant.st.sectorShocks")}>
              <textarea
                className="h-14 w-full resize-none rounded-[2px] border border-input bg-background px-2 py-1 font-mono text-[11px] outline-none focus:border-primary"
                value={sectorText}
                onChange={(e) => setSectorText(e.target.value)}
                placeholder={"Banks: -15\nCapital Goods: -8"}
              />
            </Field>
            <Field label={t("quant.st.stockShocks")}>
              <textarea
                className="h-14 w-full resize-none rounded-[2px] border border-input bg-background px-2 py-1 font-mono text-[11px] outline-none focus:border-primary"
                value={stockText}
                onChange={(e) => setStockText(e.target.value)}
                placeholder={"JKH: -30\nCOMB: -12"}
              />
            </Field>
            {parseError && <p className="font-mono text-[10.5px] text-rose-500">{parseError}</p>}
            <Button variant="default" size="sm" className="w-full" onClick={() => run.mutate()} disabled={run.isPending || !!parseError}>
              {run.isPending ? t("workflows.running") : t("quant.st.run")}
            </Button>
            <ErrorLine error={run.error} />
          </div>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-2.5">
        {run.isPending && <Skeleton className="h-[520px] w-full" />}
        {!run.isPending && !run.data && (
          <Card className="flex-1">
            <EmptyState className="m-2.5 min-h-[420px] flex-1">
              {run.isError ? t("quant.st.failed") : t("quant.st.empty")}
            </EmptyState>
          </Card>
        )}
        {!run.isPending && run.data && <StressView rep={run.data} />}
      </div>
    </div>
  );
}

function StressView({ rep }: { rep: StressReport }) {
  const lang = useLang();
  const rows = useMemo(
    () => [
      ...rep.worstWeeks.map((r) => ({ group: t("quant.st.worstWeek"), r })),
      ...rep.worstMonths.map((r) => ({ group: t("quant.st.worstMonth"), r })),
      ...rep.scenarios.map((r) => ({ group: t("quant.st.scenario"), r })),
      ...(rep.custom ? [{ group: t("screener.view.custom"), r: rep.custom }] : []),
    ],
    [rep, lang]
  );
  const [sel, setSel] = useState(0);
  const worst = rows.reduce<StressResult | null>((acc, x) => (acc === null || x.r.impactLkr < acc.impactLkr ? x.r : acc), null);
  const current = rows[sel]?.r ?? rows[0]?.r;
  return (
    <>
      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
        <Kpi label={t("quant.st.value")} value={lkr(rep.startValue)} sub={t("quant.st.asOf", { asOf: rep.asOf })} />
        <Kpi label={t("quant.st.worstShown")} value={worst ? lkr(worst.impactLkr) : "n/a"} sub={worst ? `${signed(worst.impactPct)} · ${worst.name}` : undefined} tone="text-rose-500" />
        <Kpi label={t("quant.st.history")} value={rep.historyFrom ? `${rep.historyFrom.slice(0, 7)} → ${rep.historyTo?.slice(0, 7)}` : "n/a"} sub={t("quant.st.historySub")} />
        <Kpi label={t("quant.st.betas")} value={`${rep.sensitivities.filter((s) => s.betaMarket !== null).length}/${rep.sensitivities.length}`} sub={t("quant.st.betasSub")} />
      </div>
      <div className="grid grid-cols-1 items-stretch gap-2.5 2xl:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.st.results")}</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{t("quant.st.resultsHint")}</span>
          </CardHeader>
          <div className="flex-1 overflow-x-auto">
            <table className="w-full font-mono text-[11px] tabular">
              <thead>
                <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                  <th className="px-2.5 py-1 text-left font-normal">{t("common.type")}</th>
                  <th className="px-2 py-1 text-left font-normal">{t("quant.st.window")}</th>
                  <th className="px-2 py-1 text-right font-normal">ASPI</th>
                  <th className="px-2 py-1 text-right font-normal">{t("quant.st.impact")}</th>
                  <th className="px-2.5 py-1 text-right font-normal">%</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((x, i) => (
                  <tr
                    key={`${x.group}-${x.r.id}-${i}`}
                    onClick={() => setSel(i)}
                    className={cn("cursor-pointer border-b border-border/50 hover:bg-accent/40", i === sel && "bg-amber-500/10")}
                  >
                    <td className="px-2.5 py-1 text-muted-foreground">{x.group}</td>
                    <td className="px-2 py-1">
                      {x.r.window ? `${x.r.window.from} → ${x.r.window.to}` : x.r.name}
                      {x.r.hypothetical && <span className="ml-1 text-[9.5px] text-muted-foreground">(hyp.)</span>}
                    </td>
                    <td className={cn("px-2 py-1 text-right", tone(x.r.window?.indexChangePct ?? x.r.shock?.marketPct))}>
                      {signed(x.r.window?.indexChangePct ?? x.r.shock?.marketPct ?? null, 1)}
                    </td>
                    <td className={cn("px-2 py-1 text-right", tone(x.r.impactLkr))}>{fmtNum(x.r.impactLkr, 0)}</td>
                    <td className={cn("px-2.5 py-1 text-right", tone(x.r.impactPct))}>{signed(x.r.impactPct)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{current ? current.name : t("quant.st.breakdown")}</CardTitle>
            {current && current.proxiedPct > 0 && (
              <span className="font-mono text-[10px] text-amber-600 dark:text-amber-400">{t("quant.st.proxied", { proxiedPct: fmtNum(current.proxiedPct, 0) })}</span>
            )}
          </CardHeader>
          {current ? (
            <div className="flex-1 overflow-x-auto">
              <table className="w-full font-mono text-[11px] tabular">
                <thead>
                  <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                    <th className="px-2.5 py-1 text-left font-normal">{t("quant.st.holding")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("quant.st.move")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("quant.st.impact")}</th>
                    <th className="px-2.5 py-1 text-left font-normal">{t("economics.cal.basis")}</th>
                  </tr>
                </thead>
                <tbody>
                  {current.holdings.map((h) => (
                    <tr key={h.symbol} className="border-b border-border/50">
                      <td className="px-2.5 py-1">{short(h.symbol)}</td>
                      <td className={cn("px-2 py-1 text-right", tone(h.movePct))}>{signed(h.movePct, 1)}</td>
                      <td className={cn("px-2 py-1 text-right", tone(h.impactLkr))}>{fmtNum(h.impactLkr, 0)}</td>
                      <td className="px-2.5 py-1 text-[10px] text-muted-foreground">{h.basis}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState className="m-2.5 flex-1">{t("common.noResults")}</EmptyState>
          )}
          {current?.description && <div className="px-2.5 py-1.5 font-mono text-[10px] text-muted-foreground">{current.description}</div>}
        </Card>
      </div>
      <Card className="flex-1">
        <CardHeader>
          <CardTitle>{t("quant.st.sens")}</CardTitle>
        </CardHeader>
        <div className="overflow-x-auto">
          <table className="w-full font-mono text-[11px] tabular">
            <thead>
              <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1 text-left font-normal">{t("quant.st.holding")}</th>
                <th className="px-2 py-1 text-right font-normal">β ASPI</th>
                <th className="px-2 py-1 text-right font-normal">{t("quant.st.obs")}</th>
                <th className="px-2 py-1 text-left font-normal">{t("quant.st.sectorIndex")}</th>
                <th className="px-2 py-1 text-right font-normal">{t("quant.st.betaSector")}</th>
                <th className="px-2.5 py-1 text-right font-normal">{t("quant.st.obs")}</th>
              </tr>
            </thead>
            <tbody>
              {rep.sensitivities.map((s) => (
                <tr key={s.symbol} className="border-b border-border/50">
                  <td className="px-2.5 py-1">{short(s.symbol)}</td>
                  <td className="px-2 py-1 text-right">{s.betaMarket === null ? "n/a" : fmtNum(s.betaMarket, 2)}</td>
                  <td className="px-2 py-1 text-right text-muted-foreground">{s.marketObs}</td>
                  <td className="px-2 py-1">{s.sectorIndex ?? "n/a"}</td>
                  <td className="px-2 py-1 text-right">{s.betaSector === null ? "n/a" : fmtNum(s.betaSector, 2)}</td>
                  <td className="px-2.5 py-1 text-right text-muted-foreground">{s.sectorObs}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Assumptions items={[...rep.assumptions, rep.disclaimer]} />
      </Card>
    </>
  );
}
