import { useMemo, useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Area,
  Bar,
  CartesianGrid,
  ComposedChart,
  ReferenceDot,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  Building2,
  ExternalLink,
  FileText,
  Info,
  Sparkles,
  TrendingDown,
  TrendingUp,
  Upload,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton, TopProgressBar } from "@/components/ui/skeleton";
import { TickerLink } from "@/components/TickerLink";
import {
  api,
  type AnnouncementDetail,
  type CorrelatedEvent,
  type MarketOverview,
  type PDFAnalysisResult,
} from "@/lib/api";
import { requestLLMConfig } from "@/lib/llmConfig";
import {
  deltaBg,
  deltaTone,
  fmtChartLabel,
  fmtCompact,
  fmtNum,
  fmtSign,
  rangePct,
} from "@/lib/format";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const PERIODS = ["1D", "1W", "1M", "3M", "1Y"] as const;
type ExplorerTab = "events" | "reports" | "filings" | "news" | "profile";

interface StockExplorerProps {
  mode: "STOCK" | "ASPI";
  symbol: string;
  overview?: MarketOverview;
  onModeChange: (m: "STOCK" | "ASPI") => void;
  compactPane?: boolean;
  onOpenFullProfile?: () => void;
}

export function StockExplorer({
  mode,
  symbol,
  overview,
  onModeChange,
  compactPane = false,
  onOpenFullProfile,
}: StockExplorerProps) {
  const queryClient = useQueryClient();
  const [period, setPeriod] = useState<(typeof PERIODS)[number]>("1Y");
  const [tab, setTab] = useState<ExplorerTab>("events");
  const [selectedEventId, setSelectedEventId] = useState<string | null>(null);
  const [expandedAnncId, setExpandedAnncId] = useState<number | null>(null);
  const [pdfAnalysis, setPdfAnalysis] = useState<PDFAnalysisResult | null>(null);
  const [csvStatus, setCsvStatus] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const explorerQuery = useQuery({
    queryKey: ["explorer", symbol, period],
    queryFn: () => api.explorer(symbol, period),
    enabled: mode === "STOCK" && Boolean(symbol),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });

  const fundamentalsQuery = useQuery({
    queryKey: ["fundamentals", symbol],
    queryFn: () => api.fundamentals(symbol),
    enabled: mode === "STOCK" && Boolean(symbol),
    staleTime: 60_000,
  });

  const analyzePdfMut = useMutation({
    mutationFn: (item: { title: string; pdfUrl: string }) =>
      api.analyzePdf(symbol, { ...item, llm: requestLLMConfig() }),
    onSuccess: (res) => {
      setPdfAnalysis(res);
      void queryClient.invalidateQueries({ queryKey: ["fundamentals", symbol] });
    },
  });

  const handleCsvUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      const res = await api.importCandlesCsv(symbol, text);
      setCsvStatus(`Imported ${res.imported} bars into TimescaleDB`);
      void queryClient.invalidateQueries({ queryKey: ["health"] });
    } catch (err) {
      setCsvStatus(`Import failed: ${(err as Error).message}`);
    } finally {
      e.target.value = "";
    }
  };

  const anncDetailQuery = useQuery<AnnouncementDetail>({
    queryKey: ["annc-detail", expandedAnncId],
    queryFn: () => api.announcementDetail(expandedAnncId!),
    enabled: expandedAnncId !== null,
  });

  const data = explorerQuery.data;

  const chartData = useMemo(() => {
    if (mode === "ASPI") {
      return (overview?.aspiChart || []).map((pt) => ({
        ...pt,
        label: fmtChartLabel(pt.t, "1D"),
      }));
    }
    return (data?.chart || []).map((pt) => ({
      ...pt,
      label: fmtChartLabel(pt.t, period),
    }));
  }, [mode, overview?.aspiChart, data?.chart, period]);

  const activeEvent: CorrelatedEvent | undefined = useMemo(() => {
    if (!data?.events?.length) return undefined;
    if (selectedEventId) {
      return data.events.find((e) => e.id === selectedEventId) || data.events[data.events.length - 1];
    }
    return data.events[data.events.length - 1];
  }, [data?.events, selectedEventId]);

  const isPositive = useMemo(() => {
    if (mode === "ASPI") return (overview?.aspi.change || 0) >= 0;
    if (period === "1D") return (data?.detail?.change ?? data?.quote?.change ?? 0) >= 0;
    if (chartData.length >= 2) {
      return chartData[chartData.length - 1].p >= chartData[0].p;
    }
    return true;
  }, [mode, overview, period, data, chartData]);

  const strokeColor = isPositive ? "#10b981" : "#f43f5e";

  const eventMarkerColor = (kind: CorrelatedEvent["kind"]) => {
    switch (kind) {
      case "spike":
        return "#10b981";
      case "drop":
        return "#f43f5e";
      case "dividend":
        return "#f59e0b";
      default:
        return "#38bdf8";
    }
  };

  if (mode === "ASPI") {
    const aspi = overview?.aspi;
    return (
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Badge variant="amber">INDEX · GP</Badge>
            <CardTitle>{t("markets.explorer.aspiTitle")}</CardTitle>
          </div>
          <div className="inline-flex rounded-md border border-border bg-background p-0.5">
            <button
              type="button"
              onClick={() => onModeChange("ASPI")}
              className="rounded px-2 py-0.5 font-mono text-[11px] bg-secondary text-foreground cursor-pointer"
            >
              ASPI
            </button>
            <button
              type="button"
              onClick={() => onModeChange("STOCK")}
              className="rounded px-2 py-0.5 font-mono text-[11px] text-muted-foreground hover:text-foreground cursor-pointer"
            >
              {symbol.replace(/\.N0000$/, "")}
            </button>
          </div>
        </CardHeader>

        <div className="flex flex-wrap items-start justify-between gap-3 px-3.5 pt-3 pb-1">
          <div>
            <div className="flex items-center gap-2">
              <span className="font-mono text-lg font-bold">ASPI</span>
              <Badge>{t("markets.explorer.benchmark")}</Badge>
            </div>
            <p className="text-xs text-muted-foreground">
              All Share Price Index — Intraday Session Curve
            </p>
          </div>
          <div className="text-right">
            <div className="tabular text-2xl font-bold">{fmtNum(aspi?.value)}</div>
            <div className={cn("tabular text-xs font-semibold", deltaTone(aspi?.change))}>
              {fmtSign(aspi?.change)} ({fmtSign(aspi?.pct)}%) today
            </div>
          </div>
        </div>

        <div className="h-[250px] w-full px-2 pb-2">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={chartData} margin={{ top: 10, right: 12, left: 0, bottom: 0 }}>
              <defs>
                <linearGradient id="aspiGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={strokeColor} stopOpacity={0.28} />
                  <stop offset="100%" stopColor={strokeColor} stopOpacity={0.01} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.08} />
              <XAxis
                dataKey="label"
                tick={{ fontSize: 10, fill: "currentColor", opacity: 0.6 }}
                tickLine={false}
                axisLine={false}
                minTickGap={36}
              />
              <YAxis
                orientation="right"
                domain={["auto", "auto"]}
                tick={{ fontSize: 10, fill: "currentColor", opacity: 0.6 }}
                tickLine={false}
                axisLine={false}
                width={54}
                tickFormatter={(v: number) => fmtNum(v, 0)}
              />
              <Tooltip
                contentStyle={{
                  background: "var(--popover)",
                  border: "1px solid var(--border)",
                  borderRadius: "6px",
                  fontSize: "11px",
                  fontFamily: "var(--font-mono)",
                }}
              />
              <Area
                type="monotone"
                dataKey="p"
                name="ASPI"
                stroke={strokeColor}
                strokeWidth={1.8}
                fill="url(#aspiGrad)"
                isAnimationActive={false}
              />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      </Card>
    );
  }

  const detail = data?.detail;
  const quote = data?.quote;
  const tech = data?.technicals;
  // Indicators without enough daily history are listed in tech.unavailable.
  const techNA = (field: string) => !!tech?.unavailable?.includes(field);
  const price = detail?.price ?? quote?.price ?? 0;
  const change = detail?.change ?? quote?.change ?? 0;
  const pct = detail?.pct ?? quote?.pct ?? 0;
  const prevClose = detail?.prevClose ?? quote?.prevClose ?? 0;

  return (
    <Card className="shrink-0">
      <CardHeader>
        <div className="flex items-center gap-2 flex-wrap">
          <Badge variant="amber">EXPLORER · GP</Badge>
          <CardTitle>{t("markets.explorer.title")}</CardTitle>
          <span className="hidden sm:inline font-mono text-[10.5px] text-muted-foreground">
            {t("markets.explorer.hint")}
          </span>
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-[2px] border border-border bg-background p-0.5">
            <button
              type="button"
              onClick={() => onModeChange("ASPI")}
              className="rounded-[2px] px-2 py-0.5 font-mono text-[10.5px] text-muted-foreground hover:text-foreground cursor-pointer"
            >
              ASPI
            </button>
            <button
              type="button"
              onClick={() => onModeChange("STOCK")}
              className="rounded-[2px] px-2 py-0.5 font-mono text-[10.5px] bg-secondary text-foreground cursor-pointer"
            >
              EQUITY
            </button>
          </div>
        </div>
      </CardHeader>

      <TopProgressBar active={explorerQuery.isFetching} />

      {explorerQuery.isPending && !data ? (
        <div className="space-y-2.5 p-3">
          <div className="flex justify-between gap-4">
            <Skeleton className="h-[42px] w-56" />
            <Skeleton className="h-[42px] w-36" />
          </div>
          <Skeleton className={cn("w-full", compactPane ? "h-[205px]" : "h-[260px]")} />
          <Skeleton className="h-[52px] w-full" />
          <div className="grid grid-cols-6 gap-1.5">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-[50px] w-full" />
            ))}
          </div>
        </div>
      ) : explorerQuery.isError && !data ? (
        <div className="p-6 text-center text-xs text-rose-500">
          Failed to load explorer data for {symbol}. Make sure the Go backend is running on port 8090.
        </div>
      ) : (
        <div
          className={cn(
            "transition-opacity duration-150",
            explorerQuery.isPlaceholderData && "opacity-70"
          )}
        >
          {/* Hero Price Header */}
          <div className="flex flex-wrap items-start justify-between gap-3 px-3.5 pt-3 pb-2">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <TickerLink
                  symbol={detail?.symbol || symbol}
                  onNavigate={onOpenFullProfile ? () => onOpenFullProfile() : undefined}
                  className="font-mono text-lg font-bold tracking-tight text-foreground"
                >
                  {detail?.symbol || symbol}
                </TickerLink>
                {detail?.isin && <Badge variant="outline" className="font-mono">ISIN {detail.isin}</Badge>}
                {tech && (
                  <Badge variant={tech.macdBias === "Bullish" ? "positive" : "negative"}>
                    {tech.macdBias} Momentum
                  </Badge>
                )}
                {compactPane && onOpenFullProfile && (
                  <button
                    type="button"
                    onClick={onOpenFullProfile}
                    className="inline-flex items-center gap-1 border border-amber-500/50 bg-amber-500/12 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-600 transition-colors hover:bg-amber-500/20 dark:text-amber-400 cursor-pointer"
                  >
                    FULL PROFILE →
                  </button>
                )}
              </div>
              <p className="mt-0.5 text-xs text-muted-foreground truncate">
                {detail?.name || quote?.name}
              </p>
            </div>
            <div className="text-right">
              <div className="tabular text-2xl font-bold leading-none">
                <span className="mr-1 text-xs font-medium text-muted-foreground">LKR</span>
                {fmtNum(price)}
              </div>
              <div className={cn("mt-1 tabular text-xs font-semibold", deltaTone(change))}>
                {fmtSign(change)} ({fmtSign(pct)}%) vs prev {fmtNum(prevClose)}
              </div>
            </div>
          </div>

          {/* Timeframe Bar + Event Legend */}
          <div className="flex flex-wrap items-center justify-between gap-2 px-3.5 pb-1.5">
            <div className="inline-flex rounded-md border border-border bg-background p-0.5">
              {PERIODS.map((p) => (
                <button
                  key={p}
                  type="button"
                  onClick={() => {
                    setPeriod(p);
                    setSelectedEventId(null);
                  }}
                  className={cn(
                    "rounded px-2.5 py-0.5 font-mono text-[11px] font-medium transition-colors cursor-pointer",
                    period === p
                      ? "bg-secondary text-foreground shadow-[inset_0_0_0_1px_var(--border)]"
                      : "text-muted-foreground hover:text-foreground"
                  )}
                >
                  {p}
                </button>
              ))}
            </div>

            <div className="flex items-center gap-3 font-mono text-[10px] text-muted-foreground">
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full bg-emerald-500" /> Rally
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full bg-rose-500" /> Pullback
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full bg-amber-500" /> Dividend/Filing
              </span>
              <input
                ref={fileInputRef}
                type="file"
                accept=".csv,text/csv"
                onChange={(e) => void handleCsvUpload(e)}
                className="hidden"
              />
              <button
                type="button"
                onClick={() => fileInputRef.current?.click()}
                title="Upload 5Y/All-Time OHLCV CSV (date,open,high,low,close,volume) into TimescaleDB"
                className="inline-flex items-center gap-1 rounded-[2px] border border-border bg-secondary px-1.5 py-0.5 text-[10px] text-foreground hover:border-primary/50 cursor-pointer"
              >
                <Upload className="h-2.5 w-2.5" /> 5Y CSV
              </button>
              {csvStatus && <span className="text-emerald-500">{csvStatus}</span>}
            </div>
          </div>

          {/* Interactive Event-Overlaid Price & Volume Chart */}
          <div className={cn("w-full px-2", compactPane ? "h-[205px]" : "h-[260px]")}>
            <ResponsiveContainer width="100%" height="100%">
              <ComposedChart data={chartData} margin={{ top: 14, right: 8, left: 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="priceFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor={strokeColor} stopOpacity={0.26} />
                    <stop offset="100%" stopColor={strokeColor} stopOpacity={0.01} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="2 3" stroke="currentColor" opacity={0.07} />
                <XAxis
                  dataKey="date"
                  tick={{ fontSize: 10, fill: "currentColor", opacity: 0.6 }}
                  tickLine={false}
                  axisLine={false}
                  minTickGap={34}
                  tickFormatter={(v: string) =>
                    period === "1D" ? v : v.slice(5)
                  }
                />
                <YAxis
                  yAxisId="price"
                  orientation="right"
                  domain={["auto", "auto"]}
                  tick={{ fontSize: 10, fill: "currentColor", opacity: 0.6 }}
                  tickLine={false}
                  axisLine={false}
                  width={54}
                  tickFormatter={(v: number) => fmtNum(v, v >= 1000 ? 0 : 2)}
                />
                <YAxis yAxisId="vol" hide domain={[0, (dataMax: number) => Math.max(1, dataMax * 4)]} />
                <Tooltip
                  contentStyle={{
                    background: "var(--popover)",
                    border: "1px solid var(--border)",
                    borderRadius: "6px",
                    fontSize: "11px",
                    fontFamily: "var(--font-mono)",
                  }}
                  formatter={(value, name) => {
                    const num = Number(value);
                    if (name === "Volume") return [fmtCompact(num), "Volume"];
                    return [`LKR ${fmtNum(num)}`, "Price"];
                  }}
                />
                {period === "1D" && prevClose > 0 && (
                  <ReferenceLine
                    yAxisId="price"
                    y={prevClose}
                    stroke="#f59e0b"
                    strokeDasharray="4 4"
                    strokeOpacity={0.55}
                  />
                )}
                <Bar
                  yAxisId="vol"
                  dataKey="q"
                  name="Volume"
                  fill="currentColor"
                  opacity={0.14}
                  isAnimationActive={false}
                />
                <Area
                  yAxisId="price"
                  type="monotone"
                  dataKey="p"
                  name="Price"
                  stroke={strokeColor}
                  strokeWidth={1.8}
                  fill="url(#priceFill)"
                  isAnimationActive={false}
                />

                {/* Overlay Detected Price Swings & Official Events Directly on the Chart */}
                {(data?.events || []).map((ev) => {
                  const isActive = activeEvent?.id === ev.id;
                  return (
                    <ReferenceDot
                      key={ev.id}
                      yAxisId="price"
                      x={ev.dateIso}
                      y={ev.price}
                      r={isActive ? 7 : 5}
                      fill={eventMarkerColor(ev.kind)}
                      stroke="var(--background)"
                      strokeWidth={2}
                      style={{ cursor: "pointer" }}
                      onClick={() => {
                        setSelectedEventId(ev.id);
                        setTab("events");
                      }}
                    />
                  );
                })}
              </ComposedChart>
            </ResponsiveContainer>
          </div>

          {/* Reserved Event Callout Slot (zero layout shift between 1D and 1Y) */}
          <div className="mx-2.5 mb-2 min-h-[52px] rounded-[2px] border border-cyan-500/25 bg-cyan-500/8 px-2.5 py-1.5">
            {activeEvent && period !== "1D" ? (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2 min-w-0">
                    <Sparkles className="h-3 w-3 text-cyan-500 shrink-0" />
                    <span className="font-mono text-[10px] font-semibold uppercase text-cyan-600 dark:text-cyan-400">
                      {activeEvent.dateIso}
                    </span>
                    {activeEvent.movePct !== 0 && (
                      <span
                        className={cn(
                          "rounded-[2px] border px-1.5 py-0.2 tabular text-[10px] font-semibold",
                          deltaBg(activeEvent.movePct)
                        )}
                      >
                        {fmtSign(activeEvent.movePct)}% · LKR {fmtNum(activeEvent.price)}
                      </span>
                    )}
                    <span className="truncate text-[11.5px] font-semibold">{activeEvent.headline}</span>
                  </div>
                </div>
                <p className="mt-0.5 line-clamp-1 text-[11px] text-muted-foreground">
                  {activeEvent.explanation}
                </p>
              </>
            ) : (
              <div className="flex h-full min-h-[38px] items-center justify-between gap-2 font-mono text-[10.5px] text-muted-foreground">
                <span className="flex items-center gap-1.5">
                  <Sparkles className="h-3 w-3 text-cyan-500 shrink-0" />
                  Intraday {symbol} tick session — switch to 1M, 3M, or 1Y to overlay CSE disclosures &amp; news catalysts.
                </span>
                <span className="hidden sm:inline tabular shrink-0">
                  Day: {fmtNum(detail?.low)}–{fmtNum(detail?.high)}
                </span>
              </div>
            )}
          </div>

          {/* Beginner-Friendly Key Metrics & Technical Strip */}
          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 border-t border-border bg-secondary/40">
            <div className="border-r border-b lg:border-b-0 border-border p-2.5">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">{t("markets.explorer.marketCap")}</div>
              <div className="mt-0.5 tabular text-xs font-semibold">
                LKR {fmtCompact(detail?.marketCap)}
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">
                {detail?.marketCapPct ? `${fmtNum(detail.marketCapPct)}% of CSE` : "—"}
              </div>
            </div>

            <div className="border-r border-b lg:border-b-0 border-border p-2.5">
              <div className="font-mono text-[10px] uppercase text-muted-foreground">{t("markets.explorer.range52")}</div>
              <div className="mt-0.5 tabular text-xs font-semibold">
                {detail?.p12Low ? `${fmtNum(detail.p12Low)}–${fmtNum(detail.p12High)}` : "—"}
              </div>
              {detail?.p12Low ? (
                <div className="relative mt-1.5 h-1 rounded-full bg-muted">
                  <span
                    style={{ left: `${rangePct(price, detail.p12Low, detail.p12High)}%` }}
                    className="absolute -top-0.5 h-2 w-2 -translate-x-1/2 rounded-full bg-amber-500"
                  />
                </div>
              ) : null}
            </div>

            <div
              className="border-r border-b lg:border-b-0 border-border p-2.5"
              title="RSI-14 measures buying/selling momentum from 0 to 100. Above 70 = overheated; below 30 = oversold."
            >
              <div className="flex items-center gap-1 font-mono text-[10px] uppercase text-muted-foreground">
                RSI-14 <Info className="h-2.5 w-2.5 opacity-60" />
              </div>
              <div className="mt-0.5 tabular text-xs font-semibold">
                {tech && !techNA("rsi14") ? fmtNum(tech.rsi14, 1) : "n/a"}
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">
                {tech?.rsiLabel || "Momentum"}
              </div>
            </div>

            <div
              className="border-r border-b lg:border-b-0 border-border p-2.5"
              title="50-day Simple Moving Average shows the medium-term price trend."
            >
              <div className="flex items-center gap-1 font-mono text-[10px] uppercase text-muted-foreground">
                SMA-50 <Info className="h-2.5 w-2.5 opacity-60" />
              </div>
              <div className="mt-0.5 tabular text-xs font-semibold">
                {tech?.sma50 && !techNA("sma50") ? fmtNum(tech.sma50) : "n/a"}
              </div>
              <div className={cn("font-mono text-[10px]", deltaTone(tech?.sma50DiffPct))}>
                {tech && !techNA("sma50DiffPct") ? `${fmtSign(tech.sma50DiffPct, 1)}% vs avg` : "under 50 bars"}
              </div>
            </div>

            <div
              className="border-r border-border p-2.5"
              title="1-Year and 1-Month cumulative price change."
            >
              <div className="font-mono text-[10px] uppercase text-muted-foreground">{t("markets.explorer.ret")}</div>
              <div className="mt-0.5 flex items-center gap-1.5 tabular text-xs font-semibold">
                <span className={deltaTone(tech?.return1M)}>
                  {tech && !techNA("return1M") ? `${fmtSign(tech.return1M, 1)}%` : "n/a"}
                </span>
                <span className="text-muted-foreground">/</span>
                <span className={deltaTone(tech?.return1Y)}>
                  {tech && !techNA("return1Y") ? `${fmtSign(tech.return1Y, 1)}%` : "n/a"}
                </span>
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">
                ATR {tech && !techNA("atr14Pct") ? `${fmtNum(tech.atr14Pct, 1)}%` : "n/a"} swing
              </div>
            </div>

            <div
              className="p-2.5"
              title="Beta measures how strongly this stock moves compared to the overall CSE market (1.0 = moves with market)."
            >
              <div className="flex items-center gap-1 font-mono text-[10px] uppercase text-muted-foreground">
                Beta <Info className="h-2.5 w-2.5 opacity-60" />
              </div>
              <div className="mt-0.5 tabular text-xs font-semibold">
                {detail?.betaAspi ? `${fmtNum(detail.betaAspi)} / ${fmtNum(detail.betaSl20)}` : "—"}
              </div>
              <div className="font-mono text-[10px] text-muted-foreground">ASPI / SL20</div>
            </div>
          </div>

          {/* Deep-Dive Tabs: Shown cleanly on Equity Research desk (or compactly hidden in split Markets mode so Equities Tape fills viewport!) */}
          {!compactPane && (
          <div className="border-t border-border">
            <div className="flex items-center gap-1 overflow-x-auto border-b border-border bg-secondary/25 px-3 py-1.5">
              {(
                [
                  { id: "events", label: t("markets.explorer.tab.events", { count: data?.events?.length || 0 }) },
                  { id: "reports", label: t("markets.explorer.tab.reports", { count: data?.financials?.length || 0 }) },
                  { id: "filings", label: t("markets.explorer.tab.filings", { count: data?.announcements?.length || 0 }) },
                  { id: "news", label: t("markets.explorer.tab.news", { count: data?.news?.length || 0 }) },
                  { id: "profile", label: t("markets.explorer.tab.profile") },
                ] as { id: ExplorerTab; label: string }[]
              ).map((tb) => (
                <button
                  key={tb.id}
                  type="button"
                  onClick={() => setTab(tb.id)}
                  className={cn(
                    "rounded px-2.5 py-1 text-[11px] font-medium whitespace-nowrap transition-colors cursor-pointer",
                    tab === tb.id
                      ? "bg-card text-foreground border border-border shadow-xs"
                      : "text-muted-foreground hover:text-foreground"
                  )}
                >
                  {tb.label}
                </button>
              ))}
            </div>

            <div className="max-h-[250px] overflow-y-auto p-3">
              {tab === "events" && (
                <div className="space-y-2">
                  {(data?.events || []).length === 0 ? (
                    <p className="text-xs text-muted-foreground">
                      {t("markets.explorer.noEvents")}
                    </p>
                  ) : (
                    [...(data?.events || [])].reverse().map((ev) => (
                      <button
                        key={ev.id}
                        type="button"
                        onClick={() => setSelectedEventId(ev.id)}
                        className={cn(
                          "w-full rounded-md border p-2.5 text-left transition-colors cursor-pointer",
                          activeEvent?.id === ev.id
                            ? "border-amber-500/45 bg-amber-500/8"
                            : "border-border bg-secondary/30 hover:bg-accent"
                        )}
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            {ev.kind === "spike" ? (
                              <TrendingUp className="h-3.5 w-3.5 text-emerald-500" />
                            ) : ev.kind === "drop" ? (
                              <TrendingDown className="h-3.5 w-3.5 text-rose-500" />
                            ) : (
                              <Sparkles className="h-3.5 w-3.5 text-amber-500" />
                            )}
                            <span className="font-mono text-[11px] font-semibold">{ev.dateIso}</span>
                            <span className="tabular text-[11px] text-muted-foreground">
                              LKR {fmtNum(ev.price)}
                            </span>
                          </div>
                          {ev.movePct !== 0 && (
                            <span
                              className={cn(
                                "rounded border px-1.5 py-0.5 tabular text-[10.5px] font-semibold",
                                deltaBg(ev.movePct)
                              )}
                            >
                              {fmtSign(ev.movePct)}%
                            </span>
                          )}
                        </div>
                        <div className="mt-1 text-xs font-medium">{ev.headline}</div>
                        <p className="mt-0.5 text-[11px] text-muted-foreground">{ev.explanation}</p>
                      </button>
                    ))
                  )}
                </div>
              )}

              {tab === "reports" && (
                <div className="space-y-2">
                  {pdfAnalysis && (
                    <div className="rounded-md border border-sky-500/30 bg-sky-500/8 p-2.5 text-xs">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-mono text-[10.5px] font-semibold uppercase text-sky-600 dark:text-sky-400">
                          Extracted · {pdfAnalysis.record.periodLabel}
                        </span>
                        <Badge variant={pdfAnalysis.usedLlm ? "sky" : "amber"}>
                          {pdfAnalysis.usedLlm ? "LLM Teardown" : "Poppler Extraction"}
                        </Badge>
                      </div>
                      <div className="mt-1.5 flex flex-wrap gap-3 font-mono text-[11px]">
                        <span>
                          EPS:{" "}
                          <strong>
                            {pdfAnalysis.record.epsTtm !== undefined
                              ? `LKR ${fmtNum(pdfAnalysis.record.epsTtm)}`
                              : "—"}
                          </strong>
                        </span>
                        <span>
                          NAV / Share:{" "}
                          <strong>
                            {pdfAnalysis.record.navPerShare !== undefined
                              ? `LKR ${fmtNum(pdfAnalysis.record.navPerShare)}`
                              : "—"}
                          </strong>
                        </span>
                        {pdfAnalysis.record.epsTtm && pdfAnalysis.record.epsTtm > 0 && price > 0 ? (
                          <span>
                            Implied P/E: <strong>{fmtNum(price / pdfAnalysis.record.epsTtm, 1)}x</strong>
                          </span>
                        ) : null}
                      </div>
                      <p className="mt-1.5 whitespace-pre-wrap text-[11.5px] leading-relaxed text-muted-foreground">
                        {pdfAnalysis.record.summary}
                      </p>
                    </div>
                  )}

                  {fundamentalsQuery.data?.fundamentals &&
                    fundamentalsQuery.data.fundamentals.length > 0 &&
                    !pdfAnalysis && (
                      <div className="rounded-md border border-border bg-secondary/40 p-2 text-[11px]">
                        <span className="font-mono text-[10px] uppercase text-emerald-500">
                          Saved in PostgreSQL:
                        </span>{" "}
                        {fundamentalsQuery.data.fundamentals[0].periodLabel}
                        {fundamentalsQuery.data.fundamentals[0].epsTtm !== undefined &&
                          ` · EPS LKR ${fmtNum(fundamentalsQuery.data.fundamentals[0].epsTtm)}`}
                        {fundamentalsQuery.data.fundamentals[0].navPerShare !== undefined &&
                          ` · NAV LKR ${fmtNum(fundamentalsQuery.data.fundamentals[0].navPerShare)}`}
                      </div>
                    )}

                  {(data?.financials || []).length === 0 ? (
                    <p className="text-xs text-muted-foreground">No quarterly or annual PDF filings returned.</p>
                  ) : (
                    data!.financials.map((f) => (
                      <div
                        key={f.id}
                        className="flex items-center justify-between gap-2 rounded-md border border-border bg-secondary/30 px-2.5 py-2 hover:border-amber-500/40"
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <FileText className="h-3.5 w-3.5 text-amber-500 shrink-0" />
                          <div className="min-w-0">
                            <div className="truncate text-xs font-medium">{f.title}</div>
                            <div className="font-mono text-[10px] text-muted-foreground">
                              {f.type.toUpperCase()} · Uploaded {f.uploadedDate}
                            </div>
                          </div>
                        </div>
                        <div className="flex items-center gap-1.5 shrink-0">
                          <button
                            type="button"
                            disabled={analyzePdfMut.isPending}
                            onClick={() => analyzePdfMut.mutate({ title: f.title, pdfUrl: f.pdfUrl })}
                            className="inline-flex items-center gap-1 rounded border border-sky-500/30 bg-sky-500/12 px-2 py-0.5 font-mono text-[10.5px] font-medium text-sky-700 dark:text-sky-300 hover:bg-sky-500/20 disabled:opacity-50 cursor-pointer"
                          >
                            <Sparkles className="h-3 w-3" />
                            {analyzePdfMut.isPending ? "Reading..." : "Analyze"}
                          </button>
                          <a
                            href={f.pdfUrl}
                            target="_blank"
                            rel="noopener noreferrer"
                            title="Open official CSE PDF"
                            className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
                          >
                            <ExternalLink className="h-3.5 w-3.5" />
                          </a>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              )}

              {tab === "filings" && (
                <div className="space-y-1.5">
                  {(data?.announcements || []).slice(0, 20).map((a) => {
                    const isExp = expandedAnncId === a.announcementId;
                    return (
                      <div
                        key={a.id}
                        className="rounded-md border border-border bg-secondary/30 px-2.5 py-2"
                      >
                        <button
                          type="button"
                          onClick={() =>
                            setExpandedAnncId(isExp ? null : a.announcementId)
                          }
                          className="flex w-full items-center justify-between gap-2 text-left cursor-pointer"
                        >
                          <span className="font-mono text-[11px] font-semibold text-amber-600 dark:text-amber-400">
                            {a.category}
                          </span>
                          <span className="font-mono text-[10.5px] text-muted-foreground">
                            {a.date}
                          </span>
                        </button>
                        {isExp && (
                          <div className="mt-1.5 border-t border-border pt-1.5 text-[11.5px] text-muted-foreground">
                            {anncDetailQuery.isLoading
                              ? "Loading full CSE disclosure..."
                              : anncDetailQuery.data?.remarks || "Official filing recorded on CSE."}
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}

              {tab === "news" && (
                <div className="space-y-1.5">
                  {(data?.news || []).length === 0 ? (
                    <p className="text-xs text-muted-foreground">No matched recent press articles found.</p>
                  ) : (
                    data!.news.map((n, idx) => (
                      <a
                        key={idx}
                        href={n.link}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="block rounded-md border border-border bg-secondary/30 px-2.5 py-2 hover:border-sky-500/40 hover:bg-accent"
                      >
                        <div className="flex items-center justify-between gap-2 font-mono text-[10px] text-muted-foreground">
                          <span className="text-sky-600 dark:text-sky-400">{n.source}</span>
                          <span>{n.dateIso || n.date}</span>
                        </div>
                        <div className="mt-0.5 text-xs font-medium">{n.title}</div>
                      </a>
                    ))
                  )}
                </div>
              )}

              {tab === "profile" && (
                <div className="space-y-3 text-xs">
                  {detail?.businessSummary && (
                    <div>
                      <div className="mb-1 flex items-center gap-1.5 font-mono text-[10.5px] uppercase text-muted-foreground">
                        <Building2 className="h-3 w-3" /> Business Summary
                      </div>
                      <p className="leading-relaxed text-muted-foreground">
                        {detail.businessSummary}
                      </p>
                    </div>
                  )}
                  {detail?.directors && detail.directors.length > 0 && (
                    <div>
                      <div className="mb-1 font-mono text-[10.5px] uppercase text-muted-foreground">
                        Board of Directors ({detail.directors.length})
                      </div>
                      <div className="flex flex-wrap gap-1.5">
                        {detail.directors.map((d, i) => (
                          <Badge key={i} variant="outline">
                            {d.name}
                          </Badge>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
          )}
        </div>
      )}
    </Card>
  );
}
