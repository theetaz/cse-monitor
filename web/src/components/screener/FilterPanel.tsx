import { Plus, X } from "lucide-react";
import type { MetricsCatalog, RangeFilter, ScreenerSpec } from "@/lib/api/screener";
import { cn } from "@/lib/utils";
import { currentLang, tDynamic, useT } from "@/lib/i18n";
import { groupLabel, metricLabel } from "./columns";
import { signalCatalogLabel, signalCatalogRule } from "@/lib/i18n/serverLabels";

interface FilterPanelProps {
  spec: ScreenerSpec;
  catalog: MetricsCatalog | undefined;
  sectors: string[];
  onChange: (patch: Partial<ScreenerSpec>) => void;
}

const VERDICT_FILTERS = [
  { id: "pe:cheap", label: "P/E cheap" },
  { id: "pb:cheap", label: "P/B cheap" },
  { id: "dy:cheap", label: "DY rich" },
  { id: "pe:high", label: "P/E high" },
  { id: "pb:high", label: "P/B high" },
];

function NumberBox({ value, onChange, placeholder }: { value?: number; onChange: (v?: number) => void; placeholder: string }) {
  return (
    <input
      type="number"
      step="any"
      value={value ?? ""}
      placeholder={placeholder}
      onChange={(e) => onChange(e.target.value === "" ? undefined : Number(e.target.value))}
      className="w-16 border border-border bg-background px-1 py-0.5 font-mono text-[10.5px] text-foreground outline-none focus:border-amber-500"
    />
  );
}

function toggle(list: string[] | undefined, id: string): string[] | undefined {
  const cur = list ?? [];
  const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
  return next.length > 0 ? next : undefined;
}

/**
 * Server-side filters: official sectors, range filters on any metric, signal
 * and verdict flags. Range filters never drop n/a stocks silently: the
 * workspace shows how many were excluded and "include n/a" keeps them.
 */
export function FilterPanel({ spec, catalog, sectors, onChange }: FilterPanelProps) {
  const t = useT();
  const ranges = spec.ranges ?? [];
  const metrics = catalog?.metrics ?? [];
  const used = new Set(ranges.map((r) => r.metric));

  const setRange = (i: number, patch: Partial<RangeFilter>) => {
    const next = ranges.map((r, j) => (j === i ? { ...r, ...patch } : r));
    onChange({ ranges: next });
  };

  return (
    <div className="space-y-1.5 border-b border-border bg-muted/20 px-2.5 py-1.5 font-mono text-[10px]">
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="text-[9px] uppercase tracking-wide text-muted-foreground/70">{t("screener.filter.sectors")}</span>
        {(spec.sectors ?? []).map((s) => (
          <span key={s} className="inline-flex items-center gap-0.5 border border-amber-500/40 bg-amber-500/10 px-1 py-0.5">
            {s}
            <button type="button" onClick={() => onChange({ sectors: toggle(spec.sectors, s) })} aria-label={t("screener.filter.remove", { name: s })}>
              <X className="h-2.5 w-2.5" />
            </button>
          </span>
        ))}
        <select
          value=""
          onChange={(e) => e.target.value && onChange({ sectors: toggle(spec.sectors, e.target.value) })}
          className="max-w-[190px] border border-border bg-background px-1 py-0.5 text-[10.5px] text-foreground outline-none"
        >
          <option value="">{t("screener.filter.addSector")}</option>
          {sectors
            .filter((s) => !(spec.sectors ?? []).includes(s))
            .map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
        </select>

        <span className="ml-2 text-[9px] uppercase tracking-wide text-muted-foreground/70">{t("screener.filter.flags")}</span>
        <label className="inline-flex cursor-pointer items-center gap-1 text-muted-foreground">
          <input
            type="checkbox"
            checked={Boolean(spec.sl20Only)}
            onChange={(e) => onChange({ sl20Only: e.target.checked || undefined })}
          />
          SL20
        </label>
        <label className="inline-flex cursor-pointer items-center gap-1 text-muted-foreground">
          <input
            type="checkbox"
            checked={Boolean(spec.crossingsOnly)}
            onChange={(e) => onChange({ crossingsOnly: e.target.checked || undefined })}
          />
          {t("screener.filter.crossings")}
        </label>
        {VERDICT_FILTERS.map((v) => (
          <button
            key={v.id}
            type="button"
            onClick={() => onChange({ verdicts: toggle(spec.verdicts, v.id) })}
            title={currentLang() === "en" ? catalog?.verdictNote : t("screener.verdictNote")}
            className={cn(
              "border px-1 py-0.5",
              spec.verdicts?.includes(v.id)
                ? "border-emerald-500/50 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
                : "border-border text-muted-foreground hover:text-foreground"
            )}
          >
            {tDynamic(`screener.filter.verdict.${v.id}`, v.label)}
          </button>
        ))}
      </div>

      {catalog && catalog.signals.length > 0 && (
        <div className="flex flex-wrap items-center gap-1">
          <span className="text-[9px] uppercase tracking-wide text-muted-foreground/70" title={catalog.signalNote}>
            {t("screener.filter.signalsAny")}
          </span>
          {catalog.signals.map((s) => (
            <button
              key={s.code}
              type="button"
              title={signalCatalogRule(s)}
              onClick={() => onChange({ signals: toggle(spec.signals, s.code) })}
              className={cn(
                "border px-1 py-0.5",
                spec.signals?.includes(s.code)
                  ? "border-sky-500/50 bg-sky-500/10 text-sky-700 dark:text-sky-400"
                  : "border-border text-muted-foreground hover:text-foreground"
              )}
            >
              {signalCatalogLabel(s)}
            </button>
          ))}
        </div>
      )}

      <div className="flex flex-wrap items-center gap-1.5">
        <span className="text-[9px] uppercase tracking-wide text-muted-foreground/70">{t("screener.filter.ranges")}</span>
        {ranges.map((r, i) => {
          const m = metrics.find((x) => x.key === r.metric);
          return (
            <span key={r.metric} className="inline-flex items-center gap-1 border border-border bg-background/60 px-1 py-0.5">
              <span className="text-foreground" title={m?.help}>
                {m ? metricLabel(m.key, m.label) : r.metric}
                {m?.unit ? ` (${m.unit})` : ""}
              </span>
              <NumberBox value={r.min} onChange={(v) => setRange(i, { min: v })} placeholder={t("screener.filter.min")} />
              <span className="text-muted-foreground">–</span>
              <NumberBox value={r.max} onChange={(v) => setRange(i, { max: v })} placeholder={t("screener.filter.max")} />
              <button
                type="button"
                onClick={() => onChange({ ranges: ranges.filter((_, j) => j !== i) })}
                aria-label={t("screener.filter.removeFilter", { name: m ? metricLabel(m.key, m.label) : r.metric })}
                className="text-muted-foreground hover:text-rose-500"
              >
                <X className="h-2.5 w-2.5" />
              </button>
            </span>
          );
        })}
        <label className="inline-flex items-center gap-0.5 text-muted-foreground">
          <Plus className="h-3 w-3" />
          <select
            value=""
            onChange={(e) => e.target.value && onChange({ ranges: [...ranges, { metric: e.target.value }] })}
            className="max-w-[190px] border border-border bg-background px-1 py-0.5 text-[10.5px] text-foreground outline-none"
          >
            <option value="">{t("screener.filter.addRange")}</option>
            {["market", "liquidity", "technical", "fundamental", "dividend", "ownership"].map((g) => {
              const opts = metrics.filter((m) => m.group === g && !used.has(m.key));
              if (opts.length === 0) return null;
              return (
                <optgroup key={g} label={groupLabel(g)}>
                  {opts.map((m) => (
                    <option key={m.key} value={m.key}>
                      {metricLabel(m.key, m.label)}
                      {m.unit ? ` (${m.unit})` : ""}
                    </option>
                  ))}
                </optgroup>
              );
            })}
          </select>
        </label>
        {ranges.length > 0 && (
          <label
            className="inline-flex cursor-pointer items-center gap-1 text-muted-foreground"
            title={t("screener.filter.includeNaTitle")}
          >
            <input
              type="checkbox"
              checked={Boolean(spec.includeNa)}
              onChange={(e) => onChange({ includeNa: e.target.checked || undefined })}
            />
            {t("screener.filter.includeNa")}
          </label>
        )}
      </div>
    </div>
  );
}
