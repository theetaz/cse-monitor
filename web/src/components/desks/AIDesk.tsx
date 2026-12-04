import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bot, Check, Copy, Send, Sparkles } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type MarketOverview, type SectorQuote, type StockQuote } from "@/lib/api";
import { fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

type AgentPersona = "equity" | "macro" | "geopolitics" | "tutor";

interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  persona?: AgentPersona;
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

export function AIDesk({ selectedSymbol, overview, stocks, sectors, onInspectStock }: AIDeskProps) {
  const [persona, setPersona] = useState<AgentPersona>("equity");
  const [input, setInput] = useState("");
  const [copiedPrompt, setCopiedPrompt] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([
    {
      id: "welcome",
      role: "assistant",
      persona: "equity",
      content:
        "Welcome to the Sri Lanka Multi-Agent Research Desk. Pick a specialist agent on the left or ask about any CSE ticker (like JKH, COMB, HNB), sector rotation, political/IMF impact, or beginner terms. Every answer is grounded on your live Go backend feed — and you can copy a full LLM prompt with live market context at any time.",
    },
  ]);

  const geoQuery = useQuery({ queryKey: ["intel-geopolitics"], queryFn: api.geopolitics, staleTime: 5 * 60_000 });
  const econQuery = useQuery({ queryKey: ["intel-economics"], queryFn: api.economics, staleTime: 30 * 60_000 });

  const synthesizeAnswer = (q: string, activePersona: AgentPersona): string => {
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
        `• Liquidity & Size: Session turnover LKR ${fmtCompact(matched.turnover)} across ${fmtCompact(matched.trades)} trades (${fmtCompact(matched.volume)} shares). Market Cap: LKR ${fmtCompact(matched.marketCap)}.`,
        activePersona === "tutor"
          ? `• Plain English: Turnover tells you how much real money traded in this stock today. Switch to the Research desk to inspect its 1Y chart pins and official CSE filings.`
          : `• Research Tip: Open the Research desk (DES) for ${matched.shortSymbol} to view its 1Y event-overlaid chart, RSI-14/SMA-50 signals, and quarterly PDF reports.`,
      ].join("\n");
    }

    if (activePersona === "geopolitics" || lower.includes("politic") || lower.includes("imf") || lower.includes("oil") || lower.includes("geo")) {
      const geo = geoQuery.data;
      if (!geo) return "Geopolitics feed is still loading. Try again in a moment.";
      const topEv = geo.events.slice(0, 3).map((e) => `• [${e.tone} · ${e.theme}] ${e.title}`).join("\n");
      return [
        `Sri Lanka Geopolitical Risk Pulse: ${geo.riskIndex}/100 (${geo.riskLabel}) — Dominant theme: ${geo.activeTheme}.`,
        geo.headlineSummary,
        "",
        "Latest tracked signals:",
        topEv,
        "",
        "Transmission takeaway: Domestic policy/IMF headlines primarily move Banks & Diversified Financials, while LKR/shipping shocks differentiate USD exporters (HAYL, TJL, JKH port) from import-heavy domestic sectors.",
      ].join("\n");
    }

    if (activePersona === "macro" || lower.includes("gdp") || lower.includes("inflation") || lower.includes("reserve") || lower.includes("fx") || lower.includes("rupee")) {
      const econ = econQuery.data;
      if (!econ) return "Sri Lanka macro indicators are loading from World Bank...";
      const lines = econ.indicators.map(
        (ind) => `• ${ind.name} (${ind.latestYear || "latest"}): ${fmtNum(ind.latestValue)} ${ind.unit} (${fmtSign(ind.delta)} YoY)`
      );
      return [
        `Sri Lanka Macro Snapshot (World Bank LKA + CBSL):`,
        `• CBSL Indicative USD/LKR: ${fmtNum(econ.usdToLkr, 2)} (${econ.fxDate})`,
        ...lines,
      ].join("\n");
    }

    // Default market synthesis
    const topTurn = [...stocks].sort((a, b) => b.turnover - a.turnover).slice(0, 3);
    const bestSec = [...sectors].sort((a, b) => b.pct - a.pct)[0];
    const worstSec = [...sectors].sort((a, b) => a.pct - b.pct)[0];

    return [
      `CSE Live Session Brief (${overview?.marketStatus || "Synced"}):`,
      `• Indices: ASPI ${fmtNum(overview?.aspi.value)} (${fmtSign(overview?.aspi.pct)}%) | S&P SL20 ${fmtNum(overview?.snp.value)} (${fmtSign(overview?.snp.pct)}%).`,
      `• Activity: LKR ${fmtCompact(overview?.turnover)} turnover across ${fmtCompact(overview?.trades)} trades. Breadth: ${overview?.breadth.advancers ?? 0} advancers vs ${overview?.breadth.decliners ?? 0} decliners.`,
      bestSec && worstSec
        ? `• Sector Rotation: ${bestSec.name} led (${fmtSign(bestSec.pct)}%) while ${worstSec.name} lagged (${fmtSign(worstSec.pct)}%).`
        : "",
      topTurn.length
        ? `• Heaviest Turnover: ${topTurn.map((t) => `${t.shortSymbol} (${fmtSign(t.pct)}%, LKR ${fmtCompact(t.turnover)})`).join(" · ")}.`
        : "",
      `• Note: Informational synthesis grounded on live public feeds — not financial advice.`,
    ]
      .filter(Boolean)
      .join("\n");
  };

  const submitQuery = (text: string) => {
    const trimmed = text.trim();
    if (!trimmed) return;
    const reply = synthesizeAnswer(trimmed, persona);
    setMessages((prev) => [
      ...prev,
      { id: `u-${Date.now()}`, role: "user", content: trimmed },
      { id: `a-${Date.now() + 1}`, role: "assistant", persona, content: reply },
    ]);
    setInput("");
  };

  const handleCopyPromptPack = async () => {
    const md = await api.contextText("md", selectedSymbol);
    const prompt = `You are a Sri Lanka Colombo Stock Exchange (CSE) research analyst. Explain clearly for a non-finance investor without jargon, citing exact figures below:\n\n${md}`;
    await navigator.clipboard?.writeText(prompt);
    setCopiedPrompt(true);
    setTimeout(() => setCopiedPrompt(false), 1800);
  };

  return (
    <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-[270px_minmax(0,1fr)]">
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

          <div className="pt-2 border-t border-border">
            <Button variant="agent" className="w-full" onClick={handleCopyPromptPack}>
              {copiedPrompt ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              {copiedPrompt ? "Copied Prompt + Live Data" : "Copy LLM Prompt Pack"}
            </Button>
            <p className="mt-1.5 text-[10.5px] text-muted-foreground">
              Copies a grounded Markdown context pack for {selectedSymbol} + CSE session ready for Claude, Gemini, or ChatGPT.
            </p>
          </div>
        </div>
      </Card>

      {/* Chat & Prompt Workspace */}
      <Card className="flex flex-col min-h-[560px]">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Bot className="h-4 w-4 text-sky-500" />
            <CardTitle>
              {PERSONAS.find((p) => p.id === persona)?.name} — Live Grounded Terminal Chat
            </CardTitle>
          </div>
          <Badge variant="outline">Grounded on CSE + World Bank + CBSL</Badge>
        </CardHeader>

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
                </div>
              )}
              {m.content}
            </div>
          ))}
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
                onClick={() => submitQuery(q)}
                className="rounded-full border border-border bg-card px-2.5 py-1 text-[11px] text-muted-foreground hover:border-sky-500/40 hover:text-foreground cursor-pointer"
              >
                {q}
              </button>
            ))}
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              submitQuery(input);
            }}
            className="flex gap-2"
          >
            <Input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Ask about any ticker (JKH, COMB, HNB), Sri Lanka macro, or political shocks..."
              className="h-8"
            />
            <Button type="submit" variant="agent" className="h-8 px-3">
              <Send className="h-3.5 w-3.5" /> Ask
            </Button>
          </form>
        </div>
      </Card>
    </div>
  );
}
