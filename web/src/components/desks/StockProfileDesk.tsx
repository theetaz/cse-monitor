import { useMemo, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  ArrowUpRight,
  BarChart3,
  Bot,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  FileText,
  Newspaper,
  PanelLeftOpen,
  PanelRightOpen,
  RefreshCw,
  Search,
  Send,
  Sparkles,
  Scale,
  Star,
  Table2,
  TrendingUp,
  Users,
  X,
} from "lucide-react";
import {
  api,
  type AnnouncementDetail,
  type CorrelatedEvent,
  type MarketOverview,
  type StockQuote,
} from "@/lib/api";
import { aiReplyText } from "@/lib/aiReply";
import { formatCompact, formatLKR, formatPct, formatPrice } from "@/lib/format";
import { TradingChart } from "@/components/TradingChart";
import {
  CompanyCapitalFlowDiagram,
  FinancialsVisualCharts,
  OverviewVisualStrip,
  PeersScatterChart,
  ShareholdersOwnershipVisual,
  SignalsRadarAndGauge,
  TechnicalOscillatorChart,
} from "@/components/ProfileVisuals";
import { TickerLink } from "@/components/TickerLink";
import { InvestorLink } from "@/components/InvestorLink";
import { FilingStatusBadge, filingPeriodLabel, isUsableFiling } from "@/components/FilingStatusBadge";
import { Skeleton, TopProgressBar } from "@/components/ui/skeleton";
import { FinancialsPanel } from "@/components/financials/FinancialsPanel";
import { ValuationPanel } from "@/components/financials/ValuationPanel";

interface StockProfileDeskProps {
  symbol: string;
  stocks: StockQuote[];
  overview?: MarketOverview;
  isStarred: (sym: string) => boolean;
  onToggleStar: (sym: string) => void;
  onSelectSymbol: (sym: string) => void;
  onSelectInvestor?: (investorName: string) => void;
}

type ProfileTab = "summary" | "charts" | "signals" | "financials" | "valuation" | "shareholders" | "peers";
type DocTab = "quarterly" | "annual" | "other";
type WireTab = "announcements" | "media";
type Period = "1D" | "1W" | "1M" | "3M" | "1Y";

function loadBYOKConfig() {
  try {
    const raw = localStorage.getItem("cse-monitor-llm-cfg");
    if (!raw) return undefined;
    const parsed = JSON.parse(raw);
    if (parsed?.apiKey || parsed?.baseUrl) return parsed;
  } catch {
    // ignore
  }
  return undefined;
}

function YoYBadge({ label, value }: { label: string; value?: number }) {
  if (value === undefined || value === null) return null;
  const pos = value >= 0;
  return (
    <span className="inline-flex items-center gap-0.5 font-mono text-[10px] tabular">
      <span className="text-muted-foreground">{label}:</span>
      <span className={pos ? "font-semibold text-emerald-500" : "font-semibold text-rose-500"}>
        {pos ? "+" : ""}
        {value.toFixed(0)}%
      </span>
    </span>
  );
}

function ImportanceBars({ level }: { level: number }) {
  return (
    <span className="inline-flex items-center gap-[2px]" title={`Impact level ${level}/3`}>
      {[1, 2, 3].map((i) => (
        <span
          key={i}
          className={`h-2.5 w-[3px] rounded-[1px] ${
            i <= level
              ? level >= 3
                ? "bg-emerald-500"
                : level === 2
                  ? "bg-amber-500"
                  : "bg-sky-500"
              : "bg-border"
          }`}
        />
      ))}
    </span>
  );
}

function toneClasses(tone: string) {
  switch (tone) {
    case "emerald":
      return "border-emerald-500/35 bg-emerald-500/12 text-emerald-600 dark:text-emerald-400";
    case "amber":
      return "border-amber-500/35 bg-amber-500/12 text-amber-600 dark:text-amber-400";
    case "sky":
      return "border-sky-500/35 bg-sky-500/12 text-sky-600 dark:text-sky-400";
    case "rose":
      return "border-rose-500/35 bg-rose-500/12 text-rose-600 dark:text-rose-400";
    default:
      return "border-border bg-muted text-muted-foreground";
  }
}

export function StockProfileDesk({
  symbol,
  stocks,
  isStarred,
  onToggleStar,
  onSelectSymbol,
  onSelectInvestor,
}: StockProfileDeskProps) {
  const qc = useQueryClient();

  const [tab, setTab] = useState<ProfileTab>("summary");
  const [docTab, setDocTab] = useState<DocTab>("quarterly");
  const [wireTab, setWireTab] = useState<WireTab>("announcements");
  const [period, setPeriod] = useState<Period>("1Y");
  const [leftOpen, setLeftOpen] = useState(true);
  const [rightOpen, setRightOpen] = useState(true);
  const [onlyHighImpact, setOnlyHighImpact] = useState(false);

  // Ticker quick-switcher popover state
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pickerQuery, setPickerQuery] = useState("");

  // Expanded announcement detail cache
  const [expandedAnncId, setExpandedAnncId] = useState<number | null>(null);
  const [anncDetails, setAnncDetails] = useState<Record<number, AnnouncementDetail>>({});

  // Selected chart event highlight
  const [selectedEvent, setSelectedEvent] = useState<CorrelatedEvent | null>(null);

  // Cross-CSE shareholder search
  const [shQuery, setShQuery] = useState("");
  const [shActiveSearch, setShActiveSearch] = useState("");

  // Scoped Ask AI drawer
  const [aiOpen, setAiOpen] = useState(false);
  const [aiInput, setAiInput] = useState("");
  const [aiMessages, setAiMessages] = useState<{ role: "user" | "assistant"; text: string }[]>([]);

  const profileQuery = useQuery({
    queryKey: ["stock-profile", symbol, period],
    queryFn: () => api.stockProfile(symbol, period),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });

  const shSearchQuery = useQuery({
    queryKey: ["shareholder-search", shActiveSearch],
    queryFn: () => api.searchShareholders(shActiveSearch, 60),
    enabled: shActiveSearch.trim().length >= 2,
    staleTime: 60_000,
  });

  const parseFilingsMut = useMutation({
    mutationFn: (limit: number) => api.parseCompanyFilings(symbol, limit),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["stock-profile", symbol] });
      qc.invalidateQueries({ queryKey: ["stocks"] });
    },
  });

  const aiSummaryMut = useMutation({
    mutationFn: () => api.stockSummary(symbol, loadBYOKConfig()),
    onSuccess: (brief) => {
      qc.setQueryData(["stock-profile", symbol, period], (old: typeof profileQuery.data) =>
        old ? { ...old, brief } : old
      );
    },
  });

  const aiChatMut = useMutation({
    mutationFn: (prompt: string) =>
      api.aiChat({
        persona: "equity_analyst",
        symbol,
        prompt,
        llm: loadBYOKConfig(),
      }),
    onSuccess: (res) => {
      setAiMessages((prev) => [...prev, { role: "assistant", text: aiReplyText(res) }]);
    },
    onError: (err) => {
      setAiMessages((prev) => [
        ...prev,
        { role: "assistant", text: `Unable to reach analyst engine: ${(err as Error).message}` },
      ]);
    },
  });

  const profile = profileQuery.data;
  const quote = profile?.quote;

  const filteredPickerStocks = useMemo(() => {
    const q = pickerQuery.trim().toLowerCase();
    const list = q
      ? stocks.filter(
          (s) =>
            s.symbol.toLowerCase().includes(q) ||
            s.shortSymbol.toLowerCase().includes(q) ||
            s.name.toLowerCase().includes(q)
        )
      : stocks.slice(0, 40);
    return list.slice(0, 30);
  }, [stocks, pickerQuery]);

  const filteredDocs = useMemo(() => {
    const docs = profile?.documents || [];
    return docs.filter((d) => d.docType === docTab);
  }, [profile?.documents, docTab]);

  const filteredAnnc = useMemo(() => {
    const list = profile?.announcements || [];
    return onlyHighImpact ? list.filter((a) => a.importance >= 3) : list;
  }, [profile?.announcements, onlyHighImpact]);

  const toggleExpandAnnc = async (anncId: number) => {
    if (expandedAnncId === anncId) {
      setExpandedAnncId(null);
      return;
    }
    setExpandedAnncId(anncId);
    if (anncId > 0 && !anncDetails[anncId]) {
      try {
        const det = await api.announcementDetail(anncId);
        setAnncDetails((prev) => ({ ...prev, [anncId]: det }));
      } catch {
        // leave fallback text
      }
    }
  };

  const handleSendAI = (promptText?: string) => {
    const text = (promptText ?? aiInput).trim();
    if (!text || aiChatMut.isPending) return;
    setAiMessages((prev) => [...prev, { role: "user", text }]);
    if (!promptText) setAiInput("");
    aiChatMut.mutate(text);
  };

  const starred = isStarred(symbol);
  const priceUp = (quote?.change ?? 0) >= 0;

  return (
    <div className="relative flex h-full min-h-0 flex-col bg-background">
      <TopProgressBar active={profileQuery.isFetching || parseFilingsMut.isPending} />

      <div className="flex min-h-0 flex-1 gap-1.5 overflow-hidden">
        {/* LEFT RAIL: FINANCIAL DOCUMENTS */}
        {leftOpen ? (
          <aside className="hidden w-[276px] shrink-0 flex-col border border-border bg-card lg:flex">
            <div className="flex items-center justify-between border-b border-border bg-muted/40 px-2.5 py-2">
              <div className="flex items-center gap-1.5">
                <FileText className="h-3.5 w-3.5 text-amber-500" />
                <span className="font-mono text-[11px] font-semibold uppercase tracking-wider text-foreground">
                  Financial Documents
                </span>
              </div>
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => parseFilingsMut.mutate(4)}
                  disabled={parseFilingsMut.isPending}
                  title="Parse latest 4 CSE PDFs for YoY growth & Top 20 shareholders"
                  className="inline-flex items-center gap-1 border border-border bg-background px-1.5 py-0.5 font-mono text-[9.5px] text-amber-600 transition-colors hover:border-amber-500/50 dark:text-amber-400 disabled:opacity-50"
                >
                  <RefreshCw
                    className={`h-2.5 w-2.5 ${parseFilingsMut.isPending ? "animate-spin" : ""}`}
                  />
                  {parseFilingsMut.isPending ? "Parsing" : "Parse PDFs"}
                </button>
                <button
                  type="button"
                  onClick={() => setLeftOpen(false)}
                  className="p-0.5 text-muted-foreground hover:text-foreground"
                  title="Collapse Financial Documents"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>

            {/* Quarterly | Annual | Other tabs */}
            <div className="grid grid-cols-3 border-b border-border bg-muted/20 p-1 text-[10px]">
              {(["quarterly", "annual", "other"] as DocTab[]).map((dt) => {
                const count = (profile?.documents || []).filter((d) => d.docType === dt).length;
                return (
                  <button
                    key={dt}
                    type="button"
                    onClick={() => setDocTab(dt)}
                    className={`flex items-center justify-center gap-1 py-1 font-mono uppercase tracking-wider ${
                      docTab === dt
                        ? "border border-amber-500/40 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                        : "text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    <span>{dt}</span>
                    <span className="text-[9px] opacity-70">{count}</span>
                  </button>
                );
              })}
            </div>

            <div className="flex-1 space-y-1.5 overflow-y-auto p-2">
              {profileQuery.isLoading ? (
                Array.from({ length: 5 }).map((_, i) => (
                  <div key={i} className="space-y-1.5 border border-border p-2">
                    <Skeleton className="h-3 w-4/5" />
                    <Skeleton className="h-2.5 w-1/2" />
                    <Skeleton className="h-4 w-full" />
                  </div>
                ))
              ) : filteredDocs.length === 0 ? (
                <div className="border border-dashed border-border p-3 text-center font-mono text-[11px] text-muted-foreground">
                  No {docTab} PDFs listed for {symbol}.
                </div>
              ) : (
                filteredDocs.map((doc) => (
                  <div
                    key={doc.pdfUrl || doc.id}
                    className="group border border-border bg-background/60 p-2 transition-colors hover:border-amber-500/40"
                  >
                    <div className="flex items-start justify-between gap-1.5">
                      <a
                        href={doc.pdfUrl}
                        target="_blank"
                        rel="noreferrer"
                        className="line-clamp-2 text-[11.5px] font-medium leading-snug text-foreground group-hover:text-amber-600 dark:group-hover:text-amber-400"
                      >
                        {doc.title}
                      </a>
                      <a
                        href={doc.pdfUrl}
                        target="_blank"
                        rel="noreferrer"
                        title="Open official CSE PDF"
                        className="shrink-0 text-muted-foreground hover:text-amber-500"
                      >
                        <ExternalLink className="h-3 w-3" />
                      </a>
                    </div>
                    <div className="mt-1 flex items-center justify-between font-mono text-[9.5px] text-muted-foreground tabular">
                      <span>{doc.filingDate || "CSE Filing"}</span>
                      {doc.uploadedDate && <span>Uploaded {doc.uploadedDate}</span>}
                    </div>

                    {doc.parsed ? (
                      <div className="mt-1.5 border-t border-border/60 pt-1.5">
                        <div className="flex flex-wrap items-center justify-between gap-1">
                          <span className="font-mono text-[9.5px] font-semibold text-sky-600 dark:text-sky-400">
                            YoY Growth
                          </span>
                          {doc.eps !== undefined && (
                            <span className="font-mono text-[10px] tabular text-foreground">
                              EPS: <span className="font-semibold">{doc.eps.toFixed(2)}</span>{" "}
                              {doc.epsYoyPct !== undefined && (
                                <span
                                  className={
                                    doc.epsYoyPct >= 0 ? "text-emerald-500" : "text-rose-500"
                                  }
                                >
                                  ({doc.epsYoyPct >= 0 ? "+" : ""}
                                  {doc.epsYoyPct.toFixed(0)}%)
                                </span>
                              )}
                            </span>
                          )}
                        </div>
                        <div className="mt-0.5 flex flex-wrap gap-x-2.5 gap-y-0.5">
                          <YoYBadge label="R" value={doc.revYoyPct} />
                          <YoYBadge label="PBTx" value={doc.pbtYoyPct} />
                          <YoYBadge label="NP" value={doc.npYoyPct} />
                          {doc.nav !== undefined && (
                            <span className="font-mono text-[10px] text-muted-foreground tabular">
                              NAV: <span className="text-foreground">{doc.nav.toFixed(2)}</span>
                            </span>
                          )}
                        </div>
                      </div>
                    ) : (
                      <div className="mt-1.5 flex items-center justify-between border-t border-border/50 pt-1 font-mono text-[9.5px] text-muted-foreground">
                        <span>Official CSE PDF</span>
                        <span className="text-amber-600/80 dark:text-amber-400/80">
                          Click Parse PDFs ↑
                        </span>
                      </div>
                    )}
                  </div>
                ))
              )}
            </div>
          </aside>
        ) : (
          <button
            type="button"
            onClick={() => setLeftOpen(true)}
            title="Show Financial Documents"
            className="hidden w-7 shrink-0 flex-col items-center gap-2 border border-border bg-card py-3 text-muted-foreground hover:text-foreground lg:flex"
          >
            <PanelLeftOpen className="h-3.5 w-3.5 text-amber-500" />
            <span className="font-mono text-[9px] uppercase tracking-widest [writing-mode:vertical-rl]">
              Documents
            </span>
          </button>
        )}

        {/* CENTER WORKSPACE: TICKER HEADER + 6 KPIs + 6 DEEP-DIVE TABS */}
        <section className="flex min-w-0 flex-1 flex-col border border-border bg-card lg:h-full lg:min-h-0">
          {/* Identity + 6 TTM KPIs header strip */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-2">
            {/* Left: Ticker switcher + price */}
            <div className="flex flex-wrap items-center gap-3">
              <div className="relative">
                <button
                  type="button"
                  onClick={() => setPickerOpen((v) => !v)}
                  className="flex items-center gap-2 border border-border bg-background px-2.5 py-1.5 text-left transition-colors hover:border-amber-500/50"
                >
                  <div>
                    <div className="flex items-center gap-1.5">
                      <span className="font-mono text-sm font-bold text-foreground">
                        {symbol}
                      </span>
                      <ChevronDown className="h-3.5 w-3.5 text-muted-foreground" />
                    </div>
                    <div className="max-w-[200px] truncate text-[10.5px] text-muted-foreground">
                      {quote?.name || "Loading company…"}
                    </div>
                  </div>
                </button>

                {pickerOpen && (
                  <div className="terminal-modal absolute left-0 top-full z-40 mt-1 w-72 border border-border bg-card shadow-xl">
                    <div className="flex items-center gap-1.5 border-b border-border px-2 py-1.5">
                      <Search className="h-3.5 w-3.5 text-muted-foreground" />
                      <input
                        autoFocus
                        value={pickerQuery}
                        onChange={(e) => setPickerQuery(e.target.value)}
                        placeholder="Switch CSE ticker (JKH, COMB, SAMP)..."
                        className="w-full bg-transparent font-mono text-xs text-foreground outline-none placeholder:text-muted-foreground"
                      />
                      <button
                        type="button"
                        onClick={() => setPickerOpen(false)}
                        className="text-muted-foreground hover:text-foreground"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                    <div className="max-h-64 overflow-y-auto">
                      {filteredPickerStocks.map((st) => (
                        <button
                          key={st.symbol}
                          type="button"
                          onClick={() => {
                            onSelectSymbol(st.symbol);
                            setPickerOpen(false);
                            setPickerQuery("");
                          }}
                          className={`flex w-full items-center justify-between border-b border-border/40 px-2.5 py-1.5 text-left text-xs hover:bg-muted/60 ${
                            st.symbol === symbol ? "bg-amber-500/10" : ""
                          }`}
                        >
                          <div className="min-w-0 pr-2">
                            <div className="font-mono font-semibold text-foreground">
                              {st.symbol}
                            </div>
                            <div className="truncate text-[10px] text-muted-foreground">
                              {st.name}
                            </div>
                          </div>
                          <div className="shrink-0 text-right font-mono tabular">
                            <div className="text-[11px] font-semibold">
                              {formatPrice(st.price)}
                            </div>
                            <div
                              className={`text-[10px] ${
                                st.pct >= 0 ? "text-emerald-500" : "text-rose-500"
                              }`}
                            >
                              {formatPct(st.pct)}
                            </div>
                          </div>
                        </button>
                      ))}
                    </div>
                  </div>
                )}
              </div>

              <button
                type="button"
                onClick={() => onToggleStar(symbol)}
                title={starred ? "Remove from Watchlist" : "Add to Watchlist"}
                className={`border p-1.5 transition-colors ${
                  starred
                    ? "border-amber-500/50 bg-amber-500/15 text-amber-500"
                    : "border-border text-muted-foreground hover:text-foreground"
                }`}
              >
                <Star className={`h-3.5 w-3.5 ${starred ? "fill-amber-500" : ""}`} />
              </button>

              <div className="min-w-[125px]">
                <div className="font-mono text-lg font-bold leading-none text-foreground tabular">
                  <span className="mr-1 text-[11px] font-normal text-muted-foreground">LKR</span>
                  {quote ? formatPrice(quote.price) : "—"}
                </div>
                <div
                  className={`mt-0.5 font-mono text-[11px] font-medium tabular ${
                    priceUp ? "text-emerald-500" : "text-rose-500"
                  }`}
                >
                  {quote
                    ? `${priceUp ? "+" : ""}${quote.change.toFixed(2)} (${formatPct(quote.pct)})`
                    : "—"}
                </div>
              </div>

              {profile && (
                <div className="hidden flex-col gap-0.5 xl:flex">
                  {quote?.sector && (
                    <span className="inline-flex w-fit border border-border bg-background px-1.5 py-0.5 font-mono text-[9.5px] uppercase text-muted-foreground">
                      {quote.sector}
                    </span>
                  )}
                  <span
                    className={`inline-flex w-fit border px-1.5 py-0.5 font-mono text-[9.5px] font-semibold ${
                      profile.smartScore >= 65
                        ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-500"
                        : profile.smartScore <= 40
                          ? "border-rose-500/40 bg-rose-500/10 text-rose-500"
                          : "border-amber-500/40 bg-amber-500/10 text-amber-500"
                    }`}
                  >
                    HEURISTIC SCORE {profile.smartScore}/100
                  </span>
                </div>
              )}
            </div>

            {/* Right: 6 TTM KPI cards (EPS, P/E, NAV, P/B, ROE, DY) */}
            <div className="flex flex-col items-end">
              <div className="grid grid-cols-6 gap-1.5 border border-border bg-background px-2.5 py-1.5">
                {[
                  {
                    label: "EPS TTM",
                    val: profile?.kpis.eps !== undefined ? profile.kpis.eps.toFixed(2) : "n/a",
                    basis: profile?.kpis.epsBasis,
                  },
                  {
                    label: "P/E",
                    val: profile?.kpis.pe !== undefined ? profile.kpis.pe.toFixed(2) : "n/a",
                    basis: profile?.kpis.peBasis,
                  },
                  {
                    label: "NAV",
                    val: profile?.kpis.nav !== undefined ? profile.kpis.nav.toFixed(2) : "n/a",
                    basis: profile?.kpis.navBasis,
                  },
                  {
                    label: "P/B",
                    val: profile?.kpis.pb !== undefined ? profile.kpis.pb.toFixed(2) : "n/a",
                    basis: profile?.kpis.pbBasis,
                  },
                  {
                    label: "ROE",
                    val: profile?.kpis.roe !== undefined ? `${profile.kpis.roe.toFixed(1)}%` : "n/a",
                    basis: profile?.kpis.roeBasis,
                  },
                  {
                    label: "DY",
                    val: profile?.kpis.dy !== undefined ? `${profile.kpis.dy.toFixed(2)}%` : "n/a",
                    basis: undefined,
                  },
                ].map((k) => (
                  <div
                    key={k.label}
                    className="min-w-[46px] text-center"
                    title={k.basis || (profile?.kpis.reasons || []).join("\n") || undefined}
                  >
                    <div className="font-mono text-[9px] uppercase tracking-wider text-muted-foreground">
                      {k.label}
                    </div>
                    <div
                      className={`font-mono text-xs font-bold tabular ${
                        k.val === "n/a" ? "text-muted-foreground" : "text-foreground"
                      }`}
                    >
                      {k.val}
                      {k.basis && profile?.kpis.unverified && k.label !== "DY" ? (
                        <span className="ml-0.5 text-amber-500">*</span>
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
              <span
                className="mt-0.5 max-w-[420px] truncate font-mono text-[9px] text-muted-foreground"
                title={[profile?.kpis.note, ...(profile?.kpis.reasons || [])].filter(Boolean).join("\n")}
              >
                {profile?.kpis.note || "From parsed CSE filings"}
                {profile?.kpis.epsPeriodEnd ? ` · EPS to ${profile.kpis.epsPeriodEnd}` : ""}
                {profile?.kpis.unverified ? " · * includes values flagged for review" : ""}
              </span>
            </div>
          </div>

          {/* 6 Sub-Tabs + Timeframe + Ask AI bar */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/20 px-2.5 py-1.5">
            <div className="flex flex-wrap items-center gap-1">
              {(
                [
                  { id: "summary", label: "AI Summary", icon: Sparkles },
                  { id: "charts", label: "Charts", icon: BarChart3 },
                  { id: "signals", label: "Signals", icon: Activity },
                  { id: "financials", label: "Financials", icon: Table2 },
                  { id: "valuation", label: "Valuation", icon: Scale },
                  { id: "shareholders", label: "Shareholders", icon: Users },
                  { id: "peers", label: "Peers", icon: TrendingUp },
                ] as const
              ).map(({ id, label, icon: Icon }) => (
                <button
                  key={id}
                  type="button"
                  onClick={() => setTab(id)}
                  className={`inline-flex items-center gap-1.5 border px-2.5 py-1 font-mono text-[11px] transition-colors ${
                    tab === id
                      ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                      : "border-transparent text-muted-foreground hover:border-border hover:text-foreground"
                  }`}
                >
                  <Icon className="h-3 w-3" />
                  <span>{label}</span>
                  {id === "shareholders" && (profile?.shareholders.length ?? 0) > 0 && (
                    <span className="text-[9px] opacity-75">({profile?.shareholders.length})</span>
                  )}
                  {id === "peers" && (profile?.peers.peerCount ?? 0) > 0 && (
                    <span className="text-[9px] opacity-75">({profile?.peers.peerCount})</span>
                  )}
                </button>
              ))}
            </div>

            <div className="flex items-center gap-1.5">
              {tab === "charts" && (
                <div className="flex items-center border border-border bg-background">
                  {(["1D", "1W", "1M", "3M", "1Y"] as Period[]).map((p) => (
                    <button
                      key={p}
                      type="button"
                      onClick={() => {
                        setPeriod(p);
                        setSelectedEvent(null);
                      }}
                      className={`px-2 py-0.5 font-mono text-[10px] cursor-pointer ${
                        period === p
                          ? "bg-amber-500 font-semibold text-black"
                          : "text-muted-foreground hover:text-foreground"
                      }`}
                    >
                      {p}
                    </button>
                  ))}
                </div>
              )}

              <button
                type="button"
                onClick={() => setAiOpen((v) => !v)}
                className={`inline-flex items-center gap-1.5 border px-2.5 py-1 font-mono text-[10.5px] font-semibold transition-colors ${
                  aiOpen
                    ? "border-sky-500 bg-sky-500 text-white"
                    : "border-sky-500/50 bg-sky-500/15 text-sky-600 hover:bg-sky-500/25 dark:text-sky-400"
                }`}
              >
                <Bot className="h-3.5 w-3.5" />
                <span>Ask AI</span>
              </button>
            </div>
          </div>

          {/* Main scrollable center body */}
          <div className="flex-1 overflow-y-auto p-3">
            {profileQuery.isLoading && !profile ? (
              <div className="space-y-3">
                <Skeleton className="h-6 w-64" />
                <Skeleton className="h-24 w-full" />
                <div className="grid grid-cols-2 gap-3">
                  <Skeleton className="h-32 w-full" />
                  <Skeleton className="h-32 w-full" />
                </div>
              </div>
            ) : profile ? (
              <>
                {/* TAB 1: AI SUMMARY */}
                {tab === "summary" && (
                  <div className="space-y-4">
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-2">
                      <div>
                        <h2 className="text-base font-bold text-foreground">Executive Overview</h2>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          {profile.brief.usedLlm
                            ? "Synthesized via LLM from live CSE filings & market telemetry"
                            : "Structured real-time brief from live CSE quotes, PDF filings & disclosures"}
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => aiSummaryMut.mutate()}
                        disabled={aiSummaryMut.isPending}
                        className="inline-flex items-center gap-1.5 border border-amber-500/50 bg-amber-500/10 px-2.5 py-1 font-mono text-[10.5px] font-semibold text-amber-600 hover:bg-amber-500/20 dark:text-amber-400 disabled:opacity-50"
                      >
                        <Sparkles
                          className={`h-3 w-3 ${aiSummaryMut.isPending ? "animate-spin" : ""}`}
                        />
                        {aiSummaryMut.isPending ? "Synthesizing..." : "Refresh AI Summary"}
                      </button>
                    </div>

                    <div className="space-y-3 text-[13px] leading-relaxed text-foreground/90">
                      <p className="whitespace-pre-line">{profile.brief.overview}</p>
                      {profile.company?.businessSummary && (
                        <p className="border-l-2 border-amber-500/60 bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
                          {profile.company.businessSummary}
                        </p>
                      )}
                    </div>

                    {/* Visual Capital Structure & Income Waterfall Flow Diagram */}
                    <CompanyCapitalFlowDiagram
                      profile={profile}
                      onSelectInvestor={onSelectInvestor}
                    />

                    {/* 1Y Sparkchart + 52W Price Range & Valuation Gauges */}
                    <OverviewVisualStrip profile={profile} />

                    {/* Financial Performance + Valuation Posture */}
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                      <div className="border border-border bg-background/60 p-3">
                        <div className="font-mono text-[10px] font-semibold uppercase tracking-wider text-amber-600 dark:text-amber-400">
                          Financial Performance
                        </div>
                        <p className="mt-1.5 text-xs leading-relaxed text-foreground/90">
                          {profile.brief.financials}
                        </p>
                      </div>
                      <div className="border border-border bg-background/60 p-3">
                        <div className="font-mono text-[10px] font-semibold uppercase tracking-wider text-sky-600 dark:text-sky-400">
                          Valuation & Momentum Posture
                        </div>
                        <p className="mt-1.5 text-xs leading-relaxed text-foreground/90">
                          {profile.brief.valuation}
                        </p>
                      </div>
                    </div>

                    {/* Catalysts & Risks */}
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                      <div className="border border-emerald-500/30 bg-emerald-500/5 p-3">
                        <div className="font-mono text-[10px] font-semibold uppercase tracking-wider text-emerald-600 dark:text-emerald-400">
                          Key Catalysts & Disclosures
                        </div>
                        <ul className="mt-1.5 space-y-1 text-xs text-foreground/90">
                          {profile.brief.catalysts.map((c, idx) => (
                            <li key={idx} className="flex gap-1.5">
                              <span className="text-emerald-500">▸</span>
                              <span>{c}</span>
                            </li>
                          ))}
                        </ul>
                      </div>
                      <div className="border border-rose-500/30 bg-rose-500/5 p-3">
                        <div className="font-mono text-[10px] font-semibold uppercase tracking-wider text-rose-600 dark:text-rose-400">
                          Key Risks & Watch Items
                        </div>
                        <ul className="mt-1.5 space-y-1 text-xs text-foreground/90">
                          {profile.brief.risks.map((r, idx) => (
                            <li key={idx} className="flex gap-1.5">
                              <span className="text-rose-500">▸</span>
                              <span>{r}</span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    </div>

                    {/* Consolidated Financial Performance Summary preview */}
                    <div className="border border-border bg-background/50">
                      <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5">
                        <span className="font-mono text-[10.5px] font-semibold uppercase tracking-wider text-foreground">
                          Consolidated Financial Performance Summary
                        </span>
                        <button
                          type="button"
                          onClick={() => setTab("financials")}
                          className="inline-flex items-center gap-0.5 font-mono text-[10px] text-amber-600 hover:underline dark:text-amber-400"
                        >
                          Full Table <ArrowUpRight className="h-3 w-3" />
                        </button>
                      </div>
                      {profile.financials.filter(isUsableFiling).length === 0 ? (
                        <div className="flex items-center justify-between p-3 font-mono text-xs text-muted-foreground">
                          <span>No parsed quarters for {symbol}; financials unavailable.</span>
                          <button
                            type="button"
                            onClick={() => parseFilingsMut.mutate(4)}
                            className="border border-amber-500/50 bg-amber-500/10 px-2 py-1 text-[10.5px] font-semibold text-amber-600 dark:text-amber-400"
                          >
                            Parse Latest 4 Quarters
                          </button>
                        </div>
                      ) : (
                        <div className="overflow-x-auto">
                          <table className="w-full text-left font-mono text-[11px] tabular">
                            <thead className="border-b border-border bg-muted/20 text-[9.5px] uppercase text-muted-foreground">
                              <tr>
                                <th className="px-2.5 py-1.5">Period</th>
                                <th className="px-2.5 py-1.5 text-right">Revenue</th>
                                <th className="px-2.5 py-1.5 text-right">GP Margin</th>
                                <th className="px-2.5 py-1.5 text-right">Net Profit</th>
                                <th className="px-2.5 py-1.5 text-right">NP Margin</th>
                                <th className="px-2.5 py-1.5 text-right">EPS</th>
                                <th className="px-2.5 py-1.5 text-right">NAV</th>
                              </tr>
                            </thead>
                            <tbody className="divide-y divide-border/50">
                              {profile.financials.filter(isUsableFiling).slice(0, 5).map((f) => (
                                <tr key={f.pdfUrl} className="hover:bg-muted/30">
                                  <td
                                    className="max-w-[210px] truncate px-2.5 py-1.5 font-sans text-[11.5px] text-foreground"
                                    title={f.title}
                                  >
                                    {filingPeriodLabel(f)}{" "}
                                    {f.status === "needs_review" && (
                                      <FilingStatusBadge status={f.status} reason={(f.flags || []).join("\n")} />
                                    )}
                                  </td>
                                  <td className="px-2.5 py-1.5 text-right">
                                    {f.revenueLkr ? formatLKR(f.revenueLkr) : "—"}
                                  </td>
                                  <td className="px-2.5 py-1.5 text-right">
                                    {f.gpMarginPct !== undefined ? `${f.gpMarginPct.toFixed(1)}%` : "—"}
                                  </td>
                                  <td className="px-2.5 py-1.5 text-right">
                                    {f.netProfitLkr ? formatLKR(f.netProfitLkr) : "—"}
                                  </td>
                                  <td className="px-2.5 py-1.5 text-right">
                                    {f.npMarginPct !== undefined ? `${f.npMarginPct.toFixed(1)}%` : "—"}
                                  </td>
                                  <td className="px-2.5 py-1.5 text-right font-semibold">
                                    {f.eps !== undefined ? f.eps.toFixed(2) : "—"}
                                  </td>
                                  <td className="px-2.5 py-1.5 text-right">
                                    {f.nav !== undefined ? f.nav.toFixed(2) : "—"}
                                  </td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </div>

                    {/* Board of Directors */}
                    {profile.company?.directors && profile.company.directors.length > 0 && (
                      <div className="border border-border bg-background/50 p-3">
                        <div className="mb-2 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                          Board of Directors ({profile.company.directors.length})
                        </div>
                        <div className="flex flex-wrap gap-1.5">
                          {profile.company.directors.map((d, i) => (
                            <span
                              key={i}
                              className="border border-border bg-card px-2 py-0.5 text-[11px] text-foreground"
                            >
                              {d.name}
                              {d.role ? (
                                <span className="ml-1 text-[10px] text-muted-foreground">
                                  · {d.role}
                                </span>
                              ) : null}
                            </span>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                )}

                {/* TAB 2: TRADINGVIEW CHARTS & EVENT OVERLAY */}
                {tab === "charts" && (
                  <div className="space-y-3">
                    <TradingChart
                      symbol={symbol}
                      points={profile.chart || []}
                      events={profile.events || []}
                      benchmarkPoints={period === "1D" ? undefined : profile.benchmark}
                      benchmarkLabel={profile.benchmarkLabel || "^ASPI"}
                      chartMeta={profile.chartMeta}
                      height={360}
                      onSelectEvent={setSelectedEvent}
                    />

                    {/* Synchronized RSI-14 Momentum Sub-Pane */}
                    <TechnicalOscillatorChart points={profile.chart || []} />

                    {/* Selected Event Callout */}
                    {(() => {
                      const events = profile.events || [];
                      const activeEv = selectedEvent || events[0] || null;
                      return (
                        <>
                          <div className="min-h-[56px] border border-sky-500/35 bg-sky-500/8 px-3 py-2">
                            {activeEv ? (
                              <div>
                                <div className="flex flex-wrap items-center gap-2 font-mono text-[11px]">
                                  <span className="font-semibold text-sky-600 dark:text-sky-400">
                                    {activeEv.dateIso}
                                  </span>
                                  <span
                                    className={`border px-1.5 py-0.5 text-[10px] font-semibold ${
                                      activeEv.movePct >= 0
                                        ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-500"
                                        : "border-rose-500/40 bg-rose-500/15 text-rose-500"
                                    }`}
                                  >
                                    {activeEv.movePct >= 0 ? "+" : ""}
                                    {activeEv.movePct.toFixed(2)}% · LKR {formatPrice(activeEv.price)}
                                  </span>
                                  <span className="font-sans font-semibold text-foreground">
                                    {activeEv.headline}
                                  </span>
                                </div>
                                <p className="mt-1 text-xs text-muted-foreground">
                                  {activeEv.explanation}
                                </p>
                              </div>
                            ) : (
                              <div className="font-mono text-xs text-muted-foreground">
                                No major catalyst pins in the {period} window. Switch to 1M / 3M / 1Y to inspect correlated CSE disclosures and swing events.
                              </div>
                            )}
                          </div>

                          {/* All Detected Chart Events */}
                          <div className="border border-border bg-background/50">
                            <div className="border-b border-border bg-muted/30 px-3 py-1.5 font-mono text-[10.5px] font-semibold uppercase tracking-wider">
                              Unlimited Chart Event Feed ({events.length})
                            </div>
                            {events.length === 0 ? (
                              <div className="px-3 py-4 font-mono text-xs text-muted-foreground">
                                No swing/disclosure markers detected in this {period} range.
                              </div>
                            ) : (
                              <div className="divide-y divide-border/50">
                                {events.map((ev) => (
                                  <button
                                    key={ev.id}
                                    type="button"
                                    onClick={() => setSelectedEvent(ev)}
                                    className={`flex w-full items-start justify-between gap-3 px-3 py-2 text-left transition-colors hover:bg-muted/40 ${
                                      selectedEvent?.id === ev.id ? "bg-amber-500/10" : ""
                                    }`}
                                  >
                                    <div>
                                      <div className="flex items-center gap-2 font-mono text-[10.5px]">
                                        <span className="text-muted-foreground">{ev.dateIso}</span>
                                        <span className="font-sans text-xs font-semibold text-foreground">
                                          {ev.headline}
                                        </span>
                                      </div>
                                      <p className="mt-0.5 text-[11.5px] text-muted-foreground">
                                        {ev.explanation}
                                      </p>
                                    </div>
                                    <span
                                      className={`shrink-0 font-mono text-xs font-semibold tabular ${
                                        ev.movePct >= 0 ? "text-emerald-500" : "text-rose-500"
                                      }`}
                                    >
                                      {ev.movePct >= 0 ? "+" : ""}
                                      {ev.movePct.toFixed(2)}%
                                    </span>
                                  </button>
                                ))}
                              </div>
                            )}
                          </div>
                        </>
                      );
                    })()}
                  </div>
                )}

                {/* TAB 3: SIGNALS */}
                {tab === "signals" && (
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-3 border border-border bg-muted/30 p-3">
                      <div>
                        <div className="font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                          Heuristic factor score (not a recommendation)
                        </div>
                        <div className="mt-0.5 max-w-md text-[10.5px] text-muted-foreground">
                          A count of simple price, valuation and dividend rules. It has not been back-tested and
                          does not predict returns.
                        </div>
                        <div className="mt-0.5 flex items-baseline gap-2">
                          <span className="font-mono text-2xl font-bold text-foreground tabular">
                            {profile.smartScore}
                            <span className="text-xs font-normal text-muted-foreground">/100</span>
                          </span>
                          <span
                            className={`border px-2 py-0.5 font-mono text-[10.5px] font-semibold ${
                              profile.smartScore >= 65
                                ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-500"
                                : profile.smartScore <= 40
                                  ? "border-rose-500/40 bg-rose-500/15 text-rose-500"
                                  : "border-amber-500/40 bg-amber-500/15 text-amber-500"
                            }`}
                          >
                            {profile.smartLabel}
                          </span>
                        </div>
                      </div>
                      <div className="w-full max-w-xs">
                        <div className="h-2.5 w-full overflow-hidden bg-border">
                          <div
                            className={`h-full ${
                              profile.smartScore >= 65
                                ? "bg-emerald-500"
                                : profile.smartScore <= 40
                                  ? "bg-rose-500"
                                  : "bg-amber-500"
                            }`}
                            style={{ width: `${profile.smartScore}%` }}
                          />
                        </div>
                        <div className="mt-1 flex justify-between font-mono text-[9.5px] text-muted-foreground">
                          <span>0 FEW FACTORS</span>
                          <span>50 MIXED</span>
                          <span>100 MANY FACTORS</span>
                        </div>
                      </div>
                    </div>

                    {/* 5-Factor Signal Radar Chart & Breakdown Bars */}
                    <SignalsRadarAndGauge profile={profile} />

                    <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
                      {profile.signals.map((sig, idx) => (
                        <div
                          key={idx}
                          className="border border-border bg-background/60 p-3 transition-colors hover:border-amber-500/40"
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
                              {sig.category}
                            </span>
                            <span
                              className={`border px-1.5 py-0.5 font-mono text-[9.5px] font-semibold ${
                                sig.status === "BULLISH"
                                  ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-500"
                                  : sig.status === "BEARISH"
                                    ? "border-rose-500/40 bg-rose-500/15 text-rose-500"
                                    : "border-border bg-muted text-muted-foreground"
                              }`}
                            >
                              {sig.status}
                            </span>
                          </div>
                          <div className="mt-1 flex items-baseline justify-between gap-2">
                            <span className="text-xs font-semibold text-foreground">{sig.name}</span>
                            <span className="font-mono text-sm font-bold text-foreground tabular">
                              {sig.value}
                            </span>
                          </div>
                          <p className="mt-1 text-[11.5px] leading-snug text-muted-foreground">
                            {sig.detail}
                          </p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                {/* TAB 4: FINANCIALS */}
                {tab === "financials" && (
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <h3 className="text-sm font-bold text-foreground">
                          Financial Statements (parsed from CSE filings)
                        </h3>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          Current-period column of each interim filing (group figures where published);
                          YoY against the same period a year earlier. Banks show gross income and insurers
                          gross written premium as revenue.
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => parseFilingsMut.mutate(6)}
                        disabled={parseFilingsMut.isPending}
                        className="inline-flex items-center gap-1.5 border border-amber-500/50 bg-amber-500/10 px-2.5 py-1 font-mono text-[10.5px] font-semibold text-amber-600 dark:text-amber-400 disabled:opacity-50"
                      >
                        <RefreshCw
                          className={`h-3 w-3 ${parseFilingsMut.isPending ? "animate-spin" : ""}`}
                        />
                        {parseFilingsMut.isPending
                          ? "Extracting PDFs..."
                          : "Extract Up To 6 Filings"}
                      </button>
                    </div>

                    <FinancialsPanel symbol={symbol} />

                    {/* Multi-Quarter Revenue / Net Profit / Margin & EPS / NAV Charts */}
                    <FinancialsVisualCharts
                      financials={profile.financials.filter((f) => isUsableFiling(f) && f.months === 3)}
                    />

                    <div className="overflow-x-auto border border-border">
                      <table className="w-full text-left font-mono text-[11px] tabular">
                        <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
                          <tr>
                            <th className="px-2.5 py-2">Period / Filing</th>
                            <th className="px-2.5 py-2">Status</th>
                            <th className="px-2.5 py-2 text-right">Revenue</th>
                            <th className="px-2.5 py-2 text-right">Rev YoY</th>
                            <th className="px-2.5 py-2 text-right">PBT</th>
                            <th className="px-2.5 py-2 text-right">Net Profit</th>
                            <th className="px-2.5 py-2 text-right">NP YoY</th>
                            <th className="px-2.5 py-2 text-right">GP% / NP%</th>
                            <th className="px-2.5 py-2 text-right">EPS</th>
                            <th className="px-2.5 py-2 text-right">NAV</th>
                            <th className="px-2.5 py-2 text-right">ROE</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-border/50">
                          {profile.financials.length === 0 ? (
                            <tr>
                              <td
                                colSpan={11}
                                className="px-3 py-6 text-center text-xs text-muted-foreground"
                              >
                                No filings parsed for {symbol} yet: revenue, profit, EPS and NAV are
                                unavailable. The nightly filings sync fills this table; &ldquo;Extract Up To 6
                                Filings&rdquo; runs it for this symbol now.
                              </td>
                            </tr>
                          ) : (
                            profile.financials.map((f) => (
                              <tr key={f.pdfUrl} className="hover:bg-muted/30">
                                <td className="max-w-[220px] px-2.5 py-2">
                                  <a
                                    href={f.pdfUrl}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="line-clamp-1 font-sans text-xs font-medium text-foreground hover:text-amber-500"
                                  >
                                    {f.title}
                                  </a>
                                  <div className="text-[9.5px] text-muted-foreground">
                                    {filingPeriodLabel(f)} · filed {f.uploadedDate}
                                  </div>
                                </td>
                                <td className="px-2.5 py-2">
                                  <FilingStatusBadge
                                    status={f.status}
                                    reason={[f.statusReason, ...(f.flags || [])].filter(Boolean).join("\n")}
                                  />
                                  {!isUsableFiling(f) && f.statusReason && (
                                    <div className="max-w-[160px] truncate text-[9px] text-muted-foreground" title={f.statusReason}>
                                      {f.statusReason}
                                    </div>
                                  )}
                                </td>
                                <td className="px-2.5 py-2 text-right" title={f.revenueLabel}>
                                  {f.revenueLkr ? formatLKR(f.revenueLkr) : isUsableFiling(f) ? "—" : "n/a"}
                                  {f.revenueLabel && f.revenueLabel !== "Revenue" && (
                                    <div className="text-[8.5px] text-muted-foreground">{f.revenueLabel}</div>
                                  )}
                                </td>
                                <td
                                  className={`px-2.5 py-2 text-right ${
                                    (f.revYoyPct ?? 0) >= 0 ? "text-emerald-500" : "text-rose-500"
                                  }`}
                                >
                                  {f.revYoyPct !== undefined ? formatPct(f.revYoyPct) : "—"}
                                </td>
                                <td className="px-2.5 py-2 text-right">
                                  {f.pbtLkr ? formatLKR(f.pbtLkr) : "—"}
                                </td>
                                <td className="px-2.5 py-2 text-right">
                                  {f.netProfitLkr ? formatLKR(f.netProfitLkr) : "—"}
                                </td>
                                <td
                                  className={`px-2.5 py-2 text-right ${
                                    (f.npYoyPct ?? 0) >= 0 ? "text-emerald-500" : "text-rose-500"
                                  }`}
                                >
                                  {f.npYoyPct !== undefined ? formatPct(f.npYoyPct) : "—"}
                                </td>
                                <td className="px-2.5 py-2 text-right text-muted-foreground">
                                  {f.gpMarginPct !== undefined ? `${f.gpMarginPct.toFixed(0)}%` : "—"} /{" "}
                                  {f.npMarginPct !== undefined ? `${f.npMarginPct.toFixed(0)}%` : "—"}
                                </td>
                                <td className="px-2.5 py-2 text-right font-semibold text-foreground">
                                  {f.eps !== undefined ? f.eps.toFixed(2) : "—"}
                                </td>
                                <td className="px-2.5 py-2 text-right">
                                  {f.nav !== undefined ? f.nav.toFixed(2) : "—"}
                                </td>
                                <td className="px-2.5 py-2 text-right">
                                  {f.roePct !== undefined ? `${f.roePct.toFixed(1)}%` : "—"}
                                </td>
                              </tr>
                            ))
                          )}
                        </tbody>
                      </table>
                    </div>
                  </div>
                )}

                {tab === "valuation" && <ValuationPanel symbol={symbol} />}

                {/* TAB 5: TOP 20 SHAREHOLDERS + CROSS-CSE SEARCH */}
                {tab === "shareholders" && (
                  <div className="space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <h3 className="flex items-center gap-1.5 text-sm font-bold text-foreground">
                          Top 20 Major Shareholders ({profile.shareholders.length})
                          {profile.shareholders[0]?.status === "needs_review" && (
                            <FilingStatusBadge
                              status="needs_review"
                              reason="Table incomplete or inconsistent in the filing; check the source PDF"
                            />
                          )}
                        </h3>
                        <p className="font-mono text-[10px] text-muted-foreground">
                          {profile.shareholdersAsOf ? (
                            <>
                              As at {profile.shareholdersAsOf}
                              {profile.shareholders[0]?.sourcePdfUrl && (
                                <>
                                  {" · "}
                                  <a
                                    href={profile.shareholders[0].sourcePdfUrl}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="text-amber-600 hover:underline dark:text-amber-400"
                                  >
                                    source filing
                                  </a>
                                </>
                              )}
                              {(profile.shareholderPeriods?.length ?? 0) > 1 &&
                                ` · ${profile.shareholderPeriods!.length} quarters stored`}
                              {" · "}
                            </>
                          ) : null}
                          Click any shareholder name to search all CSE holdings across parsed companies
                        </p>
                      </div>
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          setShActiveSearch(shQuery);
                        }}
                        className="flex items-center gap-1"
                      >
                        <input
                          value={shQuery}
                          onChange={(e) => setShQuery(e.target.value)}
                          placeholder="Search investor across CSE (e.g. EPF, HWIC)..."
                          className="w-60 border border-border bg-background px-2 py-1 font-mono text-[11px] text-foreground outline-none focus:border-amber-500"
                        />
                        <button
                          type="submit"
                          className="border border-amber-500/50 bg-amber-500/15 px-2.5 py-1 font-mono text-[10.5px] font-semibold text-amber-600 dark:text-amber-400"
                        >
                          Search
                        </button>
                      </form>
                    </div>

                    {/* Cross-market shareholder lookup results */}
                    {shActiveSearch && (
                      <div className="border border-sky-500/40 bg-sky-500/5 p-2.5">
                        <div className="mb-1.5 flex items-center justify-between">
                          <span className="font-mono text-[10.5px] font-semibold text-sky-600 dark:text-sky-400">
                            Cross-CSE Holdings matching &ldquo;{shActiveSearch}&rdquo; (
                            {shSearchQuery.data?.count ?? 0})
                          </span>
                          <button
                            type="button"
                            onClick={() => {
                              setShActiveSearch("");
                              setShQuery("");
                            }}
                            className="font-mono text-[10px] text-muted-foreground hover:text-foreground"
                          >
                            Clear ×
                          </button>
                        </div>
                        {shSearchQuery.isLoading ? (
                          <Skeleton className="h-12 w-full" />
                        ) : (shSearchQuery.data?.results || []).length === 0 ? (
                          <div className="font-mono text-[11px] text-muted-foreground">
                            No parsed matches yet. Parse filings on more stocks to expand the shareholder graph.
                          </div>
                        ) : (
                          <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                            {(shSearchQuery.data?.results || []).map((r, i) => (
                              <button
                                key={`${r.symbol}-${r.rank}-${i}`}
                                type="button"
                                onClick={() => onSelectSymbol(r.symbol)}
                                className="flex items-center justify-between border border-border bg-card px-2.5 py-1.5 text-left hover:border-amber-500/50"
                              >
                                <div className="min-w-0 pr-2">
                                  <div className="font-mono text-xs font-bold text-amber-600 dark:text-amber-400">
                                    {r.symbol} · #{r.rank}
                                  </div>
                                  <div className="truncate text-[11px] text-foreground">
                                    {r.shareholderName}
                                  </div>
                                </div>
                                <div className="shrink-0 text-right font-mono tabular">
                                  <div className="text-xs font-semibold text-emerald-500">
                                    {r.pctHolding.toFixed(2)}%
                                  </div>
                                  <div className="text-[10px] text-muted-foreground">
                                    {formatCompact(r.shares)} sh
                                  </div>
                                </div>
                              </button>
                            ))}
                          </div>
                        )}
                      </div>
                    )}

                    {/* Ownership Breakdown Donut & Control Summary */}
                    <ShareholdersOwnershipVisual
                      shareholders={profile.shareholders}
                      onSearchInvestor={(name) => {
                        if (onSelectInvestor) {
                          onSelectInvestor(name);
                        } else {
                          setShQuery(name);
                          setShActiveSearch(name);
                        }
                      }}
                    />

                    {/* Active Company Top 20 Table */}
                    <div className="overflow-x-auto border border-border">
                      <table className="w-full text-left font-mono text-[11px] tabular">
                        <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
                          <tr>
                            <th className="w-10 px-2.5 py-2">#</th>
                            <th className="px-2.5 py-2">Shareholder Name</th>
                            <th className="px-2.5 py-2 text-right">Shares Held</th>
                            <th className="w-40 px-2.5 py-2 text-right">Ownership %</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-border/50">
                          {profile.shareholders.length === 0 ? (
                            <tr>
                              <td
                                colSpan={4}
                                className="px-3 py-6 text-center text-xs text-muted-foreground"
                              >
                                Top 20 shareholders unavailable: no filing with a shareholder table has been
                                parsed for {symbol}.{" "}
                                <button
                                  type="button"
                                  onClick={() => parseFilingsMut.mutate(4)}
                                  className="ml-1 font-semibold text-amber-500 underline"
                                >
                                  Parse latest CSE PDFs now
                                </button>
                              </td>
                            </tr>
                          ) : (
                            profile.shareholders.map((sh) => (
                              <tr key={sh.rank} className="hover:bg-muted/30">
                                <td className="px-2.5 py-1.5 text-muted-foreground">{sh.rank}</td>
                                <td className="px-2.5 py-1.5 font-sans text-xs">
                                  <div className="flex items-center justify-between gap-2">
                                    <InvestorLink
                                      name={sh.shareholderName}
                                      onNavigate={onSelectInvestor}
                                      className="text-left font-medium text-sky-600 dark:text-sky-400"
                                    >
                                      {sh.shareholderName}
                                    </InvestorLink>
                                    <button
                                      type="button"
                                      onClick={() => {
                                        setShQuery(sh.shareholderName);
                                        setShActiveSearch(sh.shareholderName);
                                      }}
                                      className="font-mono text-[9px] text-muted-foreground hover:text-amber-500 cursor-pointer"
                                      title="Filter inline matches"
                                    >
                                      [graph]
                                    </button>
                                  </div>
                                </td>
                                <td className="px-2.5 py-1.5 text-right text-muted-foreground">
                                  {sh.shares.toLocaleString()}
                                </td>
                                <td className="px-2.5 py-1.5">
                                  <div className="flex items-center justify-end gap-2">
                                    <div className="h-1.5 w-16 overflow-hidden bg-border">
                                      <div
                                        className="h-full bg-amber-500"
                                        style={{ width: `${Math.min(100, sh.pctHolding)}%` }}
                                      />
                                    </div>
                                    <span className="w-11 text-right font-semibold text-foreground">
                                      {sh.pctHolding.toFixed(2)}%
                                    </span>
                                  </div>
                                </td>
                              </tr>
                            ))
                          )}
                        </tbody>
                      </table>
                    </div>
                  </div>
                )}

                {/* TAB 6: GICS SECTOR PEERS */}
                {tab === "peers" && (
                  <div className="space-y-3">
                    <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                      {[
                        {
                          label: "Sector Median P/E",
                          val:
                            profile.peers.sectorMedianPe !== undefined
                              ? `${profile.peers.sectorMedianPe.toFixed(2)}x`
                              : "—",
                        },
                        {
                          label: "Sector Median P/B",
                          val:
                            profile.peers.sectorMedianPb !== undefined
                              ? `${profile.peers.sectorMedianPb.toFixed(2)}x`
                              : "—",
                        },
                        {
                          label: "Sector Median DY",
                          val:
                            profile.peers.sectorMedianDy !== undefined
                              ? `${profile.peers.sectorMedianDy.toFixed(2)}%`
                              : "—",
                        },
                        {
                          label: "Sector Median 1Y",
                          val:
                            profile.peers.sectorMedian1Y !== undefined
                              ? formatPct(profile.peers.sectorMedian1Y)
                              : "—",
                        },
                      ].map((m) => (
                        <div key={m.label} className="border border-border bg-background/60 p-2.5">
                          <div className="font-mono text-[9.5px] uppercase text-muted-foreground">
                            {m.label}
                          </div>
                          <div className="mt-0.5 font-mono text-sm font-bold text-foreground tabular">
                            {m.val}
                          </div>
                        </div>
                      ))}
                    </div>

                    {/* GICS Sector Peer Scatter Plot */}
                    <PeersScatterChart
                      peers={profile.peers}
                      activeSymbol={symbol}
                      onSelectSymbol={onSelectSymbol}
                    />

                    <div className="overflow-x-auto border border-border">
                      <table className="w-full text-left font-mono text-[11px] tabular">
                        <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
                          <tr>
                            <th className="px-2.5 py-2">Ticker / Company</th>
                            <th className="px-2.5 py-2 text-right">Price</th>
                            <th className="px-2.5 py-2 text-right">Chg %</th>
                            <th className="px-2.5 py-2 text-right">Mkt Cap</th>
                            <th className="px-2.5 py-2 text-right">P/E</th>
                            <th className="px-2.5 py-2 text-right">P/B</th>
                            <th className="px-2.5 py-2 text-right">DY %</th>
                            <th className="px-2.5 py-2 text-right">1Y Ret</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-border/50">
                          {profile.peers.peers.map((p) => {
                            const active = p.symbol === symbol;
                            return (
                              <tr
                                key={p.symbol}
                                onClick={() => onSelectSymbol(p.symbol)}
                                className={`cursor-pointer transition-colors hover:bg-muted/40 ${
                                  active ? "bg-amber-500/12 font-semibold" : ""
                                }`}
                              >
                                <td className="px-2.5 py-1.5">
                                  <div className="text-foreground">
                                    <TickerLink
                                      symbol={p.symbol}
                                      onNavigate={onSelectSymbol}
                                      className="font-semibold text-amber-600 dark:text-amber-400"
                                    >
                                      {p.shortSymbol}
                                    </TickerLink>
                                    {active && (
                                      <span className="ml-1.5 bg-amber-500 px-1 text-[9px] font-bold text-black">
                                        ACTIVE
                                      </span>
                                    )}
                                  </div>
                                  <div className="max-w-[180px] truncate font-sans text-[10px] text-muted-foreground">
                                    {p.name}
                                  </div>
                                </td>
                                <td className="px-2.5 py-1.5 text-right">{formatPrice(p.price)}</td>
                                <td
                                  className={`px-2.5 py-1.5 text-right ${
                                    p.pct >= 0 ? "text-emerald-500" : "text-rose-500"
                                  }`}
                                >
                                  {formatPct(p.pct)}
                                </td>
                                <td className="px-2.5 py-1.5 text-right">
                                  {formatLKR(p.marketCap)}
                                </td>
                                <td className="px-2.5 py-1.5 text-right">
                                  {p.pe !== undefined ? p.pe.toFixed(1) : "—"}
                                </td>
                                <td className="px-2.5 py-1.5 text-right">
                                  {p.pb !== undefined ? p.pb.toFixed(2) : "—"}
                                </td>
                                <td className="px-2.5 py-1.5 text-right text-emerald-500">
                                  {p.dividendYield !== undefined
                                    ? `${p.dividendYield.toFixed(2)}%`
                                    : "—"}
                                </td>
                                <td
                                  className={`px-2.5 py-1.5 text-right ${
                                    (p.return1Y ?? 0) >= 0 ? "text-emerald-500" : "text-rose-500"
                                  }`}
                                >
                                  {p.return1Y !== undefined ? formatPct(p.return1Y) : "—"}
                                </td>
                              </tr>
                            );
                          })}
                        </tbody>
                      </table>
                    </div>
                  </div>
                )}
              </>
            ) : null}
          </div>

          {/* Scoped Ask AI Drawer (Docked at bottom of center workspace when open) */}
          {aiOpen && (
            <div className="flex h-64 shrink-0 flex-col border-t-2 border-sky-500/60 bg-background">
              <div className="flex items-center justify-between border-b border-border bg-sky-500/10 px-3 py-1.5">
                <div className="flex items-center gap-2 font-mono text-[11px] font-semibold text-sky-600 dark:text-sky-400">
                  <Bot className="h-3.5 w-3.5" />
                  <span>STOCK ANALYSIS AI CHAT — {symbol}</span>
                </div>
                <div className="flex items-center gap-1.5">
                  {[
                    "Summarize latest financials",
                    "Compare vs sector peers",
                    "Dividend & key risks",
                  ].map((q) => (
                    <button
                      key={q}
                      type="button"
                      onClick={() => handleSendAI(q)}
                      className="hidden border border-border bg-card px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground md:inline"
                    >
                      {q}
                    </button>
                  ))}
                  <button
                    type="button"
                    onClick={() => setAiOpen(false)}
                    className="text-muted-foreground hover:text-foreground"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
              <div className="flex-1 space-y-2 overflow-y-auto p-2.5 text-xs">
                {aiMessages.length === 0 ? (
                  <div className="font-mono text-[11px] text-muted-foreground">
                    Ask anything about {symbol}&rsquo;s valuation, quarterly filings, dividend history,
                    technical momentum, or peer comparison.
                  </div>
                ) : (
                  aiMessages.map((m, i) => (
                    <div
                      key={i}
                      className={`max-w-[90%] border px-2.5 py-1.5 whitespace-pre-line ${
                        m.role === "user"
                          ? "ml-auto border-amber-500/40 bg-amber-500/10 text-foreground"
                          : "border-border bg-card text-foreground/95"
                      }`}
                    >
                      {m.text}
                    </div>
                  ))
                )}
                {aiChatMut.isPending && (
                  <div className="font-mono text-[11px] text-sky-500">Analyzing {symbol}…</div>
                )}
              </div>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  handleSendAI();
                }}
                className="flex items-center gap-1.5 border-t border-border p-1.5"
              >
                <input
                  value={aiInput}
                  onChange={(e) => setAiInput(e.target.value)}
                  placeholder={`Ask about ${symbol} financials, signals, or risks...`}
                  className="flex-1 bg-card px-2 py-1 font-mono text-xs text-foreground outline-none border border-border focus:border-sky-500"
                />
                <button
                  type="submit"
                  disabled={aiChatMut.isPending || !aiInput.trim()}
                  className="inline-flex items-center gap-1 bg-sky-500 px-3 py-1 font-mono text-xs font-semibold text-white hover:bg-sky-600 disabled:opacity-50"
                >
                  <Send className="h-3 w-3" /> Send
                </button>
              </form>
            </div>
          )}
        </section>

        {/* RIGHT RAIL: NEWS & UPDATES */}
        {rightOpen ? (
          <aside className="hidden w-[296px] shrink-0 flex-col border border-border bg-card xl:flex">
            <div className="flex items-center justify-between border-b border-border bg-muted/40 px-2.5 py-2">
              <div className="flex items-center gap-1.5">
                <Newspaper className="h-3.5 w-3.5 text-amber-500" />
                <span className="font-mono text-[11px] font-semibold uppercase tracking-wider text-foreground">
                  News & Updates
                </span>
              </div>
              <button
                type="button"
                onClick={() => setRightOpen(false)}
                className="p-0.5 text-muted-foreground hover:text-foreground"
                title="Collapse News & Updates"
              >
                <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>

            <div className="flex items-center justify-between border-b border-border bg-muted/20 px-2 py-1">
              <div className="flex items-center gap-1">
                {(["announcements", "media"] as WireTab[]).map((wt) => (
                  <button
                    key={wt}
                    type="button"
                    onClick={() => setWireTab(wt)}
                    className={`px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider ${
                      wireTab === wt
                        ? "border border-emerald-500/40 bg-emerald-500/15 font-semibold text-emerald-600 dark:text-emerald-400"
                        : "text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {wt}
                  </button>
                ))}
              </div>
              {wireTab === "announcements" && (
                <button
                  type="button"
                  onClick={() => setOnlyHighImpact((v) => !v)}
                  className={`border px-1.5 py-0.5 font-mono text-[9.5px] ${
                    onlyHighImpact
                      ? "border-amber-500/50 bg-amber-500/15 text-amber-500"
                      : "border-border text-muted-foreground hover:text-foreground"
                  }`}
                >
                  High Impact
                </button>
              )}
            </div>

            <div className="flex-1 space-y-1.5 overflow-y-auto p-2">
              {wireTab === "announcements" ? (
                filteredAnnc.length === 0 ? (
                  <div className="border border-dashed border-border p-3 text-center font-mono text-[11px] text-muted-foreground">
                    No disclosures match this filter.
                  </div>
                ) : (
                  filteredAnnc.map((a) => {
                    const expanded = expandedAnncId === a.announcementId && a.announcementId > 0;
                    const det = anncDetails[a.announcementId];
                    return (
                      <div
                        key={`${a.announcementId}-${a.id}-${a.date}`}
                        className="border border-border bg-background/60 p-2 transition-colors hover:border-amber-500/40"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <button
                            type="button"
                            onClick={() => toggleExpandAnnc(a.announcementId)}
                            className="text-left text-[11.5px] font-semibold leading-snug text-foreground hover:text-amber-500"
                          >
                            {a.category}
                          </button>
                          <ImportanceBars level={a.importance} />
                        </div>
                        <div className="mt-1.5 flex items-center justify-between gap-1">
                          <span
                            className={`inline-flex border px-1.5 py-0.5 font-mono text-[9px] font-semibold ${toneClasses(
                              a.tone
                            )}`}
                          >
                            {a.tag}
                          </span>
                          <span className="font-mono text-[9.5px] text-muted-foreground tabular">
                            {a.date}
                          </span>
                        </div>
                        {expanded && (
                          <div className="mt-2 border-t border-border/60 pt-1.5 text-[11px] leading-relaxed text-muted-foreground">
                            {det ? (
                              <>
                                <p className="text-foreground/90">{det.remarks || "No remarks provided."}</p>
                                {(det.xdDate || det.paymentDate || det.agmDate) && (
                                  <div className="mt-1 flex flex-wrap gap-2 font-mono text-[9.5px] text-amber-500">
                                    {det.xdDate && <span>XD: {det.xdDate}</span>}
                                    {det.paymentDate && <span>Pay: {det.paymentDate}</span>}
                                    {det.agmDate && <span>AGM: {det.agmDate}</span>}
                                  </div>
                                )}
                              </>
                            ) : (
                              <span className="font-mono text-[10px]">Loading disclosure details…</span>
                            )}
                          </div>
                        )}
                      </div>
                    );
                  })
                )
              ) : (profile?.news || []).length === 0 ? (
                <div className="border border-dashed border-border p-3 text-center font-mono text-[11px] text-muted-foreground">
                  No recent media coverage matched {symbol}.
                </div>
              ) : (
                (profile?.news || []).map((n, i) => (
                  <a
                    key={i}
                    href={n.link}
                    target="_blank"
                    rel="noreferrer"
                    className="block border border-border bg-background/60 p-2 transition-colors hover:border-amber-500/40"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <span className="text-[11.5px] font-medium leading-snug text-foreground">
                        {n.title}
                      </span>
                      <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground" />
                    </div>
                    <div className="mt-1.5 flex items-center justify-between font-mono text-[9.5px]">
                      <span
                        className={`border px-1.5 py-0.5 font-semibold ${
                          n.sentiment === "POSITIVE"
                            ? "border-emerald-500/40 bg-emerald-500/12 text-emerald-500"
                            : n.sentiment === "NEGATIVE"
                              ? "border-rose-500/40 bg-rose-500/12 text-rose-500"
                              : "border-border bg-muted text-muted-foreground"
                        }`}
                      >
                        {n.sentiment}
                      </span>
                      <span className="text-muted-foreground">
                        {n.source} · {n.dateIso || n.date}
                      </span>
                    </div>
                  </a>
                ))
              )}
            </div>
          </aside>
        ) : (
          <button
            type="button"
            onClick={() => setRightOpen(true)}
            title="Show News & Updates"
            className="hidden w-7 shrink-0 flex-col items-center gap-2 border border-border bg-card py-3 text-muted-foreground hover:text-foreground xl:flex"
          >
            <PanelRightOpen className="h-3.5 w-3.5 text-amber-500" />
            <span className="font-mono text-[9px] uppercase tracking-widest [writing-mode:vertical-rl]">
              Disclosures
            </span>
          </button>
        )}
      </div>
    </div>
  );
}
