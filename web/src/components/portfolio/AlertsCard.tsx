import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Bell, BellRing, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type StockQuote } from "@/lib/api";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";

/**
 * The legacy server-side price alerts of this session, and a link that opens the Alerts desk with
 * a symbol prefilled (the desk builds every alert kind, so its form is not duplicated here).
 */
export function AlertsCard({
  stocks,
  onInspectStock,
  onOpenAlerts,
  holdingSymbols = [],
}: {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
  onOpenAlerts?: (symbol: string) => void;
  holdingSymbols?: string[];
}) {
  const queryClient = useQueryClient();
  const alertsQuery = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, retry: false });
  const delAlertMut = useMutation({
    mutationFn: api.deleteAlert,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["alerts"] }),
  });
  const [alertSym, setAlertSym] = useState(holdingSymbols[0] ?? "");
  const stockMap = useMemo(() => {
    const m = new Map<string, StockQuote>();
    stocks.forEach((s) => {
      m.set(s.symbol.toUpperCase(), s);
      m.set(s.shortSymbol.toUpperCase(), s);
    });
    return m;
  }, [stocks]);
  const resolveSymbol = (raw: string) => {
    const k = raw.trim().toUpperCase();
    if (!k) return "";
    return stockMap.get(k)?.symbol ?? (k.includes(".") ? k : `${k}.N0000`);
  };
  const alerts = alertsQuery.data?.alerts ?? [];
  return (
    <>
          {/* Server-Side Price Alerts List */}
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Badge variant="sky">ALERTS · SSE</Badge>
                <CardTitle>PostgreSQL Price Alerts ({alerts.length})</CardTitle>
              </div>
              <span className="font-mono text-[10.5px] text-muted-foreground">
                Evaluated automatically by Go on every CSE sync
              </span>
            </CardHeader>
            <div className="flex-1 divide-y divide-border/60">
              {alerts.length === 0 ? (
                <div className="p-4 text-xs text-muted-foreground">
                  No price alerts from the old form. New alerts are created in the Alerts desk.
                </div>
              ) : (
                alerts.map((a) => {
                  const live = stockMap.get(a.symbol.toUpperCase());
                  return (
                    <div
                      key={a.id}
                      className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        {a.triggered ? (
                          <BellRing className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                        ) : (
                          <Bell className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                        )}
                        <button
                          type="button"
                          onClick={() => onInspectStock(a.symbol)}
                          className="font-mono font-bold text-amber-600 dark:text-amber-400 hover:underline cursor-pointer"
                        >
                          {a.symbol.replace(/\.N0000$/, "")}
                        </button>
                        <span className="font-mono text-[11px]">
                          {a.condition === "above" ? "≥" : "≤"} LKR {fmtNum(a.targetPrice)}
                        </span>
                        {a.note && (
                          <span className="truncate text-[11px] text-muted-foreground">
                            · {a.note}
                          </span>
                        )}
                        {a.webhookUrl && (
                          <span
                            className={cn(
                              "truncate font-mono text-[10px]",
                              a.webhookStatus?.startsWith("failed") ? "text-rose-500" : "text-muted-foreground"
                            )}
                            title={a.webhookUrl}
                          >
                            · webhook {a.webhookStatus || (a.triggered ? "pending" : "armed")}
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2">
                        {live && (
                          <span className="tabular text-[11px] text-muted-foreground">
                            Now {fmtNum(live.price)}
                          </span>
                        )}
                        <Badge variant={a.triggered ? "positive" : "outline"}>
                          {a.triggered ? "TRIGGERED" : "WATCHING"}
                        </Badge>
                        <button
                          type="button"
                          onClick={() => delAlertMut.mutate(a.id)}
                          className="rounded p-1 text-muted-foreground hover:bg-rose-500/15 hover:text-rose-500 cursor-pointer"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </Card>
          <Card className="flex flex-col">
            <CardHeader>
              <div className="flex items-center gap-2">
                <Bell className="h-3.5 w-3.5 text-sky-500" />
                <CardTitle>Create an alert</CardTitle>
              </div>
            </CardHeader>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const sym = resolveSymbol(alertSym);
                if (sym) onOpenAlerts?.(sym);
              }}
              className="flex flex-1 flex-col gap-2.5 p-3"
            >
              <p className="text-[11px] leading-relaxed text-muted-foreground">
                Alerts are built in the Alerts desk: price levels, % moves, volume spikes, 52-week highs and lows, dividends,
                filings and announcements, for one stock or all of your holdings at once, delivered in the app, by web push,
                email or webhooks.
              </p>
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">Ticker</label>
                <Input
                  value={alertSym}
                  onChange={(e) => setAlertSym(e.target.value)}
                  list="pf-stocks"
                  className="font-mono uppercase"
                />
              </div>
              {holdingSymbols.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {holdingSymbols.slice(0, 8).map((sym) => (
                    <button
                      key={sym}
                      type="button"
                      onClick={() => setAlertSym(sym)}
                      className={cn(
                        "border px-1.5 py-0.5 font-mono text-[10px]",
                        resolveSymbol(alertSym) === sym
                          ? "border-sky-500/60 bg-sky-500/10 text-sky-600 dark:text-sky-400"
                          : "border-border text-muted-foreground hover:text-foreground"
                      )}
                    >
                      {sym.replace(/\.N0000$/, "")}
                    </button>
                  ))}
                </div>
              )}
              <Button type="submit" variant="agent" className="mt-auto w-full" disabled={!onOpenAlerts || !resolveSymbol(alertSym)}>
                <Bell className="h-3.5 w-3.5" /> Open the Alerts desk for {resolveSymbol(alertSym).replace(/\.N0000$/, "") || "…"}
                <ArrowRight className="h-3.5 w-3.5" />
              </Button>
            </form>
          </Card>
    </>
  );
}
