import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Download, GitCompare, MessageSquarePlus, Send, Trash2, X } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import type { StockQuote } from "@/lib/api";
import { aiApi } from "@/lib/api/ai";
import type { AgentChatMessage } from "@/lib/api/agents";
import { AgentAnswer, LiveTurnView, TurnNote, useAgentAsk } from "@/components/ai/AgentChatParts";
import { PersonaSelect, personaSuggestions, usePersona } from "@/components/ai/PersonaPicker";
import { loadPersona, savePersona } from "@/lib/api/personas";
import { cn } from "@/lib/utils";

interface StockChatPanelProps {
  symbol: string;
  stocks?: StockQuote[];
  onClose?: () => void;
}

const SUGGESTIONS = ["Summarise the latest results", "How is the dividend record?", "Who owns the company?", "What events are coming up?"];

/**
 * Multi-turn stock chat (I2, I7): saved threads per user, grounded and cited, with two-stock compare.
 * Answers run the tool-calling loop, so the model can fetch peers, the market, macro or chart data,
 * and the tool calls stream in while it works.
 */
export function StockChatPanel({ symbol, stocks = [], onClose }: StockChatPanelProps) {
  const qc = useQueryClient();
  const [threadId, setThreadId] = useState<number | null>(null);
  const [input, setInput] = useState("");
  const [compareWith, setCompareWith] = useState("");
  const [showCompare, setShowCompare] = useState(false);
  const [persona, setPersonaState] = useState(loadPersona);
  const personaInfo = usePersona(persona);
  const setPersona = (id: string) => {
    savePersona(id);
    setPersonaState(id);
  };
  const bottomRef = useRef<HTMLDivElement>(null);

  const threadsQ = useQuery({ queryKey: ["ai-threads", symbol], queryFn: () => aiApi.threads(symbol), staleTime: 30_000 });
  const threads = useMemo(() => threadsQ.data?.threads ?? [], [threadsQ.data]);

  useEffect(() => {
    setThreadId(null);
  }, [symbol]);
  const activeId = threadId ?? threads[0]?.id ?? null;

  const threadQ = useQuery({
    queryKey: ["ai-thread", activeId],
    queryFn: () => aiApi.thread(activeId!),
    enabled: activeId !== null,
  });
  const thread = threadQ.data;

  const create = useMutation({
    mutationFn: (symbols: string[]) => aiApi.createThread(symbols),
    onSuccess: (th) => {
      setThreadId(th.id);
      setShowCompare(false);
      setCompareWith("");
      qc.invalidateQueries({ queryKey: ["ai-threads"] });
    },
  });

  const ensureThread = useCallback(async () => {
    if (activeId !== null) return activeId;
    const th = await aiApi.createThread([symbol]);
    setThreadId(th.id);
    return th.id;
  }, [activeId, symbol]);
  const ask = useAgentAsk(ensureThread, persona);

  const remove = useMutation({
    mutationFn: (id: number) => aiApi.deleteThread(id),
    onSuccess: () => {
      setThreadId(null);
      qc.invalidateQueries({ queryKey: ["ai-threads"] });
    },
  });

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [thread?.messages?.length, ask.live?.calls.length, ask.pending]);

  const send = (text?: string) => {
    const q = (text ?? input).trim();
    if (!q || ask.pending) return;
    setInput("");
    void ask.ask(q);
  };

  const compareOptions = useMemo(
    () => stocks.filter((s) => s.symbol !== symbol).map((s) => s.symbol).sort(),
    [stocks, symbol]
  );
  const startCompare = () => {
    const other = compareWith.trim().toUpperCase();
    if (!other) return;
    create.mutate([symbol, other.includes(".") ? other : `${other}.N0000`]);
  };

  const messages = (thread?.messages ?? []) as AgentChatMessage[];

  return (
    <div className="flex h-[380px] shrink-0 flex-col border-t-2 border-sky-500/60 bg-background">
      <div className="flex items-center justify-between gap-2 border-b border-border bg-sky-500/10 px-3 py-1.5">
        <div className="flex min-w-0 items-center gap-2 font-mono text-[11px] font-semibold text-sky-600 dark:text-sky-400">
          <Bot className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate">RESEARCH CHAT · {thread ? thread.symbols.join(" vs ") : symbol}</span>
        </div>
        <div className="flex items-center gap-1.5">
          <PersonaSelect value={persona} onChange={setPersona} disabled={ask.pending} />
          <button
            type="button"
            onClick={() => create.mutate([symbol])}
            disabled={create.isPending}
            className="inline-flex items-center gap-1 border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
          >
            <MessageSquarePlus className="h-3 w-3" /> New
          </button>
          <button
            type="button"
            onClick={() => setShowCompare((v) => !v)}
            className={cn(
              "inline-flex items-center gap-1 border px-1.5 py-0.5 font-mono text-[9.5px]",
              showCompare ? "border-sky-500 text-sky-500" : "border-border bg-card text-muted-foreground hover:text-foreground"
            )}
          >
            <GitCompare className="h-3 w-3" /> Compare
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
          {onClose && (
            <button type="button" onClick={onClose} className="text-muted-foreground hover:text-foreground">
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      {showCompare && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            startCompare();
          }}
          className="flex items-center gap-1.5 border-b border-border bg-muted/30 px-3 py-1"
        >
          <span className="font-mono text-[10px] text-muted-foreground">Compare {symbol} with</span>
          <input
            list="chat-compare-symbols"
            value={compareWith}
            onChange={(e) => setCompareWith(e.target.value)}
            placeholder="e.g. COMB.N0000"
            className="w-40 border border-border bg-card px-1.5 py-0.5 font-mono text-[11px] outline-none focus:border-sky-500"
          />
          <datalist id="chat-compare-symbols">
            {compareOptions.map((s) => (
              <option key={s} value={s} />
            ))}
          </datalist>
          <button
            type="submit"
            disabled={!compareWith.trim() || create.isPending}
            className="border border-sky-500/50 bg-sky-500/10 px-2 py-0.5 font-mono text-[10px] text-sky-600 disabled:opacity-50 dark:text-sky-400"
          >
            Start comparison
          </button>
          {create.isError && <span className="font-mono text-[10px] text-rose-500">{(create.error as Error).message}</span>}
        </form>
      )}

      <div className="flex min-h-0 flex-1">
        <div className="hidden w-[190px] shrink-0 overflow-y-auto border-r border-border md:block">
          {threadsQ.isLoading ? (
            <div className="space-y-1 p-2">
              <Skeleton className="h-6 w-full" />
              <Skeleton className="h-6 w-full" />
            </div>
          ) : threads.length === 0 ? (
            <div className="p-2 font-mono text-[10px] text-muted-foreground">
              No saved chats for {symbol} yet. Questions you ask are saved here.
            </div>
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
                  Answers use only stored data on {thread ? thread.symbols.join(" and ") : symbol} (filings, valuation,
                  ownership, dividends, events, announcements, tagged news). With an AI model the answer can also call
                  read-only tools (peers, market, macro, chart technicals, your portfolio) and cites every fact and tool
                  result used. AI answers are not financial advice.
                </p>
                {personaInfo && (
                  <p className="text-sky-600 dark:text-sky-400">
                    {personaInfo.name}: {personaInfo.description}
                  </p>
                )}
                <div className="flex flex-wrap gap-1">
                  {personaSuggestions(personaInfo, SUGGESTIONS, symbol).map((q) => (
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
              placeholder={`Ask about ${thread ? thread.symbols.join(" vs ") : symbol}…`}
              className="flex-1 border border-border bg-card px-2 py-1 font-mono text-xs text-foreground outline-none focus:border-sky-500"
            />
            <button
              type="submit"
              disabled={ask.pending || !input.trim()}
              className="inline-flex items-center gap-1 bg-sky-500 px-3 py-1 font-mono text-xs font-semibold text-white hover:bg-sky-600 disabled:opacity-50"
            >
              <Send className="h-3 w-3" /> Send
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}
