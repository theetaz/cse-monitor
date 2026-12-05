import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink, Lock, Pencil, Plus, Trash2, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { extrasApi, type BrokerCall, type BrokerCallInput, type BrokerRating } from "@/lib/api/extras";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const RATING_LABEL: Record<BrokerRating, string> = {
  get buy() { return t("common.buy"); },
  get accumulate() { return t("research.bc.rating.accumulate"); },
  get hold() { return t("research.bc.rating.hold"); },
  get reduce() { return t("research.bc.rating.reduce"); },
  get sell() { return t("common.sell"); },
  get not_rated() { return t("research.bc.rating.notRated"); },
};

const RATING_VARIANT: Record<BrokerRating, "positive" | "negative" | "default" | "outline"> = {
  buy: "positive",
  accumulate: "positive",
  hold: "default",
  reduce: "negative",
  sell: "negative",
  not_rated: "outline",
};

function today(): string {
  return new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Colombo" });
}

interface FormState {
  broker: string;
  rating: BrokerRating;
  targetPrice: string;
  priceAtCall: string;
  callDate: string;
  horizon: string;
  sourceUrl: string;
  note: string;
}

function emptyForm(lastPrice?: number): FormState {
  return {
    broker: "",
    rating: "buy",
    targetPrice: "",
    priceAtCall: lastPrice && lastPrice > 0 ? lastPrice.toFixed(2) : "",
    callDate: today(),
    horizon: "",
    sourceUrl: "",
    note: "",
  };
}

function fromCall(c: BrokerCall): FormState {
  return {
    broker: c.broker,
    rating: c.rating,
    targetPrice: c.targetPrice != null ? String(c.targetPrice) : "",
    priceAtCall: c.priceAtCall != null ? String(c.priceAtCall) : "",
    callDate: c.callDate,
    horizon: c.horizon,
    sourceUrl: c.sourceUrl,
    note: c.note,
  };
}

function toInput(symbol: string, f: FormState): BrokerCallInput {
  const num = (s: string) => (s.trim() === "" ? null : Number(s));
  return {
    symbol,
    broker: f.broker,
    rating: f.rating,
    targetPrice: num(f.targetPrice),
    priceAtCall: num(f.priceAtCall),
    callDate: f.callDate,
    horizon: f.horizon,
    sourceUrl: f.sourceUrl.trim(),
    note: f.note,
  };
}

const inputCls = "h-7 w-full border border-border bg-background px-1.5 font-mono text-[11px] focus:border-primary focus:outline-none";

function CallForm({
  symbol,
  initial,
  onDone,
  editId,
}: {
  symbol: string;
  initial: FormState;
  onDone: () => void;
  editId?: number;
}) {
  const qc = useQueryClient();
  const [f, setF] = useState<FormState>(initial);
  const set = (k: keyof FormState) => (e: { target: { value: string } }) => setF((s) => ({ ...s, [k]: e.target.value }));
  const save = useMutation({
    mutationFn: () => (editId ? extrasApi.updateBrokerCall(editId, toInput(symbol, f)) : extrasApi.createBrokerCall(toInput(symbol, f))),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["broker-calls"] });
      onDone();
    },
  });
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
      className="grid grid-cols-2 gap-1.5 border border-border bg-muted/20 p-2 sm:grid-cols-4"
    >
      <label className="col-span-2 flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.broker")}<input className={inputCls} value={f.broker} onChange={set("broker")} maxLength={80} required placeholder={t("research.bc.brokerPh")} />
      </label>
      <label className="flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.rating.label")}<select className={inputCls} value={f.rating} onChange={set("rating")}>
          {(Object.keys(RATING_LABEL) as BrokerRating[]).map((r) => (
            <option key={r} value={r}>
              {RATING_LABEL[r]}
            </option>
          ))}
        </select>
      </label>
      <label className="flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.callDate")}<input className={inputCls} type="date" value={f.callDate} max={today()} onChange={set("callDate")} required />
      </label>
      <label className="flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.targetLkr")}<input className={inputCls} type="number" step="0.01" min="0.01" value={f.targetPrice} onChange={set("targetPrice")} />
      </label>
      <label className="flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.priceAtCallLkr")}<input className={inputCls} type="number" step="0.01" min="0.01" value={f.priceAtCall} onChange={set("priceAtCall")} />
      </label>
      <label className="flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.horizon")}<input className={inputCls} value={f.horizon} onChange={set("horizon")} maxLength={40} placeholder={t("research.bc.horizonPh")} />
      </label>
      <label className="flex flex-col gap-0.5 text-[10px] text-muted-foreground">{t("research.bc.sourceLink")}<input className={inputCls} type="url" value={f.sourceUrl} onChange={set("sourceUrl")} maxLength={500} placeholder="https://" />
      </label>
      <label className="col-span-2 flex flex-col gap-0.5 text-[10px] text-muted-foreground sm:col-span-4">{t("portfolio.pp.note")}<textarea
          className="min-h-[44px] w-full resize-y border border-border bg-background px-1.5 py-1 text-[11px] focus:border-primary focus:outline-none"
          value={f.note}
          onChange={set("note")}
          maxLength={2000}
        />
      </label>
      <div className="col-span-2 flex items-center justify-between gap-2 sm:col-span-4">
        <span className="text-[10.5px] text-rose-500">{save.isError ? (save.error as Error).message : ""}</span>
        <div className="flex gap-1.5">
          <button type="button" onClick={onDone} className="border border-border px-2 py-0.5 font-mono text-[10px] text-muted-foreground hover:text-foreground">{t("common.cancel")}</button>
          <button
            type="submit"
            disabled={save.isPending}
            className="border border-amber-500/50 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-600 disabled:opacity-50 dark:text-amber-400"
          >
            {save.isPending ? t("common.saving") : editId ? t("workflows.saveChanges") : t("research.bc.add")}
          </button>
        </div>
      </div>
    </form>
  );
}

/**
 * The user's own record of brokers' research calls on a stock (X8). Sri
 * Lankan broker research is sent to clients and is not published in a
 * structured public form, so calls are entered by hand and stay private.
 */
export function BrokerCallsPanel({ symbol, lastPrice }: { symbol: string; lastPrice?: number }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["broker-calls", symbol], queryFn: () => extrasApi.brokerCalls(symbol), staleTime: 60_000 });
  const [mode, setMode] = useState<{ kind: "none" } | { kind: "add" } | { kind: "edit"; call: BrokerCall }>({ kind: "none" });
  const del = useMutation({
    mutationFn: (id: number) => extrasApi.deleteBrokerCall(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["broker-calls"] }),
  });
  const calls = q.data?.calls ?? [];

  return (
    <section className="border border-border">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-2.5 py-1.5">
        <div className="flex items-center gap-1.5">
          <Lock className="h-3.5 w-3.5 text-muted-foreground" />
          <h4 className="text-[12px] font-semibold">{t("research.bc.title")}</h4>
          <Badge variant="outline">private</Badge>
        </div>
        {mode.kind === "none" ? (
          <button
            type="button"
            onClick={() => setMode({ kind: "add" })}
            className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-600 dark:text-amber-400"
          >
            <Plus className="h-3 w-3" />{" "}{t("research.bc.record")}</button>
        ) : (
          <button type="button" onClick={() => setMode({ kind: "none" })} className="text-muted-foreground hover:text-foreground" aria-label={t("research.bc.closeForm")}>
            <X className="h-3.5 w-3.5" />
          </button>
        )}
      </div>
      <div className="space-y-2 p-2.5">
        {mode.kind === "add" && <CallForm symbol={symbol} initial={emptyForm(lastPrice)} onDone={() => setMode({ kind: "none" })} />}
        {mode.kind === "edit" && (
          <CallForm symbol={symbol} initial={fromCall(mode.call)} editId={mode.call.id} onDone={() => setMode({ kind: "none" })} />
        )}
        {q.isLoading ? (
          <div className="text-[11px] text-muted-foreground">{t("alerts.loading")}</div>
        ) : q.isError ? (
          <div className="text-[11px] text-rose-500">{t("research.bc.loadFailed", { message: (q.error as Error).message })}</div>
        ) : calls.length === 0 ? (
          <p className="text-[11px] text-muted-foreground">{t("research.bc.empty", { symbol: symbol })}</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[560px] border-collapse text-[11px]">
              <thead>
                <tr className="text-left font-mono text-[9.5px] uppercase text-muted-foreground">
                  <th className="py-1 font-medium">{t("calendar.date")}</th>
                  <th className="py-1 font-medium">{t("research.bc.broker")}</th>
                  <th className="py-1 font-medium">{t("research.bc.rating.label")}</th>
                  <th className="py-1 text-right font-medium">{t("research.bc.target")}</th>
                  <th className="py-1 text-right font-medium" title={t("research.bc.upsideTitle")}>{t("research.bc.upside")}</th>
                  <th className="py-1 text-right font-medium" title={t("research.bc.sinceTitle")}>{t("research.bc.since")}</th>
                  <th className="py-1" />
                </tr>
              </thead>
              <tbody>
                {calls.map((c) => (
                  <tr key={c.id} className="border-t border-border/60 align-top" title={c.note || undefined}>
                    <td className="py-1 pr-2 font-mono">{c.callDate}</td>
                    <td className="py-1 pr-2">
                      <div className="flex items-center gap-1">
                        <span className="truncate">{c.broker}</span>
                        {c.sourceUrl && (
                          <a href={c.sourceUrl} target="_blank" rel="noopener noreferrer nofollow" className="text-muted-foreground hover:text-foreground" aria-label={t("world.openSource")}>
                            <ExternalLink className="h-2.5 w-2.5" />
                          </a>
                        )}
                      </div>
                      {(c.horizon || c.note) && (
                        <div className="line-clamp-1 text-[10px] text-muted-foreground">{[c.horizon, c.note].filter(Boolean).join(" · ")}</div>
                      )}
                    </td>
                    <td className="py-1 pr-2">
                      <Badge variant={RATING_VARIANT[c.rating]}>{RATING_LABEL[c.rating]}</Badge>
                      {c.targetReached && <Badge variant="sky" className="ml-1">{t("research.bc.targetHit")}</Badge>}
                    </td>
                    <td className="py-1 pr-2 text-right font-mono tabular">{c.targetPrice != null ? fmtNum(c.targetPrice, 2) : "n/a"}</td>
                    <td className={cn("py-1 pr-2 text-right font-mono tabular", deltaTone(c.upsidePct))}>
                      {c.upsidePct != null ? `${fmtSign(c.upsidePct, 1)}%` : "n/a"}
                    </td>
                    <td className={cn("py-1 pr-2 text-right font-mono tabular", deltaTone(c.sinceCallPct))}>
                      {c.sinceCallPct != null ? `${fmtSign(c.sinceCallPct, 1)}%` : "n/a"}
                    </td>
                    <td className="py-1 text-right whitespace-nowrap">
                      <button type="button" onClick={() => setMode({ kind: "edit", call: c })} className="p-0.5 text-muted-foreground hover:text-foreground" aria-label={t("research.bc.edit")}>
                        <Pencil className="h-3 w-3" />
                      </button>
                      <button
                        type="button"
                        onClick={() => del.mutate(c.id)}
                        disabled={del.isPending}
                        className="p-0.5 text-muted-foreground hover:text-rose-500"
                        aria-label={t("research.bc.delete")}
                      >
                        <Trash2 className="h-3 w-3" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <p className="text-[10px] text-muted-foreground">
          {q.data?.note ?? t("research.bc.private")}
        </p>
      </div>
    </section>
  );
}
