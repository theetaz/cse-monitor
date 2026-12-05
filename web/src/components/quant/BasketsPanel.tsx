import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { chartsApi } from "@/lib/api/charts";
import { quantApi, type Basket, type BasketInput, type Rebalance, type Weighting } from "@/lib/api/quant";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { COMPARE_COLORS } from "@/components/charts/chartUtils";
import { EmptyState, ErrorLine, Kpi, selectClass, short } from "@/components/portfolio/common";
import { Assumptions, Field, Segmented, signed, tone } from "./shared";
import { t } from "@/lib/i18n";

const EMPTY: BasketInput = { name: "", weighting: "equal", rebalance: "quarterly", baseDate: "", symbols: [] };

const RANGES = ["6M", "1Y", "3Y", "5Y"] as const;

/** Custom index baskets: build, save, chart against ASPI and S&P SL20. */
export function BasketsPanel({ onInspectStock }: { onInspectStock: (s: string) => void }) {
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["baskets"], queryFn: quantApi.baskets, staleTime: 60_000 });
  const baskets = list.data?.baskets ?? [];
  const [selId, setSelId] = useState<number | null>(null);
  const [draft, setDraft] = useState<BasketInput>(EMPTY);
  const [symText, setSymText] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const sel = baskets.find((b) => b.id === selId) ?? baskets[0];

  useEffect(() => {
    if (!selId && baskets[0]) setSelId(baskets[0].id);
  }, [baskets, selId]);

  const startEdit = (b?: Basket) => {
    setEditingId(b?.id ?? null);
    const d = b ? { name: b.name, weighting: b.weighting, rebalance: b.rebalance, baseDate: b.baseDate ?? "", symbols: b.symbols } : EMPTY;
    setDraft(d);
    setSymText(d.symbols.map(short).join(", "));
  };

  const parsed = useMemo(
    () =>
      symText
        .split(/[\s,]+/)
        .map((x) => x.trim().toUpperCase())
        .filter(Boolean),
    [symText]
  );

  const save = useMutation({
    mutationFn: () => quantApi.saveBasket({ ...draft, baseDate: draft.baseDate || undefined, symbols: parsed }, editingId ?? undefined),
    onSuccess: (b) => {
      void qc.invalidateQueries({ queryKey: ["baskets"] });
      void qc.invalidateQueries({ queryKey: ["basket-series"] });
      setSelId(b.id);
      setEditingId(b.id);
    },
  });
  const del = useMutation({
    mutationFn: (id: number) => quantApi.deleteBasket(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["baskets"] });
      setSelId(null);
      startEdit();
    },
  });

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[340px_minmax(0,1fr)]">
      <div className="flex min-w-0 flex-col gap-2.5">
        <Card>
          <CardHeader>
            <CardTitle>{t("quant.bk.mine")}</CardTitle>
            <Button size="xs" onClick={() => startEdit()}>{t("workflows.new")}</Button>
          </CardHeader>
          <div className="max-h-[220px] overflow-y-auto">
            {list.isLoading && <Skeleton className="m-2.5 h-16" />}
            <ErrorLine error={list.error} />
            {list.data && baskets.length === 0 && (
              <EmptyState className="m-2.5 min-h-[70px]">{list.data.personal ? t("quant.bk.none") : t("quant.bk.perSession")}</EmptyState>
            )}
            {baskets.map((b) => (
              <button
                key={b.id}
                type="button"
                onClick={() => setSelId(b.id)}
                className={cn(
                  "flex w-full items-center justify-between gap-2 border-b border-border/50 px-2.5 py-1.5 text-left font-mono text-[11px] hover:bg-accent/40",
                  sel?.id === b.id && "bg-amber-500/10"
                )}
              >
                <span className="truncate font-semibold">{b.name}</span>
                <span className="shrink-0 text-[10px] text-muted-foreground">
                  {b.symbols.length} · {b.weighting} · {b.rebalance}
                </span>
              </button>
            ))}
          </div>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>{editingId ? t("quant.bk.edit") : t("quant.bk.new")}</CardTitle>
            {editingId && (
              <Button size="xs" variant="ghost" className="text-rose-500" onClick={() => del.mutate(editingId)} disabled={del.isPending}>{t("alerts.delete")}</Button>
            )}
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <Field label={t("common.name")}>
              <Input className="h-7 text-xs" value={draft.name} maxLength={60} onChange={(e) => setDraft({ ...draft, name: e.target.value })} placeholder="Blue-chip banks" />
            </Field>
            <Field label={t("quant.bk.weighting")}>
              <Segmented<Weighting>
                value={draft.weighting}
                onChange={(w) => setDraft({ ...draft, weighting: w })}
                options={[
                  { id: "equal", label: t("quant.bk.equal") },
                  { id: "mcap", label: t("common.marketCap") },
                  { id: "float", label: t("ownership.freeFloat"), title: t("quant.bk.floatTitle") },
                ]}
              />
            </Field>
            <div className="grid grid-cols-2 gap-2">
              <Field label={t("quant.bk.rebalance")}>
                <select className={selectClass} value={draft.rebalance} onChange={(e) => setDraft({ ...draft, rebalance: e.target.value as Rebalance })}>
                  <option value="quarterly">{t("quant.bk.quarterly")}</option>
                  <option value="monthly">{t("quant.bk.monthly")}</option>
                  <option value="none">{t("quant.bk.never")}</option>
                </select>
              </Field>
              <Field label={t("quant.bk.baseDate")}>
                <Input type="date" className="h-7 text-xs" value={draft.baseDate ?? ""} onChange={(e) => setDraft({ ...draft, baseDate: e.target.value })} />
              </Field>
            </div>
            <Field label={t("quant.bk.symbols", { parsedCount: parsed.length })}>
              <textarea
                className="h-20 w-full resize-none rounded-[2px] border border-input bg-background px-2 py-1 font-mono text-[11px] uppercase outline-none focus:border-primary"
                value={symText}
                onChange={(e) => setSymText(e.target.value)}
                placeholder="COMB, HNB, SAMP, NDB"
              />
            </Field>
            <Button variant="default" size="sm" className="w-full" onClick={() => save.mutate()} disabled={save.isPending || !draft.name.trim() || parsed.length === 0}>
              {save.isPending ? t("common.saving") : editingId ? t("workflows.saveChanges") : t("quant.bk.save")}
            </Button>
            <ErrorLine error={save.error ?? del.error} />
            <p className="font-mono text-[10px] leading-relaxed text-muted-foreground">{t("quant.bk.note")}</p>
          </div>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-2.5">
        {sel ? (
          <BasketView basket={sel} onEdit={() => startEdit(sel)} onInspectStock={onInspectStock} />
        ) : (
          <Card className="flex-1">
            <EmptyState className="m-2.5 min-h-[420px] flex-1">{t("quant.bk.empty")}</EmptyState>
          </Card>
        )}
      </div>
    </div>
  );
}

function BasketView({ basket, onEdit, onInspectStock }: { basket: Basket; onEdit: () => void; onInspectStock: (s: string) => void }) {
  const [range, setRange] = useState<(typeof RANGES)[number]>("1Y");
  const series = useQuery({ queryKey: ["basket-series", basket.id, basket.updatedAt], queryFn: () => quantApi.basketSeries(basket.id), staleTime: 5 * 60_000 });
  const cmp = useQuery({
    queryKey: ["basket-compare", basket.id, basket.updatedAt, range],
    queryFn: () => chartsApi.compare([`@B${basket.id}`, "^ASPI", "^SL20"], range, "D"),
    staleTime: 5 * 60_000,
  });
  const res = series.data?.series;
  const rows = useMemo(() => {
    const byDate = new Map<string, Record<string, number | string>>();
    for (const s of cmp.data?.series ?? []) {
      for (const p of s.points) {
        if (p.v === null || p.v === undefined) continue;
        const row = byDate.get(p.t) ?? { date: p.t };
        row[s.key] = p.v;
        byDate.set(p.t, row);
      }
    }
    return [...byDate.values()].sort((a, b) => String(a.date).localeCompare(String(b.date)));
  }, [cmp.data]);

  return (
    <>
      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4">
        <Kpi label={basket.name} value={res ? fmtNum(res.last, 2) : "n/a"} sub={res ? t("quant.bk.since", { baseDate: res.baseDate }) : series.isLoading ? t("alerts.loading") : undefined} />
        <Kpi label={t("quant.bk.changeSince")} value={res ? signed(res.changePct) : "n/a"} tone={tone(res?.changePct)} />
        {(cmp.data?.series ?? [])
          .filter((s) => s.kind === "index")
          .map((s) => (
            <Kpi key={s.key} label={`${s.label} (${range})`} value={signed(s.changePct)} tone={tone(s.changePct)} sub={t("quant.bk.from", { s: s.baseDate ?? "n/a" })} />
          ))}
      </div>
      <Card>
        <CardHeader>
          <CardTitle>{t("quant.bk.vs")}</CardTitle>
          <div className="flex items-center gap-2">
            <Segmented value={range} onChange={setRange} options={RANGES.map((r) => ({ id: r, label: r }))} />
            <Button size="xs" onClick={onEdit}>{t("common.edit")}</Button>
          </div>
        </CardHeader>
        <div className="relative h-[280px]">
          {cmp.isLoading ? (
            <Skeleton className="absolute inset-2" />
          ) : cmp.isError ? (
            <EmptyState className="absolute inset-2 text-rose-500">{(cmp.error as Error).message}</EmptyState>
          ) : rows.length < 2 ? (
            <EmptyState className="absolute inset-2">{cmp.data?.note || t("quant.bk.notEnough")}</EmptyState>
          ) : (
            <div className="absolute inset-2">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={rows} margin={{ top: 4, right: 8, left: 0, bottom: 0 }}>
                  <CartesianGrid stroke="currentColor" strokeOpacity={0.08} vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 10 }} minTickGap={40} />
                  <YAxis tick={{ fontSize: 10 }} width={44} domain={["auto", "auto"]} />
                  <Tooltip contentStyle={{ fontSize: 11 }} formatter={(v) => fmtNum(Number(v), 2)} />
                  <Legend wrapperStyle={{ fontSize: 10 }} />
                  {(cmp.data?.series ?? []).map((s, i) => (
                    <Line
                      key={s.key}
                      dataKey={s.key}
                      name={s.label}
                      stroke={COMPARE_COLORS[i % COMPARE_COLORS.length]}
                      dot={false}
                      strokeWidth={s.kind === "basket" ? 1.8 : 1.2}
                      isAnimationActive={false}
                      connectNulls
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </div>
        {cmp.data?.note && <div className="border-t border-border px-2.5 py-1 font-mono text-[10px] text-muted-foreground">{cmp.data.note}</div>}
      </Card>
      <Card className="flex-1">
        <CardHeader>
          <CardTitle>{t("quant.bk.constituents")}</CardTitle>
          {res && (
            <span className="font-mono text-[10px] text-muted-foreground">{t("quant.bk.meta", { weighting: basket.weighting === "equal" ? t("quant.bk.equal") : basket.weighting === "mcap" ? t("common.marketCap") : t("ownership.freeFloat"), count: res.rebalances })}</span>
          )}
        </CardHeader>
        {series.isLoading ? (
          <Skeleton className="m-2.5 h-32" />
        ) : series.isError ? (
          <EmptyState className="m-2.5 text-rose-500">{(series.error as Error).message}</EmptyState>
        ) : res ? (
          <>
            <div className="overflow-x-auto">
              <table className="w-full font-mono text-[11px] tabular">
                <thead>
                  <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                    <th className="px-2.5 py-1 text-left font-normal">{t("workflows.stock")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("quant.bk.weightNow")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("quant.mc.return")}</th>
                    <th className="px-2 py-1 text-right font-normal">{t("ownership.freeFloat")}</th>
                    <th className="px-2.5 py-1 text-left font-normal">{t("quant.bk.includedFrom")}</th>
                  </tr>
                </thead>
                <tbody>
                  {res.constituents.map((c) => (
                    <tr key={c.symbol} className="border-b border-border/50">
                      <td className="px-2.5 py-1">
                        <button type="button" className="cursor-pointer hover:text-primary" onClick={() => onInspectStock(c.symbol)}>
                          {short(c.symbol)}
                        </button>
                      </td>
                      <td className="px-2 py-1 text-right">{fmtNum(c.weightPct, 1)}%</td>
                      <td className={cn("px-2 py-1 text-right", tone(c.returnPct))}>{signed(c.returnPct, 1)}</td>
                      <td className="px-2 py-1 text-right" title={c.basis}>
                        {c.floatPct === undefined ? "n/a" : `${fmtNum(c.floatPct, 0)}%`}
                      </td>
                      <td className="px-2.5 py-1 text-muted-foreground">{c.includedFrom ?? "n/a"}</td>
                    </tr>
                  ))}
                  {res.excluded.map((e) => (
                    <tr key={e.symbol} className="border-b border-border/50 text-rose-500">
                      <td className="px-2.5 py-1">{short(e.symbol)}</td>
                      <td colSpan={4} className="px-2 py-1">
                        excluded: {e.reason}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Assumptions title={t("common.notes")} items={res.notes} />
          </>
        ) : null}
      </Card>
    </>
  );
}
