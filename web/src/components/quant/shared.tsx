import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Input } from "@/components/ui/input";
import { portfolioApi } from "@/lib/api/portfolio";
import type { Coverage, Exclusion, ScanUniverse } from "@/lib/api/quant";
import { chartsApi } from "@/lib/api/charts";
import { researchApi } from "@/lib/api/research";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { fieldLabel, selectClass, short } from "@/components/portfolio/common";
import { t } from "@/lib/i18n";

/** Small segmented control in the terminal style. */
export function Segmented<T extends string | number>({
  value,
  options,
  onChange,
  className,
}: {
  value: T;
  options: { id: T; label: string; title?: string }[];
  onChange: (v: T) => void;
  className?: string;
}) {
  return (
    <div className={cn("flex border border-border bg-background font-mono text-[10px]", className)}>
      {options.map((o) => (
        <button
          key={String(o.id)}
          type="button"
          title={o.title}
          onClick={() => onChange(o.id)}
          className={cn(
            "flex-1 px-1.5 py-1 uppercase tracking-wider cursor-pointer whitespace-nowrap",
            value === o.id ? "bg-amber-500/15 text-amber-600 dark:text-amber-400" : "text-muted-foreground hover:text-foreground"
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Field({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <label className={cn("block min-w-0", className)}>
      <span className={fieldLabel}>{label}</span>
      {children}
    </label>
  );
}

export function NumberInput({
  value,
  onChange,
  min,
  max,
  step,
  placeholder,
}: {
  value: number | "";
  onChange: (v: number | "") => void;
  min?: number;
  max?: number;
  step?: number;
  placeholder?: string;
}) {
  return (
    <Input
      type="number"
      inputMode="decimal"
      className="h-7 text-xs tabular"
      value={value}
      min={min}
      max={max}
      step={step}
      placeholder={placeholder}
      onChange={(e) => onChange(e.target.value === "" ? "" : Number(e.target.value))}
    />
  );
}

/** Bulleted list of assumptions / notes under a result. */
export function Assumptions({ items, title = t("backtest.assumptions"), className }: { items?: string[]; title?: string; className?: string }) {
  if (!items || items.length === 0) return null;
  return (
    <div className={cn("border-t border-border px-2.5 py-1.5 font-mono text-[10px] leading-relaxed text-muted-foreground", className)}>
      <div className="mb-0.5 uppercase tracking-wider">{title}</div>
      <ul className="list-disc space-y-0.5 pl-4">
        {items.map((a, i) => (
          <li key={i}>{a}</li>
        ))}
      </ul>
    </div>
  );
}

/** Which stocks had history, and which were left out and why. */
export function CoverageList({ coverage, excluded }: { coverage?: Coverage[]; excluded?: Exclusion[] }) {
  return (
    <div className="space-y-1 font-mono text-[10.5px]">
      {(coverage ?? []).map((c) => (
        <div key={c.symbol} className="grid grid-cols-[minmax(0,1fr)_auto] gap-2">
          <span className="truncate">{short(c.symbol)}</span>
          <span className={cn("tabular", c.tradedPct < 60 ? "text-amber-600 dark:text-amber-400" : "text-muted-foreground")}>
            traded {c.tradedDays}/{c.sessions} ({fmtNum(c.tradedPct, 0)}%)
          </span>
        </div>
      ))}
      {(excluded ?? []).map((e) => (
        <div key={e.symbol} className="text-rose-500">
          {short(e.symbol)}: {e.reason}
        </div>
      ))}
    </div>
  );
}

export const tone = (v: number | null | undefined) =>
  v === null || v === undefined ? "" : v > 0 ? "text-emerald-600 dark:text-emerald-400" : v < 0 ? "text-rose-500" : "";

export const signed = (v: number | null | undefined, dec = 2, suffix = "%") =>
  v === null || v === undefined || Number.isNaN(v) ? "n/a" : `${v > 0 ? "+" : ""}${fmtNum(v, dec)}${suffix}`;

/** Picks a stock universe: all, SL20, a sector, a watchlist, a portfolio or a list. */
export function UniversePicker({
  value,
  onChange,
  scopes = ["symbols", "watchlist", "portfolio", "sector", "sl20", "all"],
}: {
  value: ScanUniverse;
  onChange: (u: ScanUniverse) => void;
  scopes?: ScanUniverse["scope"][];
}) {
  const watchlists = useQuery({ queryKey: ["watchlists"], queryFn: researchApi.watchlists, staleTime: 60_000, enabled: value.scope === "watchlist" });
  const portfolios = useQuery({ queryKey: ["portfolios"], queryFn: portfolioApi.list, staleTime: 30_000, enabled: value.scope === "portfolio" });
  const indices = useQuery({ queryKey: ["chart-indices"], queryFn: chartsApi.indices, staleTime: 10 * 60_000, enabled: value.scope === "sector" });
  const sectors = (indices.data?.indices ?? []).filter((i) => i.kind === "sector");
  const labels: Record<ScanUniverse["scope"], string> = {
    all: t("quant.universe.all"),
    sl20: "S&P SL20",
    sector: t("common.sector"),
    watchlist: t("common.watchlist"),
    portfolio: t("common.portfolio"),
    symbols: t("workflows.f.symbols"),
  };
  return (
    <div className="grid grid-cols-[minmax(0,9rem)_minmax(0,1fr)] gap-2">
      <Field label={t("quant.universe.label")}>
        <select className={selectClass} value={value.scope} onChange={(e) => onChange({ scope: e.target.value as ScanUniverse["scope"] })}>
          {scopes.map((s) => (
            <option key={s} value={s}>
              {labels[s]}
            </option>
          ))}
        </select>
      </Field>
      {value.scope === "symbols" && (
        <Field label={t("quant.universe.symbolsList")}>
          <Input
            className="h-7 text-xs uppercase"
            list="pf-stocks"
            value={(value.symbols ?? []).join(", ")}
            placeholder="JKH, COMB, HNB"
            onChange={(e) =>
              onChange({
                scope: "symbols",
                symbols: e.target.value
                  .split(/[\s,]+/)
                  .map((x) => x.trim().toUpperCase())
                  .filter((x, i, arr) => x !== "" || i === arr.length - 1),
              })
            }
          />
        </Field>
      )}
      {value.scope === "watchlist" && (
        <Field label={t("common.watchlist")}>
          <select className={selectClass} value={value.id ?? ""} onChange={(e) => onChange({ scope: "watchlist", id: Number(e.target.value) || undefined })}>
            <option value="">{watchlists.isLoading ? t("common.loading") : t("workflows.f.pickWatchlist")}</option>
            {(watchlists.data?.watchlists ?? []).map((w) => (
              <option key={w.id} value={w.id}>
                {w.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      {value.scope === "portfolio" && (
        <Field label={t("common.portfolio")}>
          <select className={selectClass} value={value.id ?? ""} onChange={(e) => onChange({ scope: "portfolio", id: Number(e.target.value) || undefined })}>
            <option value="">{portfolios.isLoading ? t("common.loading") : t("workflows.f.pickPortfolio")}</option>
            {(portfolios.data?.portfolios ?? []).map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      {value.scope === "sector" && (
        <Field label={t("common.sector")}>
          <select className={selectClass} value={value.sector ?? ""} onChange={(e) => onChange({ scope: "sector", sector: e.target.value })}>
            <option value="">{indices.isLoading ? t("common.loading") : sectors.length ? t("workflows.f.pickSector") : t("quant.universe.noSectors")}</option>
            {sectors.map((s) => (
              <option key={s.code} value={s.name}>
                {s.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      {(value.scope === "all" || value.scope === "sl20") && (
        <div className="self-end pb-1 font-mono text-[10px] text-muted-foreground">
          {value.scope === "all" ? t("quant.universe.allNote") : t("quant.universe.sl20Note")}
        </div>
      )}
    </div>
  );
}

/** Cleans a universe for the API (drops blanks in a symbol list). */
export function cleanUniverse(u: ScanUniverse): ScanUniverse {
  if (u.scope === "symbols") return { scope: "symbols", symbols: (u.symbols ?? []).filter(Boolean) };
  return u;
}
