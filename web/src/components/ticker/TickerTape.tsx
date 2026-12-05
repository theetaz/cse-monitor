import { useEffect, useMemo, useState } from "react";
import { Pause, Play, X } from "lucide-react";
import type { MarketOverview, StockQuote } from "@/lib/api";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

interface TapeItem {
  key: string;
  label: string;
  value: number;
  pct: number;
  symbol?: string;
}

/** Index levels first, then the most traded stocks by session turnover. */
export function tapeItems(overview: MarketOverview | undefined, stocks: StockQuote[], count = 30): TapeItem[] {
  const out: TapeItem[] = [];
  if (overview?.aspi?.value) out.push({ key: "ASPI", label: "ASPI", value: overview.aspi.value, pct: overview.aspi.pct });
  if (overview?.snp?.value) out.push({ key: "SL20", label: "S&P SL20", value: overview.snp.value, pct: overview.snp.pct });
  const top = stocks
    .filter((s) => s.price > 0 && s.turnover > 0)
    .sort((a, b) => b.turnover - a.turnover)
    .slice(0, count);
  for (const s of top) out.push({ key: s.symbol, label: s.shortSymbol || s.symbol, value: s.price, pct: s.pct, symbol: s.symbol });
  return out;
}

function usePrefersReducedMotion(): boolean {
  const [reduced, setReduced] = useState(
    () => typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches
  );
  useEffect(() => {
    const mq = window.matchMedia?.("(prefers-reduced-motion: reduce)");
    if (!mq) return;
    const on = () => setReduced(mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);
  return reduced;
}

function Item({ it, onSelect }: { it: TapeItem; onSelect?: (sym: string) => void }) {
  const tone = it.pct > 0 ? "text-emerald-500" : it.pct < 0 ? "text-rose-500" : "text-muted-foreground";
  const body = (
    <>
      <span className="font-semibold text-foreground">{it.label}</span>
      <span className="tabular">{fmtNum(it.value, 2)}</span>
      <span className={cn("tabular", tone)}>
        {it.pct > 0 ? "▲" : it.pct < 0 ? "▼" : "•"}
        {fmtNum(Math.abs(it.pct), 2)}%
      </span>
    </>
  );
  return it.symbol && onSelect ? (
    <button type="button" onClick={() => onSelect(it.symbol!)} className="inline-flex items-center gap-1.5 px-3 hover:bg-accent/60">
      {body}
    </button>
  ) : (
    <span className="inline-flex items-center gap-1.5 px-3">{body}</span>
  );
}

/**
 * Scrolling ticker tape of the indices and the most traded stocks (M9).
 * It pauses on hover, on keyboard focus and with the pause button, and does
 * not move at all when the system asks for reduced motion (it becomes a
 * horizontally scrollable strip).
 */
export function TickerTape({
  overview,
  stocks,
  onSelectStock,
  onClose,
}: {
  overview?: MarketOverview;
  stocks: StockQuote[];
  onSelectStock?: (sym: string) => void;
  onClose?: () => void;
}) {
  const items = useMemo(() => tapeItems(overview, stocks), [overview, stocks]);
  const reduced = usePrefersReducedMotion();
  const [paused, setPaused] = useState(false);
  const animate = !reduced && items.length > 0;
  // Speed scales with length: about 4 s per item keeps symbols readable.
  const duration = Math.max(40, items.length * 4);

  return (
    <div className="flex h-6 shrink-0 items-center border-b border-border bg-card font-mono text-[10.5px]" role="region" aria-label={t("tape.label")}>
      <style>{`@keyframes cse-tape{from{transform:translateX(0)}to{transform:translateX(-50%)}}
.cse-tape-track{animation:cse-tape var(--tape-dur) linear infinite}
.cse-tape:hover .cse-tape-track,.cse-tape:focus-within .cse-tape-track,.cse-tape[data-paused="true"] .cse-tape-track{animation-play-state:paused}
@media (prefers-reduced-motion: reduce){.cse-tape-track{animation:none}}`}</style>
      <span className="shrink-0 px-2 text-[9.5px] font-semibold uppercase tracking-wider text-primary">{t("tape.tape")}</span>
      {items.length === 0 ? (
        <span className="flex-1 text-muted-foreground">{t("tape.waiting")}</span>
      ) : animate ? (
        <div className="cse-tape relative min-w-0 flex-1 overflow-hidden" data-paused={paused}>
          <div className="cse-tape-track flex w-max whitespace-nowrap" style={{ ["--tape-dur" as string]: `${duration}s` }}>
            {[0, 1].map((copy) => (
              <div key={copy} className="flex" aria-hidden={copy === 1}>
                {items.map((it) => (
                  <Item key={`${copy}-${it.key}`} it={it} onSelect={copy === 0 ? onSelectStock : undefined} />
                ))}
              </div>
            ))}
          </div>
        </div>
      ) : (
        <div className="flex min-w-0 flex-1 overflow-x-auto whitespace-nowrap">
          {items.map((it) => (
            <Item key={it.key} it={it} onSelect={onSelectStock} />
          ))}
        </div>
      )}
      {animate && (
        <button
          type="button"
          onClick={() => setPaused((p) => !p)}
          className="shrink-0 px-1.5 text-muted-foreground hover:text-foreground"
          aria-label={paused ? t("tape.resume") : t("tape.pause")}
          aria-pressed={paused}
        >
          {paused ? <Play className="h-3 w-3" /> : <Pause className="h-3 w-3" />}
        </button>
      )}
      {onClose && (
        <button type="button" onClick={onClose} className="shrink-0 px-1.5 text-muted-foreground hover:text-foreground" aria-label={t("tape.hide")}>
          <X className="h-3 w-3" />
        </button>
      )}
    </div>
  );
}
