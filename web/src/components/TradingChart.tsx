import { useEffect, useMemo, useRef, useState } from "react";
import {
  AreaSeries,
  CandlestickSeries,
  ColorType,
  CrosshairMode,
  HistogramSeries,
  LineSeries,
  LineStyle,
  createChart,
  createSeriesMarkers,
  type IChartApi,
  type Time,
  type SeriesMarker,
} from "lightweight-charts";
import type { ChartPoint, CorrelatedEvent } from "@/lib/api";
import { formatCompact, formatPrice } from "@/lib/format";

interface TradingChartProps {
  symbol: string;
  points: ChartPoint[];
  events?: CorrelatedEvent[];
  benchmarkPoints?: ChartPoint[];
  benchmarkLabel?: string;
  height?: number;
  onSelectEvent?: (ev: CorrelatedEvent) => void;
}

type ChartStyle = "area" | "candles" | "line";

function isIntradaySeries(points: ChartPoint[]): boolean {
  if (points.length < 2) return false;
  const dates = new Set<string>();
  let withDate = 0;
  for (const p of points) {
    if (p.date) {
      dates.add(p.date);
      withDate++;
    }
  }
  return withDate >= 2 && dates.size <= 2 && points.length > dates.size;
}

function toChartTime(p: ChartPoint, intraday: boolean): Time | null {
  if (intraday && p.t && p.t > 0) {
    // Shift by +5h30m so lightweight-charts' UTC time axis displays Colombo IST clock times cleanly.
    const sec = p.t > 1e11 ? Math.floor(p.t / 1000) : Math.floor(p.t);
    return (sec + 19800) as Time;
  }
  if (p.date && /^\d{4}-\d{2}-\d{2}$/.test(p.date)) {
    return p.date as Time;
  }
  if (p.t && p.t > 0) {
    const sec = p.t > 1e11 ? Math.floor(p.t / 1000) : Math.floor(p.t);
    return sec as Time;
  }
  return null;
}

function dedupeSorted(points: ChartPoint[]): { time: Time; key: string; pt: ChartPoint }[] {
  if (!Array.isArray(points) || points.length === 0) return [];
  const intraday = isIntradaySeries(points);
  const byKey = new Map<string, { time: Time; key: string; pt: ChartPoint }>();
  for (const pt of points) {
    if (!Number.isFinite(pt.p) || pt.p <= 0) continue;
    const t = toChartTime(pt, intraday);
    if (t === null) continue;
    const key = String(t);
    byKey.set(key, { time: t, key, pt });
  }
  const arr = Array.from(byKey.values());
  arr.sort((a, b) => {
    if (typeof a.time === "number" && typeof b.time === "number") return a.time - b.time;
    return String(a.time).localeCompare(String(b.time));
  });
  return arr;
}

function calcSMA(data: { time: Time; value: number }[], period: number) {
  const out: { time: Time; value: number }[] = [];
  let sum = 0;
  for (let i = 0; i < data.length; i++) {
    sum += data[i].value;
    if (i >= period) sum -= data[i - period].value;
    if (i >= period - 1) {
      out.push({ time: data[i].time, value: Number((sum / period).toFixed(3)) });
    }
  }
  return out;
}

function calcBollinger(data: { time: Time; value: number }[], period = 20, mult = 2) {
  const upper: { time: Time; value: number }[] = [];
  const lower: { time: Time; value: number }[] = [];
  for (let i = period - 1; i < data.length; i++) {
    let sum = 0;
    for (let j = i - period + 1; j <= i; j++) sum += data[j].value;
    const mean = sum / period;
    let sq = 0;
    for (let j = i - period + 1; j <= i; j++) {
      const d = data[j].value - mean;
      sq += d * d;
    }
    const sd = Math.sqrt(sq / period);
    upper.push({ time: data[i].time, value: Number((mean + mult * sd).toFixed(3)) });
    lower.push({ time: data[i].time, value: Number((mean - mult * sd).toFixed(3)) });
  }
  return { upper, lower };
}

export function TradingChart({
  symbol,
  points,
  events = [],
  benchmarkPoints,
  benchmarkLabel = "^ASPI",
  height = 330,
  onSelectEvent,
}: TradingChartProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<IChartApi | null>(null);

  const [style, setStyle] = useState<ChartStyle>("area");
  const [showSMA20, setShowSMA20] = useState(true);
  const [showSMA50, setShowSMA50] = useState(true);
  const [showBB, setShowBB] = useState(false);
  const [showVol, setShowVol] = useState(true);
  const [compareBench, setCompareBench] = useState(false);
  const [isDark, setIsDark] = useState(() =>
    typeof document !== "undefined" ? document.documentElement.classList.contains("dark") : true
  );
  const [hoverInfo, setHoverInfo] = useState<{
    date: string;
    price: number;
    volume?: number;
    pct?: number;
  } | null>(null);

  useEffect(() => {
    if (typeof document === "undefined") return;
    const obs = new MutationObserver(() => {
      setIsDark(document.documentElement.classList.contains("dark"));
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  }, []);

  const cleaned = useMemo(() => dedupeSorted(points), [points]);
  const benchCleaned = useMemo(
    () => (benchmarkPoints ? dedupeSorted(benchmarkPoints) : []),
    [benchmarkPoints]
  );

  const isPositive = useMemo(() => {
    if (cleaned.length < 2) return true;
    return cleaned[cleaned.length - 1].pt.p >= cleaned[0].pt.p;
  }, [cleaned]);

  useEffect(() => {
    const el = containerRef.current;
    if (!el || cleaned.length === 0) return;

    const bg = isDark ? "#0d1117" : "#ffffff";
    const textCol = isDark ? "#8b949e" : "#4b5563";
    const gridCol = isDark ? "rgba(48, 54, 61, 0.45)" : "rgba(226, 232, 240, 0.8)";
    const borderCol = isDark ? "#21262d" : "#e2e8f0";
    const upCol = isDark ? "#10b981" : "#059669";
    const downCol = isDark ? "#f43f5e" : "#e11d48";
    const accentCol = isPositive ? upCol : downCol;

    const chart = createChart(el, {
      width: el.clientWidth,
      height,
      layout: {
        background: { type: ColorType.Solid, color: bg },
        textColor: textCol,
        fontFamily: "'JetBrains Mono', ui-monospace, monospace",
        fontSize: 10,
      },
      grid: {
        vertLines: { color: gridCol },
        horzLines: { color: gridCol },
      },
      crosshair: {
        mode: CrosshairMode.Normal,
        vertLine: { color: isDark ? "#484f58" : "#94a3b8", style: LineStyle.Dashed },
        horzLine: { color: isDark ? "#484f58" : "#94a3b8", style: LineStyle.Dashed },
      },
      rightPriceScale: {
        borderColor: borderCol,
        scaleMargins: { top: 0.08, bottom: showVol && !compareBench ? 0.24 : 0.08 },
      },
      timeScale: {
        borderColor: borderCol,
        timeVisible: true,
        secondsVisible: false,
      },
    });
    chartRef.current = chart;

    const basePrice = cleaned[0].pt.p || 1;
    const lineData = cleaned.map((c) => ({
      time: c.time,
      value: compareBench ? Number((((c.pt.p - basePrice) / basePrice) * 100).toFixed(2)) : c.pt.p,
    }));

    let mainSeries: ReturnType<typeof chart.addSeries>;

    if (compareBench) {
      mainSeries = chart.addSeries(LineSeries, {
        color: accentCol,
        lineWidth: 2,
        priceFormat: { type: "percent" },
        title: symbol.split(".")[0],
      });
      mainSeries.setData(lineData);

      if (benchCleaned.length > 1) {
        const b0 = benchCleaned[0].pt.p || 1;
        const bSeries = chart.addSeries(LineSeries, {
          color: "#f59e0b",
          lineWidth: 2,
          lineStyle: LineStyle.Solid,
          priceFormat: { type: "percent" },
          title: benchmarkLabel,
        });
        bSeries.setData(
          benchCleaned.map((c) => ({
            time: c.time,
            value: Number((((c.pt.p - b0) / b0) * 100).toFixed(2)),
          }))
        );
      }
    } else if (style === "candles") {
      mainSeries = chart.addSeries(CandlestickSeries, {
        upColor: upCol,
        downColor: downCol,
        borderUpColor: upCol,
        borderDownColor: downCol,
        wickUpColor: upCol,
        wickDownColor: downCol,
      });
      const ohlc = cleaned.map((c, idx) => {
        const prevClose = idx > 0 ? cleaned[idx - 1].pt.p : c.pt.p;
        const close = c.pt.p;
        const open = prevClose;
        const high = Math.max(open, close, c.pt.h || close);
        const low = Math.min(open, close, c.pt.l && c.pt.l > 0 ? c.pt.l : close);
        return { time: c.time, open, high, low, close };
      });
      mainSeries.setData(ohlc);
    } else if (style === "line") {
      mainSeries = chart.addSeries(LineSeries, {
        color: accentCol,
        lineWidth: 2,
      });
      mainSeries.setData(lineData);
    } else {
      mainSeries = chart.addSeries(AreaSeries, {
        lineColor: accentCol,
        topColor: isPositive
          ? isDark
            ? "rgba(16, 185, 129, 0.24)"
            : "rgba(5, 150, 105, 0.18)"
          : isDark
            ? "rgba(244, 63, 94, 0.24)"
            : "rgba(225, 29, 72, 0.16)",
        bottomColor: "rgba(0, 0, 0, 0)",
        lineWidth: 2,
      });
      mainSeries.setData(lineData);
    }

    // Technical Overlays (when not in % comparison mode).
    if (!compareBench) {
      if (showSMA20 && lineData.length >= 20) {
        const s20 = chart.addSeries(LineSeries, {
          color: "#38bdf8",
          lineWidth: 1,
          priceLineVisible: false,
          lastValueVisible: false,
        });
        s20.setData(calcSMA(lineData, 20));
      }
      if (showSMA50 && lineData.length >= 50) {
        const s50 = chart.addSeries(LineSeries, {
          color: "#f59e0b",
          lineWidth: 1,
          priceLineVisible: false,
          lastValueVisible: false,
        });
        s50.setData(calcSMA(lineData, 50));
      }
      if (showBB && lineData.length >= 20) {
        const bb = calcBollinger(lineData, 20, 2);
        const bbColor = isDark ? "rgba(148, 163, 184, 0.55)" : "rgba(100, 116, 139, 0.55)";
        const upSeries = chart.addSeries(LineSeries, {
          color: bbColor,
          lineWidth: 1,
          lineStyle: LineStyle.Dotted,
          priceLineVisible: false,
          lastValueVisible: false,
        });
        const loSeries = chart.addSeries(LineSeries, {
          color: bbColor,
          lineWidth: 1,
          lineStyle: LineStyle.Dotted,
          priceLineVisible: false,
          lastValueVisible: false,
        });
        upSeries.setData(bb.upper);
        loSeries.setData(bb.lower);
      }

      // Volume histogram overlay.
      if (showVol) {
        const volData = cleaned
          .map((c, idx) => {
            const prev = idx > 0 ? cleaned[idx - 1].pt.p : c.pt.p;
            const up = c.pt.p >= prev;
            return {
              time: c.time,
              value: c.pt.q || 0,
              color: up
                ? isDark
                  ? "rgba(16, 185, 129, 0.28)"
                  : "rgba(5, 150, 105, 0.22)"
                : isDark
                  ? "rgba(244, 63, 94, 0.28)"
                  : "rgba(225, 29, 72, 0.22)",
            };
          })
          .filter((v) => v.value > 0);

        if (volData.length > 0) {
          const volSeries = chart.addSeries(HistogramSeries, {
            priceFormat: { type: "volume" },
            priceScaleId: "",
          });
          volSeries.priceScale().applyOptions({
            scaleMargins: { top: 0.8, bottom: 0 },
          });
          volSeries.setData(volData);
        }
      }
    }

    // Event markers on the price series.
    if (events.length > 0) {
      const validTimeSet = new Set(cleaned.map((c) => String(c.time)));
      const markers: SeriesMarker<Time>[] = [];
      for (const ev of events) {
        if (!ev.dateIso || !validTimeSet.has(ev.dateIso)) continue;
        const isSpike = ev.kind === "spike" || ev.movePct > 0;
        const isDrop = ev.kind === "drop" || ev.movePct < 0;
        const isDiv = ev.kind === "dividend" || ev.kind === "filing";
        markers.push({
          time: ev.dateIso as Time,
          position: isDrop ? "aboveBar" : "belowBar",
          color: isDiv ? "#f59e0b" : isSpike ? upCol : downCol,
          shape: isDiv ? "circle" : isSpike ? "arrowUp" : "arrowDown",
          text: isDiv
            ? ev.kind === "dividend"
              ? "DIV"
              : "FIL"
            : `${ev.movePct >= 0 ? "+" : ""}${ev.movePct.toFixed(1)}%`,
        });
      }
      markers.sort((a, b) => String(a.time).localeCompare(String(b.time)));
      if (markers.length > 0) {
        createSeriesMarkers(mainSeries, markers);
      }
    }

    chart.timeScale().fitContent();

    const byTimeMap = new Map(cleaned.map((c) => [String(c.time), c.pt]));
    const evByDate = new Map(events.map((e) => [e.dateIso, e]));

    chart.subscribeCrosshairMove((param) => {
      if (!param.time) {
        setHoverInfo(null);
        return;
      }
      const key = String(param.time);
      const pt = byTimeMap.get(key);
      if (pt) {
        const pct = ((pt.p - basePrice) / basePrice) * 100;
        setHoverInfo({
          date: pt.date || key,
          price: pt.p,
          volume: pt.q,
          pct,
        });
      }
    });

    chart.subscribeClick((param) => {
      if (!param.time || !onSelectEvent) return;
      const ev = evByDate.get(String(param.time));
      if (ev) onSelectEvent(ev);
    });

    const ro = new ResizeObserver(() => {
      if (containerRef.current) {
        chart.applyOptions({ width: containerRef.current.clientWidth });
      }
    });
    ro.observe(el);

    return () => {
      ro.disconnect();
      chart.remove();
      chartRef.current = null;
    };
  }, [
    cleaned,
    benchCleaned,
    events,
    style,
    showSMA20,
    showSMA50,
    showBB,
    showVol,
    compareBench,
    isDark,
    isPositive,
    height,
    symbol,
    benchmarkLabel,
    onSelectEvent,
  ]);

  const latest = cleaned[cleaned.length - 1]?.pt;
  const displayDate = hoverInfo?.date || latest?.date || "—";
  const displayPrice = hoverInfo?.price ?? latest?.p ?? 0;
  const displayVol = hoverInfo?.volume ?? latest?.q;

  return (
    <div className="flex flex-col border border-border bg-card">
      {/* Chart toolbar + fixed-height OHLC crosshair strip */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-2.5 py-1.5 text-[10px]">
        <div className="flex flex-wrap items-center gap-1">
          {(["area", "candles", "line"] as ChartStyle[]).map((st) => (
            <button
              key={st}
              type="button"
              disabled={compareBench}
              onClick={() => setStyle(st)}
              className={`border px-1.5 py-0.5 font-mono uppercase tracking-wider transition-colors ${
                style === st && !compareBench
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-border text-muted-foreground hover:text-foreground disabled:opacity-40"
              }`}
            >
              {st}
            </button>
          ))}

          <span className="mx-0.5 text-border">|</span>

          <button
            type="button"
            onClick={() => setShowSMA20((v) => !v)}
            disabled={compareBench}
            className={`border px-1.5 py-0.5 font-mono transition-colors ${
              showSMA20 && !compareBench
                ? "border-sky-500/50 bg-sky-500/15 text-sky-600 dark:text-sky-400"
                : "border-border text-muted-foreground hover:text-foreground disabled:opacity-40"
            }`}
          >
            SMA20
          </button>
          <button
            type="button"
            onClick={() => setShowSMA50((v) => !v)}
            disabled={compareBench}
            className={`border px-1.5 py-0.5 font-mono transition-colors ${
              showSMA50 && !compareBench
                ? "border-amber-500/50 bg-amber-500/15 text-amber-600 dark:text-amber-400"
                : "border-border text-muted-foreground hover:text-foreground disabled:opacity-40"
            }`}
          >
            SMA50
          </button>
          <button
            type="button"
            onClick={() => setShowBB((v) => !v)}
            disabled={compareBench}
            className={`border px-1.5 py-0.5 font-mono transition-colors ${
              showBB && !compareBench
                ? "border-slate-400/60 bg-muted font-semibold text-foreground"
                : "border-border text-muted-foreground hover:text-foreground disabled:opacity-40"
            }`}
          >
            BB(20)
          </button>
          <button
            type="button"
            onClick={() => setShowVol((v) => !v)}
            disabled={compareBench}
            className={`border px-1.5 py-0.5 font-mono transition-colors ${
              showVol && !compareBench
                ? "border-emerald-500/50 bg-emerald-500/15 text-emerald-600 dark:text-emerald-400"
                : "border-border text-muted-foreground hover:text-foreground disabled:opacity-40"
            }`}
          >
            VOL
          </button>

          {benchCleaned.length > 1 && (
            <button
              type="button"
              onClick={() => setCompareBench((v) => !v)}
              className={`ml-0.5 border px-1.5 py-0.5 font-mono transition-colors ${
                compareBench
                  ? "border-amber-500 bg-amber-500/20 font-semibold text-amber-600 dark:text-amber-300"
                  : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              VS {benchmarkLabel} (%)
            </button>
          )}
        </div>

        {/* Fixed-width crosshair telemetry */}
        <div className="flex items-center gap-3 font-mono tabular text-muted-foreground">
          <span className="min-w-[74px] text-right">{displayDate}</span>
          <span className="min-w-[82px] text-right font-semibold text-foreground">
            LKR {formatPrice(displayPrice)}
          </span>
          {displayVol !== undefined && displayVol > 0 && (
            <span className="hidden min-w-[66px] text-right sm:inline">
              V {formatCompact(displayVol)}
            </span>
          )}
        </div>
      </div>

      {/* Fixed-height canvas prevents CLS */}
      <div className="relative w-full" style={{ height }}>
        {cleaned.length === 0 ? (
          <div className="flex h-full items-center justify-center font-mono text-xs text-muted-foreground">
            No chart points available for this timeframe.
          </div>
        ) : (
          <div ref={containerRef} className="h-full w-full" />
        )}
      </div>
    </div>
  );
}
