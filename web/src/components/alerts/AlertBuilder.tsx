import { useEffect, useMemo, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { BellPlus, ChevronDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { StockQuote } from "@/lib/api";
import {
  alertKeys,
  alertsApi,
  type AlertCatalog,
  type AlertKind,
  type AlertKindSpec,
  type AlertRepeat,
  type AlertScope,
  type NewAlertRule,
} from "@/lib/api/alerts";
import type { ChannelName } from "@/lib/api/channels";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { ChannelPicker } from "./ChannelsPanel";

const GROUPS: { key: AlertKindSpec["group"]; label: string }[] = [
  { key: "price", label: "Price" },
  { key: "technical", label: "Technical" },
  { key: "valuation", label: "Valuation" },
  { key: "event", label: "Filings & events" },
];

const fieldLabel = "mb-0.5 block font-mono text-[9.5px] font-semibold uppercase tracking-wider text-muted-foreground";
const selectCls =
  "h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring";

interface Props {
  catalog: AlertCatalog;
  stocks: StockQuote[];
  defaultSymbol?: string;
  /** Pre-select a kind/scope (e.g. from the stock profile quick action). */
  preset?: { kind?: AlertKind; symbol?: string; scope?: AlertScope };
  ruleCount: number;
}

/** Catalog-driven form for every alert kind, scope and repeat mode. */
export function AlertBuilder({ catalog, stocks, defaultSymbol, preset, ruleCount }: Props) {
  const qc = useQueryClient();
  const [kind, setKind] = useState<AlertKind>(preset?.kind ?? "price");
  const spec = useMemo(() => catalog.kinds.find((k) => k.kind === kind) ?? catalog.kinds[0], [catalog, kind]);
  const [scope, setScope] = useState<AlertScope>(preset?.scope ?? "symbol");
  const [symbol, setSymbol] = useState(preset?.symbol ?? defaultSymbol ?? "");
  const [condition, setCondition] = useState("");
  const [threshold, setThreshold] = useState("");
  const [repeat, setRepeat] = useState<AlertRepeat>("once");
  const [label, setLabel] = useState("");
  const [note, setNote] = useState("");
  const [webhookUrl, setWebhookUrl] = useState("");
  const [push, setPush] = useState(true);
  const [channels, setChannels] = useState<ChannelName[]>([]);
  const [advanced, setAdvanced] = useState(false);
  const [done, setDone] = useState<string | null>(null);

  const quote = useMemo(
    () => stocks.find((s) => s.symbol.toUpperCase() === symbol.trim().toUpperCase()),
    [stocks, symbol]
  );

  useEffect(() => {
    if (preset?.symbol) setSymbol(preset.symbol);
    if (preset?.kind) setKind(preset.kind);
    if (preset?.scope) setScope(preset.scope);
  }, [preset?.symbol, preset?.kind, preset?.scope]);

  // Reset kind-dependent fields to the kind's defaults.
  useEffect(() => {
    if (!spec) return;
    setScope((s) => (spec.scopes.includes(s) ? s : spec.scopes[0]));
    setCondition(spec.conditions?.[0]?.value ?? "");
    setThreshold(spec.defaultThreshold !== undefined ? String(spec.defaultThreshold) : "");
    setRepeat(spec.defaultRepeat);
  }, [spec]);

  // A price-type rule starts from the live price, so the user only nudges it.
  const quotedSymbol = quote?.symbol;
  const quotedPrice = quote?.price;
  useEffect(() => {
    if ((kind === "price" || kind === "level") && quotedPrice) setThreshold(quotedPrice.toFixed(2));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only when the stock or kind changes
  }, [kind, quotedSymbol]);

  const create = useMutation({
    mutationFn: (rule: NewAlertRule) => alertsApi.create(rule),
    onSuccess: (rule) => {
      setDone(rule.summary ?? "Alert created");
      setLabel("");
      setNote("");
      void qc.invalidateQueries({ queryKey: alertKeys.rules });
    },
  });

  if (!spec) return null;

  const needsThreshold = spec.threshold;
  const thresholdNum = Number(threshold);
  const thresholdValid =
    !needsThreshold ||
    (threshold.trim() !== "" &&
      Number.isFinite(thresholdNum) &&
      thresholdNum >= spec.min &&
      (spec.max === undefined || spec.max === 0 || thresholdNum <= spec.max));
  const marketCrossingLow =
    kind === "crossing" && scope === "market" && (threshold.trim() === "" || thresholdNum < catalog.minMarketCrossingValue);
  const symbolValid = scope !== "symbol" || symbol.trim().length > 0;
  const atLimit = ruleCount >= catalog.limit;
  const canSubmit = thresholdValid && symbolValid && !marketCrossingLow && !atLimit && !create.isPending;

  const submit = () => {
    setDone(null);
    const rule: NewAlertRule = {
      kind,
      scope,
      symbol: scope === "symbol" ? symbol.trim().toUpperCase() : undefined,
      condition: condition || undefined,
      threshold: needsThreshold || (kind === "crossing" && threshold.trim() !== "") ? thresholdNum : undefined,
      repeat,
      params: label.trim() ? { label: label.trim() } : undefined,
      note: note.trim() || undefined,
      webhookUrl: webhookUrl.trim() || undefined,
      push,
      channels,
    };
    create.mutate(rule);
  };

  const unit = spec.unit === "LKR" ? "LKR" : spec.unit;

  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (canSubmit) submit();
      }}
    >
      <div>
        <label className={fieldLabel} htmlFor="al-kind">
          Alert type
        </label>
        <select id="al-kind" className={selectCls} value={kind} onChange={(e) => setKind(e.target.value as AlertKind)}>
          {GROUPS.map((g) => (
            <optgroup key={g.key} label={g.label}>
              {catalog.kinds
                .filter((k) => k.group === g.key)
                .map((k) => (
                  <option key={k.kind} value={k.kind}>
                    {k.label}
                  </option>
                ))}
            </optgroup>
          ))}
        </select>
        <p className="mt-1 text-[11px] leading-snug text-muted-foreground">{spec.description}</p>
      </div>

      {spec.scopes.length > 1 && (
        <div>
          <span className={fieldLabel}>Applies to</span>
          <div className="flex flex-wrap gap-1">
            {spec.scopes.map((s) => (
              <button
                key={s}
                type="button"
                onClick={() => setScope(s)}
                className={cn(
                  "h-6 rounded-[2px] border px-2 font-mono text-[10.5px]",
                  scope === s
                    ? "border-primary bg-primary/15 text-primary"
                    : "border-border text-muted-foreground hover:text-foreground"
                )}
              >
                {catalog.scopes.find((o) => o.value === s)?.label ?? s}
              </button>
            ))}
          </div>
        </div>
      )}

      {scope === "symbol" && (
        <div>
          <label className={fieldLabel} htmlFor="al-symbol">
            Stock
          </label>
          <Input
            id="al-symbol"
            list="al-symbols"
            value={symbol}
            onChange={(e) => setSymbol(e.target.value.toUpperCase())}
            placeholder="JKH.N0000"
            autoComplete="off"
            className="h-7 font-mono uppercase"
          />
          <datalist id="al-symbols">
            {stocks.map((s) => (
              <option key={s.symbol} value={s.symbol}>
                {s.name}
              </option>
            ))}
          </datalist>
          <p className="mt-0.5 truncate font-mono text-[10px] text-muted-foreground">
            {quote ? `${quote.name} · last LKR ${fmtNum(quote.price, 2)}` : symbol ? "Not in today's quote list; the server checks it." : ""}
          </p>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2">
        {spec.conditions && spec.conditions.length > 0 && (
          <div className={cn(!needsThreshold && kind !== "crossing" && "col-span-2")}>
            <label className={fieldLabel} htmlFor="al-cond">
              {spec.eventDriven && kind === "announcement" ? "Category" : "Condition"}
            </label>
            <select id="al-cond" className={selectCls} value={condition} onChange={(e) => setCondition(e.target.value)}>
              {spec.conditions.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </select>
          </div>
        )}
        {(needsThreshold || kind === "crossing") && (
          <div className={cn(!spec.conditions?.length && "col-span-2")}>
            <label className={fieldLabel} htmlFor="al-threshold">
              {spec.thresholdLabel ?? (kind === "crossing" ? "Min value (LKR)" : "Threshold")}
              {unit && spec.thresholdLabel ? ` (${unit})` : ""}
            </label>
            <Input
              id="al-threshold"
              type="number"
              inputMode="decimal"
              step="any"
              min={spec.min || undefined}
              max={spec.max || undefined}
              value={threshold}
              onChange={(e) => setThreshold(e.target.value)}
              placeholder={kind === "crossing" ? (scope === "market" ? String(catalog.minMarketCrossingValue) : "any") : ""}
              className={cn("h-7 font-mono tabular", !thresholdValid && threshold.trim() !== "" && "border-rose-500")}
            />
          </div>
        )}
      </div>
      {marketCrossingLow && (
        <p className="text-[10.5px] text-amber-600 dark:text-amber-400">
          Whole-market crossing alerts need a minimum value of at least LKR {fmtNum(catalog.minMarketCrossingValue, 0)}, otherwise every small crossing would notify you.
        </p>
      )}
      {!thresholdValid && needsThreshold && threshold.trim() !== "" && (
        <p className="text-[10.5px] text-rose-500">
          Enter a value of at least {spec.min}
          {spec.max ? ` and at most ${spec.max}` : ""}.
        </p>
      )}

      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className={fieldLabel} htmlFor="al-repeat">
            Repeat
          </label>
          <select id="al-repeat" className={selectCls} value={repeat} onChange={(e) => setRepeat(e.target.value as AlertRepeat)}>
            {catalog.repeatModes.map((m) => (
              <option key={m.value} value={m.value}>
                {m.label}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label className={fieldLabel} htmlFor="al-label">
            Label (optional)
          </label>
          <Input id="al-label" value={label} maxLength={60} onChange={(e) => setLabel(e.target.value)} placeholder="e.g. Buy zone" className="h-7" />
        </div>
      </div>

      <label className="flex cursor-pointer items-center gap-2 text-[11px] text-foreground">
        <input type="checkbox" checked={push} onChange={(e) => setPush(e.target.checked)} className="accent-primary" />
        Send a push notification to my devices
      </label>
      <div>
        <span className={fieldLabel}>Also send to</span>
        <ChannelPicker value={channels} onChange={setChannels} />
      </div>

      <button
        type="button"
        onClick={() => setAdvanced((a) => !a)}
        className="inline-flex items-center gap-1 text-[10.5px] text-muted-foreground hover:text-foreground"
      >
        <ChevronDown className={cn("h-3 w-3 transition-transform", advanced && "rotate-180")} /> Note and webhook
      </button>
      {advanced && (
        <div className="space-y-2">
          <div>
            <label className={fieldLabel} htmlFor="al-note">
              Note
            </label>
            <Input id="al-note" value={note} maxLength={200} onChange={(e) => setNote(e.target.value)} placeholder="Why this alert matters" className="h-7" />
          </div>
          <div>
            <label className={fieldLabel} htmlFor="al-webhook">
              Webhook URL (https)
            </label>
            <Input
              id="al-webhook"
              type="url"
              value={webhookUrl}
              onChange={(e) => setWebhookUrl(e.target.value)}
              placeholder="https://hooks.example.com/…"
              className="h-7 font-mono"
            />
            <p className="mt-0.5 text-[10px] text-muted-foreground">The server POSTs a JSON payload when the alert fires (private addresses are refused).</p>
          </div>
        </div>
      )}

      <p className="border-l-2 border-border pl-2 text-[10.5px] leading-snug text-muted-foreground">
        <span className="font-semibold text-foreground/80">Data basis:</span> {spec.basis}
      </p>

      {create.isError && <p className="text-[11px] text-rose-500">{(create.error as Error).message}</p>}
      {done && !create.isPending && <p className="text-[11px] text-emerald-600 dark:text-emerald-400">Created: {done}</p>}
      {atLimit && <p className="text-[11px] text-amber-600 dark:text-amber-400">You have reached the limit of {catalog.limit} alerts. Delete one first.</p>}

      <Button type="submit" variant="default" size="sm" disabled={!canSubmit} className="w-full">
        <BellPlus className="h-3.5 w-3.5" />
        {create.isPending ? "Creating…" : "Create alert"}
      </Button>
    </form>
  );
}
