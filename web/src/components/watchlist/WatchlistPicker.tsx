import { useState } from "react";
import { Check, ListPlus, Plus } from "lucide-react";
import { useWatchlist } from "@/hooks/useWatchlist";
import { cn } from "@/lib/utils";
import { Popover } from "./Popover";
import { t } from "@/lib/i18n";

/**
 * Adds or removes one symbol across every named watchlist. Usable wherever a
 * symbol appears (stock header, compare view, portfolio rows).
 */
export function WatchlistPicker({
  symbol,
  className,
  compact = false,
  align = "right",
}: {
  symbol: string;
  className?: string;
  compact?: boolean;
  align?: "left" | "right";
}) {
  const wl = useWatchlist();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const inLists = wl.listsContaining(symbol);
  const count = inLists.length;

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    const n = name.trim();
    if (!n) return;
    try {
      await wl.createList(n, [symbol]);
      setName("");
    } catch {
      // shown below via mutationError
    }
  };

  return (
    <div className={cn("relative inline-flex", className)}>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setOpen((o) => !o);
        }}
        title={count > 0 ? t("markets.wl.inCount", { count: count }) : t("markets.wl.addTo")}
        aria-label={t("markets.wl.for", { symbol: symbol })}
        className={cn(
          "inline-flex items-center gap-1 border font-mono transition-colors cursor-pointer",
          compact ? "p-1 text-[10px]" : "px-1.5 py-1 text-[10px]",
          count > 0
            ? "border-amber-500/50 bg-amber-500/10 text-amber-600 dark:text-amber-400"
            : "border-border text-muted-foreground hover:text-foreground"
        )}
      >
        <ListPlus className="h-3.5 w-3.5" />
        {!compact && <span>{count > 0 ? count : t("markets.wl.lists")}</span>}
      </button>
      <Popover open={open} onClose={() => setOpen(false)} align={align} className="w-60">
        <div onClick={(e) => e.stopPropagation()}>
          <div className="border-b border-border bg-secondary/70 px-2.5 py-1.5 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">{t("markets.wl.header", { sym: symbol.replace(/\.N0000$/, "") })}</div>
          {wl.loading ? (
            <div className="p-2.5 font-mono text-[11px] text-muted-foreground">{t("alerts.loading")}</div>
          ) : wl.error ? (
            <div className="p-2.5 font-mono text-[11px] text-rose-500">{t("markets.wl.loadError")}</div>
          ) : !wl.persisted ? (
            <div className="p-2.5 font-mono text-[11px] text-muted-foreground">{t("markets.wl.needSession")}</div>
          ) : (
            <ul className="max-h-56 overflow-y-auto py-1">
              {wl.lists.map((l) => {
                const on = l.symbols.includes(symbol);
                return (
                  <li key={l.id}>
                    <button
                      type="button"
                      onClick={() => (on ? wl.removeFrom(l.id, symbol) : wl.addTo(l.id, symbol))}
                      className="flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-xs hover:bg-accent cursor-pointer"
                    >
                      <span
                        className={cn(
                          "flex h-3.5 w-3.5 shrink-0 items-center justify-center border",
                          on ? "border-amber-500 bg-amber-500 text-black" : "border-border"
                        )}
                      >
                        {on && <Check className="h-2.5 w-2.5" />}
                      </span>
                      <span className="min-w-0 flex-1 truncate">{l.name}</span>
                      <span className="font-mono text-[10px] text-muted-foreground">{l.symbols.length}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
          {wl.persisted && (
            <form onSubmit={create} className="flex items-center gap-1 border-t border-border p-1.5">
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={60}
                placeholder={t("markets.wl.newWithStock")}
                className="h-6 min-w-0 flex-1 border border-input bg-background px-1.5 text-[11px] outline-none focus:border-primary"
              />
              <button
                type="submit"
                disabled={!name.trim()}
                className="inline-flex h-6 items-center border border-border px-1.5 text-muted-foreground hover:text-foreground disabled:opacity-40 cursor-pointer"
                aria-label={t("markets.wl.createList")}
              >
                <Plus className="h-3 w-3" />
              </button>
            </form>
          )}
          {wl.mutationError && (
            <div className="border-t border-border px-2.5 py-1 font-mono text-[10px] text-rose-500">
              {wl.mutationError.message}
            </div>
          )}
        </div>
      </Popover>
    </div>
  );
}
