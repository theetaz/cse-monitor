import { Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { Condition, Op, Operand, Rule, ScannerCatalog } from "@/lib/api/quant";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const sel = "h-6 min-w-0 rounded-[2px] border border-input bg-background px-1 font-mono text-[11px] text-foreground outline-none focus:border-primary";
const num = "h-6 w-14 rounded-[2px] border border-input bg-background px-1 font-mono text-[11px] tabular outline-none focus:border-primary";

const m = (x: number) => x;

/** Ready-made rules; the first is the roadmap's example. */
export const RULE_TEMPLATES: { id: string; label: string; rule: Rule }[] = [
  {
    id: "rsi-rebound",
    get label() { return t("workflows.tpl.rsiRebound"); },
    rule: {
      combine: "all",
      conditions: [
        { left: { type: "indicator", field: "rsi", period: 14 }, op: "crosses_above", right: { type: "number", value: 30 } },
        { left: { type: "indicator", field: "close" }, op: "gt", right: { type: "indicator", field: "sma", period: 50 } },
        { left: { type: "indicator", field: "volume" }, op: "gt", right: { type: "indicator", field: "avg_volume", period: 20, mult: m(2) } },
      ],
    },
  },
  {
    id: "golden",
    get label() { return t("workflows.tpl.golden"); },
    rule: { combine: "all", conditions: [{ left: { type: "indicator", field: "close" }, op: "crosses_above", right: { type: "indicator", field: "sma", period: 200 } }] },
  },
  {
    id: "breakout",
    get label() { return t("workflows.tpl.breakout"); },
    rule: {
      combine: "all",
      conditions: [
        { left: { type: "indicator", field: "close" }, op: "gt", right: { type: "indicator", field: "high_n", period: 20 } },
        { left: { type: "indicator", field: "volume" }, op: "gt", right: { type: "indicator", field: "avg_volume", period: 20, mult: m(1.5) } },
      ],
    },
  },
  {
    id: "macd",
    get label() { return t("workflows.tpl.macd"); },
    rule: {
      combine: "all",
      conditions: [
        { left: { type: "indicator", field: "macd" }, op: "crosses_above", right: { type: "indicator", field: "macd_signal" } },
        { left: { type: "indicator", field: "adx", period: 14 }, op: "gt", right: { type: "number", value: 20 } },
      ],
    },
  },
];

export const DEFAULT_CONDITION: Condition = {
  left: { type: "indicator", field: "rsi", period: 14 },
  op: "lt",
  right: { type: "number", value: 30 },
};

export function OperandEditor({ value, onChange, catalog }: { value: Operand; onChange: (o: Operand) => void; catalog: ScannerCatalog }) {
  const field = catalog.fields.find((f) => f.key === value.field);
  return (
    <div className="flex min-w-0 items-center gap-1">
      <select
        className={cn(sel, "w-[5.6rem] shrink-0")}
        value={value.type}
        onChange={(e) => {
          const t = e.target.value as Operand["type"];
          if (t === "number") onChange({ type: "number", value: 0 });
          else if (t === "metric") onChange({ type: "metric", key: catalog.metrics[0]?.key });
          else onChange({ type: "indicator", field: "close" });
        }}
      >
        <option value="indicator">{t("workflows.operand.indicator")}</option>
        <option value="metric">{t("workflows.operand.metric")}</option>
        <option value="number">{t("workflows.operand.number")}</option>
      </select>
      {value.type === "indicator" && (
        <>
          <select
            className={cn(sel, "min-w-[5rem] flex-1")}
            value={value.field}
            onChange={(e) => {
              const f = catalog.fields.find((x) => x.key === e.target.value);
              onChange({ type: "indicator", field: e.target.value, period: f?.period || undefined, mult: value.mult });
            }}
          >
            {["price", "trend", "momentum", "volatility", "volume"].map((g) => (
              <optgroup key={g} label={g}>
                {catalog.fields
                  .filter((f) => f.group === g)
                  .map((f) => (
                    <option key={f.key} value={f.key} title={f.help}>
                      {f.label}
                    </option>
                  ))}
              </optgroup>
            ))}
          </select>
          {field?.period ? (
            <input
              type="number"
              className={cn(num, "w-12 shrink-0")}
              title={t("workflows.periodTitle")}
              min={field.minPeriod ?? 1}
              max={catalog.limits.period}
              value={value.period ?? field.period}
              onChange={(e) => onChange({ ...value, period: Number(e.target.value) || undefined })}
            />
          ) : null}
          <span className="shrink-0 font-mono text-[10px] text-muted-foreground">×</span>
          <input
            type="number"
            className={cn(num, "w-10 shrink-0")}
            title={t("workflows.multTitle")}
            step={0.1}
            placeholder="1"
            value={value.mult ?? ""}
            onChange={(e) => onChange({ ...value, mult: e.target.value === "" ? undefined : Number(e.target.value) })}
          />
        </>
      )}
      {value.type === "metric" && (
        <select className={cn(sel, "min-w-0 flex-1")} value={value.key} onChange={(e) => onChange({ type: "metric", key: e.target.value })}>
          {catalog.metrics.map((mt) => (
            <option key={mt.key} value={mt.key}>
              {mt.label}
              {mt.unit ? ` (${mt.unit})` : ""}
            </option>
          ))}
        </select>
      )}
      {value.type === "number" && (
        <input
          type="number"
          className={cn(num, "w-24")}
          step="any"
          value={value.value ?? 0}
          onChange={(e) => onChange({ type: "number", value: Number(e.target.value) })}
        />
      )}
    </div>
  );
}

/** Edits a scanner rule: conditions over indicators, screener metrics and numbers. */
export function RuleBuilder({ value, onChange, catalog }: { value: Rule; onChange: (r: Rule) => void; catalog: ScannerCatalog }) {
  const set = (i: number, c: Condition) => onChange({ ...value, conditions: value.conditions.map((x, j) => (j === i ? c : x)) });
  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-2 font-mono text-[10.5px] text-muted-foreground">{t("workflows.match")}<select className={sel} value={value.combine} onChange={(e) => onChange({ ...value, combine: e.target.value as Rule["combine"] })}>
          <option value="all">all</option>
          <option value="any">any</option>
        </select>{t("workflows.ofThese")}</div>
      {value.conditions.map((c, i) => {
        const crosses = c.op === "crosses_above" || c.op === "crosses_below";
        return (
          <div key={i} className="relative space-y-1 border border-border bg-background/40 p-1.5 pr-6">
            <OperandEditor value={c.left} catalog={catalog} onChange={(o) => set(i, { ...c, left: o })} />
            <div className="flex flex-wrap items-center gap-1">
              <select className={cn(sel, "w-[7.2rem]")} value={c.op} onChange={(e) => set(i, { ...c, op: e.target.value as Op })}>
                {catalog.ops.map((o) => (
                  <option key={o.op} value={o.op}>
                    {o.label}
                  </option>
                ))}
              </select>
              {crosses && (
                <label className="flex items-center gap-1 font-mono text-[10px] text-muted-foreground" title={t("workflows.withinTitle")}>
                  within
                  <input
                    type="number"
                    className={cn(num, "w-10")}
                    min={1}
                    max={catalog.limits.within}
                    value={c.within ?? 1}
                    onChange={(e) => set(i, { ...c, within: Number(e.target.value) || 1 })}
                  />
                  d
                </label>
              )}
            </div>
            <OperandEditor value={c.right} catalog={catalog} onChange={(o) => set(i, { ...c, right: o })} />
            <button
              type="button"
              title={t("workflows.removeCondition")}
              className="absolute right-1 top-1 text-muted-foreground hover:text-rose-500 disabled:opacity-30"
              disabled={value.conditions.length <= 1}
              onClick={() => onChange({ ...value, conditions: value.conditions.filter((_, j) => j !== i) })}
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        );
      })}
      <Button
        size="xs"
        onClick={() => onChange({ ...value, conditions: [...value.conditions, DEFAULT_CONDITION] })}
        disabled={value.conditions.length >= catalog.limits.conditions}
      >
        <Plus className="mr-1 h-3 w-3" />{" "}{t("workflows.condition")}</Button>
    </div>
  );
}

/** Short human text for a rule (the backend's Describe is authoritative). */
export function describeOperand(o: Operand, catalog?: ScannerCatalog): string {
  if (o.type === "number") return String(o.value ?? 0);
  if (o.type === "metric") return catalog?.metrics.find((x) => x.key === o.key)?.label ?? o.key ?? "metric";
  const f = catalog?.fields.find((x) => x.key === o.field);
  const base = `${f?.label ?? o.field}${o.period ? `(${o.period})` : ""}`;
  return o.mult && o.mult !== 1 ? `${o.mult}× ${base}` : base;
}
