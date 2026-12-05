import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellRing, CalendarClock, Newspaper, RefreshCw, Save, Sunrise } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { FactList, GroundedText } from "@/components/ai/GroundedText";
import { agentLLMConfig, agentsApi, onBriefLink, takePendingBrief, type BriefKind, type BriefSettings } from "@/lib/api/agents";
import { cn } from "@/lib/utils";

// Morning brief and end-of-day news digest (roadmap 3.5): per-user opt-in and schedule, stored
// history, and a viewer with the cited facts. Scheduled briefs arrive in the notification centre
// (and as a push notification when enabled) and link here with ?brief=ID.

const KIND_META: Record<BriefKind, { label: string; icon: typeof Sunrise }> = {
  morning: { label: "Morning brief", icon: Sunrise },
  digest: { label: "News digest", icon: Newspaper },
};

function Toggle({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <label className="flex cursor-pointer items-center gap-1.5 text-[11px]">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="accent-sky-500" />
      {label}
    </label>
  );
}

function SettingsCard() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["ai-brief-settings"], queryFn: agentsApi.briefSettings, staleTime: 60_000 });
  const [draft, setDraft] = useState<BriefSettings | null>(null);
  useEffect(() => {
    if (q.data) setDraft(q.data.settings);
  }, [q.data]);
  const save = useMutation({
    mutationFn: (s: BriefSettings) => agentsApi.saveBriefSettings(s),
    onSuccess: (v) => {
      qc.setQueryData(["ai-brief-settings"], v);
      setDraft(v.settings);
    },
  });
  if (q.isLoading || !draft) return <Skeleton className="h-28 w-full" />;
  if (q.isError) return <div className="font-mono text-[10.5px] text-rose-500">{(q.error as Error).message}</div>;
  const sched = q.data!.schedule;
  const push = q.data!.push;
  const dirty = JSON.stringify(draft) !== JSON.stringify(q.data!.settings);
  const set = (patch: Partial<BriefSettings>) => setDraft({ ...draft, ...patch });
  return (
    <div className="space-y-1.5 border border-border bg-card p-2">
      <div className="flex items-center gap-1.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
        <CalendarClock className="h-3 w-3" /> Schedule · Colombo time · trading days
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)_104px] items-center gap-x-2 gap-y-1">
        <Toggle checked={draft.morningEnabled} onChange={(v) => set({ morningEnabled: v })} label="Morning brief" />
        <input
          type="time"
          value={draft.morningTime}
          min={sched.morning.earliest}
          max={sched.morning.latest}
          onChange={(e) => set({ morningTime: e.target.value })}
          className="border border-border bg-background px-1 py-0.5 font-mono text-[11px]"
        />
        <Toggle checked={draft.digestEnabled} onChange={(v) => set({ digestEnabled: v })} label="News digest" />
        <input
          type="time"
          value={draft.digestTime}
          min={sched.digest.earliest}
          max={sched.digest.latest}
          onChange={(e) => set({ digestTime: e.target.value })}
          className="border border-border bg-background px-1 py-0.5 font-mono text-[11px]"
        />
      </div>
      <Toggle checked={draft.push} onChange={(v) => set({ push: v })} label="Also send a push notification" />
      {draft.push && push && !push.enabled && (
        <div className="font-mono text-[9.5px] text-amber-600 dark:text-amber-400">
          Push is not available on this server{push.reason ? `: ${push.reason}` : ""}. Briefs still arrive in the notification centre.
        </div>
      )}
      <div className="font-mono text-[9.5px] leading-snug text-muted-foreground">
        Morning {sched.morning.earliest}–{sched.morning.latest} · digest {sched.digest.earliest}–{sched.digest.latest}.{" "}
        {sched.usesServerModel ? "Written by the server's AI model." : sched.note}
      </div>
      {save.isError && <div className="font-mono text-[10px] text-rose-500">{(save.error as Error).message}</div>}
      <Button size="xs" variant={dirty ? "agent" : "outline"} disabled={!dirty || save.isPending} onClick={() => save.mutate(draft)}>
        <Save className="h-3 w-3" /> {save.isPending ? "Saving…" : dirty ? "Save schedule" : "Saved"}
      </Button>
    </div>
  );
}

export function BriefsPanel({ className }: { className?: string }) {
  const qc = useQueryClient();
  const [selected, setSelected] = useState<number | null>(() => takePendingBrief());
  const [kind, setKind] = useState<BriefKind | "all">("all");
  const [activeFact, setActiveFact] = useState<string | null>(null);

  useEffect(() => onBriefLink((id) => setSelected(takePendingBrief() ?? id)), []);

  const listQ = useQuery({
    queryKey: ["ai-briefs", kind],
    queryFn: () => agentsApi.briefs(kind === "all" ? undefined : kind),
    staleTime: 60_000,
  });
  const briefs = useMemo(() => listQ.data?.briefs ?? [], [listQ.data]);
  const activeId = selected ?? briefs[0]?.id ?? null;
  const briefQ = useQuery({ queryKey: ["ai-brief", activeId], queryFn: () => agentsApi.brief(activeId!), enabled: activeId !== null });

  const generate = useMutation({
    mutationFn: (k: BriefKind) => agentsApi.generateBrief(k, agentLLMConfig(), false),
    onSuccess: (res) => {
      qc.setQueryData(["ai-brief", res.brief.id], res);
      setSelected(res.brief.id);
      qc.invalidateQueries({ queryKey: ["ai-briefs"] });
    },
  });

  const data = briefQ.data;
  const sum = data?.summary;
  const cited = useMemo(() => new Set((sum?.citations ?? []).map((f) => f.id)), [sum]);

  return (
    <div className={cn("grid min-h-0 grid-cols-1 gap-2.5 lg:grid-cols-[270px_minmax(0,1fr)] 2xl:grid-cols-[270px_minmax(0,1fr)_340px]", className)}>
      <div className="flex min-h-0 flex-col gap-2">
        <SettingsCard />
        <div className="grid grid-cols-2 gap-1.5">
          {(Object.keys(KIND_META) as BriefKind[]).map((k) => {
            const Icon = KIND_META[k].icon;
            return (
              <Button key={k} size="xs" variant="agent" disabled={generate.isPending} onClick={() => generate.mutate(k)}>
                {generate.isPending && generate.variables === k ? <RefreshCw className="h-3 w-3 animate-spin" /> : <Icon className="h-3 w-3" />}
                {k === "morning" ? "Brief now" : "Digest now"}
              </Button>
            );
          })}
        </div>
        {generate.isError && <div className="font-mono text-[10px] text-rose-500">{(generate.error as Error).message}</div>}
        <div className="flex min-h-0 flex-1 flex-col border border-border">
          <div className="flex items-center gap-1 border-b border-border bg-muted/30 px-1.5 py-1 font-mono text-[9.5px]">
            {(["all", "morning", "digest"] as const).map((k) => (
              <button
                key={k}
                type="button"
                onClick={() => setKind(k)}
                className={cn(
                  "border px-1.5 py-0.5 uppercase",
                  kind === k ? "border-sky-500 text-sky-600 dark:text-sky-400" : "border-transparent text-muted-foreground hover:text-foreground"
                )}
              >
                {k === "all" ? "All" : KIND_META[k].label}
              </button>
            ))}
          </div>
          <div className="min-h-[120px] flex-1 overflow-y-auto">
            {listQ.isLoading ? (
              <div className="space-y-1 p-2">
                <Skeleton className="h-7 w-full" />
                <Skeleton className="h-7 w-full" />
              </div>
            ) : listQ.isError ? (
              <div className="p-2 font-mono text-[10px] text-rose-500">{(listQ.error as Error).message}</div>
            ) : briefs.length === 0 ? (
              <div className="p-2 font-mono text-[10px] text-muted-foreground">
                No briefs yet. Turn on the schedule above, or press &quot;Brief now&quot; to build today&apos;s.
              </div>
            ) : (
              briefs.map((b) => {
                const Icon = KIND_META[b.kind]?.icon ?? Sunrise;
                return (
                  <button
                    key={b.id}
                    type="button"
                    onClick={() => setSelected(b.id)}
                    className={cn(
                      "flex w-full items-start gap-1.5 border-b border-border/50 px-2 py-1.5 text-left hover:bg-muted/40",
                      b.id === activeId ? "bg-sky-500/10" : ""
                    )}
                  >
                    <Icon className="mt-0.5 h-3 w-3 shrink-0 text-amber-500" />
                    <span className="min-w-0">
                      <span className="block truncate text-[11px] font-medium text-foreground">{b.title}</span>
                      <span className="font-mono text-[9px] text-muted-foreground">
                        {b.usedLlm ? "AI" : "structured"} · {b.trigger} · {b.createdAt.slice(11, 16)}
                      </span>
                    </span>
                  </button>
                );
              })
            )}
          </div>
        </div>
      </div>

      <div className="flex min-h-[420px] min-w-0 flex-col border border-border bg-card">
        {activeId === null ? (
          <div className="flex flex-1 items-center justify-center p-6 text-center font-mono text-[11px] text-muted-foreground">
            <div className="space-y-1">
              <BellRing className="mx-auto h-5 w-5" />
              <p>The morning brief covers overnight macro, the last session, movers, foreign flow, today&apos;s events and news on your holdings and watchlist.</p>
              <p>The digest wraps up the day&apos;s announcements and news after the close.</p>
            </div>
          </div>
        ) : briefQ.isLoading ? (
          <div className="space-y-2 p-3">
            <Skeleton className="h-5 w-1/2" />
            <Skeleton className="h-32 w-full" />
          </div>
        ) : briefQ.isError ? (
          <div className="p-3 font-mono text-[11px] text-rose-500">{(briefQ.error as Error).message}</div>
        ) : data && sum ? (
          <>
            <div className="flex flex-wrap items-center gap-1.5 border-b border-border px-3 py-1.5">
              <span className="text-xs font-semibold">{data.brief.title}</span>
              <Badge variant={sum.usedLlm ? "sky" : "outline"}>{sum.label}</Badge>
              {sum.model && <span className="font-mono text-[9.5px] text-muted-foreground">{sum.model}</span>}
              <span className="ml-auto font-mono text-[9.5px] text-muted-foreground">
                {sum.citations.length} of {sum.facts.length} facts cited · built {data.brief.createdAt.slice(0, 16).replace("T", " ")}
              </span>
            </div>
            <div className="flex-1 space-y-2 overflow-y-auto p-3">
              {sum.reason && <div className="font-mono text-[10px] text-amber-600 dark:text-amber-400">{sum.reason}</div>}
              <GroundedText text={sum.text} facts={sum.facts} activeFact={activeFact} onCite={setActiveFact} />
              {sum.usedLlm && sum.gaps && sum.gaps.length > 0 && (
                <div className="font-mono text-[10px] text-muted-foreground">
                  Not available: {sum.gaps.join("; ")}
                </div>
              )}
              <div className="border-t border-border pt-1.5 font-mono text-[9.5px] text-muted-foreground">{sum.disclaimer}</div>
              <div className="2xl:hidden">
                <FactList facts={sum.facts} cited={cited} activeFact={activeFact} onSelect={setActiveFact} />
              </div>
            </div>
          </>
        ) : null}
      </div>

      <div className="hidden min-h-0 flex-col border border-border 2xl:flex">
        <div className="border-b border-border bg-muted/30 px-2 py-1 font-mono text-[9.5px] font-semibold uppercase tracking-wider text-muted-foreground">
          Evidence
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto p-1.5">
          {sum ? (
            <FactList facts={sum.facts} cited={cited} activeFact={activeFact} onSelect={setActiveFact} />
          ) : (
            <div className="font-mono text-[10px] text-muted-foreground">Facts behind the selected brief appear here.</div>
          )}
        </div>
      </div>
    </div>
  );
}
