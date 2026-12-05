import { useEffect, useMemo, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, BellOff, ExternalLink, Pause, Pencil, Play, Search, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  channelKeys,
  monitorsApi,
  splitTerms,
  type ChannelName,
  type KeywordMonitor,
  type MonitorHit,
  type MonitorInput,
  type MonitorPreviewHit,
  type MonitorSource,
} from "@/lib/api/channels";
import { cn } from "@/lib/utils";
import { ChannelPicker } from "./ChannelsPanel";
import { Highlighted } from "./DeliveryBadges";
import { timeAgo } from "./NotificationBell";

const fieldLabel = "mb-0.5 block font-mono text-[9.5px] font-semibold uppercase tracking-wider text-muted-foreground";
const SOURCE_LABEL: Record<MonitorSource, string> = { news: "News", announcement: "Announcement", filing: "Filing" };
const SOURCE_CLS: Record<MonitorSource, string> = {
  news: "text-sky-600 dark:text-sky-400",
  announcement: "text-amber-600 dark:text-amber-400",
  filing: "text-emerald-600 dark:text-emerald-400",
};

function usePresets() {
  return useQuery({ queryKey: channelKeys.presets, queryFn: monitorsApi.presets, staleTime: 60 * 60_000 });
}

function useMonitors() {
  return useQuery({ queryKey: channelKeys.monitors, queryFn: monitorsApi.list, staleTime: 30_000 });
}

function fmtWhen(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (!Number.isFinite(d.getTime())) return "";
  const age = Date.now() - d.getTime();
  return age < 36 * 3600_000 ? timeAgo(iso) : d.toLocaleDateString("en-GB", { day: "2-digit", month: "short" });
}

/** One matched item (results feed and preview). */
function HitRow({ hit, onInspect }: { hit: MonitorHit | MonitorPreviewHit; onInspect?: (sym: string) => void }) {
  const when = "createdAt" in hit ? fmtWhen(hit.publishedAt ?? hit.createdAt) : fmtWhen(hit.publishedAt ?? hit.date);
  const external = hit.link && hit.link.startsWith("https://") ? hit.link : undefined;
  return (
    <li className="px-2.5 py-1.5">
      <div className="flex items-center gap-1.5 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
        <span className={SOURCE_CLS[hit.source]}>{SOURCE_LABEL[hit.source]}</span>
        {hit.publisher && <span className="truncate normal-case tracking-normal">{hit.publisher}</span>}
        {hit.symbol &&
          (onInspect ? (
            <button type="button" onClick={() => onInspect(hit.symbol!)} className="text-foreground hover:text-primary">
              {hit.symbol}
            </button>
          ) : (
            <span>{hit.symbol}</span>
          ))}
        {"monitorName" in hit && hit.monitorName && <span className="truncate normal-case tracking-normal text-violet-600 dark:text-violet-400">· {hit.monitorName}</span>}
        <span className="ml-auto shrink-0 normal-case tracking-normal">{when}</span>
      </div>
      <div className="text-[11.5px] leading-snug text-foreground">
        {external ? (
          <a href={external} target="_blank" rel="noreferrer noopener" className="hover:text-primary">
            <Highlighted text={hit.title} spans={hit.spans} />
            <ExternalLink className="ml-1 inline h-2.5 w-2.5 text-muted-foreground" />
          </a>
        ) : (
          <Highlighted text={hit.title} spans={hit.spans} />
        )}
      </div>
      {hit.summary && hit.spans.some((s) => s.field === "summary") && (
        <p className="line-clamp-2 text-[10.5px] text-muted-foreground">
          <Highlighted text={hit.summary} spans={hit.spans} field="summary" />
        </p>
      )}
      <div className="mt-0.5 flex flex-wrap items-center gap-1 text-[9.5px] text-muted-foreground">
        <span>Matched:</span>
        {hit.matched.map((m) => (
          <span key={m} className="rounded-[2px] bg-primary/15 px-1 font-mono text-primary">
            {m}
          </span>
        ))}
        {"backfill" in hit && hit.backfill && <span title="Found when the monitor was created or edited; not notified">· earlier item</span>}
      </div>
    </li>
  );
}

const EMPTY_FORM = {
  name: "",
  terms: "",
  symbols: "",
  exclude: "",
  categories: [] as string[],
  mode: "any" as "any" | "all",
  sources: ["news", "announcement", "filing"] as MonitorSource[],
  channels: [] as ChannelName[],
  push: true,
};

function formFrom(m: KeywordMonitor) {
  return {
    name: m.name,
    terms: m.terms.join(", "),
    symbols: m.symbols.join(", "),
    exclude: m.exclude.join(", "),
    categories: m.categories,
    mode: m.mode,
    sources: m.sources,
    channels: m.channels,
    push: m.push,
  };
}

/** Create or edit a monitor, with a live preview against current items. */
export function MonitorBuilder({ editing, onDone }: { editing?: KeywordMonitor | null; onDone: () => void }) {
  const qc = useQueryClient();
  const presets = usePresets();
  const monitors = useMonitors();
  const [f, setF] = useState(EMPTY_FORM);
  const [preview, setPreview] = useState<{ hits: MonitorPreviewHit[]; scanned: number } | null>(null);
  useEffect(() => {
    setF(editing ? formFrom(editing) : EMPTY_FORM);
    setPreview(null);
  }, [editing]);

  const input: MonitorInput = useMemo(
    () => ({
      name: f.name.trim() || undefined,
      terms: splitTerms(f.terms),
      symbols: splitTerms(f.symbols).map((s) => s.toUpperCase()),
      exclude: splitTerms(f.exclude),
      categories: f.categories,
      mode: f.mode,
      sources: f.sources,
      channels: f.channels,
      push: f.push,
    }),
    [f]
  );
  const empty = input.terms.length + (input.symbols?.length ?? 0) + (input.categories?.length ?? 0) === 0;
  const atLimit = !editing && (monitors.data?.monitors.length ?? 0) >= (monitors.data?.limit ?? 25);

  const runPreview = useMutation({ mutationFn: () => monitorsApi.preview(input), onSuccess: setPreview });
  const save = useMutation({
    mutationFn: () => (editing ? monitorsApi.update(editing.id, { ...input, active: editing.active }) : monitorsApi.create(input)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: channelKeys.monitors });
      void qc.invalidateQueries({ queryKey: channelKeys.hits });
      setF(EMPTY_FORM);
      setPreview(null);
      onDone();
    },
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((p) => ({ ...p, [k]: v }));
  const toggleIn = <T,>(list: T[], v: T) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);

  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (!empty && !atLimit) save.mutate();
      }}
    >
      <div>
        <label className={fieldLabel} htmlFor="km-terms">
          Words and phrases
        </label>
        <textarea
          id="km-terms"
          value={f.terms}
          onChange={(e) => set("terms", e.target.value)}
          rows={2}
          placeholder="rights issue, CBSL, acqui*"
          className="w-full resize-y rounded-md border border-input bg-background px-2 py-1 text-xs text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
        />
      </div>
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className={fieldLabel} htmlFor="km-symbols">
            Tickers
          </label>
          <Input id="km-symbols" value={f.symbols} onChange={(e) => set("symbols", e.target.value)} placeholder="JKH, COMB" className="h-7 font-mono" />
        </div>
        <div>
          <label className={fieldLabel} htmlFor="km-exclude">
            Exclude words
          </label>
          <Input id="km-exclude" value={f.exclude} onChange={(e) => set("exclude", e.target.value)} placeholder="debenture" className="h-7" />
        </div>
      </div>
      <div>
        <span className={fieldLabel}>Categories</span>
        {presets.isError ? (
          <p className="text-[10.5px] text-rose-500">Could not load categories.</p>
        ) : (
          <div className="flex flex-wrap gap-1">
            {(presets.data?.presets ?? []).map((p) => {
              const on = f.categories.includes(p.key);
              return (
                <button
                  key={p.key}
                  type="button"
                  title={`${p.description} Matches: ${p.phrases.join(", ")}`}
                  onClick={() => set("categories", toggleIn(f.categories, p.key))}
                  className={cn(
                    "h-[20px] rounded-[2px] border px-1.5 text-[10px]",
                    on ? "border-primary/50 bg-primary/15 text-primary" : "border-border text-muted-foreground hover:text-foreground"
                  )}
                >
                  {p.label}
                </button>
              );
            })}
          </div>
        )}
      </div>
      <div className="grid grid-cols-[auto_1fr] items-center gap-x-2 gap-y-1">
        <span className={cn(fieldLabel, "mb-0")}>Match</span>
        <div className="flex gap-1">
          {(["any", "all"] as const).map((m) => (
            <Button key={m} type="button" size="xs" variant={f.mode === m ? "secondary" : "ghost"} className="h-5 px-1.5 text-[10px]" onClick={() => set("mode", m)}>
              {m === "any" ? "Any term" : "All terms"}
            </Button>
          ))}
        </div>
        <span className={cn(fieldLabel, "mb-0")}>Sources</span>
        <div className="flex flex-wrap gap-2">
          {(presets.data?.sources ?? []).map((s) => (
            <label key={s.value} className="flex cursor-pointer items-center gap-1 text-[10.5px] text-foreground">
              <input
                type="checkbox"
                className="accent-primary"
                checked={f.sources.includes(s.value)}
                onChange={() => set("sources", toggleIn(f.sources, s.value))}
              />
              {s.label}
            </label>
          ))}
        </div>
      </div>
      <div>
        <label className={fieldLabel} htmlFor="km-name">
          Name (optional)
        </label>
        <Input id="km-name" value={f.name} maxLength={60} onChange={(e) => set("name", e.target.value)} placeholder="Rights issues in my sector" className="h-7" />
      </div>
      <label className="flex cursor-pointer items-center gap-2 text-[11px] text-foreground">
        <input type="checkbox" checked={f.push} onChange={(e) => set("push", e.target.checked)} className="accent-primary" />
        Push notification for new matches
      </label>
      <div>
        <span className={fieldLabel}>Also send to</span>
        <ChannelPicker value={f.channels} onChange={(c) => set("channels", c)} />
      </div>
      {presets.data?.syntax && <p className="border-l-2 border-border pl-2 text-[10px] leading-snug text-muted-foreground">{presets.data.syntax}</p>}
      {(save.isError || runPreview.isError) && <p className="text-[11px] text-rose-500">{((save.error ?? runPreview.error) as Error).message}</p>}
      {atLimit && <p className="text-[11px] text-amber-600 dark:text-amber-400">Monitor limit reached ({monitors.data?.limit}). Delete one first.</p>}
      <div className="flex gap-1.5">
        <Button type="button" size="sm" variant="secondary" disabled={empty || runPreview.isPending} onClick={() => runPreview.mutate()} className="flex-1">
          <Search className="h-3.5 w-3.5" /> {runPreview.isPending ? "Checking…" : "Preview"}
        </Button>
        <Button type="submit" size="sm" variant="default" disabled={empty || atLimit || save.isPending} className="flex-1">
          {save.isPending ? "Saving…" : editing ? "Save changes" : "Create monitor"}
        </Button>
        {editing && (
          <Button type="button" size="sm" variant="ghost" onClick={onDone}>
            Cancel
          </Button>
        )}
      </div>
      {preview && (
        <div className="rounded-[2px] border border-border">
          <p className="border-b border-border px-2.5 py-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
            Preview · {preview.hits.length} of {preview.scanned} current items match
          </p>
          {preview.hits.length === 0 ? (
            <p className="px-2.5 py-2 text-[11px] text-muted-foreground">Nothing in the current news, announcements or filings matches yet.</p>
          ) : (
            <ul className="max-h-64 divide-y divide-border/50 overflow-y-auto">
              {preview.hits.map((h, i) => (
                <HitRow key={i} hit={h} />
              ))}
            </ul>
          )}
        </div>
      )}
    </form>
  );
}

function MonitorRow({
  m,
  selected,
  onSelect,
  onEdit,
}: {
  m: KeywordMonitor;
  selected: boolean;
  onSelect: () => void;
  onEdit: () => void;
}) {
  const qc = useQueryClient();
  const presets = usePresets();
  const invalidate = () => qc.invalidateQueries({ queryKey: channelKeys.monitors });
  const patch = useMutation({
    mutationFn: (p: { active?: boolean; push?: boolean; channels?: ChannelName[] }) => monitorsApi.patch(m.id, p),
    onSuccess: invalidate,
  });
  const remove = useMutation({
    mutationFn: () => monitorsApi.remove(m.id),
    onSuccess: () => {
      void invalidate();
      void qc.invalidateQueries({ queryKey: channelKeys.hits });
    },
  });
  const catLabel = (k: string) => presets.data?.presets.find((p) => p.key === k)?.label ?? k;
  return (
    <li className={cn("px-2.5 py-1.5", selected && "bg-primary/[0.06]", !m.active && "opacity-70")}>
      <div className="flex items-start gap-2">
        <span className={cn("mt-1 h-1.5 w-1.5 shrink-0 rounded-full", m.active ? "bg-emerald-500" : "bg-muted-foreground/50")} />
        <button type="button" onClick={onSelect} className="min-w-0 flex-1 text-left">
          <div className="truncate text-[11.5px] font-semibold text-foreground hover:text-primary">{m.name}</div>
          <div className="flex flex-wrap gap-0.5 pt-0.5">
            {m.terms.map((tx) => (
              <span key={`t${tx}`} className="rounded-[2px] border border-border px-1 text-[9.5px] text-foreground">
                {tx}
              </span>
            ))}
            {m.symbols.map((tx) => (
              <span key={`s${tx}`} className="rounded-[2px] border border-border px-1 font-mono text-[9.5px] text-foreground">
                {tx}
              </span>
            ))}
            {m.categories.map((tx) => (
              <span key={`c${tx}`} className="rounded-[2px] border border-primary/40 px-1 text-[9.5px] text-primary">
                {catLabel(tx)}
              </span>
            ))}
            {m.exclude.length > 0 && <span className="text-[9.5px] text-muted-foreground">not: {m.exclude.join(", ")}</span>}
          </div>
          <div className="font-mono text-[10px] text-muted-foreground">
            {m.mode === "all" ? "All terms" : "Any term"} · {m.sources.map((s) => SOURCE_LABEL[s]).join(", ")} · {m.matchCount} match
            {m.matchCount === 1 ? "" : "es"}
            {m.lastMatchAt ? `, last ${timeAgo(m.lastMatchAt)}` : ""}
          </div>
        </button>
        <div className="flex shrink-0 items-center gap-0.5">
          <button
            type="button"
            title={m.push ? "Push on: click to turn off" : "Push off: click to turn on"}
            onClick={() => patch.mutate({ push: !m.push })}
            className={cn("rounded-[2px] p-1 hover:bg-accent", m.push ? "text-primary" : "text-muted-foreground")}
          >
            {m.push ? <Bell className="h-3 w-3" /> : <BellOff className="h-3 w-3" />}
          </button>
          <button type="button" title="Edit" onClick={onEdit} className="rounded-[2px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground">
            <Pencil className="h-3 w-3" />
          </button>
          <button
            type="button"
            title={m.active ? "Pause" : "Resume"}
            onClick={() => patch.mutate({ active: !m.active })}
            className="rounded-[2px] p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            {m.active ? <Pause className="h-3 w-3" /> : <Play className="h-3 w-3" />}
          </button>
          <button
            type="button"
            title="Delete monitor and its matches"
            onClick={() => remove.mutate()}
            className="rounded-[2px] p-1 text-muted-foreground hover:bg-accent hover:text-rose-500"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      </div>
      <div className="pl-3.5 pt-1">
        <ChannelPicker compact value={m.channels} onChange={(c) => patch.mutate({ channels: c })} disabled={patch.isPending} />
      </div>
      {(patch.isError || remove.isError) && <p className="pl-3.5 text-[10.5px] text-rose-500">{((patch.error ?? remove.error) as Error).message}</p>}
    </li>
  );
}

/** The user's monitors with switches; selecting one filters the results feed. */
export function MonitorList({
  selected,
  onSelect,
  onEdit,
}: {
  selected: number | null;
  onSelect: (id: number | null) => void;
  onEdit: (m: KeywordMonitor) => void;
}) {
  const q = useMonitors();
  if (q.isLoading) return <p className="px-2.5 py-2 text-[11px] text-muted-foreground">Loading monitors…</p>;
  if (q.isError) return <p className="px-2.5 py-2 text-[11px] text-rose-500">Could not load monitors: {(q.error as Error).message}</p>;
  const list = q.data?.monitors ?? [];
  if (list.length === 0)
    return (
      <p className="px-2.5 py-3 text-[11px] text-muted-foreground">
        No monitors yet. Watch headlines and CSE announcements for words such as “rights issue”, a ticker, or a category like CBSL.
      </p>
    );
  return (
    <ul className="divide-y divide-border/50">
      {list.map((m) => (
        <MonitorRow key={m.id} m={m} selected={selected === m.id} onSelect={() => onSelect(selected === m.id ? null : m.id)} onEdit={() => onEdit(m)} />
      ))}
    </ul>
  );
}

/** Results feed of every monitor (or one), newest first, with highlights. */
export function MonitorFeed({ monitorId, onInspect }: { monitorId: number | null; onInspect?: (sym: string) => void }) {
  const [pages, setPages] = useState(1);
  useEffect(() => setPages(1), [monitorId]);
  const limit = Math.min(50 * pages, 200);
  const q = useQuery({
    queryKey: [...channelKeys.hits, monitorId ?? 0, limit],
    queryFn: () => monitorsApi.hits({ monitor: monitorId ?? undefined, limit }),
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
  });
  if (q.isLoading) return <p className="px-2.5 py-3 text-[11px] text-muted-foreground">Loading matches…</p>;
  if (q.isError) return <p className="px-2.5 py-3 text-[11px] text-rose-500">Could not load matches: {(q.error as Error).message}</p>;
  const hits = q.data?.hits ?? [];
  if (hits.length === 0)
    return (
      <p className="px-2.5 py-3 text-[11px] text-muted-foreground">
        No matches yet. Monitors check the news wire, CSE announcements and filings every minute; matches already in the feeds when a monitor is
        created appear here without a notification.
      </p>
    );
  return (
    <>
      <ul className="divide-y divide-border/50">
        {hits.map((h) => (
          <HitRow key={h.id} hit={h} onInspect={onInspect} />
        ))}
      </ul>
      {hits.length >= limit && limit < 200 && (
        <button
          type="button"
          onClick={() => setPages((p) => p + 1)}
          className="block w-full border-t border-border py-1.5 text-center text-[10.5px] text-muted-foreground hover:text-foreground"
        >
          Load more
        </button>
      )}
    </>
  );
}
