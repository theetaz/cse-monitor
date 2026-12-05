import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, BellRing, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type StockQuote } from "@/lib/api";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Server-side price alerts (list and create), moved from the old portfolio desk unchanged. */
export function AlertsCard({ stocks, onInspectStock }: { stocks: StockQuote[]; onInspectStock: (symbol: string) => void }) {
  const queryClient = useQueryClient();
  const alertsQuery = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, retry: false });
  const addAlertMut = useMutation({
    mutationFn: api.addAlert,
    onSuccess: () => {
      setAlertWebhook("");
      void queryClient.invalidateQueries({ queryKey: ["alerts"] });
    },
  });
  const delAlertMut = useMutation({
    mutationFn: api.deleteAlert,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["alerts"] }),
  });
  const [alertSym, setAlertSym] = useState("COMB.N0000");
  const [alertCond, setAlertCond] = useState<"above" | "below">("above");
  const [alertPrice, setAlertPrice] = useState("215.00");
  const [alertNote, setAlertNote] = useState("Breakout watch");
  const [alertWebhook, setAlertWebhook] = useState("");
  const stockMap = useMemo(() => {
    const m = new Map<string, StockQuote>();
    stocks.forEach((s) => {
      m.set(s.symbol.toUpperCase(), s);
      m.set(s.shortSymbol.toUpperCase(), s);
    });
    return m;
  }, [stocks]);
  const alerts = alertsQuery.data?.alerts ?? [];
  const handleAddAlert = (e: React.FormEvent) => {
    e.preventDefault();
    const tp = Number(alertPrice);
    if (!alertSym.trim() || tp <= 0) return;
    addAlertMut.mutate({
      symbol: alertSym.trim().toUpperCase(),
      condition: alertCond,
      targetPrice: tp,
      note: alertNote,
      webhookUrl: alertWebhook.trim() || undefined,
    });
  };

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
                  No price alerts set. Create an alert on the right to monitor breakouts or dips automatically.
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
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <Bell className="h-3.5 w-3.5 text-sky-500" />
                <CardTitle>Create Price Alert</CardTitle>
              </div>
            </CardHeader>
            <form onSubmit={handleAddAlert} className="space-y-2.5 p-3">
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Ticker
                  </label>
                  <Input
                    value={alertSym}
                    onChange={(e) => setAlertSym(e.target.value)}
                    className="font-mono uppercase"
                  />
                </div>
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Condition
                  </label>
                  <select
                    value={alertCond}
                    onChange={(e) => setAlertCond(e.target.value as "above" | "below")}
                    className="h-7 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground"
                  >
                    <option value="above">Price ≥ Target</option>
                    <option value="below">Price ≤ Target</option>
                  </select>
                </div>
              </div>
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                  Target Price (LKR)
                </label>
                <Input
                  type="number"
                  step="0.01"
                  value={alertPrice}
                  onChange={(e) => setAlertPrice(e.target.value)}
                  className="font-mono"
                />
              </div>
              <Input
                value={alertNote}
                onChange={(e) => setAlertNote(e.target.value)}
                placeholder="Alert note..."
              />
              <div>
                <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                  Webhook URL (optional)
                </label>
                <Input
                  type="url"
                  inputMode="url"
                  value={alertWebhook}
                  onChange={(e) => setAlertWebhook(e.target.value)}
                  placeholder="https://discord.com/api/webhooks/…"
                  className="font-mono text-[11px]"
                />
                <p className="mt-1 font-mono text-[10px] text-muted-foreground">
                  HTTPS only. Slack, Discord and generic JSON receivers are supported.
                </p>
              </div>
              {addAlertMut.isError && (
                <p className="font-mono text-[10px] text-rose-500">{(addAlertMut.error as Error).message}</p>
              )}
              <Button type="submit" variant="agent" className="w-full" disabled={addAlertMut.isPending}>
                <Bell className="h-3.5 w-3.5" /> Add Alert
              </Button>
            </form>
          </Card>
    </>
  );
}
