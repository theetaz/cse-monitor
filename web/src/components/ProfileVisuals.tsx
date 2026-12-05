import { useMemo } from "react";
import {
  Area,
  AreaChart,
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  Pie,
  PieChart,
  ReferenceLine,
  ResponsiveContainer,
  Scatter,
  ScatterChart,
  Tooltip,
  XAxis,
  YAxis,
  ZAxis,
} from "recharts";
import type {
  PeerComparison,
  QuarterlyFinancial,
  ShareholderRecord,
  StockProfilePayload,
} from "@/lib/api";
import { formatLKR, formatPct, formatPrice } from "@/lib/format";
import { t, useLang } from "@/lib/i18n";

const PIE_COLORS = ["#f59e0b", "#10b981", "#38bdf8", "#a855f7", "#f43f5e", "#64748b", "#334155"];

/**
 * 1. Interactive SVG Capital & Income Flow Diagram (Ownership -> Company Core -> Financial Waterfall)
 */
export function CompanyCapitalFlowDiagram({
  profile,
  onSelectInvestor,
}: {
  profile: StockProfilePayload;
  onSelectInvestor?: (name: string) => void;
}) {
  const topSh = profile.shareholders.slice(0, 3);
  const top20Sum = profile.shareholders.reduce((acc, s) => acc + s.pctHolding, 0);
  const publicFloat = Math.max(0, 100 - top20Sum);
  // Newest filing with usable values (unsupported or scanned filings carry none).
  const latest = profile.financials.find((f) => !f.status || f.status === "ok" || f.status === "needs_review");

  const leftNodes =
    topSh.length > 0
      ? [
          ...topSh.map((s) => ({
            title: s.shareholderName.length > 22 ? s.shareholderName.slice(0, 21) + "…" : s.shareholderName,
            fullName: s.shareholderName,
            sub: t("profile.pv.stake", { pct: s.pctHolding.toFixed(1) }),
            color: "#f59e0b",
          })),
          {
            title: t("profile.pv.otherFloat"),
            fullName: "",
            sub: `${Math.max(0, 100 - topSh.reduce((a, b) => a + b.pctHolding, 0)).toFixed(1)}%`,
            color: "#64748b",
          },
        ]
      : [
          { title: t("profile.pv.strategic"), fullName: "", sub: t("profile.pv.parsePdfs"), color: "#f59e0b" },
          { title: t("profile.pv.instFloat"), fullName: "", sub: `${profile.peers.sector || t("profile.pv.cseListed")}`, color: "#38bdf8" },
          { title: t("profile.pv.publicFloat"), fullName: "", sub: t("profile.pv.retailFunds"), color: "#64748b" },
        ];

  const rightNodes = [
    {
      title: t("profile.pv.revenue"),
      val: latest?.revenueLkr ? formatLKR(latest.revenueLkr) : "n/a",
      sub: latest?.revYoyPct !== undefined ? t("profile.pv.yoy", { pct: formatPct(latest.revYoyPct) }) : t("profile.pv.latestFiling"),
      color: "#38bdf8",
    },
    {
      title: t("profile.pv.grossProfit"),
      val: latest?.grossProfitLkr
        ? formatLKR(latest.grossProfitLkr)
        : latest?.gpMarginPct !== undefined
          ? t("profile.pv.gp", { pct: latest.gpMarginPct.toFixed(1) })
          : "—",
      sub: latest?.gpMarginPct !== undefined ? t("profile.pv.margin", { pct: latest.gpMarginPct.toFixed(1) }) : t("profile.pv.opSpread"),
      color: "#a855f7",
    },
    {
      title: t("profile.pv.netProfit"),
      val: latest?.netProfitLkr ? formatLKR(latest.netProfitLkr) : "—",
      sub:
        latest?.npMarginPct !== undefined
          ? t("profile.pv.npMargin", { pct: latest.npMarginPct.toFixed(1) })
          : latest?.npYoyPct !== undefined
            ? t("profile.pv.yoy", { pct: formatPct(latest.npYoyPct) })
            : t("profile.pv.bottomLine"),
      color: "#10b981",
    },
    {
      title: t("profile.pv.shValue"),
      val:
        profile.kpis.pb !== undefined
          ? `P/B ${profile.kpis.pb.toFixed(2)}x`
          : `LKR ${formatPrice(profile.quote.price)}`,
      sub:
        profile.kpis.dy !== undefined
          ? t("profile.pv.dy", { dy: profile.kpis.dy.toFixed(2) })
          : profile.kpis.nav !== undefined
            ? `NAV LKR ${profile.kpis.nav.toFixed(2)}`
            : t("profile.pv.float", { pct: publicFloat.toFixed(0) }),
      color: "#f59e0b",
    },
  ];

  const leftYs = leftNodes.length === 4 ? [36, 92, 148, 204] : [50, 120, 190];
  const rightYs = [36, 92, 148, 204];

  return (
    <div className="border border-border bg-background/60 p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-amber-600 dark:text-amber-400">{t("profile.pv.flowTitle")}</span>
        <span className="font-mono text-[9.5px] text-muted-foreground">{t("profile.pv.flowSub", { symbol: profile.symbol })}</span>
      </div>

      <div className="overflow-x-auto">
        <svg viewBox="0 0 820 245" className="h-[215px] w-full min-w-[640px] select-none">
          {/* Left -> Center curved flow paths */}
          {leftNodes.map((n, i) => {
            const y = leftYs[i];
            return (
              <path
                key={`lpath-${i}`}
                d={`M 210 ${y} C 265 ${y}, 270 122, 320 122`}
                fill="none"
                stroke={n.color}
                strokeOpacity={0.55}
                strokeWidth={i === 0 ? 3 : 1.8}
              />
            );
          })}

          {/* Center -> Right curved flow paths */}
          {rightNodes.map((n, i) => {
            const y = rightYs[i];
            return (
              <path
                key={`rpath-${i}`}
                d={`M 500 122 C 550 122, 555 ${y}, 606 ${y}`}
                fill="none"
                stroke={n.color}
                strokeOpacity={0.6}
                strokeWidth={2.2}
              />
            );
          })}

          {/* Left Ownership Nodes (Clickable → Investor Profile) */}
          {leftNodes.map((n, i) => {
            const y = leftYs[i];
            const clickable = Boolean(n.fullName && onSelectInvestor);
            return (
              <g
                key={`lnode-${i}`}
                onClick={() => {
                  if (n.fullName && onSelectInvestor) onSelectInvestor(n.fullName);
                }}
                className={clickable ? "cursor-pointer" : undefined}
              >
                <rect
                  x={10}
                  y={y - 21}
                  width={200}
                  height={42}
                  rx={3}
                  className="fill-card stroke-border hover:stroke-sky-500"
                  strokeWidth={1.2}
                />
                <rect x={10} y={y - 21} width={4} height={42} rx={1} fill={n.color} />
                <text x={22} y={y - 4} className="fill-foreground font-sans text-[10.5px] font-semibold">
                  {n.title}
                </text>
                <text x={22} y={y + 12} className="fill-muted-foreground font-mono text-[9.5px]">
                  {n.sub}
                </text>
              </g>
            );
          })}

          {/* Center Company Core Hub */}
          <g>
            <rect
              x={320}
              y={66}
              width={180}
              height={112}
              rx={5}
              className="fill-card"
              stroke="#f59e0b"
              strokeWidth={1.8}
            />
            <text
              x={410}
              y={90}
              textAnchor="middle"
              className="fill-amber-500 font-mono text-[13px] font-bold"
            >
              {profile.symbol}
            </text>
            <text
              x={410}
              y={108}
              textAnchor="middle"
              className="fill-foreground font-mono text-[11px] font-semibold"
            >
              LKR {formatPrice(profile.quote.price)} ({formatPct(profile.quote.pct)})
            </text>
            <text
              x={410}
              y={128}
              textAnchor="middle"
              className="fill-muted-foreground font-mono text-[9.5px]"
            >{t("profile.pv.mcap", { v: formatLKR(profile.quote.marketCap) })}</text>
            <rect
              x={345}
              y={140}
              width={130}
              height={24}
              rx={3}
              fill={profile.smartScore >= 65 ? "rgba(16,185,129,0.16)" : "rgba(245,158,11,0.16)"}
              stroke={profile.smartScore >= 65 ? "#10b981" : "#f59e0b"}
              strokeWidth={1}
            />
            <text
              x={410}
              y={156}
              textAnchor="middle"
              fill={profile.smartScore >= 65 ? "#10b981" : "#f59e0b"}
              className="font-mono text-[9.5px] font-bold"
            >{t("profile.pv.smart", { score: profile.smartScore })}</text>
          </g>

          {/* Right Financial Output Nodes */}
          {rightNodes.map((n, i) => {
            const y = rightYs[i];
            return (
              <g key={`rnode-${i}`}>
                <rect
                  x={606}
                  y={y - 21}
                  width={204}
                  height={42}
                  rx={3}
                  className="fill-card stroke-border"
                  strokeWidth={1.2}
                />
                <rect x={806} y={y - 21} width={4} height={42} rx={1} fill={n.color} />
                <text x={616} y={y - 5} fill={n.color} className="font-mono text-[9px] font-bold">
                  {n.title}
                </text>
                <text
                  x={798}
                  y={y - 4}
                  textAnchor="end"
                  className="fill-foreground font-mono text-[10.5px] font-bold"
                >
                  {n.val}
                </text>
                <text x={616} y={y + 12} className="fill-muted-foreground font-mono text-[9.5px]">
                  {n.sub}
                </text>
              </g>
            );
          })}
        </svg>
      </div>
    </div>
  );
}

/**
 * 2. Overview Visual Strip: 1Y Mini Trajectory + 52W Price Range Gauge + Valuation vs Sector Bars
 */
export function OverviewVisualStrip({ profile }: { profile: StockProfilePayload }) {
  const chartData = useMemo(() => {
    const pts = profile.chart || [];
    const step = Math.max(1, Math.floor(pts.length / 45));
    return pts.filter((_, i) => i % step === 0 || i === pts.length - 1);
  }, [profile.chart]);

  const lo52 = profile.company?.p12Low || 0;
  const hi52 = profile.company?.p12High || 0;
  const px = profile.quote.price;
  const pos52 = hi52 > lo52 ? Math.max(2, Math.min(98, ((px - lo52) / (hi52 - lo52)) * 100)) : 50;
  const isUp = chartData.length > 1 ? chartData[chartData.length - 1].p >= chartData[0].p : true;

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      {/* Mini 1Y Sparkchart */}
      <div className="border border-border bg-background/60 p-3">
        <div className="mb-1 flex items-center justify-between font-mono text-[10px]">
          <span className="font-semibold uppercase text-muted-foreground">{t("profile.pv.trajectory")}</span>
          <span className={isUp ? "font-semibold text-emerald-500" : "font-semibold text-rose-500"}>
            {profile.technicals ? `1Y ${formatPct(profile.technicals.return1Y)}` : ""}
          </span>
        </div>
        <div className="h-[115px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={chartData} margin={{ top: 4, right: 4, left: 4, bottom: 0 }}>
              <defs>
                <linearGradient id="ovMiniGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor={isUp ? "#10b981" : "#f43f5e"} stopOpacity={0.3} />
                  <stop offset="95%" stopColor={isUp ? "#10b981" : "#f43f5e"} stopOpacity={0} />
                </linearGradient>
              </defs>
              <XAxis dataKey="date" hide />
              <YAxis domain={["auto", "auto"]} hide />
              <Tooltip
                contentStyle={{
                  backgroundColor: "var(--card)",
                  borderColor: "var(--border)",
                  fontSize: "10.5px",
                  fontFamily: "var(--font-mono)",
                }}
                formatter={(v) => [`LKR ${formatPrice(Number(v))}`, t("common.close")]}
              />
              <Area
                type="monotone"
                dataKey="p"
                stroke={isUp ? "#10b981" : "#f43f5e"}
                strokeWidth={1.8}
                fill="url(#ovMiniGrad)"
                isAnimationActive={false}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </div>

      {/* 52-Week Position + Peer Valuation Bars */}
      <div className="flex flex-col justify-between gap-2.5 border border-border bg-background/60 p-3 font-mono text-[10.5px]">
        <div>
          <div className="flex items-center justify-between text-[10px] text-muted-foreground">
            <span>{t("profile.pv.range52")}</span>
            <span className="font-semibold text-foreground">{t("profile.pv.ofRange", { pct: pos52.toFixed(0) })}</span>
          </div>
          <div className="relative mt-2 h-2.5 w-full bg-muted">
            <div
              className="h-full bg-gradient-to-r from-rose-500 via-amber-500 to-emerald-500 opacity-75"
              style={{ width: `${pos52}%` }}
            />
            <div
              className="absolute top-1/2 h-4 w-1.5 -translate-y-1/2 bg-foreground"
              style={{ left: `calc(${pos52}% - 3px)` }}
            />
          </div>
          <div className="mt-1 flex justify-between text-[10px] text-muted-foreground tabular">
            <span>{t("profile.pv.low", { v: lo52 > 0 ? formatPrice(lo52) : "—" })}</span>
            <span className="font-semibold text-amber-500">{t("profile.pv.now", { v: formatPrice(px) })}</span>
            <span>{t("profile.pv.high", { v: hi52 > 0 ? formatPrice(hi52) : "—" })}</span>
          </div>
        </div>

        {/* Relative P/B vs Sector Median bar */}
        <div className="space-y-1.5 border-t border-border/60 pt-2">
          <div className="flex justify-between text-[10px]">
            <span className="text-muted-foreground">{t("profile.pv.valVsSector")}</span>
            <span className="text-sky-500">{profile.peers.sector || "CSE"}</span>
          </div>
          <div className="grid grid-cols-2 gap-2 text-[10px] tabular">
            <div className="border border-border/70 bg-card px-2 py-1">
              <div className="text-muted-foreground">{t("profile.pv.pbVsMedian")}</div>
              <div className="font-bold text-foreground">
                {profile.kpis.pb !== undefined ? `${profile.kpis.pb.toFixed(2)}x` : "—"}{" "}
                <span className="font-normal text-muted-foreground">
                  / {profile.peers.sectorMedianPb !== undefined ? `${profile.peers.sectorMedianPb.toFixed(2)}x` : "—"}
                </span>
              </div>
            </div>
            <div className="border border-border/70 bg-card px-2 py-1">
              <div className="text-muted-foreground">{t("profile.pv.beta")}</div>
              <div className="font-bold text-foreground">
                {profile.company
                  ? `${profile.company.betaAspi.toFixed(2)} / ${profile.company.betaSl20.toFixed(2)}`
                  : "—"}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

/**
 * 5. Multi-Quarter Financials Charts (Revenue vs Net Profit + Margins + EPS/NAV)
 */
export function FinancialsVisualCharts({ financials }: { financials: QuarterlyFinancial[] }) {
  const series = useMemo(() => {
    return financials
      .slice(0, 8)
      .reverse()
      .map((f, i) => ({
        period: f.periodEnd || f.filingDate || `Q${i + 1}`,
        // Missing values stay null (no bar) rather than plotting a misleading zero.
        revM: f.revenueLkr !== undefined ? Number((f.revenueLkr / 1e6).toFixed(1)) : null,
        npM: f.netProfitLkr !== undefined ? Number((f.netProfitLkr / 1e6).toFixed(1)) : null,
        npMargin: f.npMarginPct ?? null,
        eps: f.eps ?? null,
        nav: f.nav ?? null,
      }));
  }, [financials]);

  if (series.length === 0) return null;

  return (
    <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
      {/* Revenue & Net Profit ComposedChart */}
      <div className="border border-border bg-background/60 p-3">
        <div className="mb-1.5 flex items-center justify-between font-mono text-[10px]">
          <span className="font-semibold uppercase text-muted-foreground">{t("profile.pv.revVsNp")}</span>
        </div>
        <div className="h-[210px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={series} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
              <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
              <XAxis dataKey="period" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} />
              <YAxis yAxisId="left" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} width={52} />
              <YAxis
                yAxisId="right"
                orientation="right"
                tickFormatter={(v) => `${v}%`}
                tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                width={38}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: "var(--card)",
                  borderColor: "var(--border)",
                  fontSize: "10.5px",
                  fontFamily: "var(--font-mono)",
                }}
              />
              <Bar yAxisId="left" dataKey="revM" name="Revenue (LKR M)" fill="#38bdf8" radius={[2, 2, 0, 0]} />
              <Bar yAxisId="left" dataKey="npM" name="Net Profit (LKR M)" fill="#10b981" radius={[2, 2, 0, 0]} />
              <Line
                yAxisId="right"
                type="monotone"
                dataKey="npMargin"
                name="NP Margin %"
                stroke="#f59e0b"
                strokeWidth={2}
                dot={{ r: 3 }}
              />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      </div>

      {/* NAV & EPS Per Share Progression */}
      <div className="border border-border bg-background/60 p-3">
        <div className="mb-1.5 flex items-center justify-between font-mono text-[10px]">
          <span className="font-semibold uppercase text-muted-foreground">{t("profile.pv.perShare")}</span>
        </div>
        <div className="h-[210px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={series} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
              <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
              <XAxis dataKey="period" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} />
              <YAxis yAxisId="left" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} width={46} />
              <YAxis yAxisId="right" orientation="right" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} width={42} />
              <Tooltip
                contentStyle={{
                  backgroundColor: "var(--card)",
                  borderColor: "var(--border)",
                  fontSize: "10.5px",
                  fontFamily: "var(--font-mono)",
                }}
              />
              <Area
                yAxisId="left"
                type="monotone"
                dataKey="nav"
                name="NAV / Share (LKR)"
                stroke="#a855f7"
                fill="rgba(168,85,247,0.16)"
                strokeWidth={2}
              />
              <Bar yAxisId="right" dataKey="eps" name="EPS (LKR)" fill="#f59e0b" radius={[2, 2, 0, 0]} />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      </div>
    </div>
  );
}

/**
 * 6. Ownership Breakdown Donut Chart + Top Control Concentration (Shareholders Tab)
 */
export function ShareholdersOwnershipVisual({
  shareholders,
  onSearchInvestor,
}: {
  shareholders: ShareholderRecord[];
  onSearchInvestor: (name: string) => void;
}) {
  const lang = useLang();
  const pieData = useMemo(() => {
    if (shareholders.length === 0) return [];
    const top5 = shareholders.slice(0, 5).map((s) => ({
      name: s.shareholderName,
      value: Number(s.pctHolding.toFixed(2)),
    }));
    const restTop20 = shareholders
      .slice(5)
      .reduce((acc, s) => acc + s.pctHolding, 0);
    const totalTop20 = shareholders.reduce((acc, s) => acc + s.pctHolding, 0);
    const pubFloat = Math.max(0, 100 - totalTop20);
    const out = [...top5];
    if (restTop20 > 0) out.push({ name: t("profile.pv.ranks"), value: Number(restTop20.toFixed(2)) });
    if (pubFloat > 0) out.push({ name: t("profile.pv.retailFloat"), value: Number(pubFloat.toFixed(2)) });
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shareholders, lang]);

  if (pieData.length === 0) return null;

  const top5Sum = shareholders.slice(0, 5).reduce((a, b) => a + b.pctHolding, 0);
  const top20Sum = shareholders.reduce((a, b) => a + b.pctHolding, 0);

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-[240px_minmax(0,1fr)] border border-border bg-background/60 p-3">
      <div className="h-[195px] w-full">
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie
              data={pieData}
              dataKey="value"
              nameKey="name"
              innerRadius={48}
              outerRadius={78}
              paddingAngle={1.5}
              isAnimationActive={false}
            >
              {pieData.map((_, i) => (
                <Cell key={i} fill={PIE_COLORS[i % PIE_COLORS.length]} />
              ))}
            </Pie>
            <Tooltip
              contentStyle={{
                backgroundColor: "var(--card)",
                borderColor: "var(--border)",
                fontSize: "10.5px",
                fontFamily: "var(--font-mono)",
              }}
              formatter={(v) => [`${Number(v).toFixed(2)}%`, t("investors.col.stakeShort")]}
            />
          </PieChart>
        </ResponsiveContainer>
      </div>

      <div className="flex flex-col justify-between gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[10px]">
          <span className="font-semibold uppercase text-muted-foreground">{t("profile.pv.concTitle")}</span>
          <span className="text-amber-500 tabular">{t("profile.pv.conc", { top5: top5Sum.toFixed(1), top20: top20Sum.toFixed(1), float: Math.max(0, 100 - top20Sum).toFixed(1) })}</span>
        </div>
        <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">
          {pieData.map((d, i) => (
            <button
              key={d.name}
              type="button"
              onClick={() => {
                if (!d.name.startsWith("Ranks") && !d.name.startsWith("Public")) {
                  onSearchInvestor(d.name);
                }
              }}
              className="flex items-center justify-between gap-2 border border-border/60 bg-card px-2 py-1 text-left text-[11px] hover:border-amber-500/50"
            >
              <span className="flex items-center gap-1.5 min-w-0">
                <span
                  className="h-2.5 w-2.5 shrink-0 rounded-[1px]"
                  style={{ backgroundColor: PIE_COLORS[i % PIE_COLORS.length] }}
                />
                <span className="truncate text-foreground">{d.name}</span>
              </span>
              <span className="shrink-0 font-mono font-semibold tabular text-foreground">
                {d.value.toFixed(1)}%
              </span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

/**
 * 7. GICS Sector Peer Scatter Plot (Peers Tab)
 */
export function PeersScatterChart({
  peers,
  activeSymbol,
  onSelectSymbol,
}: {
  peers: PeerComparison;
  activeSymbol: string;
  onSelectSymbol: (sym: string) => void;
}) {
  const data = useMemo(
    () =>
      peers.peers.map((p) => ({
        symbol: p.symbol,
        short: p.shortSymbol,
        name: p.name,
        x: Number((p.marketCap / 1e9).toFixed(2)),
        y: Number((p.return1Y ?? p.pct).toFixed(2)),
        z: Math.max(40, Math.min(260, Math.round(p.turnover / 500_000) + 50)),
        active: p.symbol === activeSymbol,
      })),
    [peers.peers, activeSymbol]
  );

  if (data.length < 2) return null;

  return (
    <div className="border border-border bg-background/60 p-3">
      <div className="mb-1 flex items-center justify-between font-mono text-[10px]">
        <span className="font-semibold uppercase text-muted-foreground">{t("profile.pv.peerTitle", { sector: peers.sector })}</span>
        <span className="text-amber-500">{t("profile.pv.peerHint")}</span>
      </div>
      <div className="h-[200px] w-full">
        <ResponsiveContainer width="100%" height="100%">
          <ScatterChart margin={{ top: 10, right: 16, left: 0, bottom: 8 }}>
            <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
            <XAxis
              type="number"
              dataKey="x"
              name="Market Cap"
              unit="B"
              tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
            />
            <YAxis
              type="number"
              dataKey="y"
              name="Return"
              unit="%"
              tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
              width={44}
            />
            <ZAxis type="number" dataKey="z" range={[45, 220]} />
            <ReferenceLine y={0} stroke="var(--border)" />
            <Tooltip
              cursor={{ strokeDasharray: "3 3" }}
              contentStyle={{
                backgroundColor: "var(--card)",
                borderColor: "var(--border)",
                fontSize: "10.5px",
                fontFamily: "var(--font-mono)",
              }}
              formatter={(value, name) => [String(value), String(name)]}
              labelFormatter={(_, payload) => {
                const pt = payload?.[0]?.payload as { short?: string; name?: string } | undefined;
                return pt ? `${pt.short} — ${pt.name}` : "";
              }}
            />
            <Scatter
              data={data}
              onClick={(node: unknown) => {
                const p = (node as { payload?: { symbol?: string }; symbol?: string } | null);
                const sym = p?.payload?.symbol || p?.symbol;
                if (sym) onSelectSymbol(sym);
              }}
              className="cursor-pointer"
            >
              {data.map((entry) => (
                <Cell
                  key={entry.symbol}
                  fill={entry.active ? "#f59e0b" : entry.y >= 0 ? "#10b981" : "#f43f5e"}
                  fillOpacity={entry.active ? 1 : 0.72}
                  stroke={entry.active ? "#ffffff" : "none"}
                  strokeWidth={entry.active ? 2 : 0}
                />
              ))}
            </Scatter>
          </ScatterChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}
