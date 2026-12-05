import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { X } from "lucide-react";
import { api } from "@/lib/api";
import { chartsApi } from "@/lib/api/charts";
import { quantApi } from "@/lib/api/quant";
import { Input } from "@/components/ui/input";
import { COMPARE_COLORS } from "./chartUtils";
import { t } from "@/lib/i18n";

/** Picks up to `max` stocks or indices to compare with the chart's symbol. */
export function ComparePicker({
  symbol,
  selected,
  max,
  onChange,
}: {
  symbol: string;
  selected: string[];
  max: number;
  onChange: (next: string[]) => void;
}) {
  const [q, setQ] = useState("");
  const stocksQ = useQuery({ queryKey: ["stocks"], queryFn: api.stocks, staleTime: 60_000 });
  const indicesQ = useQuery({ queryKey: ["chart-indices"], queryFn: chartsApi.indices, staleTime: 10 * 60_000 });
  // The user's custom baskets (Portfolio → Quant lab) compare as "@B<id>".
  const basketsQ = useQuery({ queryKey: ["baskets"], queryFn: quantApi.baskets, staleTime: 60_000 });
  const basketName = (key: string) => basketsQ.data?.baskets.find((b) => `@B${b.id}` === key)?.name;
  const f = q.trim().toUpperCase();
  const full = selected.length >= max;

  const indices = useMemo(() => {
    const list = (indicesQ.data?.indices ?? []).filter((ix) => ix.days > 0);
    // Broad indices first (ASPI, S&P SL20), then sectors.
    list.sort((a, b) => (a.kind === b.kind ? a.name.localeCompare(b.name) : a.kind === "broad" ? -1 : 1));
    return list.filter((ix) => !f || ix.code.includes(f) || ix.name.toUpperCase().includes(f));
  }, [indicesQ.data, f]);

  const stocks = useMemo(() => {
    const list = stocksQ.data?.stocks ?? [];
    return list
      .filter((s) => s.symbol !== symbol && (!f || s.symbol.includes(f) || s.name.toUpperCase().includes(f)))
      .slice(0, f ? 40 : 15);
  }, [stocksQ.data, f, symbol]);

  const add = (key: string) => {
    if (full || selected.includes(key)) return;
    onChange([...selected, key]);
  };

  return (
    <div className="font-mono text-[11px]">
      <div className="border-b border-border px-2.5 py-1.5 text-[10px] uppercase tracking-wider text-muted-foreground">{t("chart.cmp.head", { count: selected.length, max: max })}</div>
      <div className="flex flex-wrap gap-1 px-2.5 py-1.5">
        <span className="border px-1.5 py-0.5" style={{ borderColor: COMPARE_COLORS[0], color: COMPARE_COLORS[0] }}>
          {symbol}
        </span>
        {selected.map((s, i) => (
          <span
            key={s}
            className="inline-flex items-center gap-1 border px-1.5 py-0.5"
            style={{ borderColor: COMPARE_COLORS[(i + 1) % COMPARE_COLORS.length], color: COMPARE_COLORS[(i + 1) % COMPARE_COLORS.length] }}
          >
            {basketName(s) ?? s}
            <button type="button" title={t("chart.remove")} onClick={() => onChange(selected.filter((x) => x !== s))}>
              <X className="h-3 w-3" />
            </button>
          </span>
        ))}
      </div>
      <div className="border-y border-border px-2.5 py-1.5">
        <Input
          placeholder={t("chart.cmp.searchPh")}
          className="h-6 font-mono text-[11px]"
          value={q}
          onChange={(e) => setQ(e.currentTarget.value)}
        />
      </div>
      <div className="bg-muted/30 px-2.5 py-1 text-[9.5px] uppercase tracking-wider text-muted-foreground">{t("chart.cmp.indices")}</div>
      {indicesQ.isLoading ? (
        <div className="px-2.5 py-1.5 text-muted-foreground">{t("chart.cmp.loadingIdx")}</div>
      ) : indicesQ.isError ? (
        <div className="px-2.5 py-1.5 text-rose-500">{t("chart.cmp.idxError")}</div>
      ) : indices.length === 0 ? (
        <div className="px-2.5 py-1.5 text-muted-foreground">{t("chart.cmp.noIdx")}</div>
      ) : (
        indices.map((ix) => (
          <button
            key={ix.code}
            type="button"
            disabled={full || selected.includes(`^${ix.code}`)}
            onClick={() => add(`^${ix.code}`)}
            className="flex w-full items-center gap-2 px-2.5 py-1 text-left hover:bg-muted/50 disabled:opacity-40"
          >
            <span className="w-14 shrink-0 font-semibold text-foreground">^{ix.code}</span>
            <span className="truncate font-sans text-muted-foreground">{ix.name}</span>
            <span className="ml-auto shrink-0 text-[9.5px] text-muted-foreground">{ix.days}d</span>
          </button>
        ))
      )}
      {(basketsQ.data?.baskets.length ?? 0) > 0 && (
        <>
          <div className="bg-muted/30 px-2.5 py-1 text-[9.5px] uppercase tracking-wider text-muted-foreground">{t("chart.cmp.baskets")}</div>
          {basketsQ.data!.baskets
            .filter((b) => !f || b.name.toUpperCase().includes(f))
            .map((b) => (
              <button
                key={b.id}
                type="button"
                disabled={full || selected.includes(`@B${b.id}`)}
                onClick={() => add(`@B${b.id}`)}
                className="flex w-full items-center gap-2 px-2.5 py-1 text-left hover:bg-muted/50 disabled:opacity-40"
              >
                <span className="w-24 shrink-0 truncate font-semibold text-foreground">{b.name}</span>
                <span className="truncate font-sans text-muted-foreground">{t("chart.cmp.basketMeta", { count: b.symbols.length, weighting: b.weighting })}</span>
              </button>
            ))}
        </>
      )}
      <div className="bg-muted/30 px-2.5 py-1 text-[9.5px] uppercase tracking-wider text-muted-foreground">{t("quant.opt.stocks")}</div>
      {stocksQ.isLoading ? (
        <div className="px-2.5 py-1.5 text-muted-foreground">{t("chart.cmp.loadingStocks")}</div>
      ) : stocks.length === 0 ? (
        <div className="px-2.5 py-1.5 text-muted-foreground">{t("chart.cmp.noStock")}</div>
      ) : (
        stocks.map((s) => (
          <button
            key={s.symbol}
            type="button"
            disabled={full || selected.includes(s.symbol)}
            onClick={() => add(s.symbol)}
            className="flex w-full items-center gap-2 px-2.5 py-1 text-left hover:bg-muted/50 disabled:opacity-40"
          >
            <span className="w-24 shrink-0 font-semibold text-foreground">{s.symbol}</span>
            <span className="truncate font-sans text-muted-foreground">{s.name}</span>
          </button>
        ))
      )}
    </div>
  );
}
