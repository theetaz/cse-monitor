import type { PresetInfo } from "@/lib/api/screener";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import { groupLabel } from "./columns";
import { presetLabel, presetDescription } from "@/lib/i18n/serverLabels";

const ORDER: PresetInfo["group"][] = ["market", "activity", "value", "events"];

interface PresetBarProps {
  presets: PresetInfo[] | undefined;
  active: string | undefined;
  loading: boolean;
  error: string | null;
  onSelect: (preset: PresetInfo) => void;
}

/** Server-defined preset screens grouped by theme; unavailable ones show why. */
export function PresetBar({ presets, active, loading, error, onSelect }: PresetBarProps) {
  const t = useT();
  if (loading) {
    return <div className="px-2.5 py-1 font-mono text-[10px] text-muted-foreground">{t("screener.presets.loading")}</div>;
  }
  if (error || !presets) {
    return (
      <div className="px-2.5 py-1 font-mono text-[10px] text-rose-500">{t("screener.presets.unavailable", { error: error ?? t("screener.presets.noResponse") })}</div>
    );
  }
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 px-2.5 py-1">
      {ORDER.map((g) => {
        const items = presets.filter((p) => p.group === g);
        if (items.length === 0) return null;
        return (
          <div key={g} className="flex flex-wrap items-center gap-1">
            <span className="font-mono text-[9px] uppercase tracking-wide text-muted-foreground/70">{groupLabel(g)}</span>
            {items.map((p) => {
              const isActive = (active ?? "all") === p.id;
              return (
                <button
                  key={p.id}
                  type="button"
                  disabled={!p.available}
                  onClick={() => onSelect(p)}
                  title={p.available ? `${presetDescription(p)}${p.source ? `\n${t("screener.presets.source", { source: p.source })}` : ""}` : t("screener.presets.unavailableItem", { reason: p.unavailable })}
                  className={cn(
                    "border px-1.5 py-0.5 font-mono text-[10px]",
                    isActive
                      ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                      : "border-border text-muted-foreground hover:text-foreground",
                    !p.available && "cursor-not-allowed line-through opacity-50"
                  )}
                >
                  {presetLabel(p)}
                  {p.count !== undefined && p.available && <span className="ml-1 opacity-60">{p.count}</span>}
                </button>
              );
            })}
          </div>
        );
      })}
    </div>
  );
}
