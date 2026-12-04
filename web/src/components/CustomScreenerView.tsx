import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Plus, Save, Send, SlidersHorizontal, Trash2, X } from "lucide-react";
import { api, dividendYieldTitle, type ScreenerFilterSpec, type StockQuote } from "@/lib/api";
import { aiErrorText, aiReplyText } from "@/lib/aiReply";
import { formatLKR, formatPct, formatPrice } from "@/lib/format";
import { NA, countWith } from "@/lib/coverage";

interface CustomScreenerViewProps {
  stocks: StockQuote[];
  sectors: string[];
  onSelectStock: (symbol: string) => void;
}

const BUILTIN_SECTIONS: {
  id: string;
  name: string;
  filters: ScreenerFilterSpec;
  sortBy: SortField;
  sortDir: "asc" | "desc";
}[] = [
  {
    id: "builtin-value",
    name: "Deep Value (P/B ≤ 1.2)",
    filters: { maxPb: 1.2 },
    sortBy: "pb",
    sortDir: "asc",
  },
  {
    id: "builtin-dividend",
    name: "Dividend Income (DY ≥ 4%)",
    filters: { minDy: 4 },
    sortBy: "dy",
    sortDir: "desc",
  },
  {
    id: "builtin-oversold",
    name: "Oversold Bounce (RSI ≤ 40)",
    filters: { maxRsi: 40 },
    sortBy: "rsi",
    sortDir: "asc",
  },
  {
    id: "builtin-momentum",
    name: "1Y Momentum Leaders (≥ 15%)",
    filters: { minRet1Y: 15, minTurnoverM: 1 },
    sortBy: "ret1y",
    sortDir: "desc",
  },
  {
    id: "builtin-crossings",
    name: "Crossings Today",
    filters: { crossingsOnly: true },
    sortBy: "turnover",
    sortDir: "desc",
  },
];

type SortField = "turnover" | "marketCap" | "pct" | "pe" | "pb" | "dy" | "rsi" | "ret1y";

function loadBYOKConfig() {
  try {
    const raw = localStorage.getItem("cse-monitor-llm-cfg");
    if (raw) return JSON.parse(raw);
  } catch {
    // ignore
  }
  return undefined;
}

export function CustomScreenerView({
  stocks,
  sectors,
  onSelectStock,
}: CustomScreenerViewProps) {
  const qc = useQueryClient();

  const [filters, setFilters] = useState<ScreenerFilterSpec>({});
  const [sortBy, setSortBy] = useState<SortField>("turnover");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");
  const [activeSectionKey, setActiveSectionKey] = useState<string>("all");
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
    mutationFn: () =>
      api.createScreenerSection({
        name: newName.trim(),
        filters,
        sortBy,
        sortDir,
      }),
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

  const filtered = useMemo(() => {
    const q = (filters.query || "").trim().toLowerCase();
    const list = stocks.filter((st) => {
      if (q && !st.symbol.toLowerCase().includes(q) && !st.name.toLowerCase().includes(q)) {
        return false;
      }
      if (filters.sector && st.sector !== filters.sector) return false;
      if (filters.maxPe !== undefined && (st.pe === undefined || st.pe <= 0 || st.pe > filters.maxPe)) {
        return false;
      }
      if (filters.maxPb !== undefined && (st.pb === undefined || st.pb <= 0 || st.pb > filters.maxPb)) {
        return false;
      }
      if (
        filters.minDy !== undefined &&
        (st.dividendYield === undefined || st.dividendYield < filters.minDy)
      ) {
        return false;
      }
      if (filters.minRsi !== undefined && (st.rsi14 === undefined || st.rsi14 < filters.minRsi)) {
        return false;
      }
      if (filters.maxRsi !== undefined && (st.rsi14 === undefined || st.rsi14 > filters.maxRsi)) {
        return false;
      }
      if (
        filters.minRet1Y !== undefined &&
        (st.return1Y === undefined || st.return1Y < filters.minRet1Y)
      ) {
        return false;
      }
      if (
        filters.minTurnoverM !== undefined &&
        st.turnover < filters.minTurnoverM * 1_000_000
      ) {
        return false;
      }
      if (filters.crossingsOnly && st.crossingVolume <= 0) return false;
      return true;
    });

    const val = (st: StockQuote): number => {
      switch (sortBy) {
        case "marketCap":
          return st.marketCap;
        case "pct":
          return st.pct;
        case "pe":
          return st.pe ?? (sortDir === "asc" ? 9999 : -1);
        case "pb":
          return st.pb ?? (sortDir === "asc" ? 9999 : -1);
        case "dy":
          return st.dividendYield ?? -1;
        case "rsi":
          return st.rsi14 ?? (sortDir === "asc" ? 999 : -1);
        case "ret1y":
          return st.return1Y ?? -999;
        default:
          return st.turnover;
      }
    };

    list.sort((a, b) => (sortDir === "desc" ? val(b) - val(a) : val(a) - val(b)));
    return list;
  }, [stocks, filters, sortBy, sortDir]);

  // Stocks that pass the non-data filters but are dropped only because a
  // filtered field has no value. Shown so missing data is not mistaken for
  // a failed condition.
  const missing = useMemo(() => {
    const q = (filters.query || "").trim().toLowerCase();
    type MissingField = { label: string; active: boolean; get: (st: StockQuote) => number | undefined };
    const all: MissingField[] = [
      { label: "P/E", active: filters.maxPe !== undefined, get: (st) => st.pe },
      { label: "P/B", active: filters.maxPb !== undefined, get: (st) => st.pb },
      { label: "DY", active: filters.minDy !== undefined, get: (st) => st.dividendYield },
      {
        label: "RSI-14",
        active: filters.minRsi !== undefined || filters.maxRsi !== undefined,
        get: (st) => st.rsi14,
      },
      { label: "1Y %", active: filters.minRet1Y !== undefined, get: (st) => st.return1Y },
    ];
    const fields = all.filter((f) => f.active);
    const byField: Record<string, number> = {};
    let total = 0;
    if (fields.length === 0) return { total, byField };
    for (const st of stocks) {
      if (q && !st.symbol.toLowerCase().includes(q) && !st.name.toLowerCase().includes(q)) continue;
      if (filters.sector && st.sector !== filters.sector) continue;
      if (filters.minTurnoverM !== undefined && st.turnover < filters.minTurnoverM * 1_000_000) continue;
      if (filters.crossingsOnly && st.crossingVolume <= 0) continue;
      let any = false;
      for (const f of fields) {
        if (f.get(st) == null) {
          byField[f.label] = (byField[f.label] || 0) + 1;
          any = true;
        }
      }
      if (any) total++;
    }
    return { total, byField };
  }, [stocks, filters]);

  const cov = useMemo(
    () => ({
      total: stocks.length,
      pe: countWith(stocks, "pe"),
      pb: countWith(stocks, "pb"),
      dy: countWith(stocks, "dividendYield"),
      rsi: countWith(stocks, "rsi14"),
      ret1y: countWith(stocks, "return1Y"),
    }),
    [stocks]
  );

  const aiMut = useMutation({
    mutationFn: (question: string) => {
      const topSummary = filtered
        .slice(0, 12)
        .map(
          (s) =>
            `${s.shortSymbol}: LKR ${s.price.toFixed(2)} (${s.pct >= 0 ? "+" : ""}${s.pct.toFixed(1)}%), MCap ${(s.marketCap / 1e9).toFixed(1)}B, PE=${s.pe?.toFixed(1) ?? "n/a"}, PB=${s.pb?.toFixed(2) ?? "n/a"}, DY=${s.dividendYield?.toFixed(1) ?? "n/a"}%, RSI=${s.rsi14?.toFixed(0) ?? "n/a"}`
        )
        .join("\n");
      return api.aiChat({
        persona: "screener_strategist",
        symbol: filtered[0]?.symbol || "JKH.N0000",
        prompt: `Screener matched ${filtered.length} CSE equities. Top matches:\n${topSummary}\n\nUser question: ${question}`,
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

  const applySection = (
    key: string,
    nextFilters: ScreenerFilterSpec,
    nextSort: SortField,
    nextDir: "asc" | "desc"
  ) => {
    setActiveSectionKey(key);
    setFilters(nextFilters);
    setSortBy(nextSort);
    setSortDir(nextDir);
  };

  const numInput = (val: number | undefined, onChange: (n: number | undefined) => void, ph: string) => (
    <input
      type="number"
      step="any"
      value={val ?? ""}
      onChange={(e) => onChange(e.target.value === "" ? undefined : Number(e.target.value))}
      placeholder={ph}
      className="w-20 border border-border bg-background px-1.5 py-0.5 font-mono text-[11px] text-foreground outline-none focus:border-amber-500"
    />
  );

  return (
    <div className="flex h-full min-h-0 flex-col border border-border bg-card">
      {/* Saved Custom Sections Strip */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1">
          <SlidersHorizontal className="mr-1 h-3.5 w-3.5 text-amber-500" />
          <button
            type="button"
            onClick={() => applySection("all", {}, "turnover", "desc")}
            className={`border px-2 py-0.5 font-mono text-[10px] ${
              activeSectionKey === "all"
                ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                : "border-border text-muted-foreground hover:text-foreground"
            }`}
          >
            All ({stocks.length})
          </button>

          {BUILTIN_SECTIONS.map((sec) => (
            <button
              key={sec.id}
              type="button"
              onClick={() => applySection(sec.id, sec.filters, sec.sortBy, sec.sortDir)}
              className={`border px-2 py-0.5 font-mono text-[10px] ${
                activeSectionKey === sec.id
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              {sec.name}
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
                onClick={() =>
                  applySection(
                    `saved-${sec.id}`,
                    sec.filters || {},
                    (sec.sortBy as SortField) || "turnover",
                    sec.sortDir || "desc"
                  )
                }
                className="px-2 py-0.5 hover:text-foreground"
              >
                ★ {sec.name}
              </button>
              <button
                type="button"
                onClick={() => deleteMut.mutate(sec.id)}
                title="Delete saved section"
                className="border-l border-border/60 px-1 py-0.5 text-muted-foreground hover:text-rose-500"
              >
                <Trash2 className="h-2.5 w-2.5" />
              </button>
            </div>
          ))}
        </div>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => setSaveOpen((v) => !v)}
            className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/10 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-600 dark:text-amber-400"
          >
            <Plus className="h-3 w-3" /> Save Section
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
            SAVE CURRENT FILTERS AS CUSTOM SECTION (UNLIMITED, FREE):
          </span>
          <input
            autoFocus
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder="e.g. Banks Under 1x Book"
            className="w-56 border border-border bg-background px-2 py-0.5 font-mono text-xs text-foreground outline-none focus:border-amber-500"
          />
          <button
            type="submit"
            disabled={!newName.trim() || saveMut.isPending}
            className="inline-flex items-center gap-1 bg-amber-500 px-2.5 py-0.5 font-mono text-[10.5px] font-bold text-black disabled:opacity-50"
          >
            <Save className="h-3 w-3" /> Save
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

      {/* Multi-Criteria Filter Controls */}
      <div className="flex flex-wrap items-center gap-2 border-b border-border bg-muted/20 px-2.5 py-1.5 font-mono text-[10px]">
        <select
          value={filters.sector || ""}
          onChange={(e) => setFilters((f) => ({ ...f, sector: e.target.value || undefined }))}
          className="max-w-[160px] border border-border bg-background px-1.5 py-0.5 text-[10.5px] text-foreground outline-none"
        >
          <option value="">All GICS Sectors</option>
          {sectors.map((sec) => (
            <option key={sec} value={sec}>
              {sec}
            </option>
          ))}
        </select>

        <label className="flex items-center gap-1 text-muted-foreground">
          Max P/E {numInput(filters.maxPe, (v) => setFilters((f) => ({ ...f, maxPe: v })), "e.g. 12")}
        </label>
        <label className="flex items-center gap-1 text-muted-foreground">
          Max P/B {numInput(filters.maxPb, (v) => setFilters((f) => ({ ...f, maxPb: v })), "e.g. 1.2")}
        </label>
        <label className="flex items-center gap-1 text-muted-foreground">
          Min DY% {numInput(filters.minDy, (v) => setFilters((f) => ({ ...f, minDy: v })), "e.g. 4")}
        </label>
        <label className="flex items-center gap-1 text-muted-foreground">
          Max RSI {numInput(filters.maxRsi, (v) => setFilters((f) => ({ ...f, maxRsi: v })), "e.g. 45")}
        </label>
        <label className="flex items-center gap-1 text-muted-foreground">
          Min 1Y%{" "}
          {numInput(filters.minRet1Y, (v) => setFilters((f) => ({ ...f, minRet1Y: v })), "e.g. 10")}
        </label>
        <label className="flex items-center gap-1 text-muted-foreground">
          Min T/O (M){" "}
          {numInput(
            filters.minTurnoverM,
            (v) => setFilters((f) => ({ ...f, minTurnoverM: v })),
            "e.g. 5"
          )}
        </label>

        <label className="inline-flex cursor-pointer items-center gap-1 text-muted-foreground">
          <input
            type="checkbox"
            checked={Boolean(filters.crossingsOnly)}
            onChange={(e) =>
              setFilters((f) => ({ ...f, crossingsOnly: e.target.checked || undefined }))
            }
          />
          Crossings
        </label>

        <span className="ml-auto font-semibold text-foreground tabular">
          {filtered.length} MATCHES
        </span>
        {missing.total > 0 && (
          <span
            className="tabular text-amber-600 dark:text-amber-400"
            title={Object.entries(missing.byField)
              .map(([k, v]) => `${v} without ${k}`)
              .join(", ")}
          >
            {missing.total} EXCLUDED: NO DATA (
            {Object.entries(missing.byField)
              .map(([k, v]) => `${k} ${v}`)
              .join(", ")}
            )
          </span>
        )}
      </div>

      {/* Results Table */}
      <div className="min-h-0 flex-1 overflow-auto">
        <table className="w-full text-left font-mono text-[11px] tabular">
          <thead className="sticky top-0 z-10 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
            <tr>
              <th className="px-2.5 py-1.5">Symbol / Company</th>
              <th className="px-2 py-1.5">Sector</th>
              <th className="px-2 py-1.5 text-right">Price</th>
              <th
                onClick={() => {
                  setSortBy("pct");
                  setSortDir((d) => (d === "desc" ? "asc" : "desc"));
                }}
                className="cursor-pointer px-2 py-1.5 text-right hover:text-foreground"
              >
                Chg %
              </th>
              <th
                onClick={() => {
                  setSortBy("pe");
                  setSortDir((d) => (d === "asc" ? "desc" : "asc"));
                }}
                className="cursor-pointer px-2 py-1.5 text-right hover:text-foreground"
              >
                P/E <span className="font-normal opacity-60">{cov.pe}/{cov.total}</span>
              </th>
              <th
                onClick={() => {
                  setSortBy("pb");
                  setSortDir((d) => (d === "asc" ? "desc" : "asc"));
                }}
                className="cursor-pointer px-2 py-1.5 text-right hover:text-foreground"
              >
                P/B <span className="font-normal opacity-60">{cov.pb}/{cov.total}</span>
              </th>
              <th
                onClick={() => {
                  setSortBy("dy");
                  setSortDir("desc");
                }}
                className="cursor-pointer px-2 py-1.5 text-right hover:text-foreground"
              >
                DY % <span className="font-normal opacity-60">{cov.dy}/{cov.total}</span>
              </th>
              <th
                onClick={() => {
                  setSortBy("rsi");
                  setSortDir((d) => (d === "asc" ? "desc" : "asc"));
                }}
                className="cursor-pointer px-2 py-1.5 text-right hover:text-foreground"
              >
                RSI-14 <span className="font-normal opacity-60">{cov.rsi}/{cov.total}</span>
              </th>
              <th
                onClick={() => {
                  setSortBy("ret1y");
                  setSortDir("desc");
                }}
                className="cursor-pointer px-2 py-1.5 text-right hover:text-foreground"
              >
                1Y % <span className="font-normal opacity-60">{cov.ret1y}/{cov.total}</span>
              </th>
              <th
                onClick={() => {
                  setSortBy("turnover");
                  setSortDir("desc");
                }}
                className="cursor-pointer px-2.5 py-1.5 text-right hover:text-foreground"
              >
                Turnover
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/40">
            {filtered.map((st) => (
              <tr
                key={st.symbol}
                onClick={() => onSelectStock(st.symbol)}
                className="cursor-pointer transition-colors hover:bg-muted/40"
              >
                <td className="px-2.5 py-1.5">
                  <div className="font-semibold text-foreground">{st.shortSymbol}</div>
                  <div className="max-w-[165px] truncate font-sans text-[10px] text-muted-foreground">
                    {st.name}
                  </div>
                </td>
                <td className="max-w-[120px] truncate px-2 py-1.5 font-sans text-[10px] text-muted-foreground">
                  {st.sector || "—"}
                </td>
                <td className="px-2 py-1.5 text-right font-semibold text-foreground">
                  {formatPrice(st.price)}
                </td>
                <td
                  className={`px-2 py-1.5 text-right font-semibold ${
                    st.pct >= 0 ? "text-emerald-500" : "text-rose-500"
                  }`}
                >
                  {formatPct(st.pct)}
                </td>
                <td className="px-2 py-1.5 text-right">{st.pe != null ? st.pe.toFixed(1) : NA}</td>
                <td className="px-2 py-1.5 text-right">{st.pb != null ? st.pb.toFixed(2) : NA}</td>
                <td className="px-2 py-1.5 text-right text-emerald-500" title={dividendYieldTitle(st)}>
                  {st.dividendYield != null ? `${st.dividendYield.toFixed(2)}%` : NA}
                </td>
                <td className="px-2 py-1.5 text-right">
                  {st.rsi14 != null ? st.rsi14.toFixed(0) : NA}
                </td>
                <td
                  className={`px-2 py-1.5 text-right ${
                    (st.return1Y ?? 0) >= 0 ? "text-emerald-500" : "text-rose-500"
                  }`}
                >
                  {st.return1Y != null ? formatPct(st.return1Y) : NA}
                </td>
                <td className="px-2.5 py-1.5 text-right">{formatLKR(st.turnover)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* Screener AI Chat Drawer */}
      {aiOpen && (
        <div className="flex h-52 shrink-0 flex-col border-t-2 border-sky-500/60 bg-background">
          <div className="flex items-center justify-between border-b border-border bg-sky-500/10 px-3 py-1">
            <span className="font-mono text-[10.5px] font-semibold text-sky-600 dark:text-sky-400">
              STOCK SCREENER AI CHAT ({filtered.length} MATCHED EQUITIES)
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
                Ask AI to rank, compare, or screen the {filtered.length} currently matched CSE stocks.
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
