import { useQuery } from "@tanstack/react-query";
import { macroApi } from "@/lib/api/macro";
import { cn } from "@/lib/utils";
import { macroChange, macroTitle, macroValue } from "./macroFormat";
import { t } from "@/lib/i18n";
import { macroItemLabel } from "@/lib/i18n/serverLabels";

/**
 * One-line macro ticker under the market bar: USD/LKR, policy rate, AWPR,
 * T-bill yields, CCPI headline and core, NCPI, reserves, Brent, net foreign
 * flow and market P/E. Every item links to its source and shows its as-of
 * date on hover; missing values read "n/a" with the reason.
 */
export function MacroTickerStrip() {
  const q = useQuery({
    queryKey: ["macro-ticker"],
    queryFn: macroApi.ticker,
    staleTime: 10 * 60_000,
    refetchInterval: 15 * 60_000,
  });
  const items = q.data?.items ?? [];

  return (
    <div className="flex h-6 shrink-0 items-center gap-3 overflow-x-auto border-b border-border bg-card px-2.5 font-mono text-[10.5px] whitespace-nowrap">
      <span className="shrink-0 text-[9.5px] font-semibold uppercase tracking-wider text-primary">{t("economics.ticker.macro")}</span>
      {q.isLoading && <span className="text-muted-foreground">{t("economics.ticker.loading")}</span>}
      {q.isError && <span className="text-rose-500">{t("economics.ticker.error")}</span>}
      {!q.isLoading && !q.isError && items.length === 0 && (
        <span className="text-muted-foreground">{t("economics.ticker.empty")}</span>
      )}
      {items.map((it) => {
        const chg = macroChange(it);
        const body = (
          <>
            <span className="text-[9.5px] text-muted-foreground">{macroItemLabel(it)}</span>
            <span className={cn("tabular font-semibold", it.value === null ? "text-muted-foreground" : "text-foreground")}>
              {macroValue(it)}
            </span>
            {chg && (
              <span
                className={cn(
                  "tabular text-[9.5px]",
                  (it.change ?? 0) > 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400"
                )}
              >
                {chg}
              </span>
            )}
          </>
        );
        return it.sourceUrl ? (
          <a
            key={it.id}
            href={it.sourceUrl}
            target="_blank"
            rel="noreferrer"
            title={macroTitle(it)}
            className="inline-flex shrink-0 items-baseline gap-1 border-r border-border pr-3 hover:text-primary"
          >
            {body}
          </a>
        ) : (
          <span key={it.id} title={macroTitle(it)} className="inline-flex shrink-0 items-baseline gap-1 border-r border-border pr-3">
            {body}
          </span>
        );
      })}
    </div>
  );
}
