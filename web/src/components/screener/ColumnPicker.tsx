import { X } from "lucide-react";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import { COLUMNS, columnLabel, columnTitle, groupLabel, type ColumnGroup } from "./columns";

const GROUPS: { id: ColumnGroup }[] = [
  { id: "market" },
  { id: "technical" },
  { id: "fundamental" },
  { id: "dividend" },
  { id: "liquidity" },
  { id: "events" },
];

interface ColumnPickerProps {
  selected: string[];
  onChange: (ids: string[]) => void;
  onClose: () => void;
}

/** Choose the columns of the Custom view; order follows the click order. */
export function ColumnPicker({ selected, onChange, onClose }: ColumnPickerProps) {
  const t = useT();
  const toggle = (id: string) =>
    onChange(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);

  return (
    <div className="border-b border-sky-500/40 bg-sky-500/5 px-2.5 py-1.5 font-mono text-[10px]">
      <div className="mb-1 flex items-center gap-2">
        <span className="font-semibold text-sky-600 dark:text-sky-400">{t("screener.picker.title")}</span>
        <span className="text-muted-foreground">{t("screener.picker.selected", { count: selected.length })}</span>
        <button type="button" onClick={() => onChange([])} className="text-muted-foreground underline hover:text-foreground">
          {t("screener.picker.reset")}
        </button>
        <button type="button" onClick={onClose} className="ml-auto text-muted-foreground hover:text-foreground" aria-label={t("screener.picker.close")}>
          <X className="h-3 w-3" />
        </button>
      </div>
      <div className="grid gap-x-3 gap-y-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
        {GROUPS.map((g) => (
          <div key={g.id} className="min-w-0">
            <div className="text-[9px] uppercase tracking-wide text-muted-foreground/70">{groupLabel(g.id)}</div>
            <div className="flex flex-wrap gap-0.5">
              {COLUMNS.filter((c) => c.group === g.id).map((c) => (
                <button
                  key={c.id}
                  type="button"
                  title={columnTitle(c)}
                  onClick={() => toggle(c.id)}
                  className={cn(
                    "border px-1 py-0.5",
                    selected.includes(c.id)
                      ? "border-sky-500/50 bg-sky-500/10 text-sky-700 dark:text-sky-400"
                      : "border-border text-muted-foreground hover:text-foreground"
                  )}
                >
                  {columnLabel(c)}
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
