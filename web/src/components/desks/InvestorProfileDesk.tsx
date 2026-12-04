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
  Building2,
  Network,
  RefreshCw,
  Search,
  TrendingUp,
  Users,
  Wallet,
} from "lucide-react";
import { api, type InvestorProfilePayload } from "@/lib/api";
import { formatCompact, formatLKR, formatPct, formatPrice } from "@/lib/format";
import { TickerLink } from "@/components/TickerLink";
import { InvestorLink } from "@/components/InvestorLink";
import { Skeleton, TopProgressBar } from "@/components/ui/skeleton";

interface InvestorProfileDeskProps {
  selectedInvestor: string;
  onSelectInvestor: (name: string) => void;
  onInspectStock: (symbol: string) => void;
}

const SECTOR_COLORS = ["#f59e0b", "#10b981", "#38bdf8", "#a855f7", "#f43f5e", "#64748b"];

function InvestorRelationshipGraph({
  profile,
  onInspectStock,
  onSelectInvestor,
}: {
  profile: InvestorProfilePayload;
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
          Interconnected Ownership &amp; Co-Investor Relationship Graph
        </span>
        <span className="text-muted-foreground">
          Click any company node → Stock Profile · Click any co-investor → Investor Profile
        </span>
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
              {profile.investorType}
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
              Session {profile.todayPnlLkr >= 0 ? "+" : ""}
              {formatLKR(profile.todayPnlLkr)} ({formatPct(profile.todayPnlPct)})
            </text>
            <text
              x={420}
              y={171}
              textAnchor="middle"
              className="fill-muted-foreground font-mono text-[9px]"
            >
              {profile.companyCount} CSE Holdings · {profile.coInvestors.length} Co-Investors
            </text>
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
              <text x={630} y={rightYs[i] + 12} className="fill-sky-400 font-mono text-[9px]">
                Co-holds: {co.sharedSymbols.map((s) => s.split(".")[0]).slice(0, 3).join(", ")}
              </text>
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

  const boardQuery = useQuery({
    queryKey: ["investor-leaderboard"],
    queryFn: () => api.investorLeaderboard(100),
    staleTime: 60_000,
  });

  const activeName =
    selectedInvestor || boardQuery.data?.investors?.[0]?.name || "HWIC Asia Fund";

  const profileQuery = useQuery({
    queryKey: ["investor-profile", activeName],
    queryFn: () => api.investorProfile(activeName),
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
      if (typeFilter !== "ALL" && inv.investorType !== typeFilter) return false;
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
                CSE Major Investors
              </span>
            </div>
            <button
              type="button"
              onClick={() => crawlMut.mutate()}
              disabled={crawlMut.isPending}
              title="Crawl Top 25 liquid CSE companies' PDFs to expand the investor wealth graph"
              className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/12 px-1.5 py-0.5 font-mono text-[9.5px] font-semibold text-amber-600 dark:text-amber-400 cursor-pointer disabled:opacity-50"
            >
              <RefreshCw className={`h-2.5 w-2.5 ${crawlMut.isPending ? "animate-spin" : ""}`} />
              {crawlMut.isPending ? "Indexing…" : "Index Top 25"}
            </button>
          </div>

          <div className="space-y-1.5 border-b border-border p-2">
            <div className="flex items-center gap-1.5 border border-border bg-background px-2 py-1">
              <Search className="h-3 w-3 text-muted-foreground" />
              <input
                value={filterText}
                onChange={(e) => setFilterText(e.target.value)}
                placeholder="Search EPF, HWIC, Melstacorp, JKH..."
                className="w-full bg-transparent font-mono text-[11px] text-foreground outline-none"
              />
            </div>
            <div className="flex flex-wrap gap-1 font-mono text-[9px]">
              {["ALL", "Sovereign / Pension", "Institutional Fund", "Corporate Group", "Individual / HNW"].map(
                (t) => (
                  <button
                    key={t}
                    type="button"
                    onClick={() => setTypeFilter(t)}
                    className={`border px-1.5 py-0.5 cursor-pointer ${
                      typeFilter === t
                        ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-500"
                        : "border-border text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {t === "ALL" ? "All" : t.split(" / ")[0]}
                  </button>
                )
              )}
            </div>
            <div className="flex justify-between font-mono text-[9.5px] text-muted-foreground">
              <span>{boardQuery.data?.companiesIndexed ?? 0} CSE companies indexed</span>
              <span>{filteredBoard.length} investors</span>
            </div>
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
                No indexed shareholders match. Click &ldquo;Index Top 25&rdquo; above to crawl CSE
                filings.
              </div>
            ) : (
              filteredBoard.map((inv, idx) => {
                const isSelected = inv.name.toLowerCase() === activeName.toLowerCase();
                return (
                  <button
                    key={inv.name}
                    type="button"
                    onClick={() => onSelectInvestor(inv.name)}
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
                        <span className="text-sky-500">{inv.investorType}</span>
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
          {/* Header */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-muted/30 px-3.5 py-2.5">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <Wallet className="h-4 w-4 text-sky-500" />
                <h2 className="text-base font-bold text-foreground">{profile?.name || activeName}</h2>
                {profile && (
                  <span className="border border-sky-500/40 bg-sky-500/12 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-sky-500">
                    {profile.investorType}
                  </span>
                )}
              </div>
              <p className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                Interconnected Sri Lanka CSE Investor Profile · Tracked across Top 20 official CSE
                shareholder filings
              </p>
            </div>
            {profile && (
              <div className="text-right font-mono tabular">
                <div className="text-[9.5px] uppercase text-muted-foreground">
                  Tracked CSE Equity Wealth
                </div>
                <div className="text-xl font-bold text-amber-500">
                  {formatLKR(profile.totalWealthLkr)}
                </div>
              </div>
            )}
          </div>

          <div className="flex-1 space-y-3 overflow-y-auto p-3">
            {profileQuery.isLoading && !profile ? (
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
                    <div className="text-[9.5px] uppercase text-muted-foreground">Session P&amp;L</div>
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
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      1Y Portfolio Growth
                    </div>
                    <div
                      className={`mt-0.5 text-sm font-bold tabular ${
                        wealthUp ? "text-emerald-500" : "text-rose-500"
                      }`}
                    >
                      {profile.growth1YPct !== undefined ? formatPct(profile.growth1YPct) : "—"}
                    </div>
                    <div className="text-[10px] text-muted-foreground">
                      Replayed on TimescaleDB
                    </div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      Est. Annual Dividends
                    </div>
                    <div className="mt-0.5 text-sm font-bold text-emerald-500 tabular">
                      {profile.estAnnualDividendLkr > 0
                        ? formatLKR(profile.estAnnualDividendLkr)
                        : "—"}
                    </div>
                    <div className="text-[10px] text-muted-foreground">From TTM cash DY%</div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      Tracked Companies
                    </div>
                    <div className="mt-0.5 text-sm font-bold text-foreground tabular">
                      {profile.companyCount} CSE Equities
                    </div>
                    <div className="text-[10px] text-muted-foreground">
                      Avg stake {profile.avgStakePct.toFixed(2)}%
                    </div>
                  </div>

                  <div className="border border-border bg-background/60 p-2.5">
                    <div className="text-[9.5px] uppercase text-muted-foreground">
                      Co-Investor Ties
                    </div>
                    <div className="mt-0.5 text-sm font-bold text-sky-500 tabular">
                      {profile.coInvestors.length} Linked
                    </div>
                    <div className="text-[10px] text-muted-foreground">Shared Top-20 stakes</div>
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
                        365-Day Tracked Portfolio Wealth Trajectory (LKR)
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
                          Historical daily candles still warming for these holdings.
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
                              formatter={(val) => [formatLKR(Number(val)), "Tracked Wealth"]}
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
                  </div>

                  {/* GICS Sector Allocation Donut */}
                  <div className="border border-border bg-background/60 p-3">
                    <div className="mb-1.5 font-mono text-[10px] font-semibold uppercase text-muted-foreground">
                      GICS Sector Exposure Breakdown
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
                              formatter={(v) => [`${Number(v).toFixed(1)}%`, "Weight"]}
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
                              <span className="truncate font-sans text-foreground">{s.sector}</span>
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
                      <Building2 className="h-3.5 w-3.5 text-amber-500" />
                      Publicly Disclosed CSE Equity Holdings ({profile.holdings.length})
                    </span>
                    <span className="text-muted-foreground">Click any ticker → 3-Pane Profile</span>
                  </div>
                  <div className="overflow-x-auto">
                    <table className="w-full text-left font-mono text-[11px] tabular">
                      <thead className="border-b border-border bg-muted/20 text-[9.5px] uppercase text-muted-foreground">
                        <tr>
                          <th className="px-2.5 py-1.5">CSE Company</th>
                          <th className="px-2 py-1.5 text-right">Rank</th>
                          <th className="px-2 py-1.5 text-right">Shares</th>
                          <th className="px-2 py-1.5 text-right">Stake %</th>
                          <th className="px-2 py-1.5 text-right">Price</th>
                          <th className="px-2 py-1.5 text-right">Position Value</th>
                          <th className="px-2 py-1.5 text-right">Weight</th>
                          <th className="px-2 py-1.5 text-right">Session P&amp;L</th>
                          <th className="px-2.5 py-1.5 text-right">1Y Ret</th>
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
                            <td className="px-2 py-1.5 text-right text-muted-foreground">#{h.rank}</td>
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

                {/* Co-Investors Directory */}
                {profile.coInvestors.length > 0 && (
                  <div className="border border-border bg-background/50 p-3">
                    <div className="mb-2 font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
                      Co-Investors Sharing Positions With {profile.name} ({profile.coInvestors.length})
                    </div>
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
                            <div className="mt-0.5 font-mono text-[9.5px] text-sky-500">
                              Shared: {co.sharedSymbols.map((s) => s.split(".")[0]).join(", ")}
                            </div>
                          </div>
                          <div className="shrink-0 text-right font-mono tabular">
                            <div className="text-[11px] font-bold text-amber-500">
                              {formatLKR(co.totalWealthLkr)}
                            </div>
                            <div className="text-[9px] text-muted-foreground">{co.investorType}</div>
                          </div>
                        </InvestorLink>
                      ))}
                    </div>
                  </div>
                )}
              </>
            ) : null}
          </div>
        </section>
      </div>
    </div>
  );
}
