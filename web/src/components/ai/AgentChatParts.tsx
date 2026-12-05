import { useCallback, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, ChevronDown, ChevronRight, Loader2, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { GroundedText } from "@/components/ai/GroundedText";
import {
  agentLLMConfig,
  agentsApi,
  citableFacts,
  type AgentChatMessage,
  type AgentStreamEvent,
  type AgentTurn,
  type ToolCallRecord,
} from "@/lib/api/agents";
import { usePersona } from "@/components/ai/PersonaPicker";
import { cn } from "@/lib/utils";

// Shared pieces of the tool-calling chat (roadmap 3.2): the streaming ask hook, the tool-call
// trace and the labelled answer bubble. Used by the stock chat and the market-wide chat.

export const AI_DISCLAIMER = "AI-generated from cited data. Not financial advice.";

function argsText(args: unknown): string {
  if (!args || typeof args !== "object") return "";
  return Object.entries(args as Record<string, unknown>)
    .map(([k, v]) => `${k}=${Array.isArray(v) ? v.join(",") : typeof v === "object" ? JSON.stringify(v) : String(v)}`)
    .join(" ");
}

/** The tools an answer called, in order, with their citation ids. */
export function ToolTrace({
  calls,
  running,
  defaultOpen = false,
  className,
}: {
  calls: ToolCallRecord[];
  running?: Set<string>;
  defaultOpen?: boolean;
  className?: string;
}) {
  const [open, setOpen] = useState(defaultOpen);
  if (calls.length === 0) return null;
  const failed = calls.filter((c) => c.error).length;
  return (
    <div className={cn("border border-border/70 bg-muted/20 font-mono text-[10px]", className)}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center gap-1.5 px-1.5 py-0.5 text-left text-muted-foreground hover:text-foreground"
      >
        {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        <Wrench className="h-3 w-3" />
        <span>
          {calls.length} tool call{calls.length === 1 ? "" : "s"}
          {failed > 0 && <span className="text-rose-500"> · {failed} failed</span>}
          {running && running.size > 0 && <span className="text-sky-500"> · running…</span>}
        </span>
      </button>
      {open && (
        <div className="divide-y divide-border/50 border-t border-border/60">
          {calls.map((c) => {
            const isRunning = running?.has(c.ref);
            return (
              <div key={c.ref} className="grid grid-cols-[28px_14px_minmax(0,1fr)_auto] items-start gap-1.5 px-1.5 py-0.5">
                <span className="text-sky-600 dark:text-sky-400">{c.ref}</span>
                {isRunning ? (
                  <Loader2 className="mt-[1px] h-3 w-3 animate-spin text-sky-500" />
                ) : c.error ? (
                  <AlertTriangle className="mt-[1px] h-3 w-3 text-rose-500" />
                ) : (
                  <CheckCircle2 className="mt-[1px] h-3 w-3 text-emerald-500" />
                )}
                <span className="min-w-0">
                  <span className="text-foreground">{c.name}</span>{" "}
                  <span className="break-all text-muted-foreground">{argsText(c.args)}</span>
                  {c.error && <span className="block text-rose-500">{c.error}</span>}
                  {c.truncated && <span className="block text-amber-600 dark:text-amber-400">result truncated for the model</span>}
                </span>
                <span className="whitespace-nowrap text-muted-foreground">
                  {isRunning ? "" : `${c.durationMs} ms · ${(c.chars / 1000).toFixed(1)}k`}
                </span>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

function answerLabel(m: AgentChatMessage): string {
  if (!m.usedLlm) return "Fact lookup (no AI)";
  return m.toolCalls && m.toolCalls.length > 0 ? "AI answer (with tools)" : "AI answer";
}

/** A stored assistant answer: label, model, cited facts and tool results, and the tool trace. */
export function AgentAnswer({ m }: { m: AgentChatMessage }) {
  const facts = citableFacts(m.citations, m.toolCalls);
  const cited = (m.citations || []).length;
  const persona = usePersona(m.persona);
  return (
    <div className="max-w-[94%] space-y-1 border border-border bg-card px-2.5 py-1.5">
      <div className="flex flex-wrap items-center gap-1.5 font-mono text-[9px] text-muted-foreground">
        <Badge variant={m.usedLlm ? "sky" : "outline"}>{answerLabel(m)}</Badge>
        {m.persona && (
          <Badge variant="outline" title={persona?.description}>
            {persona?.name ?? m.persona}
          </Badge>
        )}
        {m.model && <span>{m.model}</span>}
        <span>
          · {cited} source{cited === 1 ? "" : "s"} cited
        </span>
      </div>
      <GroundedText text={m.content} facts={facts} />
      {m.toolCalls && m.toolCalls.length > 0 && <ToolTrace calls={m.toolCalls} />}
      {m.usedLlm && <div className="font-mono text-[9px] text-muted-foreground">{AI_DISCLAIMER}</div>}
    </div>
  );
}

export interface LiveTurn {
  question: string;
  calls: ToolCallRecord[];
  running: Set<string>;
  step: number;
  notice?: string;
  usesModel?: boolean;
  model?: string;
  /** Reply text streamed so far in the current model step (cleared when the step calls tools). */
  draft: string;
  draftStep: number;
  persona?: string;
}

/** In-flight question with the tools being called. */
export function LiveTurnView({ live }: { live: LiveTurn }) {
  const persona = usePersona(live.persona);
  return (
    <>
      <div className="ml-auto max-w-[85%] whitespace-pre-line border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 opacity-80">
        {live.question}
      </div>
      <div className="max-w-[94%] space-y-1 border border-sky-500/30 bg-sky-500/5 px-2.5 py-1.5 font-mono text-[10.5px] text-sky-600 dark:text-sky-400">
        <div className="flex items-center gap-1.5">
          <Loader2 className="h-3 w-3 animate-spin" />
          {live.usesModel === false
            ? "No AI model configured: looking up the stored facts…"
            : live.draft
              ? `Writing the answer${live.model ? ` (${live.model})` : ""}…`
              : live.calls.length === 0
                ? `Thinking${live.model ? ` (${live.model})` : ""}…`
                : `Step ${live.step}: calling tools…`}
        </div>
        {live.calls.length > 0 && <ToolTrace calls={live.calls} running={live.running} defaultOpen={!live.draft} />}
        {live.notice && <div className="text-amber-600 dark:text-amber-400">{live.notice}</div>}
      </div>
      {live.draft && (
        <div className="max-w-[94%] space-y-1 border border-border bg-card px-2.5 py-1.5">
          <div className="flex flex-wrap items-center gap-1.5 font-mono text-[9px] text-muted-foreground">
            <Badge variant="sky">{live.calls.length > 0 ? "AI answer (with tools)" : "AI answer"}</Badge>
            {persona && <Badge variant="outline">{persona.name}</Badge>}
            {live.model && <span>{live.model}</span>}
            <span className="text-sky-600 dark:text-sky-400">· writing…</span>
          </div>
          <div className="whitespace-pre-line text-foreground">{live.draft}</div>
          <div className="font-mono text-[9px] text-muted-foreground">
            {AI_DISCLAIMER} Cited sources are linked when the answer is saved.
          </div>
        </div>
      )}
    </>
  );
}

/**
 * Streams a question into a thread. ensureThread returns the thread to ask in (creating one when
 * needed); persona selects a persona agent ("" = general); the stored turn invalidates the thread
 * queries when done.
 */
export function useAgentAsk(ensureThread: () => Promise<number>, persona = "") {
  const qc = useQueryClient();
  const [live, setLive] = useState<LiveTurn | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [last, setLast] = useState<AgentTurn | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  const ask = useCallback(
    async (question: string) => {
      const q = question.trim();
      if (!q || live) return;
      setError(null);
      setLast(null);
      const turn: LiveTurn = { question: q, calls: [], running: new Set(), step: 0, draft: "", draftStep: 0, persona };
      setLive(turn);
      const ctrl = new AbortController();
      abortRef.current = ctrl;
      let threadId: number | null = null;
      try {
        threadId = await ensureThread();
        const onEvent = (e: AgentStreamEvent) => {
          setLive((cur) => {
            if (!cur) return cur;
            const next: LiveTurn = { ...cur, calls: [...cur.calls], running: new Set(cur.running) };
            switch (e.type) {
              case "start":
                next.usesModel = e.usesModel;
                next.model = e.model;
                break;
              case "step":
                next.step = e.step;
                break;
              case "tool_call":
                next.calls.push(e.call);
                next.running.add(e.call.ref);
                next.draft = ""; // text written before a tool call is not the answer
                break;
              case "delta":
                next.draft = e.step === cur.draftStep ? cur.draft + e.text : e.text;
                next.draftStep = e.step;
                break;
              case "tool_result": {
                const i = next.calls.findIndex((c) => c.ref === e.call.ref);
                if (i >= 0) next.calls[i] = e.call;
                else next.calls.push(e.call);
                next.running.delete(e.call.ref);
                break;
              }
              case "notice":
                next.notice = e.message;
                break;
            }
            return next;
          });
        };
        const res = await agentsApi.streamChat(threadId, q, agentLLMConfig(), onEvent, ctrl.signal, persona);
        setLast(res);
      } catch (err) {
        if (!ctrl.signal.aborted) setError((err as Error).message);
      } finally {
        abortRef.current = null;
        if (threadId !== null) {
          await qc.invalidateQueries({ queryKey: ["ai-thread", threadId] });
          qc.invalidateQueries({ queryKey: ["ai-threads"] });
        }
        setLive(null);
      }
    },
    [ensureThread, live, qc, persona]
  );

  const cancel = useCallback(() => abortRef.current?.abort(), []);

  return { ask, cancel, live, error, last, pending: live !== null };
}

/** Explains how the last answer was produced (no key, no tool support, limits reached). */
export function TurnNote({ turn }: { turn: AgentTurn | null }) {
  if (!turn) return null;
  const notes: string[] = [];
  if (turn.reason) notes.push(turn.reason);
  if (turn.stoppedBy === "step_limit") notes.push(`Tool step limit reached after ${turn.steps - 1} steps; answered from the data gathered.`);
  if (turn.stoppedBy === "token_budget")
    notes.push(`Token budget of ${turn.tokenBudget.toLocaleString()} reached; answered from the data gathered.`);
  if (turn.unknownCitations && turn.unknownCitations.length > 0)
    notes.push(`The model cited ids that do not exist (${turn.unknownCitations.join(", ")}); they are struck through.`);
  if (notes.length === 0) return null;
  return (
    <div className="space-y-0.5 font-mono text-[10px] text-amber-600 dark:text-amber-400">
      {notes.map((n) => (
        <div key={n}>{n}</div>
      ))}
    </div>
  );
}
