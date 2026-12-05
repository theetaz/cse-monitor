import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, Globe2, MessageSquarePlus, Send, Square, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { aiApi } from "@/lib/api/ai";
import { agentsApi, hasBYOK, type AgentChatMessage } from "@/lib/api/agents";
import { loadLLMConfig } from "@/lib/llmConfig";
import { AgentAnswer, LiveTurnView, TurnNote, useAgentAsk } from "@/components/ai/AgentChatParts";
import { PersonaSelect, personaSuggestions, usePersona } from "@/components/ai/PersonaPicker";
import { loadPersona, savePersona } from "@/lib/api/personas";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

// Market-wide research chat (roadmap 3.2): grounded in the market fact pack (indices, breadth,
// movers, foreign flow, macro and today's events) and able to call every read-only tool,
// including the user's own portfolios and watchlists.

/** Starter questions, in the UI language. */
const suggestions = () => [
  t("ai.suggest.lastSession"),
  t("ai.suggest.sectors"),
  t("ai.suggest.holdings"),
  t("ai.suggest.events"),
  t("ai.suggest.banksPe"),
  t("ai.suggest.foreign"),
];

function modelLabel(): { text: string; byok: boolean } {
  const cfg = loadLLMConfig();
  const byok = hasBYOK(cfg);
  return byok ? { text: `BYOK · ${cfg.model}`, byok } : { text: t("ai.serverOrLookup"), byok };
}

interface MarketChatPanelProps {
  className?: string;
  /** Controlled persona ("" = general); uncontrolled panels remember the last choice. */
  persona?: string;
  onPersonaChange?: (id: string) => void;
}

export function MarketChatPanel({ className, persona: personaProp, onPersonaChange }: MarketChatPanelProps) {
  const qc = useQueryClient();
  const [ownPersona, setOwnPersona] = useState(loadPersona);
  const persona = personaProp ?? ownPersona;
  const setPersona = (id: string) => {
    savePersona(id);
    if (onPersonaChange) onPersonaChange(id);
    else setOwnPersona(id);
  };
  const personaInfo = usePersona(persona);
  const [threadId, setThreadId] = useState<number | null>(null);
  const [input, setInput] = useState("");
  const bottomRef = useRef<HTMLDivElement>(null);
  const model = useMemo(modelLabel, []);

  const threadsQ = useQuery({ queryKey: ["ai-threads", "market"], queryFn: agentsApi.marketThreads, staleTime: 30_000 });
  const threads = useMemo(() => threadsQ.data?.threads ?? [], [threadsQ.data]);
  const activeId = threadId ?? threads[0]?.id ?? null;

  const threadQ = useQuery({
    queryKey: ["ai-thread", activeId],
    queryFn: () => agentsApi.thread(activeId!),
    enabled: activeId !== null,
  });
  const thread = threadQ.data;

  const create = useMutation({
    mutationFn: () => agentsApi.createMarketThread(),
    onSuccess: (th) => {
      setThreadId(th.id);
      qc.invalidateQueries({ queryKey: ["ai-threads"] });
    },
  });
  const remove = useMutation({
    mutationFn: (id: number) => aiApi.deleteThread(id),
    onSuccess: () => {
      setThreadId(null);
      qc.invalidateQueries({ queryKey: ["ai-threads"] });
    },
  });

  const ensureThread = useCallback(async () => {
    if (activeId !== null) return activeId;
    const th = await agentsApi.createMarketThread();
    setThreadId(th.id);
    return th.id;
  }, [activeId]);
  const ask = useAgentAsk(ensureThread, persona);

  const messages = (thread?.messages ?? []) as AgentChatMessage[];
  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [messages.length, ask.live?.calls.length, ask.pending]);

  const send = (text?: string) => {
    const q = (text ?? input).trim();
    if (!q || ask.pending) return;
    setInput("");
    void ask.ask(q);
  };

  return (
    <div className={cn("flex min-h-0 flex-col border border-border bg-background", className)}>
      <div className="flex items-center justify-between gap-2 border-b border-border bg-sky-500/10 px-3 py-1.5">
        <div className="flex min-w-0 items-center gap-2 font-mono text-[11px] font-semibold text-sky-600 dark:text-sky-400">
          <Globe2 className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate">{t("ai.marketTitle", { thread: thread?.title ?? t("ai.cse") })}</span>
        </div>
        <div className="flex items-center gap-1.5">
          <PersonaSelect value={persona} onChange={setPersona} disabled={ask.pending} />
          <Badge variant={model.byok ? "positive" : "outline"} title={t("ai.setKey")}>
            {model.text}
          </Badge>
          <button
            type="button"
            onClick={() => create.mutate()}
            disabled={create.isPending}
            className="inline-flex items-center gap-1 border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
          >
            <MessageSquarePlus className="h-3 w-3" />{" "}{t("workflows.new")}</button>
          {activeId !== null && (
            <>
              <a
                href={aiApi.exportURL(activeId)}
                download
                className="inline-flex items-center gap-1 border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
                title={t("ai.download")}
              >
                <Download className="h-3 w-3" /> .md
              </a>
              <button
                type="button"
                onClick={() => remove.mutate(activeId)}
                className="p-0.5 text-muted-foreground hover:text-rose-500"
                title={t("ai.deleteChat")}
              >
                <Trash2 className="h-3 w-3" />
              </button>
            </>
          )}
        </div>
      </div>

      <div className="flex min-h-0 flex-1">
        <div className="hidden w-[200px] shrink-0 overflow-y-auto border-r border-border md:block">
          {threadsQ.isLoading ? (
            <div className="space-y-1 p-2">
              <Skeleton className="h-6 w-full" />
              <Skeleton className="h-6 w-full" />
            </div>
          ) : threadsQ.isError ? (
            <div className="p-2 font-mono text-[10px] text-rose-500">{(threadsQ.error as Error).message}</div>
          ) : threads.length === 0 ? (
            <div className="p-2 font-mono text-[10px] text-muted-foreground">{t("ai.noMarketChats")}</div>
          ) : (
            threads.map((tx) => (
              <button
                key={tx.id}
                type="button"
                onClick={() => setThreadId(tx.id)}
                className={cn(
                  "block w-full border-b border-border/50 px-2 py-1.5 text-left hover:bg-muted/40",
                  tx.id === activeId ? "bg-sky-500/10" : ""
                )}
              >
                <div className="truncate text-[11px] font-medium text-foreground">{tx.title}</div>
                <div className="font-mono text-[9px] text-muted-foreground">{t("ai.msgs", { count: tx.messageCount, updated: tx.updatedAt.slice(0, 10) })}</div>
              </button>
            ))
          )}
        </div>

        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex-1 space-y-2 overflow-y-auto p-2.5 text-xs">
            {threadQ.isLoading && activeId !== null ? (
              <Skeleton className="h-16 w-2/3" />
            ) : messages.length === 0 && !ask.pending ? (
              <div className="space-y-2 font-mono text-[11px] text-muted-foreground">
                <p>{t("ai.marketIntro")}<span className="text-sky-600 dark:text-sky-400">F#</span>{" "}{t("ai.preloaded")}<span className="text-sky-600 dark:text-sky-400">T#</span>{" "}{t("ai.toolResults")}</p>
                <p>{t("ai.noModel")}</p>
                {personaInfo && (
                  <p className="text-sky-600 dark:text-sky-400">{t("ai.personaLine", { name: personaInfo.name, description: personaInfo.description, tools: personaInfo.tools.slice(0, 3).join(", "), template: personaInfo.template.join(" / ") })}</p>
                )}
                <div className="flex flex-wrap gap-1">
                  {personaSuggestions(personaInfo, suggestions()).map((q) => (
                    <button
                      key={q}
                      type="button"
                      onClick={() => send(q)}
                      className="border border-border bg-card px-1.5 py-0.5 text-[10px] text-muted-foreground hover:text-foreground"
                    >
                      {q}
                    </button>
                  ))}
                </div>
              </div>
            ) : (
              messages.map((m) =>
                m.role === "user" ? (
                  <div
                    key={m.id}
                    className="ml-auto max-w-[85%] whitespace-pre-line border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-foreground"
                  >
                    {m.content}
                  </div>
                ) : (
                  <AgentAnswer key={m.id} m={m} />
                )
              )
            )}
            {ask.live && <LiveTurnView live={ask.live} />}
            {ask.error && <div className="font-mono text-[11px] text-rose-500">{ask.error}</div>}
            {!ask.pending && <TurnNote turn={ask.last} />}
            <div ref={bottomRef} />
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              send();
            }}
            className="flex items-center gap-1.5 border-t border-border p-1.5"
          >
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              maxLength={2000}
              placeholder={t("ai.askMarket")}
              className="flex-1 border border-border bg-card px-2 py-1 font-mono text-xs text-foreground outline-none focus:border-sky-500"
            />
            {ask.pending ? (
              <button
                type="button"
                onClick={ask.cancel}
                className="inline-flex items-center gap-1 border border-border bg-card px-3 py-1 font-mono text-xs text-muted-foreground hover:text-foreground"
              >
                <Square className="h-3 w-3" />{" "}{t("ai.stop")}</button>
            ) : (
              <button
                type="submit"
                disabled={!input.trim()}
                className="inline-flex items-center gap-1 bg-sky-500 px-3 py-1 font-mono text-xs font-semibold text-white hover:bg-sky-600 disabled:opacity-50"
              >
                <Send className="h-3 w-3" />{" "}{t("ai.send")}</button>
            )}
          </form>
        </div>
      </div>
    </div>
  );
}
