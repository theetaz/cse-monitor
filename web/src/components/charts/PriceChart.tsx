import { useEffect, useMemo, useRef } from "react";
import {
  AreaSeries,
  BarSeries,
  CandlestickSeries,
  ColorType,
  CrosshairMode,
  HistogramSeries,
  LineSeries,
  LineStyle,
  createChart,
  createSeriesMarkers,
  type IChartApi,
  type ISeriesApi,
  type SeriesMarker,
  type SeriesType,
  type Time,
} from "lightweight-charts";
import type { ChartBar, ChartEvent, ChartStyle, CompareResponse, IndicatorResult } from "@/lib/api/charts";
import { COMPARE_COLORS, EVENT_STYLE, chartTheme, eventsByBar, toChartTime } from "./chartUtils";

export interface HoverInfo {
  bar?: ChartBar;
  prevClose?: number;
  /** Comparison values (index = 100 at base) keyed by series key. */
  compare?: { key: string; label: string; value: number; color: string }[];
  /** Indicator values at the hovered bar keyed by "indicatorKey.lineKey". */
  values: Record<string, number>;
}

export interface ChartHandle {
  chart: IChartApi;
  series: ISeriesApi<SeriesType>;
  bars: ChartBar[];
}

interface PriceChartProps {
  bars: ChartBar[];
  indicators: IndicatorResult[];
  colors: Record<string, string>;
  style: ChartStyle;
  showVolume: boolean;
  compare: CompareResponse | null;
  events: ChartEvent[];
  dark: boolean;
  /** Height of the price pane in px; separate indicator panes add 110px each. 0 = fill the parent. */
  height: number;
  onHover?: (info: HoverInfo | null) => void;
  /** Events under the crosshair (pinned = clicked) with the pixel position of the bar. */
  onEvents?: (events: ChartEvent[] | null, x: number, pinned: boolean) => void;
  onReady?: (handle: ChartHandle | null) => void;
}

export const SUB_PANE_HEIGHT = 110;

/** Draws bars, overlays, oscillator panes, volume, event markers or a comparison. */
export function PriceChart({
  bars,
  indicators,
  colors,
  style,
  showVolume,
  compare,
  events,
  dark,
  height,
  onHover,
  onEvents,
  onReady,
}: PriceChartProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const cb = useRef({ onHover, onEvents, onReady });
  cb.current = { onHover, onEvents, onReady };

  const separate = useMemo(() => indicators.filter((i) => i.pane === "separate"), [indicators]);
  const overlays = useMemo(() => indicators.filter((i) => i.pane === "price"), [indicators]);
  const comparing = compare !== null && compare.series.length > 0;

  useEffect(() => {
    const el = containerRef.current;
    if (!el || bars.length === 0) return;
    const th = chartTheme(dark);
    const intraday = bars[0].t.length > 10; // 1D: "YYYY-MM-DDTHH:MM" bar times
    const chart = createChart(el, {
      autoSize: true,
      layout: {
        background: { type: ColorType.Solid, color: th.bg },
        textColor: th.text,
        fontFamily: "'JetBrains Mono', ui-monospace, monospace",
        fontSize: 10,
        panes: { separatorColor: th.border, separatorHoverColor: th.crosshair, enableResize: true },
      },
      grid: { vertLines: { color: th.grid }, horzLines: { color: th.grid } },
      crosshair: {
        mode: CrosshairMode.Normal,
        vertLine: { color: th.crosshair, style: LineStyle.Dashed },
        horzLine: { color: th.crosshair, style: LineStyle.Dashed },
      },
      rightPriceScale: { borderColor: th.border, scaleMargins: { top: 0.08, bottom: showVolume && !comparing ? 0.22 : 0.06 } },
      timeScale: { borderColor: th.border, timeVisible: intraday, secondsVisible: false, rightOffset: 4 },
    });

    const lookup: { series: ISeriesApi<SeriesType>; key: string }[] = [];
    let main: ISeriesApi<SeriesType>;
    const byTime = new Map(bars.map((b, i) => [String(toChartTime(b.t)), i]));

    if (comparing && compare) {
      const fmt = { type: "custom" as const, formatter: (v: number) => v.toFixed(1), minMove: 0.01 };
      let first: ISeriesApi<SeriesType> | null = null;
      compare.series.forEach((s, i) => {
        if (s.points.length === 0) return;
        const ser = chart.addSeries(LineSeries, {
          color: COMPARE_COLORS[i % COMPARE_COLORS.length],
          lineWidth: i === 0 ? 2 : 1,
          priceFormat: fmt,
          title: s.label,
          priceLineVisible: false,
        });
        ser.setData(s.points.map((p) => ({ time: toChartTime(p.t), value: p.v })));
        lookup.push({ series: ser, key: `cmp:${s.key}` });
        if (!first) {
          first = ser;
          ser.createPriceLine({ price: 100, color: th.level, lineStyle: LineStyle.Dotted, lineWidth: 1, axisLabelVisible: false, title: "" });
        }
      });
      main = first ?? chart.addSeries(LineSeries, {});
    } else {
      const allOpen = bars.every((b) => b.o !== null);
      const anyOpen = bars.some((b) => b.o !== null);
      const colorFor = (i: number) => (bars[i].c >= (i > 0 ? bars[i - 1].c : bars[i].c) ? th.up : th.down);
      if (style === "candles" && allOpen) {
        main = chart.addSeries(CandlestickSeries, {
          upColor: th.up, downColor: th.down, borderUpColor: th.up, borderDownColor: th.down, wickUpColor: th.up, wickDownColor: th.down,
        });
        main.setData(bars.map((b) => ({ time: toChartTime(b.t), open: b.o as number, high: b.h, low: b.l, close: b.c })));
      } else if (style === "candles" || style === "bars") {
        // Bars without a real open are high-low-close bars coloured by the
        // close-to-close change; the open tick is hidden, never invented.
        const ohlcBars = style === "bars" && allOpen;
        const lastHasOpen = bars[bars.length - 1].o !== null;
        main = chart.addSeries(BarSeries, { upColor: th.up, downColor: th.down, openVisible: ohlcBars, thinBars: false });
        // Every bar stays on this series (so its last-value label and the
        // crosshair read the latest close); bars that have a real open are
        // made transparent here and drawn by the candle series below.
        main.setData(
          bars.map((b, i) => ({
            time: toChartTime(b.t),
            open: ohlcBars ? (b.o as number) : b.c,
            high: b.h,
            low: b.l,
            close: b.c,
            color: style === "candles" && b.o !== null ? "rgba(0,0,0,0)" : ohlcBars ? undefined : colorFor(i),
          }))
        );
        if (style === "candles" && anyOpen) {
          // Sessions with a real open (captured live) are drawn as true candles.
          const candles = chart.addSeries(CandlestickSeries, {
            upColor: th.up, downColor: th.down, borderUpColor: th.up, borderDownColor: th.down, wickUpColor: th.up, wickDownColor: th.down,
            lastValueVisible: lastHasOpen, priceLineVisible: lastHasOpen,
          });
          // The transparent bar would otherwise colour the last-value label.
          if (lastHasOpen) main.applyOptions({ lastValueVisible: false, priceLineVisible: false });
          candles.setData(
            bars.map((b) => (b.o !== null ? { time: toChartTime(b.t), open: b.o, high: b.h, low: b.l, close: b.c } : { time: toChartTime(b.t) }))
          );
        }
      } else if (style === "line") {
        const pos = bars[bars.length - 1].c >= bars[0].c;
        main = chart.addSeries(LineSeries, { color: pos ? th.up : th.down, lineWidth: 2 });
        main.setData(bars.map((b) => ({ time: toChartTime(b.t), value: b.c })));
      } else {
        const pos = bars[bars.length - 1].c >= bars[0].c;
        main = chart.addSeries(AreaSeries, {
          lineColor: pos ? th.up : th.down,
          topColor: pos ? th.upFill : th.downFill,
          bottomColor: "rgba(0,0,0,0)",
          lineWidth: 2,
        });
        main.setData(bars.map((b) => ({ time: toChartTime(b.t), value: b.c })));
      }

      if (showVolume && bars.some((b) => b.v > 0)) {
        const vol = chart.addSeries(HistogramSeries, { priceFormat: { type: "volume" }, priceScaleId: "vol", lastValueVisible: false, priceLineVisible: false });
        vol.priceScale().applyOptions({ scaleMargins: { top: 0.82, bottom: 0 } });
        vol.setData(bars.map((b, i) => ({ time: toChartTime(b.t), value: b.v, color: colorFor(i) === th.up ? th.upVol : th.downVol })));
      }

      for (const ind of overlays) addIndicator(chart, ind, colors[ind.key] ?? "#38bdf8", 0, th.level, lookup);
    }

    separate.forEach((ind, i) => addIndicator(chart, ind, colors[ind.key] ?? "#38bdf8", i + 1, th.level, lookup));
    const panes = chart.panes();
    if (panes.length > 1) {
      panes[0].setStretchFactor(height > 0 ? height / SUB_PANE_HEIGHT : 3);
      for (let i = 1; i < panes.length; i++) panes[i].setStretchFactor(1);
    }

    // Corporate-action markers on the price series.
    const evMap = eventsByBar(bars, events);
    if (evMap.size > 0) {
      const markers: SeriesMarker<Time>[] = [];
      for (const [tx, list] of evMap) {
        const kinds = new Map<string, ChartEvent>();
        for (const ev of list) if (!kinds.has(ev.kind)) kinds.set(ev.kind, ev);
        for (const [kind, ev] of kinds) {
          const st = EVENT_STYLE[kind] ?? { color: "#94a3b8", position: "aboveBar" as const };
          markers.push({ time: tx as Time, position: st.position, color: st.color, shape: st.position === "aboveBar" ? "arrowDown" : "circle", text: ev.marker, size: 0.8 });
        }
      }
      markers.sort((a, b) => String(a.time).localeCompare(String(b.time)));
      createSeriesMarkers(main, markers);
    }

    chart.timeScale().fitContent();

    chart.subscribeCrosshairMove((param) => {
      const tx = param.time ? String(param.time) : null;
      const idx = tx ? byTime.get(tx) : undefined;
      if (!tx || param.point === undefined) {
        cb.current.onHover?.(null);
        cb.current.onEvents?.(null, 0, false);
        return;
      }
      const values: Record<string, number> = {};
      const cmp: HoverInfo["compare"] = [];
      for (const { series, key } of lookup) {
        const d = param.seriesData.get(series) as { value?: number } | undefined;
        if (d && typeof d.value === "number") {
          if (key.startsWith("cmp:") && compare) {
            const s = compare.series.find((x) => `cmp:${x.key}` === key);
            if (s) cmp.push({ key: s.key, label: s.label, value: d.value, color: COMPARE_COLORS[compare.series.indexOf(s) % COMPARE_COLORS.length] });
          } else {
            values[key] = d.value;
          }
        }
      }
      cb.current.onHover?.({
        bar: idx !== undefined ? bars[idx] : undefined,
        prevClose: idx !== undefined && idx > 0 ? bars[idx - 1].c : undefined,
        compare: cmp.length ? cmp : undefined,
        values,
      });
      const evs = evMap.get(tx);
      cb.current.onEvents?.(evs ?? null, param.point.x, false);
    });
    chart.subscribeClick((param) => {
      const tx = param.time ? String(param.time) : null;
      const evs = tx ? evMap.get(tx) : undefined;
      if (evs && param.point) cb.current.onEvents?.(evs, param.point.x, true);
    });

    cb.current.onReady?.({ chart, series: main, bars });
    return () => {
      cb.current.onReady?.(null);
      chart.remove();
    };
  }, [bars, overlays, separate, colors, style, showVolume, compare, comparing, events, dark, height]);

  const totalHeight = height > 0 ? height + separate.length * SUB_PANE_HEIGHT : undefined;
  return (
    <div className={height > 0 ? "relative w-full" : "relative h-full w-full"} style={totalHeight ? { height: totalHeight } : undefined}>
      <div ref={containerRef} className="absolute inset-0" />
    </div>
  );
}

function addIndicator(
  chart: IChartApi,
  ind: IndicatorResult,
  color: string,
  pane: number,
  levelColor: string,
  lookup: { series: ISeriesApi<SeriesType>; key: string }[]
) {
  let first: ISeriesApi<SeriesType> | null = null;
  ind.lines.forEach((line, li) => {
    if (line.points.length === 0) return;
    const key = `${ind.key}.${line.key}`;
    const common = { priceLineVisible: false, lastValueVisible: pane > 0 && li === 0, title: "" };
    let ser: ISeriesApi<SeriesType>;
    if (line.style === "histogram") {
      ser = chart.addSeries(HistogramSeries, { ...common, color }, pane);
      ser.setData(line.points.map((p) => ({ time: toChartTime(p.t), value: p.v, color: p.v >= 0 ? "rgba(16,185,129,0.55)" : "rgba(244,63,94,0.55)" })));
    } else {
      // Secondary lines of multi-line indicators are drawn in a lighter shade.
      const shade = li === 0 || line.style === "dashed" ? color : shadeOf(color, li);
      ser = chart.addSeries(
        LineSeries,
        {
          ...common,
          color: shade,
          lineWidth: 1,
          lineStyle: line.style === "dashed" ? LineStyle.Dashed : LineStyle.Solid,
          lineVisible: line.style !== "dots",
          pointMarkersVisible: line.style === "dots",
          pointMarkersRadius: line.style === "dots" ? 1.5 : undefined,
          crosshairMarkerVisible: false,
        },
        pane
      );
      ser.setData(line.points.map((p) => ({ time: toChartTime(p.t), value: p.v })));
    }
    lookup.push({ series: ser, key });
    if (!first) first = ser;
  });
  if (first && pane > 0) {
    for (const lvl of ind.levels ?? []) {
      (first as ISeriesApi<SeriesType>).createPriceLine({ price: lvl, color: levelColor, lineStyle: LineStyle.Dotted, lineWidth: 1, axisLabelVisible: true, title: "" });
    }
  }
}

const SECONDARY = ["#f59e0b", "#f472b6", "#a78bfa", "#84cc16"];
function shadeOf(color: string, i: number): string {
  const alt = SECONDARY.filter((c) => c !== color);
  return alt[(i - 1) % alt.length];
}
