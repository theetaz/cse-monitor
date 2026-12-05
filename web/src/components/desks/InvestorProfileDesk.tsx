import { useMemo, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  BarChart3,
  Building2,
  CalendarRange,
  Download,
  Network,
  RefreshCw,
  Search,
  TrendingUp,
  Trophy,
  UserCheck,
  Users,
  Wallet,
} from "lucide-react";
import { api } from "@/lib/api";
import { CATEGORY_COLOR, holderCategoryLabel, ownershipApi, type InvestorProfileV2 } from "@/lib/ownership";
import { HolderSearchResults } from "@/components/ownership/HolderSearchResults";
import { DirectorDealingsFeed } from "@/components/ownership/DirectorDealings";
import { InvestorLeaderboard } from "@/components/ownership/InvestorLeaderboard";
import { OwnershipGraph } from "@/components/ownership/OwnershipGraph";
import { MarketConcentration } from "@/components/ownership/MarketConcentration";
import { formatCompact, formatLKR, formatPct, formatPrice } from "@/lib/format";
import { TickerLink } from "@/components/TickerLink";
import { InvestorLink } from "@/components/InvestorLink";
import { Skeleton, TopProgressBar } from "@/components/ui/skeleton";
import { t, currentLocale } from "@/lib/i18n";
import { sectorLabel } from "@/lib/i18n/serverLabels";

interface InvestorProfileDeskProps {
  selectedInvestor: string;
  onSelectInvestor: (name: string) => void;
  onInspectStock: (symbol: string) => void;
}

/** English labels the server used before it sent category ids; kept so filtering still works against older payloads. */
const CATEGORY_LABEL_EN: Record<string, string> = {
  institution: "Institution",
  individual: "Individual",
  government: "Government",
  fund: "Fund",
  foreign: "Foreign",
  nominee_margin: "Nominee / margin",
};

const SECTOR_COLORS = ["#f59e0b", "#10b981", "#38bdf8", "#a855f7", "#f43f5e", "#64748b"];

const TYPE_FILTERS = ["ALL", "institution", "individual", "government", "fund", "foreign", "nominee_margin"];

const CHANGE_STYLE: Record<string, { text: string; cls: string }> = {
  entered: { text: "NEW", cls: "text-emerald-500" },
  increased: { text: "▲", cls: "text-emerald-500" },
  decreased: { text: "▼", cls: "text-rose-500" },
  unchanged: { text: "=", cls: "text-muted-foreground" },
};

function InvestorRelationshipGraph({
  profile,
  onInspectStock,
  onSelectInvestor,
}: {
  profile: InvestorProfileV2;
  onInspectStock: (sym: string) => void;
  onSelectInvestor: (name: string) => void;
}) {
  const topHoldings = profile.holdings.slice(0, 5);
  const topCo = profile.coInvestors.slice(0, 5);

  const leftYs =
    topHoldings.length <= 1
      ? [125]
      : topHoldings.map((_, i) => 36 + (i * 180) / Math.max(1, topHoldings.length - 1));
  const rightYs =
    topCo.length <= 1
      ? [125]
      : topCo.map((_, i) => 36 + (i * 180) / Math.max(1, topCo.length - 1));

  return (
    <div className="border border-border bg-background/60 p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 font-mono text-[10px]">
        <span className="inline-flex items-center gap-1.5 font-semibold uppercase tracking-wider text-sky-500">
          <Network className="h-3.5 w-3.5" />
          {t("investors.graphTitle")}
        </span>
        <span className="text-muted-foreground">{t("investors.ip.graphHint")}</span>
      </div>

      <div className="overflow-x-auto">
        <svg viewBox="0 0 840 255" className="h-[230px] w-full min-w-[660px] select-none">
          {/* Center -> Left Holdings paths */}
          {topHoldings.map((h, i) => (
            <path
              key={`hp-${h.symbol}`}
              d={`M 325 126 C 275 126, 265 ${leftYs[i]}, 215 ${leftYs[i]}`}
              fill="none"
              stroke="#f59e0b"
              strokeOpacity={0.55}
              strokeWidth={Math.max(1.4, Math.min(4, h.weightPct / 22))}
            />
          ))}

          {/* Center -> Right Co-Investor paths */}
          {topCo.map((co, i) => (
            <path
              key={`cp-${co.name}`}
              d={`M 515 126 C 565 126, 575 ${rightYs[i]}, 620 ${rightYs[i]}`}
              fill="none"
              stroke="#38bdf8"
              strokeOpacity={0.5}
              strokeWidth={Math.max(1.4, Math.min(3.5, co.sharedCount * 1.1))}
            />
          ))}

          {/* Left: Held CSE Companies (Clickable!) */}
          {topHoldings.map((h, i) => (
            <g
              key={`hn-${h.symbol}`}
              onClick={() => onInspectStock(h.symbol)}
              className="cursor-pointer"
            >
              <rect
                x={8}
                y={leftYs[i] - 19}
                width={207}
                height={38}
                rx={3}
                className="fill-card stroke-border hover:stroke-amber-500"
                strokeWidth={1.2}
              />
              <rect x={8} y={leftYs[i] - 19} width={4} height={38} rx={1} fill="#f59e0b" />
              <text x={20} y={leftYs[i] - 3} className="fill-amber-500 font-mono text-[10.5px] font-bold">
                {h.shortSymbol} (#{h.rank} · {h.pctHolding.toFixed(1)}%)
              </text>
              <text
                x={208}
                y={leftYs[i] - 3}
                textAnchor="end"
                className="fill-foreground font-mono text-[10px] font-semibold"
              >
                {formatLKR(h.positionValueLkr)}
              </text>
              <text x={20} y={leftYs[i] + 12} className="fill-muted-foreground font-sans text-[9.5px]">
                {h.companyName.length > 27 ? h.companyName.slice(0, 26) + "…" : h.companyName}
              </text>
            </g>
          ))}

          {/* Center: Active Investor Core */}
          <g>
            <rect
              x={325}
              y={70}
              width={190}
              height={112}
              rx={5}
              className="fill-card"
              stroke="#38bdf8"
              strokeWidth={1.8}
            />
            <text
              x={420}
              y={94}
              textAnchor="middle"
              className="fill-sky-400 font-mono text-[9.5px] font-semibold uppercase"
            >
              {holderCategoryLabel(profile.category, profile.investorType)}
            </text>
            <text
              x={420}
              y={114}
              textAnchor="middle"
              className="fill-foreground font-sans text-[11.5px] font-bold"
            >
              {profile.name.length > 24 ? profile.name.slice(0, 23) + "…" : profile.name}
            </text>
            <text
              x={420}
              y={136}
              textAnchor="middle"
              className="fill-amber-500 font-mono text-[12px] font-bold"
            >
              {formatLKR(profile.totalWealthLkr)}
            </text>
            <text
              x={420}
              y={155}
              textAnchor="middle"
              fill={profile.todayPnlLkr >= 0 ? "#10b981" : "#f43f5e"}
              className="font-mono text-[10px] font-semibold"
            >
              {t("investors.ip.session", { v: `${profile.todayPnlLkr >= 0 ? "+" : ""}${formatLKR(profile.todayPnlLkr)}`, pct: formatPct(profile.todayPnlPct) })}
            </text>
            <text
              x={420}
              y={171}
              textAnchor="middle"
              className="fill-muted-foreground font-mono text-[9px]"
            >{t("investors.ip.graphMeta", { companies: profile.companyCount, co: profile.coInvestors.length })}</text>
          </g>

          {/* Right: Co-Investors (Clickable!) */}
          {topCo.map((co, i) => (
            <g
              key={`cn-${co.name}`}
              onClick={() => onSelectInvestor(co.name)}
              className="cursor-pointer"
            >
              <rect
                x={620}
                y={rightYs[i] - 19}
                width={212}
                height={38}
                rx={3}
                className="fill-card stroke-border hover:stroke-sky-500"
                strokeWidth={1.2}
              />
              <rect x={828} y={rightYs[i] - 19} width={4} height={38} rx={1} fill="#38bdf8" />
              <text x={630} y={rightYs[i] - 3} className="fill-foreground font-sans text-[10px] font-semibold">
                {co.name.length > 24 ? co.name.slice(0, 23) + "…" : co.name}
              </text>
              <text x={630} y={rightYs[i] + 12} className="fill-sky-400 font-mono text-[9px]">{t("investors.ip.coHolds", { list: co.sharedSymbols.map((s) => s.split(".")[0]).slice(0, 3).join(", ") })}</text>
              <text
                x={820}
                y={rightYs[i] + 12}
                textAnchor="end"
                className="fill-muted-foreground font-mono text-[9px]"
              >
                {formatLKR(co.totalWealthLkr)}
              </text>
            </g>
          ))}
        </svg>
      </div>
    </div>
  );
}

export function InvestorProfileDesk({
  selectedInvestor,
  onSelectInvestor,
  onInspectStock,
}: InvestorProfileDeskProps) {
  const qc = useQueryClient();
  const [filterText, setFilterText] = useState("");
  const [typeFilter, setTypeFilter] = useState<string>("ALL");
  const [view, setView] = useState<"profile" | "dealings" | "ranking" | "graph" | "concentration">("profile");
  const [fuzzyQuery, setFuzzyQuery] = useState("");

  const boardQuery = useQuery({
    queryKey: ["investor-leaderboard"],
    queryFn: () => api.investorLeaderboard(100),
    staleTime: 60_000,
  });

  const activeName =
    selectedInvestor || boardQuery.data?.investors?.[0]?.name || "HWIC Asia Fund";

  const profileQuery = useQuery({
    queryKey: ["investor-profile", activeName],
    queryFn: () => ownershipApi.investorProfile(activeName),
    enabled: Boolean(activeName),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });

  const crawlMut = useMutation({
    mutationFn: () => api.crawlInvestors(25),
    onSuccess: () => {
      setTimeout(() => {
        qc.invalidateQueries({ queryKey: ["investor-leaderboard"] });
        qc.invalidateQueries({ queryKey: ["investor-profile"] });
      }, 6000);
    },
  });

  const filteredBoard = useMemo(() => {
    const q = filterText.trim().toLowerCase();
    return (boardQuery.data?.investors || []).filter((inv) => {
      if (typeFilter !== "ALL" && (inv.category ?? "") !== typeFilter && inv.investorType !== CATEGORY_LABEL_EN[typeFilter]) return false;
      if (!q) return true;
      return (
        inv.name.toLowerCase().includes(q) ||
        inv.symbols.some((s) => s.toLowerCase().includes(q)) ||
        inv.topSector.toLowerCase().includes(q)
      );
    });
  }, [boardQuery.data?.investors, filterText, typeFilter]);

  const profile = profileQuery.data;
  const wealthUp = (profile?.growth1YPct ?? 0) >= 0;

  return (
    <div className="relative flex h-full min-h-0 flex-col bg-background">
      <TopProgressBar active={profileQuery.isFetching || boardQuery.isFetching || crawlMut.isPending} />

      <div className="grid min-h-0 flex-1 grid-cols-1 gap-1.5 lg:grid-cols-[310px_minmax(0,1fr)]">
        {/* LEFT RAIL: CSE MAJOR INVESTORS WEALTH LEADERBOARD */}
        <aside className="flex min-h-[320px] flex-col border border-border bg-card lg:h-full lg:min-h-0">
          <div className="flex items-center justify-between border-b border-border bg-muted/40 px-2.5 py-2">
            <div className="flex items-center gap-1.5">
              <Users className="h-3.5 w-3.5 text-amber-500" />
              <span className="font-mono text-[11px] font-bold uppercase tracking-wider text-foreground">
                {t("investors.title")}
              </span>
            </div>
            <button
              type="button"
              onClick={() => crawlMut.mutate()}
              disabled={crawlMut.isPending}
              title={t("investors.crawlTitle")}
              className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/12 px-1.5 py-0.5 font-mono text-[9.5px] font-semibold text-amber-600 dark:text-amber-400 cursor-pointer disabled:opacity-50"
            >
              <RefreshCw className={`h-2.5 w-2.5 ${crawlMut.isPending ? "animate-spin" : ""}`} />
              {crawlMut.isPending ? t("investors.ip.indexing") : t("investors.ip.indexTop")}
            </button>
          </div>

          <div className="space-y-1.5 border-b border-border p-2">
            <div className="flex items-center gap-1.5 border border-border bg-background px-2 py-1">
              <Search className="h-3 w-3 text-muted-foreground" />
              <input
                value={filterText}
                onChange={(e) => setFilterText(e.target.value)}
                placeholder={t("investors.searchPlaceholder")}
                className="w-full bg-transparent font-mono text-[11px] text-foreground outline-none"
              />
            </div>
            <div className="flex flex-wrap gap-1 font-mono text-[9px]">
              {TYPE_FILTERS.map(
                (ty) => (
                  <button
                    key={ty}
                    type="button"
                    onClick={() => setTypeFilter(ty)}
                    className={`border px-1.5 py-0.5 cursor-pointer ${
                      typeFilter === ty
                        ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-500"
                        : "border-border text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {ty === "ALL" ? t("investors.all") : holderCategoryLabel(ty, ty)}
                  </button>
                )
              )}
            </div>
            <div className="flex justify-between font-mono text-[9.5px] text-muted-foreground">
              <span>{t("investors.indexed", { count: boardQuery.data?.companiesIndexed ?? 0 })}</span>
              <span>{t("investors.count", { count: filteredBoard.length })}</span>
            </div>
            {filterText.trim().length >= 2 && (
              <button
                type="button"
                onClick={() => {
                  setFuzzyQuery(filterText.trim());
                  setView("profile");
                }}
                className="w-full cursor-pointer border border-sky-500/50 bg-sky-500/10 px-2 py-1 text-left font-mono text-[10px] font-semibold text-sky-600 dark:text-sky-400"
              >
                {t("investors.fuzzy", { query: filterText.trim() })}
              </button>
            )}
          </div>

          <div className="flex-1 divide-y divide-border/40 overflow-y-auto">
            {boardQuery.isLoading ? (
              <div className="space-y-2 p-2">
                {Array.from({ length: 8 }).map((_, i) => (
                  <Skeleton key={i} className="h-12 w-full" />
                ))}
              </div>
            ) : filteredBoard.length === 0 ? (
              <div className="p-4 text-center font-mono text-xs text-muted-foreground">
                {t("investors.noMatch")}
              </div>
            ) : (
              filteredBoard.map((inv, idx) => {
                const isSelected = inv.name.toLowerCase() === activeName.toLowerCase();
                return (
                  <button
                    key={inv.name}
                    type="button"
                    onClick={() => {
                      onSelectInvestor(inv.name);
                      setView("profile");
                    }}
                    className={`flex w-full items-start justify-between gap-2 px-2.5 py-2 text-left transition-colors cursor-pointer ${
                      isSelected ? "bg-amber-500/12 border-l-2 border-l-amber-500" : "hover:bg-muted/40"
                    }`}
                  >
                    <div className="min-w-0">
                      <div className="truncate text-xs font-semibold text-foreground">
                        <span className="mr-1 font-mono text-[10px] text-muted-foreground">
                          #{idx + 1}
                        </span>
                        {inv.name}
                      </div>
                      <div className="mt-0.5 flex flex-wrap items-center gap-1.5 font-mono text-[9.5px] text-muted-foreground">
                        <span className="inline-flex items-center gap-1 text-sky-500">
                          <span
                            className="h-1.5 w-1.5"
                            style={{ backgroundColor: CATEGORY_COLOR[(inv as { category?: string }).category as keyof typeof CATEGORY_COLOR] ?? "#64748b" }}
                          />
                          {holderCategoryLabel(inv.category, inv.investorType)}
                        </span>
                        <span>· {inv.companyCount} co.</span>
                      </div>
                    </div>
                    <div className="shrink-0 text-right font-mono tabular">
                      <div className="text-[11px] font-bold text-amber-600 dark:text-amber-400">
                        {formatLKR(inv.totalWealthLkr)}
                      </div>
                      <div
                        className={`text-[9.5px] font-semibold ${
                          inv.todayPnlPct >= 0 ? "text-emerald-500" : "text-rose-500"
                        }`}
                      >
                        {formatPct(inv.todayPnlPct)}
                      </div>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        </aside>

        {/* MAIN RIGHT WORKSPACE: DEEP INVESTOR WEALTH, P&L, GROWTH & NETWORK PROFILE */}
        <section className="flex min-w-0 flex-col border border-border bg-card lg:h-full lg:min-h-0">
          <div className="flex items-center gap-1 border-b border-border bg-muted/20 px-2 py-1 font-mono text-[10px] uppercase tracking-wider">
            {([
              ["profile", t("investors.view.profile"), Wallet],
              ["ranking", t("investors.view.ranking"), Trophy],
              ["graph", t("investors.view.graph"), Network],
              ["dealings", t("investors.view.dealings"), UserCheck],
              ["concentration", t("investors.view.concentration"), BarChart3],
            ] as const).map(([id, label, Icon]) => (
              <button
                key={id}
                type="button"
                onClick={() => setView(id)}
                className={`inline-flex cursor-pointer items-center gap-1 px-2 py-0.5 ${
                  view === id
                    ? "border border-amber-500/40 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Icon className="h-3 w-3" />
                {label}
              </button>
            ))}
          </div>
          {view === "ranking" ? (
            <div className="min-h-0 flex-1 overflow-y-auto p-2">
              <InvestorLeaderboard
                onSelectStock={onInspectStock}
                onSelectInvestor={(n) => {
                  onSelectInvestor(n);
                  setView("profile");
                }}
              />
            </div>
          ) : view === "graph" ? (
            <div className="min-h-0 flex-1 overflow-y-auto p-2">
              <OwnershipGraph
                onSelectStock={onInspectStock}
                onSelectInvestor={(n) => {
                  onSelectInvestor(n);
                  setView("profile");
                }}
              />
            </div>
          ) : view === "concentration" ? (
            <div className="min-h-0 flex-1 overflow-y-auto">
              <MarketConcentration />
            </div>
          ) : view === "dealings" ? (
            <DirectorDealingsFeed onSelectSymbol={onInspectStock} />
          ) : (
          <>
          {/* Header */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/30 px-3.5 py-2.5">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <Wallet className="h-4 w-4 text-sky-500" />
                <h2 className="text-base font-bold text-foreground">{profile?.name || activeName}</h2>
                {profile && (
                  <span
                    title={t("investors.ip.rule", { rule: profile.categoryRule })}
                    className="cursor-help border border-sky-500/40 bg-sky-500/12 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-sky-500"
                  >
                    {holderCategoryLabel(profile.category, profile.investorType)}
                  </span>
                )}
                {profile?.foreign && profile.category !== "foreign" && (
                  <span className="border border-rose-500/40 bg-rose-500/10 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-rose-500">
                    {t("investors.foreign")}
                  </span>
                )}
              </div>
              <p className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                {profile && profile.matchScore < 1 ? (
                  <>
                    {t("investors.ip.closest", { query: profile.query, pct: (profile.matchScore * 100).toFixed(0) })} ·{" "}
                  </>
                ) : null}
                {profile?.spellings && profile.spellings.length > 1 && (
                  <span title={profile.spellings.join("\n")} className="cursor-help underline decoration-dotted">{t("investors.ip.spellings", { count: profile.spellings.length })}</span>
                )}
                {profile?.spellings && profile.spellings.length > 1 ? " · " : ""}
                {t("investors.ip.tablesOf", { count: profile?.companiesIndexed ?? boardQuery.data?.companiesIndexed ?? 0 })}
              </p>
            </div>
            {profile && (
              <div className="flex items-center gap-3">
                <a
                  href={ownershipApi.investorExportUrl(profile.name)}
                  className="inline-flex items-center gap-1 border border-border px-2 py-1 font-mono text-[10px] font-semibold text-muted-foreground hover:border-amber-500/50 hover:text-foreground"
                  title={t("investors.csvTitle")}
                >
                  <Download className="h-3 w-3" />
                  CSV
                </a>
                <div className="text-right font-mono tabular" title={profile.valueBasis}>
                  <div className="text-[9.5px] uppercase text-muted-foreground">
                    {t("investors.estValue")}
                  </div>
                  <div className="text-xl font-bold text-amber-500">
                    {formatLKR(profile.totalWealthLkr)}
                  </div>
                </div>
              </div>
            )}
          </div>

          <div className="flex-1 space-y-3 overflow-y-auto p-3">
            {fuzzyQuery && (
              <HolderSearchResults
                query={fuzzyQuery}
                onClear={() => setFuzzyQuery("")}
                onSelectSymbol={onInspectStock}
                onSelectInvestor={(n) => {
                  onSelectInvestor(n);
                  setFuzzyQuery("");
                }}
              />
            )}
            {profileQuery.isError && !profile ? (
              <div className="border border-rose-500/40 bg-rose-500/5 p-3 font-mono text-[11px] text-rose-500">{t("investors.ip.loadErr", { message: (profileQuery.error as Error).message })}</div>
            ) : profileQuery.isLoading && !profile ? (
              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-2 md:grid-cols-5">
                  {Array.from({ length: 5 }).map((_, i) => (
                    <Skeleton key={i} className="h-16 w-full" />
                  ))}
                </div>
                <Skeleton className="h-56 w-full" />
                <Skeleton className="h-56 w-full" />
              </div>
            ) : profile ? (
              <>
                {/* 5 Headline Wealth & Performance KPIs */}
                <div className="grid grid-cols-2 gap-2 md:grid-cols-5 font-mono">
                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">{t("investors.sessionPnl")}</div>
                    <div
                      className={`mt-0.5 text-sm font-bold tabular ${
                        profile.todayPnlLkr >= 0 ? "text-emerald-500" : "text-rose-500"
                      }`}
                    >
                      {profile.todayPnlLkr >= 0 ? "+" : ""}
                      {formatLKR(profile.todayPnlLkr)}
                    </div>
                    <div className="text-[10px] text-muted-foreground tabular">
                      {formatPct(profile.todayPnlPct)} today
                    </div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground" title={profile.wealthBasis}>{t("investors.ip.twr")}</div>
                    <div
                      className={`mt-0.5 text-sm font-bold tabular ${
                        wealthUp ? "text-emerald-500" : "text-rose-500"
                      }`}
                    >
                      {profile.growth1YPct !== undefined ? formatPct(profile.growth1YPct) : "—"}
                    </div>
                    <div className="text-[10px] text-muted-foreground">
                      {t("investors.datedHoldings")}
                    </div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      {t("investors.estDividends")}
                    </div>
                    <div className="mt-0.5 text-sm font-bold text-emerald-500 tabular">
                      {profile.estAnnualDividendLkr > 0
                        ? formatLKR(profile.estAnnualDividendLkr)
                        : "—"}
                    </div>
                    <div className="text-[10px] text-muted-foreground">{t("investors.fromDy")}</div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      {t("investors.tracked")}
                    </div>
                    <div className="mt-0.5 text-sm font-bold text-foreground tabular">{t("investors.ip.equities", { count: profile.companyCount })}</div>
                    <div className="text-[10px] text-muted-foreground">{t("investors.ip.avgStake", { pct: profile.avgStakePct.toFixed(2) })}</div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      {t("investors.coInvestor")}
                    </div>
                    <div className="mt-0.5 text-sm font-bold text-sky-500 tabular">{t("investors.ip.linked", { count: profile.coInvestors.length })}</div>
                    <div className="text-[10px] text-muted-foreground">{t("investors.sharedStakes")}</div>
                  </div>
                </div>

                {/* Interconnected Ownership & Co-Investor Relationship Graph */}
                <InvestorRelationshipGraph
                  profile={profile}
                  onInspectStock={onInspectStock}
                  onSelectInvestor={onSelectInvestor}
                />

                {/* 365-Day Historical Wealth Growth Curve + Sector Exposure Donut */}
                <div className="grid grid-cols-1 gap-3 xl:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
                  {/* Wealth Growth AreaChart */}
                  <div className="border border-border bg-background/60 p-3">
                    <div className="mb-1.5 flex items-center justify-between font-mono text-[10px]">
                      <span className="inline-flex items-center gap-1.5 font-semibold uppercase text-muted-foreground">
                        <TrendingUp className="h-3.5 w-3.5 text-emerald-500" />
                        {t("investors.valueTrend")}
                      </span>
                      {profile.growth1YPct !== undefined && (
                        <span className={wealthUp ? "font-bold text-emerald-500" : "font-bold text-rose-500"}>
                          {formatPct(profile.growth1YPct)}
                        </span>
                      )}
                    </div>
                    <div className="h-[205px] w-full">
                      {profile.wealthHistory.length < 2 ? (
                        <div className="flex h-full items-center justify-center font-mono text-xs text-muted-foreground">
                          {t("investors.noTrend")}
                        </div>
                      ) : (
                        <ResponsiveContainer width="100%" height="100%">
                          <AreaChart
                            data={profile.wealthHistory}
                            margin={{ top: 6, right: 12, left: 0, bottom: 0 }}
                          >
                            <defs>
                              <linearGradient id="invWealthGrad" x1="0" y1="0" x2="0" y2="1">
                                <stop
                                  offset="5%"
                                  stopColor={wealthUp ? "#10b981" : "#f43f5e"}
                                  stopOpacity={0.28}
                                />
                                <stop
                                  offset="95%"
                                  stopColor={wealthUp ? "#10b981" : "#f43f5e"}
                                  stopOpacity={0}
                                />
                              </linearGradient>
                            </defs>
                            <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
                            <XAxis
                              dataKey="date"
                              tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                              minTickGap={38}
                            />
                            <YAxis
                              orientation="right"
                              tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                              tickFormatter={(v) => `${(Number(v) / 1e9).toFixed(1)}B`}
                              width={48}
                              domain={["auto", "auto"]}
                            />
                            <Tooltip
                              contentStyle={{
                                backgroundColor: "var(--card)",
                                borderColor: "var(--border)",
                                fontSize: "10.5px",
                                fontFamily: "var(--font-mono)",
                              }}
                              formatter={(val) => [formatLKR(Number(val)), t("common.value")]}
                            />
                            <Area
                              type="monotone"
                              dataKey="valueLkr"
                              stroke={wealthUp ? "#10b981" : "#f43f5e"}
                              strokeWidth={2}
                              fill="url(#invWealthGrad)"
                              isAnimationActive={false}
                            />
                          </AreaChart>
                        </ResponsiveContainer>
                      )}
                    </div>
                    <p className="mt-1.5 font-mono text-[9.5px] leading-snug text-muted-foreground">
                      {profile.wealthBasis}
                    </p>
                  </div>

                  {/* GICS Sector Allocation Donut */}
                  <div className="border border-border bg-background/60 p-3">
                    <div className="mb-1.5 font-mono text-[10px] font-semibold uppercase text-muted-foreground">
                      {t("investors.sectorExposure")}
                    </div>
                    <div className="grid grid-cols-[150px_minmax(0,1fr)] items-center gap-2">
                      <div className="h-[190px] w-full">
                        <ResponsiveContainer width="100%" height="100%">
                          <PieChart>
                            <Pie
                              data={profile.sectorAllocation}
                              dataKey="weightPct"
                              nameKey="sector"
                              innerRadius={38}
                              outerRadius={66}
                              paddingAngle={2}
                              isAnimationActive={false}
                            >
                              {profile.sectorAllocation.map((_, i) => (
                                <Cell
                                  key={i}
                                  fill={SECTOR_COLORS[i % SECTOR_COLORS.length]}
                                />
                              ))}
                            </Pie>
                            <Tooltip
                              contentStyle={{
                                backgroundColor: "var(--card)",
                                borderColor: "var(--border)",
                                fontSize: "10.5px",
                                fontFamily: "var(--font-mono)",
                              }}
                              formatter={(v) => [`${Number(v).toFixed(1)}%`, t("investors.col.weight")]}
                            />
                          </PieChart>
                        </ResponsiveContainer>
                      </div>
                      <div className="space-y-1.5">
                        {profile.sectorAllocation.map((s, i) => (
                          <div
                            key={s.sector}
                            className="flex items-center justify-between gap-2 font-mono text-[10.5px]"
                          >
                            <span className="flex items-center gap-1.5 min-w-0">
                              <span
                                className="h-2.5 w-2.5 shrink-0"
                                style={{ backgroundColor: SECTOR_COLORS[i % SECTOR_COLORS.length] }}
                              />
                              <span className="truncate font-sans text-foreground">{sectorLabel(s.sector)}</span>
                            </span>
                            <span className="shrink-0 font-bold tabular text-foreground">
                              {s.weightPct.toFixed(1)}%
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>
                </div>

                {/* Holdings Portfolio Table */}
                <div className="border border-border bg-background/50">
                  <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5 font-mono text-[10.5px] font-semibold uppercase">
                    <span className="inline-flex items-center gap-1.5">
                      <Building2 className="h-3.5 w-3.5 text-amber-500" />{t("investors.ip.holdingsTitle", { count: profile.holdings.length })}</span>
                    <span className="text-muted-foreground">{t("investors.clickTicker")}</span>
                  </div>
                  <div className="overflow-x-auto">
                    <table className="w-full text-left font-mono text-[11px] tabular">
                      <thead className="border-b border-border bg-muted/20 text-[9.5px] uppercase text-muted-foreground">
                        <tr>
                          <th className="px-2.5 py-1.5">{t("investors.col.company")}</th>
                          <th className="px-2 py-1.5 text-right">{t("investors.col.rank")}</th>
                          <th className="px-2 py-1.5 text-right" title={t("investors.col.chgTitle")}>
                            {t("investors.col.chg")}
                          </th>
                          <th className="px-2 py-1.5 text-right">{t("investors.col.shares")}</th>
                          <th className="px-2 py-1.5 text-right">{t("investors.col.stake")}</th>
                          <th className="px-2 py-1.5 text-right">{t("investors.col.price")}</th>
                          <th className="px-2 py-1.5 text-right">{t("investors.col.position")}</th>
                          <th className="px-2 py-1.5 text-right">{t("investors.col.weight")}</th>
                          <th className="px-2 py-1.5 text-right">{t("investors.sessionPnl")}</th>
                          <th className="px-2.5 py-1.5 text-right">{t("investors.col.ret1y")}</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-border/40">
                        {profile.holdings.map((h) => (
                          <tr key={h.symbol} className="hover:bg-muted/30">
                            <td className="px-2.5 py-1.5">
                              <TickerLink
                                symbol={h.symbol}
                                onNavigate={onInspectStock}
                                className="font-bold text-amber-600 dark:text-amber-400"
                              >
                                {h.shortSymbol}
                              </TickerLink>
                              <div className="max-w-[190px] truncate font-sans text-[10px] text-muted-foreground">
                                {h.companyName}
                              </div>
                            </td>
                            <td className="px-2 py-1.5 text-right text-muted-foreground" title={h.asOfLabel ? t("investors.ip.tableAsAt", { date: h.asOfLabel }) : undefined}>
                              #{h.rank}
                            </td>
                            <td
                              className={`px-2 py-1.5 text-right text-[10px] font-bold ${CHANGE_STYLE[h.change ?? ""]?.cls ?? "text-muted-foreground"}`}
                              title={
                                h.changeShares
                                  ? t("investors.ip.changeShares", { v: `${h.changeShares > 0 ? "+" : ""}${h.changeShares.toLocaleString(currentLocale())}` })
                                  : h.change === "entered"
                                    ? t("ownership.mx.entered")
                                    : h.change
                                      ? t("investors.ip.unchanged")
                                      : t("investors.ip.oneTable")
                              }
                            >
                              {CHANGE_STYLE[h.change ?? ""]?.text ?? "·"}
                            </td>
                            <td className="px-2 py-1.5 text-right">{formatCompact(h.shares)}</td>
                            <td className="px-2 py-1.5 text-right font-semibold text-sky-500">
                              {h.pctHolding.toFixed(2)}%
                            </td>
                            <td className="px-2 py-1.5 text-right">{formatPrice(h.price)}</td>
                            <td className="px-2 py-1.5 text-right font-bold text-foreground">
                              {formatLKR(h.positionValueLkr)}
                            </td>
                            <td className="px-2 py-1.5 text-right text-muted-foreground">
                              {h.weightPct.toFixed(1)}%
                            </td>
                            <td
                              className={`px-2 py-1.5 text-right font-semibold ${
                                h.todayPnlLkr >= 0 ? "text-emerald-500" : "text-rose-500"
                              }`}
                            >
                              {h.todayPnlLkr >= 0 ? "+" : ""}
                              {formatLKR(h.todayPnlLkr)}
                            </td>
                            <td
                              className={`px-2.5 py-1.5 text-right ${
                                (h.return1Y ?? 0) >= 0 ? "text-emerald-500" : "text-rose-500"
                              }`}
                            >
                              {h.return1Y !== undefined ? formatPct(h.return1Y) : "—"}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>

                {/* Quarter-end value trend + former holdings */}
                <div
                  className={`grid grid-cols-1 gap-3 ${
                    profile.formerHoldings.length > 0 ? "xl:grid-cols-2" : ""
                  }`}
                >
                  <div className="border border-border bg-background/50">
                    <div className="flex items-center justify-between border-b border-border bg-muted/30 px-3 py-1.5 font-mono text-[10.5px] font-semibold uppercase">
                      <span className="inline-flex items-center gap-1.5">
                        <CalendarRange className="h-3.5 w-3.5 text-sky-500" />
                        {t("investors.quarterValue")}
                      </span>
                      <span className="normal-case text-muted-foreground">{t("investors.quarterValueNote")}</span>
                    </div>
                    {profile.quarterTrend.length === 0 ? (
                      <div className="p-3 text-center font-mono text-[11px] text-muted-foreground">{t("investors.ip.noQuarterPrices")}</div>
                    ) : (
                      <table className="w-full text-left font-mono text-[11px] tabular">
                        <thead className="border-b border-border bg-muted/20 text-[9.5px] uppercase text-muted-foreground">
                          <tr>
                            <th className="px-2.5 py-1.5">{t("investors.col.quarterEnd")}</th>
                            <th className="px-2 py-1.5 text-right">{t("investors.col.companies")}</th>
                            <th className="px-2 py-1.5 text-right">{t("investors.col.value")}</th>
                            <th className="px-2.5 py-1.5 text-right">QoQ</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-border/40">
                          {[...profile.quarterTrend].reverse().map((q, i, arr) => {
                            const prev = arr[i + 1];
                            const chg = prev && prev.valueLkr ? ((q.valueLkr - prev.valueLkr) / prev.valueLkr) * 100 : undefined;
                            return (
                              <tr key={q.asOf} className="hover:bg-muted/30">
                                <td className="px-2.5 py-1.5">{q.asOf}</td>
                                <td className="px-2 py-1.5 text-right text-muted-foreground">{q.companies}</td>
                                <td className="px-2 py-1.5 text-right font-semibold">{formatLKR(q.valueLkr)}</td>
                                <td
                                  className={`px-2.5 py-1.5 text-right ${
                                    chg === undefined ? "text-muted-foreground" : chg >= 0 ? "text-emerald-500" : "text-rose-500"
                                  }`}
                                  title={t("investors.qoqTitle")}
                                >
                                  {chg === undefined ? "—" : formatPct(chg)}
                                </td>
                              </tr>
                            );
                          })}
                        </tbody>
                      </table>
                    )}
                  </div>
                  {profile.formerHoldings.length > 0 && (
                    <div className="border border-border bg-background/50">
                      <div className="border-b border-border bg-muted/30 px-3 py-1.5 font-mono text-[10.5px] font-semibold uppercase">{t("investors.ip.former", { count: profile.formerHoldings.length })}</div>
                      <table className="w-full text-left font-mono text-[11px] tabular">
                        <thead className="border-b border-border bg-muted/20 text-[9.5px] uppercase text-muted-foreground">
                          <tr>
                            <th className="px-2.5 py-1.5">{t("investors.col.companyShort")}</th>
                            <th className="px-2 py-1.5">{t("investors.col.lastListed")}</th>
                            <th className="px-2 py-1.5 text-right">{t("investors.col.shares")}</th>
                            <th className="px-2.5 py-1.5 text-right">{t("investors.col.stakeShort")}</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-border/40">
                          {profile.formerHoldings.map((f) => (
                            <tr key={f.symbol} className="hover:bg-muted/30" title={t("investors.ip.absent", { date: f.currentAsOf })}>
                              <td className="px-2.5 py-1.5">
                                <TickerLink symbol={f.symbol} onNavigate={onInspectStock} className="font-bold text-amber-600 dark:text-amber-400">
                                  {f.symbol.split(".")[0]}
                                </TickerLink>
                                <div className="max-w-[180px] truncate font-sans text-[10px] text-muted-foreground">{f.companyName}</div>
                              </td>
                              <td className="px-2 py-1.5 text-muted-foreground">{f.lastAsOf}</td>
                              <td className="px-2 py-1.5 text-right">{formatCompact(f.lastShares)}</td>
                              <td className="px-2.5 py-1.5 text-right">{f.lastPct ? `${f.lastPct.toFixed(2)}%` : "n/a"}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </div>

                {/* Co-Investors Directory */}
                {profile.coInvestors.length > 0 && (
                  <div className="border border-border bg-background/50 p-3">
                    <div className="mb-2 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">{t("investors.ip.coTitle", { name: profile.name, count: profile.coInvestors.length })}</div>
                    <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2 xl:grid-cols-3">
                      {profile.coInvestors.map((co) => (
                        <InvestorLink
                          key={co.name}
                          name={co.name}
                          onNavigate={onSelectInvestor}
                          className="flex items-center justify-between border border-border bg-card px-2.5 py-2 hover:border-sky-500/60 hover:no-underline"
                        >
                          <div className="min-w-0 pr-2">
                            <div className="truncate text-xs font-semibold text-foreground">
                              {co.name}
                            </div>
                            <div className="mt-0.5 font-mono text-[9.5px] text-sky-500">{t("investors.ip.shared", { list: co.sharedSymbols.map((s) => s.split(".")[0]).join(", ") })}</div>
                          </div>
                          <div className="shrink-0 text-right font-mono tabular">
                            <div className="text-[11px] font-bold text-amber-500">
                              {formatLKR(co.totalWealthLkr)}
                            </div>
                            <div className="text-[9px] text-muted-foreground">{holderCategoryLabel(co.category, co.investorType)}</div>
                          </div>
                        </InvestorLink>
                      ))}
                    </div>
                  </div>
                )}
              </>
            ) : null}
          </div>
          </>
          )}
        </section>
      </div>
    </div>
  );
}
