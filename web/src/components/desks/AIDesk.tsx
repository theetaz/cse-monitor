import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Bot, Check, Copy, Globe2, KeyRound, Plug, Send, Sparkles, Sunrise } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type MarketOverview, type SectorQuote, type StockQuote } from "@/lib/api";
import { aiReplyText, hasLlmReply } from "@/lib/aiReply";
import { fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { LLM_PRESETS, loadLLMConfig, saveLLMConfig, type LLMConfig } from "@/lib/llmConfig";
import { cn } from "@/lib/utils";
import { MarketChatPanel } from "@/components/ai/MarketChatPanel";
import { BriefsPanel } from "@/components/ai/BriefsPanel";
import { ConnectAgentsPanel } from "@/components/ai/ConnectAgentsPanel";
import { hasPendingBrief, onBriefLink } from "@/lib/briefLink";

type AgentPersona = "equity" | "macro" | "geopolitics" | "tutor";

interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  persona?: AgentPersona;
  model?: string;
  content: string;
}

const PERSONAS: { id: AgentPersona; name: string; tag: string; desc: string }[] = [
  { id: "equity", name: "CSE Equity Analyst", tag: "EQUITY", desc: "Price action, turnover, beta, technicals & filings" },
  { id: "geopolitics", name: "Sri Lanka Geopolitics Officer", tag: "GEO", desc: "Political risk, IMF, oil/shipping & sector impacts" },
  { id: "macro", name: "Sri Lanka Macro Economist", tag: "MACRO", desc: "World Bank GDP/CPI/Reserves & CBSL FX channels" },
  { id: "tutor", name: "Beginner Finance Tutor", tag: "GUIDE", desc: "Plain-English explanations without finance jargon" },
];

interface AIDeskProps {
  selectedSymbol: string;
  overview?: MarketOverview;
  stocks: StockQuote[];
  sectors: SectorQuote[];
  onInspectStock: (sym: string) => void;
}

type AITab = "market" | "briefs" | "connect" | "personas";

const AI_TABS: { id: AITab; label: string; icon: typeof Bot; hint: string }[] = [
  { id: "market", label: "Market chat", icon: Globe2, hint: "Tool-calling research chat over the whole market and your portfolio" },
  { id: "briefs", label: "Briefs", icon: Sunrise, hint: "Morning brief and end-of-day news digest" },
  { id: "connect", label: "Connect agents", icon: Plug, hint: "API tokens and MCP set-up for Claude and other agents" },
  { id: "personas", label: "Persona desk", icon: Sparkles, hint: "Specialist personas and your own model key (BYOK)" },
];

/** The AI desk: market chat, briefs, MCP connections and the persona desk. */
export function AIDesk(props: AIDeskProps) {
  const [tab, setTab] = useState<AITab>(() => (hasPendingBrief() ? "briefs" : "market"));
  useEffect(() => onBriefLink(() => setTab("briefs")), []);
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-1 border-b border-border pb-1.5">
        {AI_TABS.map((t) => {
          const Icon = t.icon;
          return (
            <button
              key={t.id}
              type="button"
              title={t.hint}
              onClick={() => setTab(t.id)}
              className={cn(
                "inline-flex items-center gap-1.5 border px-2.5 py-1 font-mono text-[10.5px] font-semibold uppercase tracking-wide",
                tab === t.id
                  ? "border-sky-500/60 bg-sky-500/10 text-sky-600 dark:text-sky-400"
                  : "border-transparent text-muted-foreground hover:border-border hover:text-foreground"
              )}
            >
              <Icon className="h-3.5 w-3.5" /> {t.label}
            </button>
          );
        })}
        <span className="ml-auto hidden font-mono text-[9.5px] text-muted-foreground md:inline">
          AI output is labelled, cites its data and is not financial advice.
        </span>
      </div>
      {tab === "market" && <MarketChatPanel className="h-[calc(100vh-190px)] min-h-[520px]" />}
      {tab === "briefs" && <BriefsPanel className="h-[calc(100vh-190px)] min-h-[560px]" />}
      {tab === "connect" && <ConnectAgentsPanel />}
      {tab === "personas" && <PersonaDesk {...props} />}
    </div>
  );
}

function PersonaDesk({ selectedSymbol, overview, stocks, sectors, onInspectStock }: AIDeskProps) {
  const [persona, setPersona] = useState<AgentPersona>("equity");
  const [input, setInput] = useState("");
  const [copiedPrompt, setCopiedPrompt] = useState(false);
  const [showKeyConfig, setShowKeyConfig] = useState(false);
  const [llmCfg, setLlmCfg] = useState<LLMConfig>(() => loadLLMConfig());
  const [messages, setMessages] = useState<ChatMessage[]>([
    {
      id: "welcome",
      role: "assistant",
      persona: "equity",
      content:
        "Welcome to the Sri Lanka Multi-Agent Research Desk. Works immediately with grounded local briefs — or click 'BYOK LLM' to connect OpenAI, Google Gemini, OpenRouter, or local Ollama for live deep reasoning over CSE + World Bank + CBSL data.",
    },
  ]);

  const geoQuery = useQuery({ queryKey: ["intel-geopolitics"], queryFn: api.geopolitics, staleTime: 5 * 60_000 });
  const econQuery = useQuery({ queryKey: ["intel-economics"], queryFn: api.economics, staleTime: 30 * 60_000 });

  const chatMut = useMutation({
    mutationFn: (q: string) =>
      api.aiChat({
        persona,
        symbol: selectedSymbol,
        prompt: q,
        llm: llmCfg,
      }),
  });

  const synthesizeLocalFallback = (q: string, activePersona: AgentPersona): string => {
    const lower = q.toLowerCase();
    const matched = stocks.find(
      (s) =>
        lower.includes(s.shortSymbol.toLowerCase()) ||
        lower.includes(s.symbol.toLowerCase())
    );

    if (matched) {
      onInspectStock(matched.symbol);
      return [
        `[${matched.symbol} — ${matched.name}]`,
        `• Live Quote: LKR ${fmtNum(matched.price)} (${fmtSign(matched.pct)}% today) vs open LKR ${fmtNum(matched.open)} (day range ${fmtNum(matched.low)}–${fmtNum(matched.high)}).`,
        `• Liquidity & Size: Turnover LKR ${fmtCompact(matched.turnover)} across ${fmtCompact(matched.trades)} trades. Market Cap: LKR ${fmtCompact(matched.marketCap)}.`,
        `• Tip: Open Research (DES) for ${matched.shortSymbol} to inspect its 1Y event pins and analyze its official quarterly PDFs.`,
      ].join("\n");
    }

    if (activePersona === "geopolitics" || lower.includes("politic") || lower.includes("imf") || lower.includes("oil")) {
      const geo = geoQuery.data;
      if (!geo) return "Geopolitics feed is loading...";
      return [
        `Sri Lanka Geopolitical Risk Pulse: ${geo.riskIndex}/100 (${geo.riskLabel}) — Active theme: ${geo.activeTheme}.`,
        geo.headlineSummary,
        ...geo.events.slice(0, 3).map((e) => `• [${e.tone} · ${e.theme}] ${e.title}`),
      ].join("\n");
    }

    if (activePersona === "macro" || lower.includes("gdp") || lower.includes("inflation") || lower.includes("reserve")) {
      const econ = econQuery.data;
      if (!econ) return "Sri Lanka macro indicators are loading...";
      return [
        `Sri Lanka Macro Snapshot (World Bank LKA${econ.fxOfficial ? " + CBSL FX" : ""}):`,
        econ.usdToLkr > 0
          ? `• USD/LKR (${econ.fxOfficial ? "CBSL indicative spot" : "third-party relay"}): ${fmtNum(econ.usdToLkr, 2)} (${econ.fxDate})`
          : `• USD/LKR: n/a`,
        ...econ.indicators.map(
          (ind) => `• ${ind.name} (${ind.latestYear || "latest"}): ${fmtNum(ind.latestValue)} ${ind.unit} (${fmtSign(ind.delta)} YoY)`
        ),
      ].join("\n");
    }

    const topTurn = [...stocks].sort((a, b) => b.turnover - a.turnover).slice(0, 3);
    const bestSec = [...sectors].sort((a, b) => b.pct - a.pct)[0];
    const worstSec = [...sectors].sort((a, b) => a.pct - b.pct)[0];

    return [
      `CSE Live Session Brief (${overview?.marketStatus || "Synced"}):`,
      `• Indices: ASPI ${fmtNum(overview?.aspi.value)} (${fmtSign(overview?.aspi.pct)}%) | S&P SL20 ${fmtNum(overview?.snp.value)} (${fmtSign(overview?.snp.pct)}%).`,
      `• Activity: LKR ${fmtCompact(overview?.turnover)} turnover across ${fmtCompact(overview?.trades)} trades (${overview?.breadth.advancers ?? 0}▲ / ${overview?.breadth.decliners ?? 0}▼).`,
      bestSec && worstSec ? `• Sector Rotation: ${bestSec.name} (${fmtSign(bestSec.pct)}%) led; ${worstSec.name} (${fmtSign(worstSec.pct)}%) lagged.` : "",
      topTurn.length ? `• Turnover Leaders: ${topTurn.map((t) => `${t.shortSymbol} (${fmtSign(t.pct)}%)`).join(" · ")}.` : "",
    ]
      .filter(Boolean)
      .join("\n");
  };

  const submitQuery = async (text: string) => {
    const trimmed = text.trim();
    if (!trimmed) return;
    setMessages((prev) => [...prev, { id: `u-${Date.now()}`, role: "user", content: trimmed }]);
    setInput("");

    try {
      const res = await chatMut.mutateAsync(trimmed);
      if (hasLlmReply(res)) {
        setMessages((prev) => [
          ...prev,
          { id: `a-${Date.now()}`, role: "assistant", persona, model: res.model, content: res.reply },
        ]);
        return;
      }
      // No model reply (usually no key): say so plainly, then show the
      // grounded local brief so the desk is still useful.
      setMessages((prev) => [
        ...prev,
        {
          id: `a-${Date.now()}`,
          role: "assistant",
          persona,
          content: `${aiReplyText(res)}\n\nLocal data brief (no LLM):\n${synthesizeLocalFallback(trimmed, persona)}`,
        },
      ]);
    } catch (err) {
      setMessages((prev) => [
        ...prev,
        {
          id: `a-${Date.now()}`,
          role: "assistant",
          persona,
          content: `BYOK LLM error (${(err as Error).message}). Falling back to grounded local brief:\n\n${synthesizeLocalFallback(trimmed, persona)}`,
        },
      ]);
    }
  };

  const handleCopyPromptPack = async () => {
    const md = await api.contextText("md", selectedSymbol);
    const prompt = `You are a Sri Lanka Colombo Stock Exchange (CSE) research analyst. Explain clearly for a non-finance investor without jargon, citing exact figures below:\n\n${md}`;
    await navigator.clipboard?.writeText(prompt);
    setCopiedPrompt(true);
    setTimeout(() => setCopiedPrompt(false), 1800);
  };

  const updateCfg = (patch: Partial<LLMConfig>) => {
    const next = { ...llmCfg, ...patch };
    setLlmCfg(next);
    saveLLMConfig(next);
  };

  const byokReady = Boolean(llmCfg.apiKey.trim()) || llmCfg.baseUrl.includes("localhost");

  return (
    <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[280px_minmax(0,1fr)]">
      {/* Left Agent Persona Selector */}
      <Card className="h-fit">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="sky">AGENTS</Badge>
            <CardTitle>Specialist Desks</CardTitle>
          </div>
        </CardHeader>
        <div className="space-y-1.5 p-2.5">
          {PERSONAS.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => setPersona(p.id)}
              className={cn(
                "w-full rounded-md border p-2.5 text-left transition-colors cursor-pointer",
                persona === p.id
                  ? "border-sky-500/45 bg-sky-500/10"
                  : "border-border bg-secondary/35 hover:bg-accent"
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold">{p.name}</span>
                <Badge variant="sky">{p.tag}</Badge>
              </div>
              <p className="mt-1 text-[11px] text-muted-foreground">{p.desc}</p>
            </button>
          ))}

          <div className="space-y-1.5 pt-2 border-t border-border">
            <Button
              variant={byokReady ? "default" : "outline"}
              className="w-full"
              onClick={() => setShowKeyConfig((v) => !v)}
            >
              <KeyRound className="h-3.5 w-3.5" />
              {byokReady ? `BYOK Active (${llmCfg.model})` : "Configure BYOK LLM"}
            </Button>
            <Button variant="agent" className="w-full" onClick={handleCopyPromptPack}>
              {copiedPrompt ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copiedPrompt ? "Copied Prompt + Live Data" : "Copy LLM Prompt Pack"}
            </Button>
          </div>
        </div>
      </Card>

      {/* Chat & BYOK Settings Workspace */}
      <Card className="flex flex-col min-h-[560px]">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Bot className="h-4 w-4 text-sky-500" />
            <CardTitle>
              {PERSONAS.find((p) => p.id === persona)?.name} — Live Grounded Terminal Chat
            </CardTitle>
          </div>
          <Badge variant={byokReady ? "positive" : "outline"}>
            {byokReady ? `BYOK · ${llmCfg.model}` : "Local Grounded Mode"}
          </Badge>
        </CardHeader>

        {showKeyConfig && (
          <div className="border-b border-border bg-secondary/40 p-3 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-mono text-[10.5px] font-semibold uppercase text-muted-foreground">
                Bring Your Own LLM Key (Stored locally in browser only)
              </span>
              <div className="flex flex-wrap gap-1">
                {Object.entries(LLM_PRESETS).map(([key, p]) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => updateCfg({ baseUrl: p.baseUrl, model: p.model })}
                    className="rounded border border-border bg-card px-2 py-0.5 font-mono text-[10px] hover:border-amber-500/40 cursor-pointer"
                  >
                    {p.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <Input
                value={llmCfg.baseUrl}
                onChange={(e) => updateCfg({ baseUrl: e.target.value })}
                placeholder="OpenAI-compatible Base URL"
                className="font-mono text-[11px]"
              />
              <Input
                value={llmCfg.model}
                onChange={(e) => updateCfg({ model: e.target.value })}
                placeholder="Model (e.g. gemini-2.5-flash)"
                className="font-mono text-[11px]"
              />
              <Input
                type="password"
                value={llmCfg.apiKey}
                onChange={(e) => updateCfg({ apiKey: e.target.value })}
                placeholder="API Key (blank for local Ollama)"
                className="font-mono text-[11px]"
              />
            </div>
          </div>
        )}

        <div className="flex-1 space-y-2.5 overflow-y-auto p-3.5 max-h-[430px]">
          {messages.map((m) => (
            <div
              key={m.id}
              className={cn(
                "max-w-3xl rounded-lg border px-3 py-2.5 text-xs leading-relaxed whitespace-pre-wrap",
                m.role === "user"
                  ? "ml-auto border-amber-500/35 bg-amber-500/10"
                  : "border-border bg-secondary/40"
              )}
            >
              {m.role === "assistant" && (
                <div className="mb-1 flex items-center gap-1.5 font-mono text-[10px] uppercase text-sky-600 dark:text-sky-400">
                  <Sparkles className="h-3 w-3" />
                  {PERSONAS.find((p) => p.id === m.persona)?.name || "Terminal Agent"}
                  {m.model && <span className="text-muted-foreground">· {m.model}</span>}
                </div>
              )}
              {m.content}
            </div>
          ))}
          {chatMut.isPending && (
            <div className="max-w-md rounded-lg border border-sky-500/25 bg-sky-500/8 px-3 py-2 text-xs text-sky-600 dark:text-sky-300">
              Querying {llmCfg.model} with live CSE + CBSL + World Bank context...
            </div>
          )}
        </div>

        <div className="border-t border-border bg-secondary/25 p-3 space-y-2">
          <div className="flex flex-wrap gap-1.5">
            {[
              "Summarize today's CSE session",
              `Analyze ${selectedSymbol.replace(/\.N0000$/, "")}`,
              "How do Sri Lanka politics & IMF impact CSE?",
              "Show Sri Lanka GDP, inflation & reserves",
            ].map((q) => (
              <button
                key={q}
                type="button"
                onClick={() => void submitQuery(q)}
                className="rounded-full border border-border bg-card px-2.5 py-1 text-[11px] text-muted-foreground hover:border-sky-500/40 hover:text-foreground cursor-pointer"
              >
                {q}
              </button>
            ))}
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              void submitQuery(input);
            }}
            className="flex gap-2"
          >
            <Input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Ask about any ticker (JKH, COMB, HNB), Sri Lanka macro, or political shocks..."
              className="h-8"
            />
            <Button type="submit" variant="agent" className="h-8 px-3" disabled={chatMut.isPending}>
              <Send className="h-3.5 w-3.5" /> Ask
            </Button>
          </form>
        </div>
      </Card>
    </div>
  );
}
