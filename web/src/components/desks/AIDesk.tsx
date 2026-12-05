import { useEffect, useState } from "react";
import { Bot, Check, Copy, Globe2, KeyRound, Plug, Sparkles, Sunrise, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { api, type MarketOverview, type SectorQuote, type StockQuote } from "@/lib/api";
import { hasBYOK, LLM_PRESETS, loadLLMConfig, saveLLMConfig, type LLMConfig } from "@/lib/llmConfig";
import { loadPersona, savePersona } from "@/lib/api/personas";
import { usePersonas } from "@/components/ai/PersonaPicker";
import { cn } from "@/lib/utils";
import { MarketChatPanel } from "@/components/ai/MarketChatPanel";
import { BriefsPanel } from "@/components/ai/BriefsPanel";
import { ConnectAgentsPanel } from "@/components/ai/ConnectAgentsPanel";
import { hasPendingBrief, onBriefLink } from "@/lib/briefLink";
import { currentLang, t } from "@/lib/i18n";

interface AIDeskProps {
  selectedSymbol: string;
  overview?: MarketOverview;
  stocks: StockQuote[];
  sectors: SectorQuote[];
  onInspectStock: (sym: string) => void;
}

type AITab = "market" | "briefs" | "connect" | "personas";

const AI_TABS: { id: AITab; label: string; icon: typeof Bot; hint: string }[] = [
  { id: "market", get label() { return t("ai.tab.market"); }, icon: Globe2, get hint() { return t("ai.tab.marketHint"); } },
  { id: "briefs", get label() { return t("ai.tab.briefs"); }, icon: Sunrise, get hint() { return t("ai.tab.briefsHint"); } },
  { id: "connect", get label() { return t("ai.tab.connect"); }, icon: Plug, get hint() { return t("ai.tab.connectHint"); } },
  { id: "personas", get label() { return t("ai.tab.personas"); }, icon: Sparkles, get hint() { return t("ai.tab.personasHint"); } },
];

/** The AI desk: market chat, briefs, MCP connections and the persona desk. */
export function AIDesk(props: AIDeskProps) {
  const [tab, setTab] = useState<AITab>(() => (hasPendingBrief() ? "briefs" : "market"));
  useEffect(() => onBriefLink(() => setTab("briefs")), []);
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-1 border-b border-border pb-1.5">
        {AI_TABS.map((tx) => {
          const Icon = tx.icon;
          return (
            <button
              key={tx.id}
              type="button"
              title={tx.hint}
              onClick={() => setTab(tx.id)}
              className={cn(
                "inline-flex items-center gap-1.5 border px-2.5 py-1 font-mono text-[10.5px] font-semibold uppercase tracking-wide",
                tab === tx.id
                  ? "border-sky-500/60 bg-sky-500/10 text-sky-600 dark:text-sky-400"
                  : "border-transparent text-muted-foreground hover:border-border hover:text-foreground"
              )}
            >
              <Icon className="h-3.5 w-3.5" /> {tx.label}
            </button>
          );
        })}
        <span className="ml-auto hidden font-mono text-[9.5px] text-muted-foreground md:inline">{t("ai.disclaimer")}</span>
      </div>
      {tab === "market" && <MarketChatPanel className="h-[calc(100vh-190px)] min-h-[520px]" />}
      {tab === "briefs" && <BriefsPanel className="h-[calc(100vh-190px)] min-h-[560px]" />}
      {tab === "connect" && <ConnectAgentsPanel />}
      {tab === "personas" && <PersonaDesk selectedSymbol={props.selectedSymbol} />}
    </div>
  );
}

/**
 * Persona agents (I8): pick a specialist, then ask in the tool-calling market chat. Each persona has
 * its own system prompt, preferred tools and answer template on the server; answers keep the AI
 * labels and citations, and without a model the answer is the labelled fact lookup.
 */
function PersonaDesk({ selectedSymbol }: { selectedSymbol: string }) {
  const [persona, setPersonaState] = useState(loadPersona);
  const setPersona = (id: string) => {
    savePersona(id);
    setPersonaState(id);
  };
  const personasQ = usePersonas();
  const [copiedPrompt, setCopiedPrompt] = useState(false);
  const [showKeyConfig, setShowKeyConfig] = useState(false);
  const [llmCfg, setLlmCfg] = useState<LLMConfig>(() => loadLLMConfig());

  const handleCopyPromptPack = async () => {
    const md = await api.contextText("md", selectedSymbol);
    const lang = currentLang();
    // The prompt itself stays in English; only the requested answer language follows the UI.
    const answerIn =
      lang === "en" ? "" : ` Write the answer in ${lang === "si" ? "Sinhala" : "Tamil"}; keep tickers, company names, numbers and abbreviations such as P/E, EPS and RSI in Latin script.`;
    const prompt = `You are a Sri Lanka Colombo Stock Exchange (CSE) research analyst. Explain clearly for a non-finance investor without jargon, citing exact figures below.${answerIn}\n\n${md}`;
    await navigator.clipboard?.writeText(prompt);
    setCopiedPrompt(true);
    setTimeout(() => setCopiedPrompt(false), 1800);
  };

  const updateCfg = (patch: Partial<LLMConfig>) => {
    const next = { ...llmCfg, ...patch };
    setLlmCfg(next);
    saveLLMConfig(next);
  };
  const byokReady = hasBYOK(llmCfg);
  const general = personasQ.data?.general ?? { id: "", name: t("ai.general.name"), tag: "GENERAL", description: t("ai.general.desc") };
  const cards = [{ ...general, tools: [] as string[], template: [] as string[] }, ...(personasQ.data?.personas ?? [])];

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[300px_minmax(0,1fr)]">
      <Card className="flex min-h-0 flex-col xl:h-[calc(100vh-190px)] xl:min-h-[520px]">
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="sky">{t("ai.agents")}</Badge>
            <CardTitle>{t("ai.personaAgents")}</CardTitle>
          </div>
        </CardHeader>
        <div className="flex-1 space-y-1.5 overflow-y-auto p-2.5">
          {personasQ.isLoading && (
            <>
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
            </>
          )}
          {personasQ.isError && (
            <div className="font-mono text-[10.5px] text-rose-500">{t("ai.personasError", { message: (personasQ.error as Error).message })}</div>
          )}
          {!personasQ.isLoading &&
            cards.map((p) => (
              <button
                key={p.id || "general"}
                type="button"
                onClick={() => setPersona(p.id)}
                className={cn(
                  "w-full cursor-pointer border p-2 text-left transition-colors",
                  persona === p.id ? "border-sky-500/50 bg-sky-500/10" : "border-border bg-secondary/35 hover:bg-accent"
                )}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold">{p.name}</span>
                  <Badge variant={persona === p.id ? "sky" : "outline"}>{p.tag}</Badge>
                </div>
                <p className="mt-1 text-[11px] leading-snug text-muted-foreground">{p.description}</p>
                {p.tools.length > 0 && (
                  <div className="mt-1 flex flex-wrap items-center gap-1 font-mono text-[9px] text-muted-foreground">
                    <Wrench className="h-2.5 w-2.5" />
                    {p.tools.slice(0, 4).map((tx) => (
                      <span key={tx} className="border border-border/70 px-1">
                        {tx}
                      </span>
                    ))}
                  </div>
                )}
              </button>
            ))}
        </div>
        <div className="space-y-1.5 border-t border-border p-2.5">
          <Button variant={byokReady ? "default" : "outline"} className="w-full" onClick={() => setShowKeyConfig((v) => !v)}>
            <KeyRound className="h-3.5 w-3.5" />
            {byokReady ? t("ai.byokActive", { model: llmCfg.model }) : t("ai.byokConfigure")}
          </Button>
          {showKeyConfig && (
            <div className="space-y-1.5 border border-border bg-secondary/40 p-2">
              <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{t("ai.byokNote")}</div>
              <div className="flex flex-wrap gap-1">
                {Object.entries(LLM_PRESETS).map(([key, p]) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => updateCfg({ baseUrl: p.baseUrl, model: p.model })}
                    className="cursor-pointer border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] hover:border-amber-500/40"
                  >
                    {p.label}
                  </button>
                ))}
              </div>
              <Input
                value={llmCfg.baseUrl}
                onChange={(e) => updateCfg({ baseUrl: e.target.value })}
                placeholder={t("ai.baseUrl")}
                className="font-mono text-[11px]"
              />
              <Input
                value={llmCfg.model}
                onChange={(e) => updateCfg({ model: e.target.value })}
                placeholder={t("ai.modelPh")}
                className="font-mono text-[11px]"
              />
              <Input
                type="password"
                value={llmCfg.apiKey}
                onChange={(e) => updateCfg({ apiKey: e.target.value })}
                placeholder={t("ai.keyPh")}
                className="font-mono text-[11px]"
              />
            </div>
          )}
          <Button variant="agent" className="w-full" onClick={handleCopyPromptPack}>
            {copiedPrompt ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
            {copiedPrompt ? t("ai.copiedPack") : t("ai.copyPack")}
          </Button>
        </div>
      </Card>
      <MarketChatPanel
        key={byokReady ? `byok-${llmCfg.model}` : "server"}
        persona={persona}
        onPersonaChange={setPersona}
        className="h-[calc(100vh-190px)] min-h-[520px]"
      />
    </div>
  );
}
