import { useState } from "react";
import { Check, Pencil, Plus, Star, Trash2, X } from "lucide-react";
import { useWatchlist } from "@/hooks/useWatchlist";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

/**
 * Switches between named watchlists and manages them (create, rename,
 * make default, delete). The active list drives the star toggles and the
 * Watchlist screener preset.
 */
export function WatchlistBar({ className }: { className?: string }) {
  const wl = useWatchlist();
  const [mode, setMode] = useState<"idle" | "new" | "rename" | "delete">("idle");
  const [name, setName] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const active = wl.active;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const n = name.trim();
    if (!n) return;
    setErr(null);
    try {
      if (mode === "new") await wl.createList(n);
      else if (mode === "rename" && active) await wl.renameList(active.id, n);
      setMode("idle");
      setName("");
    } catch (x) {
      setErr((x as Error).message);
    }
  };

  const remove = async () => {
    if (!active) return;
    setErr(null);
    try {
      await wl.deleteList(active.id);
      setMode("idle");
    } catch (x) {
      setErr((x as Error).message);
    }
  };

  if (wl.loading) {
    return <div className={cn("border border-border bg-card px-2.5 py-1.5 font-mono text-[10.5px] text-muted-foreground", className)}>{t("markets.wl.loading")}</div>;
  }
  if (!wl.persisted) {
    return (
      <div className={cn("border border-border bg-card px-2.5 py-1.5 font-mono text-[10.5px] text-muted-foreground", className)}>{t("markets.wl.defaultList")}</div>
    );
  }

  return (
    <div className={cn("flex flex-wrap items-center gap-1 border border-border bg-card px-2 py-1 font-mono text-[10.5px]", className)}>
      <span className="mr-1 uppercase tracking-wider text-muted-foreground">{t("markets.wl.lists")}</span>
      {wl.lists.map((l) => (
        <button
          key={l.id}
          type="button"
          onClick={() => wl.setActive(l.id)}
          className={cn(
            "inline-flex items-center gap-1 border px-2 py-0.5 transition-colors cursor-pointer",
            active?.id === l.id
              ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
              : "border-transparent text-muted-foreground hover:text-foreground"
          )}
        >
          {l.isDefault && <Star className="h-2.5 w-2.5 fill-current" />}
          {l.name}
          <span className="opacity-60">{l.symbols.length}</span>
        </button>
      ))}

      {mode === "new" || mode === "rename" ? (
        <form onSubmit={submit} className="ml-1 flex items-center gap-1">
          <input
            autoFocus
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={60}
            placeholder={mode === "new" ? t("markets.wl.listName") : t("portfolio.newName")}
            className="h-6 w-36 border border-input bg-background px-1.5 text-[11px] outline-none focus:border-primary"
          />
          <button type="submit" aria-label={t("common.save")} className="border border-border p-1 hover:text-foreground cursor-pointer">
            <Check className="h-3 w-3" />
          </button>
          <button type="button" aria-label={t("common.cancel")} onClick={() => setMode("idle")} className="border border-border p-1 hover:text-foreground cursor-pointer">
            <X className="h-3 w-3" />
          </button>
        </form>
      ) : mode === "delete" ? (
        <span className="ml-1 inline-flex items-center gap-1">
          <span className="text-rose-500">{t("markets.wl.deleteConfirm", { name: active?.name, count: active?.symbols.length })}</span>
          <button type="button" onClick={remove} className="border border-rose-500/50 px-1.5 py-0.5 text-rose-500 hover:bg-rose-500/10 cursor-pointer">{t("alerts.delete")}</button>
          <button type="button" onClick={() => setMode("idle")} className="border border-border px-1.5 py-0.5 cursor-pointer">{t("portfolio.keep")}</button>
        </span>
      ) : (
        <span className="ml-auto inline-flex items-center gap-1">
          <button type="button" onClick={() => { setName(""); setMode("new"); }} className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground cursor-pointer">
            <Plus className="h-3 w-3" />{" "}{t("workflows.new")}</button>
          {active && (
            <>
              <button type="button" onClick={() => { setName(active.name); setMode("rename"); }} className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground cursor-pointer">
                <Pencil className="h-3 w-3" />{" "}{t("portfolio.rename")}</button>
              {!active.isDefault && (
                <button type="button" onClick={() => wl.makeDefault(active.id)} className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground cursor-pointer">
                  <Star className="h-3 w-3" />{" "}{t("markets.wl.default")}</button>
              )}
              <button
                type="button"
                disabled={wl.lists.length <= 1}
                title={wl.lists.length <= 1 ? t("markets.wl.keepOne") : t("markets.wl.deleteList")}
                onClick={() => setMode("delete")}
                className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-rose-500 disabled:opacity-40 cursor-pointer"
              >
                <Trash2 className="h-3 w-3" />
              </button>
            </>
          )}
        </span>
      )}
      {err && <span className="w-full text-rose-500">{err}</span>}
    </div>
  );
}
