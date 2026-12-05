import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, Pencil, Percent, Plus, Star, Trash2, X } from "lucide-react";
import { portfolioApi, type PortfolioListResponse } from "@/lib/api/portfolio";
import { cn } from "@/lib/utils";
import { invalidateBooks, lkr } from "./common";
import { t } from "@/lib/i18n";

type Mode = "idle" | "new" | "rename" | "delete" | "wht";

/** Chooses the active portfolio and manages portfolios and the WHT setting. */
export function PortfolioSwitcher({
  data,
  activeId,
  onSelect,
}: {
  data: PortfolioListResponse;
  activeId: number;
  onSelect: (id: number) => void;
}) {
  const qc = useQueryClient();
  const [mode, setMode] = useState<Mode>("idle");
  const [text, setText] = useState("");
  const active = data.portfolios.find((p) => p.id === activeId);

  const done = () => {
    setMode("idle");
    setText("");
    invalidateBooks(qc);
  };
  const create = useMutation({ mutationFn: portfolioApi.create, onSuccess: (p) => { onSelect(p.id); done(); } });
  const update = useMutation({
    mutationFn: (b: { name?: string; makeDefault?: boolean; whtPct?: number | null }) => portfolioApi.update(activeId, b),
    onSuccess: done,
  });
  const remove = useMutation({
    mutationFn: () => portfolioApi.remove(activeId),
    onSuccess: () => {
      const next = data.portfolios.find((p) => p.id !== activeId);
      if (next) onSelect(next.id);
      done();
    },
  });
  const err = create.error || update.error || remove.error;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const v = text.trim();
    if (mode === "new" && v) create.mutate(v);
    if (mode === "rename" && v) update.mutate({ name: v });
    if (mode === "wht") {
      if (v === "") update.mutate({ whtPct: null });
      else if (!Number.isNaN(Number(v)) && Number(v) >= 0 && Number(v) <= 100) update.mutate({ whtPct: Number(v) });
    }
  };

  const btn = "inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground cursor-pointer";

  return (
    <div className="flex flex-col gap-1 border border-border bg-card px-2 py-1.5 font-mono text-[10.5px]">
      <div className="flex flex-wrap items-center gap-1">
        <span className="mr-1 uppercase tracking-wider text-muted-foreground">{t("portfolio.portfolios")}</span>
        {data.portfolios.map((p) => (
          <button
            key={p.id}
            type="button"
            onClick={() => onSelect(p.id)}
            className={cn(
              "inline-flex items-center gap-1.5 border px-2 py-0.5 transition-colors cursor-pointer",
              p.id === activeId
                ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                : "border-transparent text-muted-foreground hover:text-foreground"
            )}
          >
            {p.isDefault && <Star className="h-2.5 w-2.5 fill-current" />}
            {p.name}
            <span className="tabular opacity-70">{lkr(p.totals.marketValue)}</span>
          </button>
        ))}

        {mode === "idle" ? (
          <span className="ml-auto inline-flex flex-wrap items-center gap-1">
            <button type="button" className={btn} onClick={() => { setText(""); setMode("new"); }}>
              <Plus className="h-3 w-3" />{" "}{t("workflows.new")}</button>
            {active && (
              <>
                <button type="button" className={btn} onClick={() => { setText(active.name); setMode("rename"); }}>
                  <Pencil className="h-3 w-3" />{" "}{t("portfolio.rename")}</button>
                {!active.isDefault && (
                  <button type="button" className={btn} onClick={() => update.mutate({ makeDefault: true })}>
                    <Star className="h-3 w-3" />{" "}{t("portfolio.makeDefault")}</button>
                )}
                <button
                  type="button"
                  className={btn}
                  title={data.whtSource}
                  onClick={() => { setText(active.whtPct === null ? "" : String(active.whtPct)); setMode("wht"); }}
                >
                  <Percent className="h-3 w-3" />{" "}{t("portfolio.whtBtn", { pct: active.effectiveWhtPct, def: active.whtPct === null ? t("portfolio.whtDefault") : "" })}</button>
                <button type="button" className={cn(btn, "hover:text-rose-500")} onClick={() => setMode("delete")} aria-label={t("portfolio.deletePortfolio")}>
                  <Trash2 className="h-3 w-3" />
                </button>
              </>
            )}
          </span>
        ) : mode === "delete" ? (
          <span className="ml-auto inline-flex flex-wrap items-center gap-1">
            <span className="text-rose-500">{t("portfolio.deleteConfirm", { name: active?.name })}</span>
            <button type="button" onClick={() => remove.mutate()} className="border border-rose-500/50 px-1.5 py-0.5 text-rose-500 hover:bg-rose-500/10 cursor-pointer">{t("alerts.delete")}</button>
            <button type="button" className={btn} onClick={() => setMode("idle")}>{t("portfolio.keep")}</button>
          </span>
        ) : (
          <form onSubmit={submit} className="ml-auto flex flex-wrap items-center gap-1">
            <input
              autoFocus
              value={text}
              onChange={(e) => setText(e.target.value)}
              maxLength={mode === "wht" ? 6 : 60}
              inputMode={mode === "wht" ? "decimal" : undefined}
              placeholder={mode === "new" ? t("portfolio.namePh") : mode === "wht" ? t("portfolio.whtPh", { defaultWhtPct: data.defaultWhtPct }) : t("portfolio.newName")}
              className="h-6 w-40 border border-input bg-background px-1.5 text-[11px] outline-none focus:border-primary"
            />
            <button type="submit" aria-label={t("common.save")} className="border border-border p-1 hover:text-foreground cursor-pointer">
              <Check className="h-3 w-3" />
            </button>
            <button type="button" aria-label={t("common.cancel")} onClick={() => setMode("idle")} className="border border-border p-1 hover:text-foreground cursor-pointer">
              <X className="h-3 w-3" />
            </button>
          </form>
        )}
      </div>
      {mode === "wht" && (
        <p className="text-muted-foreground">{t("portfolio.whtNote", { defaultWhtPct: data.defaultWhtPct, whtSource: data.whtSource })}</p>
      )}
      {err && <p className="text-rose-500">{(err as Error).message}</p>}
    </div>
  );
}
