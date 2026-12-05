import { useMemo, useState, type ReactNode } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, BellOff, CheckCheck, Pause, Play, Trash2 } from "lucide-react";
import { AlertBuilder } from "@/components/alerts/AlertBuilder";
import { ChannelPicker, ChannelsPanel } from "@/components/alerts/ChannelsPanel";
import { MonitorBuilder, MonitorFeed, MonitorList } from "@/components/alerts/MonitorsPanel";
import { NotificationRow, timeAgo, useMarkRead } from "@/components/alerts/NotificationBell";
import { PushPanel } from "@/components/alerts/PushPanel";
import { Button } from "@/components/ui/button";
import type { StockQuote } from "@/lib/api";
import { KIND_LABEL, alertKeys, alertsApi, type AlertEventRecord, type AlertRule } from "@/lib/api/alerts";
import type { ChannelName, KeywordMonitor } from "@/lib/api/channels";
import { cn } from "@/lib/utils";

function Panel({
  title,
  right,
  children,
  className,
  bodyClassName,
}: {
  title: string;
  right?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}) {
  return (
    <section className={cn("flex min-h-0 flex-col border border-border bg-card", className)}>
      <header className="flex shrink-0 items-center justify-between gap-2 border-b border-border px-2.5 py-1.5">
        <h2 className="font-mono text-[10.5px] font-bold uppercase tracking-wider text-muted-foreground">{title}</h2>
        {right}
      </header>
      <div className={cn("min-h-0 flex-1", bodyClassName)}>{children}</div>
    </section>
  );
}

const SCOPE_LABEL: Record<string, string> = {
  symbol: "Stock",
  watchlist: "Watchlist",
  portfolio: "Portfolio",
  market: "Market",
};
const REPEAT_LABEL: Record<string, string> = { once: "Once", every: "Every cross", daily: "Daily" };

function RuleRow({ rule, onInspect }: { rule: AlertRule; onInspect: (sym: string) => void }) {
  const qc = useQueryClient();
  const invalidate = () => qc.invalidateQueries({ queryKey: alertKeys.rules });
  const update = useMutation({
    mutationFn: (patch: { active?: boolean; push?: boolean; channels?: ChannelName[] }) => alertsApi.update(rule.id, patch),
    onSuccess: invalidate,
  });
  const remove = useMutation({ mutationFn: () => alertsApi.remove(rule.id), onSuccess: invalidate });
  const status = rule.active ? "active" : rule.triggered && rule.repeat === "once" ? "fired" : "paused";
  return (
    <li className={cn("flex items-start gap-2 px-2.5 py-1.5", !rule.active && "opacity-70")}>
      <span
        className={cn(
          "mt-1 h-1.5 w-1.5 shrink-0 rounded-full",
          status === "active" ? "bg-emerald-500" : status === "fired" ? "bg-amber-500" : "bg-muted-foreground/50"
        )}
        title={status}
      />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-1.5 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
          <span className="text-amber-600 dark:text-amber-400">{KIND_LABEL[rule.kind] ?? rule.kind}</span>
          <span>{SCOPE_LABEL[rule.scope] ?? rule.scope}</span>
          {rule.scope === "symbol" && rule.symbol && (
            <button type="button" onClick={() => onInspect(rule.symbol)} className="text-foreground hover:text-primary">
              {rule.symbol}
            </button>
          )}
          <span>· {rule.kind === "announcement" || rule.kind === "filing" ? "Each new item" : REPEAT_LABEL[rule.repeat] ?? rule.repeat}</span>
          {rule.webhookUrl && <span title={rule.webhookStatus || "Webhook"}>· webhook</span>}
        </div>
        <div className="text-[11.5px] text-foreground">
          {rule.params?.label ? <span className="font-semibold">{rule.params.label}: </span> : null}
          {rule.summary ?? rule.triggerMsg ?? `${rule.kind} ${rule.symbol}`}
        </div>
        <div className="font-mono text-[10px] text-muted-foreground">
          {status === "fired" ? "Fired, switched off" : status === "paused" ? "Paused" : "Watching"}
          {rule.fireCount > 0 ? ` · fired ${rule.fireCount}×, last ${timeAgo(rule.lastFiredAt ?? rule.triggeredAt)}` : ""}
          {rule.note ? ` · ${rule.note}` : ""}
        </div>
        <div className="pt-1">
          <ChannelPicker compact value={rule.channels ?? []} onChange={(c) => update.mutate({ channels: c })} disabled={update.isPending} />
        </div>
        {(update.isError || remove.isError) && (
          <div className="text-[10.5px] text-rose-500">{((update.error ?? remove.error) as Error).message}</div>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-0.5">
        <button
          type="button"
          title={rule.push ? "Push on: click to turn off" : "Push off: click to turn on"}
          onClick={() => update.mutate({ push: !rule.push })}
          disabled={update.isPending}
          className={cn("rounded-[2px] p-1 hover:bg-accent", rule.push ? "text-primary" : "text-muted-foreground")}
        >
          {rule.push ? <Bell className="h-3 w-3" /> : <BellOff className="h-3 w-3" />}
        </button>
        <button
          type="button"
          title={rule.active ? "Pause" : "Resume (re-arms the rule)"}
          onClick={() => update.mutate({ active: !rule.active })}
          disabled={update.isPending}
          className="rounded-[2px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          {rule.active ? <Pause className="h-3 w-3" /> : <Play className="h-3 w-3" />}
        </button>
        <button
          type="button"
          title="Delete"
          onClick={() => remove.mutate()}
          disabled={remove.isPending}
          className="rounded-[2px] p-1 text-muted-foreground hover:bg-accent hover:text-rose-500"
        >
          <Trash2 className="h-3 w-3" />
        </button>
      </div>
    </li>
  );
}

function TopicsList() {
  const qc = useQueryClient();
  const topics = useQuery({ queryKey: alertKeys.topics, queryFn: alertsApi.topics, staleTime: 60_000 });
  const set = useMutation({
    mutationFn: ({ key, on }: { key: string; on: boolean }) => alertsApi.setTopic(key, on),
    onSuccess: () => qc.invalidateQueries({ queryKey: alertKeys.topics }),
  });
  if (topics.isLoading) return <p className="px-2.5 py-2 text-[11px] text-muted-foreground">Loading…</p>;
  if (topics.isError)
    return <p className="px-2.5 py-2 text-[11px] text-rose-500">Could not load topics: {(topics.error as Error).message}</p>;
  const list = topics.data?.topics ?? [];
  if (list.length === 0) return <p className="px-2.5 py-2 text-[11px] text-muted-foreground">No topics available.</p>;
  return (
    <ul className="divide-y divide-border/50">
      {list.map((t) => (
        <li key={t.key} className="flex items-start gap-2 px-2.5 py-1.5">
          <input
            id={`topic-${t.key}`}
            type="checkbox"
            checked={Boolean(t.subscribed)}
            disabled={set.isPending}
            onChange={(e) => set.mutate({ key: t.key, on: e.target.checked })}
            className="mt-0.5 accent-primary"
          />
          <label htmlFor={`topic-${t.key}`} className="min-w-0 flex-1 cursor-pointer">
            <div className="text-[11.5px] text-foreground">{t.label}</div>
            <div className="text-[10.5px] text-muted-foreground">{t.description}</div>
          </label>
        </li>
      ))}
      {set.isError && <li className="px-2.5 py-1 text-[10.5px] text-rose-500">{(set.error as Error).message}</li>}
    </ul>
  );
}

function History() {
  const qc = useQueryClient();
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [pages, setPages] = useState(1);
  const limit = 40 * pages;
  const q = useQuery({
    queryKey: [...alertKeys.notifications, "desk", unreadOnly, limit],
    queryFn: () => alertsApi.notifications({ limit: Math.min(limit, 200), unread: unreadOnly }),
    placeholderData: keepPreviousData,
  });
  const markRead = useMarkRead();
  const clear = useMutation({
    mutationFn: alertsApi.clearRead,
    onSuccess: () => qc.invalidateQueries({ queryKey: alertKeys.notifications }),
  });
  const events: AlertEventRecord[] = q.data?.events ?? [];
  const unread = q.data?.unread ?? 0;
  return (
    <Panel
      title={`History${unread ? ` · ${unread} unread` : ""}`}
      className="min-h-[320px] xl:min-h-0 xl:flex-1"
      bodyClassName="overflow-y-auto"
      right={
        <div className="flex items-center gap-2 text-[10.5px]">
          <button
            type="button"
            onClick={() => setUnreadOnly((u) => !u)}
            className={cn("text-muted-foreground hover:text-foreground", unreadOnly && "text-primary")}
          >
            {unreadOnly ? "Unread" : "All"}
          </button>
          <button
            type="button"
            onClick={() => markRead.mutate("all")}
            disabled={unread === 0}
            className="inline-flex items-center gap-0.5 text-muted-foreground enabled:hover:text-foreground disabled:opacity-40"
          >
            <CheckCheck className="h-3 w-3" /> Read all
          </button>
          <button
            type="button"
            onClick={() => clear.mutate()}
            disabled={clear.isPending}
            title="Delete notifications you have read"
            className="text-muted-foreground hover:text-rose-500"
          >
            Clear read
          </button>
        </div>
      }
    >
      {q.isLoading ? (
        <p className="px-2.5 py-3 text-[11px] text-muted-foreground">Loading…</p>
      ) : q.isError ? (
        <p className="px-2.5 py-3 text-[11px] text-rose-500">Could not load history: {(q.error as Error).message}</p>
      ) : events.length === 0 ? (
        <p className="px-2.5 py-3 text-[11px] text-muted-foreground">
          {unreadOnly ? "Nothing unread." : "No notifications yet. Fired alerts, followed topics and test sends are kept here for 180 days."}
        </p>
      ) : (
        <>
          <ul className="divide-y divide-border/50">
            {events.map((ev) => (
              <NotificationRow
                key={ev.id}
                ev={ev}
                onOpen={(e) => !e.readAt && markRead.mutate([e.id])}
                onRead={(e) => markRead.mutate([e.id])}
              />
            ))}
          </ul>
          {events.length >= limit && limit < 200 && (
            <button
              type="button"
              onClick={() => setPages((p) => p + 1)}
              className="block w-full border-t border-border py-1.5 text-center text-[10.5px] text-muted-foreground hover:text-foreground"
            >
              Load more
            </button>
          )}
        </>
      )}
    </Panel>
  );
}

interface AlertsDeskProps {
  stocks: StockQuote[];
  selectedSymbol?: string;
  onInspectStock: (symbol: string) => void;
}

/** Keyword monitors view: builder with preview, results feed, monitor list and channels. */
function MonitorsView({ onInspectStock }: { onInspectStock: (symbol: string) => void }) {
  const [selected, setSelected] = useState<number | null>(null);
  const [editing, setEditing] = useState<KeywordMonitor | null>(null);
  return (
    <div className="grid grid-cols-1 gap-1.5 md:grid-cols-[minmax(0,340px)_minmax(0,1fr)] xl:min-h-0 xl:flex-1 xl:grid-cols-[340px_minmax(0,1fr)_minmax(340px,400px)]">
      <div className="flex min-h-0 flex-col gap-1.5 xl:overflow-y-auto">
        <Panel title={editing ? `Edit monitor · ${editing.name}` : "New keyword monitor"} className="shrink-0 xl:flex-1" bodyClassName="p-2.5">
          <MonitorBuilder editing={editing} onDone={() => setEditing(null)} />
        </Panel>
      </div>
      <Panel
        title={selected ? "Matches · selected monitor" : "Matches · all monitors"}
        className="min-h-[320px] max-md:order-first xl:min-h-0"
        bodyClassName="overflow-y-auto"
        right={
          selected ? (
            <button type="button" onClick={() => setSelected(null)} className="text-[10.5px] text-muted-foreground hover:text-foreground">
              Show all
            </button>
          ) : undefined
        }
      >
        <MonitorFeed monitorId={selected} onInspect={onInspectStock} />
      </Panel>
      <div className="flex min-h-0 flex-col gap-1.5 md:col-span-2 xl:col-span-1 xl:overflow-y-auto">
        <Panel title="My monitors" className="min-h-[200px] xl:flex-1" bodyClassName="overflow-y-auto">
          <MonitorList selected={selected} onSelect={setSelected} onEdit={setEditing} />
        </Panel>
        <Panel title="Delivery channels" className="shrink-0">
          <ChannelsPanel />
        </Panel>
      </div>
    </div>
  );
}

/** Alerts desk: rule builder, active rules, notification history, topics and push devices. */
export function AlertsDesk({ stocks, selectedSymbol, onInspectStock }: AlertsDeskProps) {
  const catalog = useQuery({ queryKey: alertKeys.catalog, queryFn: alertsApi.catalog, staleTime: 60 * 60_000 });
  const rules = useQuery({ queryKey: alertKeys.rules, queryFn: alertsApi.rules, staleTime: 15_000 });
  const [filter, setFilter] = useState<"all" | "active" | "off">("all");
  const list = useMemo(() => {
    const all = rules.data?.alerts ?? [];
    if (filter === "active") return all.filter((r) => r.active);
    if (filter === "off") return all.filter((r) => !r.active);
    return all;
  }, [rules.data, filter]);
  const total = rules.data?.alerts.length ?? 0;
  const activeCount = rules.data?.alerts.filter((r) => r.active).length ?? 0;

  const [view, setView] = useState<"rules" | "monitors">("rules");

  return (
    <div className="flex flex-col gap-1.5 xl:h-full xl:min-h-0">
      <div className="flex shrink-0 items-center gap-0.5 border border-border bg-card px-1.5 py-1" role="tablist" aria-label="Alerts views">
        {(
          [
            ["rules", "Alert rules"],
            ["monitors", "Keyword monitors"],
          ] as const
        ).map(([key, label]) => (
          <Button
            key={key}
            role="tab"
            aria-selected={view === key}
            size="xs"
            variant={view === key ? "secondary" : "ghost"}
            onClick={() => setView(key)}
            className="h-6 px-2 font-mono text-[10.5px] uppercase tracking-wider"
          >
            {label}
          </Button>
        ))}
        <span className="ml-auto hidden text-[10.5px] text-muted-foreground sm:inline">
          {view === "rules"
            ? "Price, technical, valuation and filing rules, delivered in-app, by push and to your channels."
            : "Words, phrases, tickers and categories watched across news and CSE announcements."}
        </span>
      </div>
      {view === "monitors" ? (
        <MonitorsView onInspectStock={onInspectStock} />
      ) : (
        <div className="grid grid-cols-1 gap-1.5 md:grid-cols-[minmax(0,340px)_minmax(0,1fr)] xl:min-h-0 xl:flex-1 xl:grid-cols-[340px_minmax(0,1fr)_minmax(340px,400px)]">
          {/* Left: builder + topics */}
          <div className="flex min-h-0 flex-col gap-1.5 xl:overflow-y-auto">
            <Panel title="New alert" className="shrink-0" bodyClassName="p-2.5">
              {catalog.isLoading ? (
                <p className="text-[11px] text-muted-foreground">Loading alert types…</p>
              ) : catalog.isError || !catalog.data ? (
                <p className="text-[11px] text-rose-500">
                  Could not load alert types{catalog.error ? `: ${(catalog.error as Error).message}` : "."}
                </p>
              ) : (
                <AlertBuilder catalog={catalog.data} stocks={stocks} defaultSymbol={selectedSymbol} ruleCount={total} />
              )}
            </Panel>
            <Panel title="Delivery channels" className="shrink-0">
              <ChannelsPanel />
            </Panel>
            <Panel title="Follow topics (all stocks)" className="shrink-0 xl:flex-1">
              <TopicsList />
            </Panel>
          </div>

          {/* Middle: rules */}
          <Panel
            title={`My alerts · ${activeCount} active / ${total}${catalog.data ? ` (max ${catalog.data.limit})` : ""}`}
            className="min-h-[200px] max-md:order-first md:min-h-[320px] xl:min-h-0"
            bodyClassName="overflow-y-auto"
            right={
              <div className="flex gap-0.5">
                {(["all", "active", "off"] as const).map((f) => (
                  <Button
                    key={f}
                    size="xs"
                    variant={filter === f ? "secondary" : "ghost"}
                    onClick={() => setFilter(f)}
                    className="h-5 px-1.5 font-mono text-[10px] uppercase"
                  >
                    {f === "off" ? "Paused / fired" : f}
                  </Button>
                ))}
              </div>
            }
          >
            {rules.isLoading ? (
              <p className="px-2.5 py-3 text-[11px] text-muted-foreground">Loading…</p>
            ) : rules.isError ? (
              <p className="px-2.5 py-3 text-[11px] text-rose-500">Could not load alerts: {(rules.error as Error).message}</p>
            ) : list.length === 0 ? (
              <div className="space-y-1 px-2.5 py-3 text-[11px] text-muted-foreground">
                <p>{total === 0 ? "No alerts yet." : "No alerts match this filter."}</p>
                {total === 0 && (
                  <p>
                    Create one on the left: a price level, a % move, a new 52-week high, an RSI or valuation threshold, or new filings for a stock. Bulk
                    alerts cover every stock in your watchlist or portfolio.
                  </p>
                )}
              </div>
            ) : (
              <ul className="divide-y divide-border/50">
                {list.map((r) => (
                  <RuleRow key={r.id} rule={r} onInspect={onInspectStock} />
                ))}
              </ul>
            )}
            {catalog.data?.evaluation && (
              <p className="border-t border-border px-2.5 py-1.5 text-[10px] leading-snug text-muted-foreground">{catalog.data.evaluation}</p>
            )}
          </Panel>

          {/* Right: history + devices */}
          <div className="flex min-h-0 flex-col gap-1.5 md:col-span-2 xl:col-span-1 xl:overflow-hidden">
            <History />
            <Panel title="Push & devices" className="shrink-0" bodyClassName="p-2.5">
              <PushPanel />
            </Panel>
          </div>
        </div>
      )}
    </div>
  );
}
