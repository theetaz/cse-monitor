import { useMemo, useState } from "react";
import { Plus, X } from "lucide-react";
import type { IndicatorDef } from "@/lib/api/charts";
import { Input } from "@/components/ui/input";
import { t } from "@/lib/i18n";

export const MAX_INDICATORS = 12;

/** Splits "bb:20,2" into its id and parameter values. */
export function parseSpec(spec: string): { id: string; params: number[] } {
  const [id, rest] = spec.split(":");
  const params = rest ? rest.split(",").map((s) => Number(s)).filter((n) => Number.isFinite(n)) : [];
  return { id: id.trim().toLowerCase(), params };
}

export function specKey(id: string, params: number[]): string {
  return params.length ? `${id}:${params.map((p) => String(+p.toFixed(4))).join(",")}` : id;
}

/** Fills missing parameters with the catalog defaults. */
export function fullParams(def: IndicatorDef | undefined, params: number[]): number[] {
  if (!def) return params;
  return def.params.map((p, i) => (params[i] !== undefined ? params[i] : p.default));
}

const GROUPS: { id: IndicatorDef["group"]; label: string }[] = [
  { id: "trend", get label() { return t("chart.group.trend"); } },
  { id: "momentum", get label() { return t("chart.group.momentum"); } },
  { id: "volatility", get label() { return t("chart.group.volatility"); } },
  { id: "volume", get label() { return t("chart.volume"); } },
];

/** Lists the indicator catalog and the active indicators with editable parameters. */
export function IndicatorPicker({
  catalog,
  active,
  colors,
  onChange,
}: {
  catalog: IndicatorDef[];
  active: string[];
  colors: string[];
  onChange: (next: string[]) => void;
}) {
  const [filter, setFilter] = useState("");
  const byId = useMemo(() => new Map(catalog.map((d) => [d.id, d])), [catalog]);
  const f = filter.trim().toLowerCase();
  const full = active.length >= MAX_INDICATORS;

  const add = (def: IndicatorDef) => {
    if (full) return;
    let key = specKey(def.id, def.params.map((p) => p.default));
    // A second copy of the same indicator gets a different first parameter.
    if (active.includes(key) && def.params.length > 0) {
      const p0 = def.params[0];
      const alt = Math.min(p0.max, p0.default * 2);
      key = specKey(def.id, [alt, ...def.params.slice(1).map((p) => p.default)]);
    }
    if (!active.includes(key)) onChange([...active, key]);
  };

  const setParam = (idx: number, pi: number, value: number) => {
    const { id, params } = parseSpec(active[idx]);
    const def = byId.get(id);
    const ps = fullParams(def, params);
    if (!def || !Number.isFinite(value)) return;
    const pd = def.params[pi];
    ps[pi] = Math.max(pd.min, Math.min(pd.max, value));
    const next = [...active];
    next[idx] = specKey(id, ps);
    onChange(Array.from(new Set(next)));
  };

  return (
    <div className="font-mono text-[11px]">
      <div className="border-b border-border px-2.5 py-1.5 text-[10px] uppercase tracking-wider text-muted-foreground">
        {t("chart.active", { count: active.length, max: MAX_INDICATORS })}
      </div>
      {active.length === 0 ? (
        <div className="px-2.5 py-2 text-muted-foreground">{t("chart.noIndicators")}</div>
      ) : (
        <div className="divide-y divide-border/60">
          {active.map((spec, i) => {
            const { id, params } = parseSpec(spec);
            const def = byId.get(id);
            const ps = fullParams(def, params);
            return (
              <div key={spec} className="flex flex-wrap items-center gap-1.5 px-2.5 py-1.5">
                <span className="h-2 w-2 shrink-0" style={{ background: colors[i % colors.length] }} />
                <span className="min-w-[44px] font-semibold text-foreground">{def?.short ?? id.toUpperCase()}</span>
                {def?.params.map((pd, pi) => (
                  <label key={pd.key} className="flex items-center gap-1 text-[10px] text-muted-foreground" title={pd.label}>
                    {pd.key}
                    <Input
                      type="number"
                      className="h-5 w-14 px-1 font-mono text-[10.5px]"
                      min={pd.min}
                      max={pd.max}
                      step={pd.step}
                      defaultValue={ps[pi]}
                      onBlur={(e) => setParam(i, pi, Number(e.currentTarget.value))}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") setParam(i, pi, Number(e.currentTarget.value));
                      }}
                    />
                  </label>
                ))}
                <button
                  type="button"
                  className="ml-auto text-muted-foreground hover:text-rose-500"
                  title={t("chart.remove")}
                  onClick={() => onChange(active.filter((_, j) => j !== i))}
                >
                  <X className="h-3 w-3" />
                </button>
              </div>
            );
          })}
        </div>
      )}
      <div className="border-y border-border px-2.5 py-1.5">
        <Input
          placeholder={t("chart.filterIndicators")}
          className="h-6 font-mono text-[11px]"
          value={filter}
          onChange={(e) => setFilter(e.currentTarget.value)}
        />
      </div>
      {GROUPS.map((g) => {
        const defs = catalog.filter(
          (d) => d.group === g.id && (!f || d.name.toLowerCase().includes(f) || d.short.toLowerCase().includes(f) || d.id.includes(f))
        );
        if (defs.length === 0) return null;
        return (
          <div key={g.id}>
            <div className="bg-muted/30 px-2.5 py-1 text-[9.5px] uppercase tracking-wider text-muted-foreground">{t(`chart.group.${g.id}`)}</div>
            {defs.map((d) => (
              <button
                key={d.id}
                type="button"
                disabled={full}
                onClick={() => add(d)}
                title={d.description}
                className="flex w-full items-center gap-2 px-2.5 py-1 text-left hover:bg-muted/50 disabled:opacity-40"
              >
                <Plus className="h-3 w-3 shrink-0 text-muted-foreground" />
                <span className="w-12 shrink-0 font-semibold text-foreground">{d.short}</span>
                <span className="truncate font-sans text-[11px] text-muted-foreground">{d.name}</span>
                <span className="ml-auto shrink-0 text-[9.5px] text-muted-foreground">{d.pane === "price" ? t("chart.ind.overlay") : t("chart.ind.pane")}</span>
              </button>
            ))}
          </div>
        );
      })}
    </div>
  );
}
