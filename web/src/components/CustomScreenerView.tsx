import { useCallback, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Plus, Save, Send, SlidersHorizontal, Trash2, X } from "lucide-react";
import { api, type StockQuote } from "@/lib/api";
import type { ScreenerResult, ScreenerSpec } from "@/lib/api/screener";
import { aiErrorText, aiReplyText } from "@/lib/aiReply";
import { requestLLMConfig } from "@/lib/llmConfig";
import { ScreenerWorkspace } from "@/components/screener/ScreenerWorkspace";
import { tDynamic, useT } from "@/lib/i18n";
import { saveSection, sectionSpec } from "@/components/screener/sections";
import { useScreenerPrefs } from "@/components/screener/useScreenerPrefs";
import { ShareMenu } from "@/components/share/ShareMenu";
import { screenerLink, takeSharedScreen } from "@/lib/share";

interface CustomScreenerViewProps {
  stocks: StockQuote[];
  sectors: string[];
  onSelectStock: (symbol: string) => void;
}

const DEFAULT_SPEC: ScreenerSpec = { sort: "turnover", dir: "desc" };

const BUILTIN_SECTIONS: { id: string; name: string; spec: ScreenerSpec }[] = [
  {
    id: "builtin-value",
    name: "Deep Value (P/B ≤ 1.2)",
    spec: { ranges: [{ metric: "pb", max: 1.2 }], sort: "pb", dir: "asc" },
  },
  {
    id: "builtin-dividend",
    name: "Dividend Income (DY ≥ 4%)",
    spec: { ranges: [{ metric: "dividendYield", min: 4 }], sort: "dividendYield", dir: "desc" },
  },
  {
    id: "builtin-oversold",
    name: "Oversold Bounce (RSI ≤ 40)",
    spec: { ranges: [{ metric: "rsi14", max: 40 }], sort: "rsi14", dir: "asc" },
  },
  {
    id: "builtin-momentum",
    name: "1Y Momentum Leaders (≥ 15%)",
    spec: {
      ranges: [
        { metric: "return1Y", min: 15 },
        { metric: "turnover", min: 1_000_000 },
      ],
      sort: "return1Y",
      dir: "desc",
    },
  },
];

// The same model settings as every other AI caller: BYOK when set, else the server's model.
const loadBYOKConfig = requestLLMConfig;

export function CustomScreenerView({
  stocks,
  sectors,
  onSelectStock,
}: CustomScreenerViewProps) {
  const t = useT();
  const qc = useQueryClient();
  const { prefs, update: updatePrefs, saveError } = useScreenerPrefs();

  // A screen shared by link (?screen=) opens with its filters applied.
  const [sharedSpec] = useState<ScreenerSpec | null>(() => takeSharedScreen());
  const [spec, setSpec] = useState<ScreenerSpec>(sharedSpec ?? DEFAULT_SPEC);
  const [result, setResult] = useState<ScreenerResult | undefined>();
  const onResult = useCallback((r: ScreenerResult | undefined) => setResult(r), []);
  // Editing a loaded section's filters leaves it unhighlighted until saved again.
  const onSpecChange = useCallback((next: ScreenerSpec) => {
    setSpec(next);
    setActiveSectionKey((k) => (k === "all" ? k : "modified"));
  }, []);
  const [activeSectionKey, setActiveSectionKey] = useState<string>(sharedSpec ? "modified" : "all");
  const [saveOpen, setSaveOpen] = useState(false);
  const [newName, setNewName] = useState("");

  // Screener AI Chat
  const [aiOpen, setAiOpen] = useState(false);
  const [aiPrompt, setAiPrompt] = useState("");
  const [aiMessages, setAiMessages] = useState<{ role: "user" | "assistant"; text: string }[]>([]);

  const sectionsQuery = useQuery({
    queryKey: ["screener-sections"],
    queryFn: api.screenerSections,
    staleTime: 60_000,
  });

  const saveMut = useMutation({
    mutationFn: () => saveSection(newName.trim(), spec, prefs.view, prefs.customColumns),
    onSuccess: (created) => {
      qc.invalidateQueries({ queryKey: ["screener-sections"] });
      setActiveSectionKey(`saved-${created.id}`);
      setNewName("");
      setSaveOpen(false);
    },
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => api.deleteScreenerSection(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["screener-sections"] });
      setActiveSectionKey("all");
    },
  });

  const matchedRows = result?.rows ?? [];
  const matchedCount = result?.matched ?? 0;

  const aiMut = useMutation({
    mutationFn: (question: string) => {
      const topSummary = matchedRows
        .slice(0, 12)
        .map(
          (s) =>
            `${s.shortSymbol}: LKR ${s.price.toFixed(2)} (${s.pct >= 0 ? "+" : ""}${s.pct.toFixed(1)}%), MCap ${(s.marketCap / 1e9).toFixed(1)}B, PE=${s.pe?.toFixed(1) ?? "n/a"}, PB=${s.pb?.toFixed(2) ?? "n/a"}, DY=${s.dividendYield?.toFixed(1) ?? "n/a"}%, RSI=${s.rsi14?.toFixed(0) ?? "n/a"}${s.peVerdict ? `, P/E vs sector ${s.peVerdict.label}` : ""}`
        )
        .join("\n");
      return api.aiChat({
        persona: "screener_strategist",
        symbol: matchedRows[0]?.symbol || "JKH.N0000",
        prompt: `Screener matched ${matchedCount} CSE equities. Top matches:\n${topSummary}\n\nUser question: ${question}`,
        llm: loadBYOKConfig(),
      });
    },
    onSuccess: (res) => {
      setAiMessages((prev) => [...prev, { role: "assistant", text: aiReplyText(res) }]);
    },
    onError: (err) => {
      setAiMessages((prev) => [...prev, { role: "assistant", text: aiErrorText(err) }]);
    },
  });

  const handleAskScreenerAI = (presetQ?: string) => {
    const q = (presetQ ?? aiPrompt).trim();
    if (!q || aiMut.isPending) return;
    setAiMessages((prev) => [...prev, { role: "user", text: q }]);
    if (!presetQ) setAiPrompt("");
    aiMut.mutate(q);
  };

  const savedSections = sectionsQuery.data?.sections || [];

  const applySection = (key: string, next: ScreenerSpec) => {
    setActiveSectionKey(key);
    setSpec(next);
  };

  return (
    <div className="flex h-full min-h-0 flex-col border border-border bg-card">
      {/* Saved Custom Sections Strip */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1">
          <SlidersHorizontal className="mr-1 h-3.5 w-3.5 text-amber-500" />
          <button
            type="button"
            onClick={() => applySection("all", DEFAULT_SPEC)}
            className={`border px-2 py-0.5 font-mono text-[10px] ${
              activeSectionKey === "all"
                ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                : "border-border text-muted-foreground hover:text-foreground"
            }`}
          >
            {t("screener.sections.all", { count: stocks.length })}
          </button>

          {BUILTIN_SECTIONS.map((sec) => (
            <button
              key={sec.id}
              type="button"
              onClick={() => applySection(sec.id, sec.spec)}
              className={`border px-2 py-0.5 font-mono text-[10px] ${
                activeSectionKey === sec.id
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              {tDynamic(`screener.sections.${sec.id}`, sec.name)}
            </button>
          ))}

          {savedSections.map((sec) => (
            <div
              key={sec.id}
              className={`inline-flex items-center border font-mono text-[10px] ${
                activeSectionKey === `saved-${sec.id}`
                  ? "border-sky-500/60 bg-sky-500/15 font-semibold text-sky-600 dark:text-sky-400"
                  : "border-border text-muted-foreground"
              }`}
            >
              <button
                type="button"
                onClick={() => {
                  const saved = sectionSpec(sec);
                  applySection(`saved-${sec.id}`, saved.spec);
                  if (saved.view) {
                    updatePrefs(
                      saved.view === "custom" && saved.columns
                        ? { view: saved.view, customColumns: saved.columns }
                        : { view: saved.view }
                    );
                  }
                }}
                className="px-2 py-0.5 hover:text-foreground"
              >
                ★ {sec.name}
              </button>
              <button
                type="button"
                onClick={() => deleteMut.mutate(sec.id)}
                title={t("screener.sections.delete")}
                className="border-l border-border/60 px-1 py-0.5 text-muted-foreground hover:text-rose-500"
              >
                <Trash2 className="h-2.5 w-2.5" />
              </button>
            </div>
          ))}
        </div>

        <div className="flex items-center gap-1.5">
          <ShareMenu
            title="Share this screen"
            label=""
            resolve={() => ({
              url: screenerLink(spec),
              text: `CSE screen: ${matchedCount} matches${
                matchedRows.length ? `, top ${matchedRows.slice(0, 5).map((r) => r.shortSymbol).join(", ")}` : ""
              }`,
            })}
          />
          <button
            type="button"
            onClick={() => setSaveOpen((v) => !v)}
            className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-600 dark:text-amber-400"
          >
            <Plus className="h-3 w-3" /> {t("screener.sections.save")}
          </button>
          <button
            type="button"
            onClick={() => setAiOpen((v) => !v)}
            className={`inline-flex items-center gap-1 border px-2 py-0.5 font-mono text-[10px] font-semibold ${
              aiOpen
                ? "border-sky-500 bg-sky-500 text-white"
                : "border-sky-500/50 bg-sky-500/15 text-sky-600 dark:text-sky-400"
            }`}
          >
            <Bot className="h-3 w-3" /> Screener AI
          </button>
        </div>
      </div>

      {/* Save Custom Section inline bar */}
      {saveOpen && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (newName.trim()) saveMut.mutate();
          }}
          className="flex items-center gap-2 border-b border-amber-500/40 bg-amber-500/8 px-3 py-1.5"
        >
          <span className="font-mono text-[10px] font-semibold text-amber-600 dark:text-amber-400">
            {t("screener.sections.saveLabel")}
          </span>
          <input
            autoFocus
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder={t("screener.sections.placeholder")}
            className="w-56 border border-border bg-background px-2 py-0.5 font-mono text-xs text-foreground outline-none focus:border-amber-500"
          />
          <button
            type="submit"
            disabled={!newName.trim() || saveMut.isPending}
            className="inline-flex items-center gap-1 bg-amber-500 px-2.5 py-0.5 font-mono text-[10.5px] font-bold text-black disabled:opacity-50"
          >
            <Save className="h-3 w-3" /> {t("screener.sections.saveBtn")}
          </button>
          <button
            type="button"
            onClick={() => setSaveOpen(false)}
            className="text-muted-foreground hover:text-foreground"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </form>
      )}

      {saveError && (
        <div className="border-b border-border px-2.5 py-0.5 font-mono text-[10px] text-amber-600 dark:text-amber-400">
          {t("screener.sections.localOnly", { error: saveError })}
        </div>
      )}

      <ScreenerWorkspace
        spec={spec}
        onSpecChange={onSpecChange}
        prefs={prefs}
        onPrefsChange={updatePrefs}
        sectors={sectors}
        onOpen={onSelectStock}
        onResult={onResult}
      />

      {/* Screener AI Chat Drawer */}
      {aiOpen && (
        <div className="flex h-52 shrink-0 flex-col border-t-2 border-sky-500/60 bg-background">
          <div className="flex items-center justify-between border-b border-border bg-sky-500/10 px-3 py-1">
            <span className="font-mono text-[10.5px] font-semibold text-sky-600 dark:text-sky-400">
              STOCK SCREENER AI CHAT ({matchedCount} MATCHED EQUITIES)
            </span>
            <div className="flex items-center gap-1.5">
              {["Top 3 picks by value/momentum", "Compare sector concentration"].map((q) => (
                <button
                  key={q}
                  type="button"
                  onClick={() => handleAskScreenerAI(q)}
                  className="hidden border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground md:inline"
                >
                  {q}
                </button>
              ))}
              <button type="button" onClick={() => setAiOpen(false)}>
                <X className="h-3.5 w-3.5 text-muted-foreground" />
              </button>
            </div>
          </div>
          <div className="flex-1 space-y-1.5 overflow-y-auto p-2 text-xs">
            {aiMessages.length === 0 ? (
              <div className="font-mono text-[11px] text-muted-foreground">
                Ask AI to rank, compare, or screen the {matchedCount} currently matched CSE stocks.
              </div>
            ) : (
              aiMessages.map((m, i) => (
                <div
                  key={i}
                  className={`max-w-[90%] whitespace-pre-line border px-2 py-1 ${
                    m.role === "user"
                      ? "ml-auto border-amber-500/40 bg-amber-500/10"
                      : "border-border bg-card"
                  }`}
                >
                  {m.text}
                </div>
              ))
            )}
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              handleAskScreenerAI();
            }}
            className="flex items-center gap-1.5 border-t border-border p-1.5"
          >
            <input
              value={aiPrompt}
              onChange={(e) => setAiPrompt(e.target.value)}
              placeholder="Ask AI about this screened stock list..."
              className="flex-1 border border-border bg-card px-2 py-1 font-mono text-xs outline-none focus:border-sky-500"
            />
            <button
              type="submit"
              disabled={aiMut.isPending || !aiPrompt.trim()}
              className="inline-flex items-center gap-1 bg-sky-500 px-2.5 py-1 font-mono text-xs font-semibold text-white disabled:opacity-50"
            >
              <Send className="h-3 w-3" /> Ask
            </button>
          </form>
        </div>
      )}
    </div>
  );
}
