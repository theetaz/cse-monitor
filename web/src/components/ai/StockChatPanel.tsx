import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Download, GitCompare, MessageSquarePlus, Send, Trash2, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import type { StockQuote } from "@/lib/api";
import { aiApi, type ChatMessage } from "@/lib/api/ai";
import { loadLLMConfig } from "@/lib/llmConfig";
import { GroundedText } from "@/components/ai/GroundedText";
import { cn } from "@/lib/utils";

interface StockChatPanelProps {
  symbol: string;
  stocks?: StockQuote[];
  onClose?: () => void;
}

const SUGGESTIONS = ["Summarise the latest results", "How is the dividend record?", "Who owns the company?", "What events are coming up?"];

function AnswerBubble({ m }: { m: ChatMessage }) {
  const cites = m.citations || [];
  return (
    <div className="max-w-[94%] border border-border bg-card px-2.5 py-1.5">
      <div className="mb-1 flex flex-wrap items-center gap-1.5 font-mono text-[9px] text-muted-foreground">
        <Badge variant={m.usedLlm ? "sky" : "outline"}>{m.usedLlm ? "AI answer" : "Fact lookup (no AI)"}</Badge>
        {m.model && <span>{m.model}</span>}
        <span>· {cites.length} fact{cites.length === 1 ? "" : "s"} cited</span>
      </div>
      <GroundedText text={m.content} facts={cites} />
    </div>
  );
}

/** Multi-turn stock chat (I2): saved threads per user, grounded and cited, with two-stock compare. */
export function StockChatPanel({ symbol, stocks = [], onClose }: StockChatPanelProps) {
  const qc = useQueryClient();
  const [threadId, setThreadId] = useState<number | null>(null);
  const [input, setInput] = useState("");
  const [compareWith, setCompareWith] = useState("");
  const [showCompare, setShowCompare] = useState(false);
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

  const refresh = (id: number) => {
    qc.invalidateQueries({ queryKey: ["ai-thread", id] });
    qc.invalidateQueries({ queryKey: ["ai-threads"] });
  };

  const create = useMutation({
    mutationFn: (symbols: string[]) => aiApi.createThread(symbols),
    onSuccess: (th) => {
      setThreadId(th.id);
      setShowCompare(false);
      setCompareWith("");
      qc.invalidateQueries({ queryKey: ["ai-threads"] });
    },
  });

  const ask = useMutation({
    mutationFn: async (text: string) => {
      let id = activeId;
      if (id === null) {
        const th = await aiApi.createThread([symbol]);
        id = th.id;
        setThreadId(id);
      }
      return { id, turn: await aiApi.ask(id, text, loadLLMConfig()) };
    },
    onSuccess: ({ id }) => refresh(id),
  });

  const remove = useMutation({
    mutationFn: (id: number) => aiApi.deleteThread(id),
    onSuccess: () => {
      setThreadId(null);
      qc.invalidateQueries({ queryKey: ["ai-threads"] });
    },
  });

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [thread?.messages?.length, ask.isPending]);

  const send = (text?: string) => {
    const q = (text ?? input).trim();
    if (!q || ask.isPending) return;
    setInput("");
    ask.mutate(q);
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

  const messages = thread?.messages ?? [];
  const lastReason = ask.data?.turn.reason;

  return (
    <div className="flex h-[380px] shrink-0 flex-col border-t-2 border-sky-500/60 bg-background">
      <div className="flex items-center justify-between gap-2 border-b border-border bg-sky-500/10 px-3 py-1.5">
        <div className="flex min-w-0 items-center gap-2 font-mono text-[11px] font-semibold text-sky-600 dark:text-sky-400">
          <Bot className="h-3.5 w-3.5 shrink-0" />
          <span className="truncate">RESEARCH CHAT · {thread ? thread.symbols.join(" vs ") : symbol}</span>
        </div>
        <div className="flex items-center gap-1.5">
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
            ) : messages.length === 0 && !ask.isPending ? (
              <div className="space-y-2 font-mono text-[11px] text-muted-foreground">
                <p>
                  Answers use only stored data on {thread ? thread.symbols.join(" and ") : symbol} (filings, valuation,
                  ownership, dividends, events, announcements, tagged news) and cite each fact used.
                </p>
                <div className="flex flex-wrap gap-1">
                  {SUGGESTIONS.map((q) => (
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
                  <AnswerBubble key={m.id} m={m} />
                )
              )
            )}
            {ask.isPending && (
              <>
                <div className="ml-auto max-w-[85%] border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 opacity-70">{ask.variables}</div>
                <div className="font-mono text-[11px] text-sky-500">Reading the stored facts…</div>
              </>
            )}
            {ask.isError && <div className="font-mono text-[11px] text-rose-500">{(ask.error as Error).message}</div>}
            {lastReason && !ask.isPending && (
              <div className="font-mono text-[10px] text-amber-600 dark:text-amber-400">{lastReason}</div>
            )}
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
              disabled={ask.isPending || !input.trim()}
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
