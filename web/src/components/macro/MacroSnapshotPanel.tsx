import { useQuery } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { macroApi } from "@/lib/api/macro";
import { shortDate } from "@/lib/coverage";
import { cn } from "@/lib/utils";
import { PanelState } from "@/components/internals/shared";
import { macroChange, macroValue } from "./macroFormat";
import { t } from "@/lib/i18n";
import { macroItemLabel } from "@/lib/i18n/serverLabels";

/** Table of every macro ticker series with its source and as-of date. */
export function MacroSnapshotPanel() {
  const q = useQuery({ queryKey: ["macro-ticker"], queryFn: macroApi.ticker, staleTime: 10 * 60_000 });
  const items = q.data?.items ?? [];
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="sky">{t("economics.snap.badge")}</Badge>
          <CardTitle>{t("economics.snap.title")}</CardTitle>
        </div>
        <span className="font-mono text-[10px] text-muted-foreground">
          {t("economics.snap.subtitle")}
        </span>
      </CardHeader>
      <PanelState loading={q.isLoading} error={q.error} empty={items.length === 0} rows={6}>
        <div className="overflow-x-auto">
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2.5 py-1.5">{t("economics.snap.series")}</th>
                <th className="px-2 py-1.5 text-right">{t("economics.snap.value")}</th>
                <th className="px-2 py-1.5 text-right">{t("economics.snap.chg")}</th>
                <th className="px-2 py-1.5">{t("economics.snap.asOf")}</th>
                <th className="px-2.5 py-1.5">{t("economics.snap.source")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {items.map((it) => (
                <tr key={it.id} className="hover:bg-muted/30">
                  <td className="px-2.5 py-1 font-semibold text-foreground">{macroItemLabel(it)}</td>
                  <td className={cn("px-2 py-1 text-right font-semibold", it.value === null && "text-muted-foreground")}>
                    {macroValue(it)}
                  </td>
                  <td
                    className={cn(
                      "px-2 py-1 text-right",
                      (it.change ?? 0) > 0 ? "text-emerald-500" : (it.change ?? 0) < 0 ? "text-rose-500" : "text-muted-foreground"
                    )}
                  >
                    {macroChange(it) || "—"}
                  </td>
                  <td className="px-2 py-1 text-muted-foreground" title={it.asOfBasis}>
                    {it.value === null ? <span title={it.reason}>{it.reason ? "n/a ⓘ" : "n/a"}</span> : shortDate(it.asOf)}
                  </td>
                  <td className="max-w-[260px] truncate px-2.5 py-1 font-sans text-[10.5px] text-muted-foreground">
                    {it.sourceUrl ? (
                      <a href={it.sourceUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 hover:text-foreground" title={it.source}>
                        {it.source} <ExternalLink className="h-2.5 w-2.5 shrink-0" />
                      </a>
                    ) : (
                      <span title={it.source}>{it.source}</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </PanelState>
    </Card>
  );
}
