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

// Market-wide research chat (roadmap 3.2): grounded in the market fact pack (indices, breadth,
// movers, foreign flow, macro and today's events) and able to call every read-only tool,
// including the user's own portfolios and watchlists.

const SUGGESTIONS = [
  "How did the market do in the last session?",
  "Which sectors led and lagged, and on what turnover?",
  "How are my holdings doing today?",
  "What events are coming up for my watchlist?",
  "Screen for banks with a P/E below 6",
  "Is foreign money flowing in or out?",
];

function modelLabel(): { text: string; byok: boolean } {
  const cfg = loadLLMConfig();
  const byok = hasBYOK(cfg);
  return byok ? { text: `BYOK · ${cfg.model}`, byok } : { text: "Server model or fact lookup", byok };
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
          <span className="truncate">MARKET CHAT · {thread?.title ?? "Colombo Stock Exchange"}</span>
        </div>
        <div className="flex items-center gap-1.5">
          <PersonaSelect value={persona} onChange={setPersona} disabled={ask.pending} />
          <Badge variant={model.byok ? "positive" : "outline"} title="Set a key under Personas → Configure BYOK LLM">
            {model.text}
          </Badge>
          <button
            type="button"
            onClick={() => create.mutate()}
            disabled={create.isPending}
            className="inline-flex items-center gap-1 border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
          >
            <MessageSquarePlus className="h-3 w-3" /> New
          </button>
          {activeId !== null && (
            <>
              <a
                href={aiApi.exportURL(activeId)}
                download
                className="inline-flex items-center gap-1 border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
                title="Download this conversation as Markdown with its cited sources"
              >
                <Download className="h-3 w-3" /> .md
              </a>
              <button
                type="button"
                onClick={() => remove.mutate(activeId)}
                className="p-0.5 text-muted-foreground hover:text-rose-500"
                title="Delete this conversation"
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
            <div className="p-2 font-mono text-[10px] text-muted-foreground">No market chats yet. Questions you ask are saved here.</div>
          ) : (
            threads.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setThreadId(t.id)}
                className={cn(
                  "block w-full border-b border-border/50 px-2 py-1.5 text-left hover:bg-muted/40",
                  t.id === activeId ? "bg-sky-500/10" : ""
                )}
              >
                <div className="truncate text-[11px] font-medium text-foreground">{t.title}</div>
                <div className="font-mono text-[9px] text-muted-foreground">
                  {t.messageCount} msgs · {t.updatedAt.slice(0, 10)}
                </div>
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
                <p>
                  Ask about the whole market. Answers start from the latest session (indices, breadth, movers, foreign flow,
                  macro and today&apos;s events) and, with an AI model, call read-only tools for stocks, screens, financials,
                  ownership, news, chart technicals and your own portfolios and watchlists. Every number is cited:{" "}
                  <span className="text-sky-600 dark:text-sky-400">F#</span> for preloaded facts,{" "}
                  <span className="text-sky-600 dark:text-sky-400">T#</span> for tool results.
                </p>
                <p>Without a model the answer is a labelled lookup of the stored facts. AI answers are not financial advice.</p>
                {personaInfo && (
                  <p className="text-sky-600 dark:text-sky-400">
                    {personaInfo.name}: {personaInfo.description} Starts with {personaInfo.tools.slice(0, 3).join(", ")}; answers
                    under {personaInfo.template.join(" / ")}.
                  </p>
                )}
                <div className="flex flex-wrap gap-1">
                  {personaSuggestions(personaInfo, SUGGESTIONS).map((q) => (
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
              placeholder="Ask about the market, sectors, macro, or your portfolio…"
              className="flex-1 border border-border bg-card px-2 py-1 font-mono text-xs text-foreground outline-none focus:border-sky-500"
            />
            {ask.pending ? (
              <button
                type="button"
                onClick={ask.cancel}
                className="inline-flex items-center gap-1 border border-border bg-card px-3 py-1 font-mono text-xs text-muted-foreground hover:text-foreground"
              >
                <Square className="h-3 w-3" /> Stop
              </button>
            ) : (
              <button
                type="submit"
                disabled={!input.trim()}
                className="inline-flex items-center gap-1 bg-sky-500 px-3 py-1 font-mono text-xs font-semibold text-white hover:bg-sky-600 disabled:opacity-50"
              >
                <Send className="h-3 w-3" /> Send
              </button>
            )}
          </form>
        </div>
      </div>
    </div>
  );
}
