import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ChartArea,
  ChartCandlestick,
  ChartLine,
  ChartNoAxesColumn,
  Flag,
  GitCompare,
  Layers,
  Maximize2,
  Minimize2,
  Minus,
  Square,
  Trash2,
  TrendingUp,
  Type,
  X,
} from "lucide-react";
import {
  chartsApi,
  type ChartBar,
  type ChartDrawing,
  type ChartEvent,
  type ChartInterval,
  type ChartStyle,
  type DrawingKind,
  type IndicatorResult,
} from "@/lib/api/charts";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";
import { PriceChart, SUB_PANE_HEIGHT, type ChartHandle, type HoverInfo } from "./PriceChart";
import { DrawingLayer, type NewDrawing } from "./DrawingLayer";
import { IndicatorPicker } from "./IndicatorPicker";
import { ComparePicker } from "./ComparePicker";
import { ChartEventList, EventCard } from "./ChartEvents";
import { Dropdown, ToolButton } from "./Dropdown";
import { useChartSettings } from "./useChartSettings";
import { COMPARE_COLORS, EVENT_STYLE, PALETTE, formatNum, useIsDark } from "./chartUtils";
import { AIChartRead } from "@/components/charts/AIChartRead";
import { currentLang, t, tDynamic } from "@/lib/i18n";
import { fmtNum } from "@/lib/format";

const RANGES = ["1D", "1M", "3M", "6M", "YTD", "1Y", "2Y", "3Y", "5Y", "MAX"];
const INTERVALS: { id: ChartInterval; label: string }[] = [
  { id: "D", label: "D" },
  { id: "W", label: "W" },
  { id: "M", label: "M" },
];
const STYLES: { id: ChartStyle; label: string; icon: typeof ChartLine }[] = [
  { id: "candles", get label() { return t("chart.style.candles"); }, icon: ChartCandlestick },
  { id: "bars", get label() { return t("chart.style.bars"); }, icon: ChartNoAxesColumn },
  { id: "line", get label() { return t("chart.style.line"); }, icon: ChartLine },
  { id: "area", get label() { return t("chart.style.area"); }, icon: ChartArea },
];
const TOOLS: { id: DrawingKind; label: string; icon: typeof Minus }[] = [
  { id: "hline", get label() { return t("chart.tool.hline"); }, icon: Minus },
  { id: "trend", get label() { return t("chart.tool.trend"); }, icon: TrendingUp },
  { id: "rect", get label() { return t("chart.tool.rect"); }, icon: Square },
  { id: "text", get label() { return t("chart.tool.text"); }, icon: Type },
];
const DRAW_COLORS = ["#f59e0b", "#38bdf8", "#10b981", "#f43f5e", "#a78bfa"];
const MAX_COMPARE = 5;
const NO_INDICATORS: IndicatorResult[] = [];
const NO_EVENTS: ChartEvent[] = [];

interface ChartWorkspaceProps {
  symbol: string;
  /** Height of the price pane in px; oscillator panes add to it. */
  height?: number;
  /** Fewer controls and no event list, for small panes. */
  compact?: boolean;
  className?: string;
}

/**
 * Full charting workspace for one security: server-built daily/weekly/monthly
 * bars, indicators, comparison, corporate-action markers and saved drawings.
 */
export function ChartWorkspace({ symbol, height = 380, compact = false, className }: ChartWorkspaceProps) {
  const dark = useIsDark();
  const qc = useQueryClient();
  const { settings, update } = useChartSettings();
  const [compareOn, setCompareOn] = useState(false);
  const [fullscreen, setFullscreen] = useState(false);
  const [tool, setTool] = useState<DrawingKind | null>(null);
  const [drawColor, setDrawColor] = useState(DRAW_COLORS[0]);
  const [handle, setHandle] = useState<ChartHandle | null>(null);
  const [hover, setHover] = useState<HoverInfo | null>(null);
  const [evHover, setEvHover] = useState<{ events: ChartEvent[]; x: number; pinned: boolean } | null>(null);
  const bodyRef = useRef<HTMLDivElement | null>(null);

  const catalogQ = useQuery({ queryKey: ["chart-catalog"], queryFn: chartsApi.catalog, staleTime: Infinity });
  const chartQ = useQuery({
    queryKey: ["chart", symbol, settings.range, settings.interval, settings.indicators.join("|")],
    queryFn: () => chartsApi.chart(symbol, settings.range, settings.interval, settings.indicators),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
    enabled: !!symbol,
  });
  const compareKeys = useMemo(() => settings.compare.filter((s) => s !== symbol).slice(0, MAX_COMPARE), [settings.compare, symbol]);
  // 1D is one session of 5-minute bars from stored intraday samples: no intervals, comparison,
  // corporate-action markers or drawings (those are anchored to daily bars).
  const intraday = settings.range === "1D";
  const comparing = compareOn && compareKeys.length > 0 && !intraday;
  const compareQ = useQuery({
    queryKey: ["chart-compare", symbol, compareKeys.join(","), settings.range, settings.interval],
    queryFn: () => chartsApi.compare([symbol, ...compareKeys], settings.range, settings.interval),
    enabled: comparing,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
  const eventsQ = useQuery({
    queryKey: ["chart-events", symbol],
    queryFn: () => chartsApi.events(symbol),
    enabled: !!symbol && settings.showEvents,
    staleTime: 10 * 60_000,
  });
  const drawingsQ = useQuery({
    queryKey: ["chart-drawings", symbol],
    queryFn: () => chartsApi.drawings(symbol),
    enabled: !!symbol,
    staleTime: Infinity,
  });

  const invalidateDrawings = () => qc.invalidateQueries({ queryKey: ["chart-drawings", symbol] });
  const saveDrawing = useMutation({
    mutationFn: (d: NewDrawing) => chartsApi.saveDrawing(symbol, d),
    onSuccess: invalidateDrawings,
  });
  const deleteDrawing = useMutation({
    mutationFn: (id: number) => chartsApi.deleteDrawing(symbol, id),
    onSuccess: invalidateDrawings,
  });
  const clearDrawings = useMutation({
    mutationFn: () => chartsApi.clearDrawings(symbol),
    onSuccess: invalidateDrawings,
  });
  const onDeleteDrawing = useCallback((id: number) => deleteDrawing.mutate(id), [deleteDrawing]);

  // Reset per-symbol interaction state.
  useEffect(() => {
    setEvHover(null);
    setHover(null);
    setTool(null);
  }, [symbol]);

  useEffect(() => {
    if (!tool) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setTool(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [tool]);

  useEffect(() => {
    if (!fullscreen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !tool) setFullscreen(false);
    };
    window.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
    };
  }, [fullscreen, tool]);

  const data = chartQ.data;
  const bars: ChartBar[] = useMemo(() => data?.bars ?? [], [data]);
  const indicators: IndicatorResult[] = useMemo(() => data?.indicators ?? [], [data]);
  const colors = useMemo(() => {
    const out: Record<string, string> = {};
    indicators.forEach((ind, i) => {
      const at = settings.indicators.indexOf(ind.key);
      out[ind.key] = PALETTE[(at >= 0 ? at : i) % PALETTE.length];
    });
    return out;
  }, [indicators, settings.indicators]);
  const kinds = useMemo(() => new Set(settings.eventKinds), [settings.eventKinds]);
  const allEvents = eventsQ.data?.events;
  const events = useMemo(() => {
    if (intraday || !settings.showEvents || !allEvents || bars.length === 0) return NO_EVENTS;
    const from = bars[0].t;
    return allEvents.filter((e) => kinds.has(e.kind) && e.date >= from);
  }, [allEvents, kinds, bars, settings.showEvents, intraday]);
  const drawings: ChartDrawing[] = drawingsQ.data?.drawings ?? [];
  const compare = comparing ? compareQ.data ?? null : null;
  const lastValues = useMemo(() => {
    const out: Record<string, number> = {};
    for (const ind of indicators)
      for (const l of ind.lines) if (l.points.length) out[`${ind.key}.${l.key}`] = l.points[l.points.length - 1].v;
    return out;
  }, [indicators]);

  const separateCount = indicators.filter((i) => i.pane === "separate").length;
  const paneHeight = fullscreen ? 0 : height;
  const meta = data?.meta;
  const rangeCovered = new Map((meta?.ranges ?? []).map((r) => [r.id, r.covered]));
  const ranges = catalogQ.data?.ranges ?? RANGES;
  const catalog = catalogQ.data?.indicators ?? [];

  const shown = hover?.bar ?? bars[bars.length - 1];
  const shownIdx = shown ? bars.indexOf(shown) : -1;
  const prevClose = hover?.bar ? hover.prevClose : shownIdx > 0 ? bars[shownIdx - 1].c : undefined;
  const chg = shown && prevClose ? ((shown.c - prevClose) / prevClose) * 100 : null;
  const values = hover?.values && Object.keys(hover.values).length ? hover.values : lastValues;

  const onEvents = useCallback((evs: ChartEvent[] | null, x: number, pinned: boolean) => {
    setEvHover((cur) => {
      if (pinned) return evs ? { events: evs, x, pinned: true } : cur;
      if (cur?.pinned) return cur;
      return evs ? { events: evs, x, pinned: false } : null;
    });
  }, []);

  const body = (
    <div
      ref={bodyRef}
      className={cn(
        "flex flex-col border border-border bg-card",
        fullscreen ? "fixed inset-0 z-50 h-screen w-screen" : "",
        className
      )}
    >
      {/* Toolbar */}
      <div className="flex flex-wrap items-center gap-1 border-b border-border bg-muted/20 px-2 py-1">
        <span className="mr-1 font-mono text-[11px] font-bold text-foreground">{symbol}</span>
        <div className="flex items-center">
          {ranges.map((r) => {
            const covered = rangeCovered.get(r);
            return (
              <ToolButton
                key={r}
                active={settings.range === r}
                className={cn("-ml-px", covered === false && settings.range !== r ? "opacity-50" : "")}
                title={
                  covered === false
                    ? t("chart.rangeNotCovered", { range: r, from: meta?.historyFrom ? t("chart.starts", { date: meta.historyFrom }) : "" })
                    : undefined
                }
                onClick={() => update({ range: r })}
              >
                {r}
              </ToolButton>
            );
          })}
        </div>
        <div className="ml-1 flex items-center">
          {INTERVALS.map((iv) => (
            <ToolButton
              key={iv.id}
              className="-ml-px"
              active={!intraday && settings.interval === iv.id}
              disabled={intraday}
              title={
                intraday
                  ? t("chart.intraday")
                  : iv.id === "D" ? t("chart.dailyBars") : iv.id === "W" ? t("chart.weeklyBars") : t("chart.monthlyBars")
              }
              onClick={() => update({ interval: iv.id })}
            >
              {iv.label}
            </ToolButton>
          ))}
        </div>
        <div className="ml-1 flex items-center">
          {STYLES.map((st) => (
            <ToolButton
              key={st.id}
              className="-ml-px"
              active={settings.style === st.id}
              title={tDynamic(`chart.style.${st.id}`, st.label)}
              disabled={comparing}
              onClick={() => update({ style: st.id })}
            >
              <st.icon className="h-3.5 w-3.5" />
            </ToolButton>
          ))}
        </div>
        <Dropdown
          title={t("chart.indicators")}
          active={settings.indicators.length > 0}
          width={360}
          label={
            <>
              <Layers className="h-3.5 w-3.5" />
              {t("chart.indicators")}{settings.indicators.length ? ` ${settings.indicators.length}` : ""}
            </>
          }
        >
          {() =>
            catalogQ.isLoading ? (
              <div className="p-3 font-mono text-xs text-muted-foreground">{t("chart.loadingCatalog")}</div>
            ) : catalogQ.isError ? (
              <div className="p-3 font-mono text-xs text-rose-500">{t("chart.catalogError")}</div>
            ) : (
              <IndicatorPicker
                catalog={catalog}
                active={settings.indicators}
                colors={PALETTE}
                onChange={(next) => update({ indicators: next })}
              />
            )
          }
        </Dropdown>
        <div className="flex items-center">
          <ToolButton
            active={comparing}
            title={intraday ? t("chart.cw.compareDaily") : compareKeys.length ? t("chart.cw.toggleCompare") : t("chart.cw.pickFirst")}
            disabled={compareKeys.length === 0 || intraday}
            onClick={() => setCompareOn((c) => !c)}
          >
            <GitCompare className="h-3.5 w-3.5" />
            {t("chart.cw.compare")}{compareKeys.length ? ` ${compareKeys.length}` : ""}
          </ToolButton>
          <Dropdown title={t("chart.pickCompare")} label="+" width={340}>
            {() => (
              <ComparePicker
                symbol={symbol}
                selected={compareKeys}
                max={catalogQ.data?.maxCompare ?? MAX_COMPARE}
                onChange={(next) => {
                  update({ compare: next });
                  setCompareOn(next.length > 0);
                }}
              />
            )}
          </Dropdown>
        </div>
        {!compact && (
          <Dropdown
            title={t("chart.eventMarkers")}
            active={settings.showEvents}
            width={220}
            label={
              <>
                <Flag className="h-3.5 w-3.5" />
                {t("chart.events")}
              </>
            }
          >
            {() => (
              <div className="py-1 font-mono text-[11px]">
                <label className="flex items-center gap-2 px-2.5 py-1 hover:bg-muted/50">
                  <input type="checkbox" checked={settings.showEvents} onChange={(e) => update({ showEvents: e.currentTarget.checked })} />
                  {t("chart.showMarkers")}
                </label>
                <div className="border-t border-border" />
                {Object.entries(EVENT_STYLE).map(([k, st]) => (
                  <label key={k} className="flex items-center gap-2 px-2.5 py-1 hover:bg-muted/50">
                    <input
                      type="checkbox"
                      checked={kinds.has(k)}
                      onChange={(e) => {
                        const on = e.currentTarget.checked;
                        update({ eventKinds: on ? [...settings.eventKinds, k] : settings.eventKinds.filter((x) => x !== k) });
                      }}
                    />
                    <span className="h-2 w-2" style={{ background: st.color }} />
                    {st.label}
                  </label>
                ))}
              </div>
            )}
          </Dropdown>
        )}
        <ToolButton active={settings.showVolume} title={t("chart.volume")} disabled={comparing} onClick={() => update({ showVolume: !settings.showVolume })}>
          {t("chart.vol")}
        </ToolButton>
        {!compact && (
          <div className="ml-1 flex items-center gap-0.5 border-l border-border pl-1.5">
            {TOOLS.map((tl) => (
              <ToolButton
                key={tl.id}
                active={tool === tl.id}
                disabled={comparing || intraday || bars.length === 0}
                title={comparing ? t("chart.drawHiddenCompare") : intraday ? t("chart.drawDailyOnly") : tDynamic(`chart.tool.${tl.id}`, tl.label)}
                onClick={() => setTool((cur) => (cur === tl.id ? null : tl.id))}
              >
                <tl.icon className="h-3.5 w-3.5" />
              </ToolButton>
            ))}
            {DRAW_COLORS.map((c) => (
              <button
                key={c}
                type="button"
                title={t("chart.drawColour")}
                onClick={() => setDrawColor(c)}
                className={cn("h-3.5 w-3.5 border", drawColor === c ? "border-foreground" : "border-transparent")}
                style={{ background: c }}
              />
            ))}
            <ToolButton
              title={t("chart.deleteAll")}
              disabled={drawings.length === 0}
              onClick={() => {
                if (window.confirm(t("chart.confirmDelete", { count: drawings.length, symbol }))) clearDrawings.mutate();
              }}
            >
              <Trash2 className="h-3.5 w-3.5" />
            </ToolButton>
          </div>
        )}
        <div className="ml-auto flex items-center gap-1">
          {chartQ.isFetching && <span className="font-mono text-[10px] text-muted-foreground">{t("chart.updating")}</span>}
          <AIChartRead symbol={symbol} indicators={settings.indicators} />
          <ToolButton title={fullscreen ? t("chart.exitFullscreen") : t("chart.fullscreen")} onClick={() => setFullscreen((f) => !f)}>
            {fullscreen ? <Minimize2 className="h-3.5 w-3.5" /> : <Maximize2 className="h-3.5 w-3.5" />}
          </ToolButton>
        </div>
      </div>

      {/* Legend */}
      <div className="flex min-h-[22px] flex-wrap items-center gap-x-3 gap-y-0.5 border-b border-border/60 px-2 py-0.5 font-mono text-[10.5px] tabular-nums">
        {comparing ? (
          compareQ.isLoading ? (
            <span className="text-muted-foreground">{t("chart.loadingCompare")}</span>
          ) : compareQ.isError ? (
            <span className="text-rose-500">{t("chart.compareFailed", { error: (compareQ.error as Error).message })}</span>
          ) : (
            (compare?.series ?? []).map((s, i) => {
              const hv = hover?.compare?.find((c) => c.key === s.key);
              const v = hv ? hv.value : s.points.length ? s.points[s.points.length - 1].v : null;
              return (
                <span key={s.key} className="flex items-center gap-1" title={s.note || t("chart.compareBase", { label: s.label, date: s.baseDate ?? "n/a" })}>
                  <span className="h-2 w-2" style={{ background: COMPARE_COLORS[i % COMPARE_COLORS.length] }} />
                  <span className="text-foreground">{s.label}</span>
                  <span className={v === null ? "text-muted-foreground" : v >= 100 ? "text-emerald-500" : "text-rose-500"}>
                    {v === null ? "n/a" : `${v.toFixed(1)} (${v >= 100 ? "+" : ""}${(v - 100).toFixed(1)}%)`}
                  </span>
                  {i > 0 && (
                    <button
                      type="button"
                      className="text-muted-foreground hover:text-rose-500"
                      title={t("chart.removeCompare")}
                      onClick={() => {
                        const next = compareKeys.filter((k) => k !== s.key);
                        update({ compare: next });
                        if (next.length === 0) setCompareOn(false);
                      }}
                    >
                      <X className="h-2.5 w-2.5" />
                    </button>
                  )}
                </span>
              );
            })
          )
        ) : shown ? (
          <>
            <span className="text-muted-foreground">{shown.t.replace("T", " ")}{shown.provisional ? t("chart.cw.provisional") : ""}</span>
            <span>
              <span className="text-muted-foreground">O </span>
              <span title={shown.o === null ? t("chart.cw.noOpen") : undefined}>{formatNum(shown.o)}</span>
            </span>
            <span><span className="text-muted-foreground">H </span>{formatNum(shown.h)}</span>
            <span><span className="text-muted-foreground">L </span>{formatNum(shown.l)}</span>
            <span><span className="text-muted-foreground">C </span>{formatNum(shown.c)}</span>
            <span className={chg === null ? "text-muted-foreground" : chg >= 0 ? "text-emerald-500" : "text-rose-500"}>
              {chg === null ? "n/a" : `${chg >= 0 ? "+" : ""}${chg.toFixed(2)}%`}
            </span>
            <span><span className="text-muted-foreground">{t("chart.vol")} </span>{fmtNum(shown.v, 0)}</span>
          </>
        ) : null}
        {!comparing &&
          indicators.map((ind) => (
            <span key={ind.key} className="group flex items-center gap-1" title={ind.note}>
              <span className="h-2 w-2" style={{ background: colors[ind.key] }} />
              <span className="text-muted-foreground">{ind.label}</span>
              {ind.lines.slice(0, 3).map((l) => {
                const v = values[`${ind.key}.${l.key}`];
                return (
                  <span key={l.key} className="text-foreground" title={l.label}>
                    {v === undefined ? "n/a" : formatNum(v, Math.abs(v) >= 1000 ? 0 : 2)}
                  </span>
                );
              })}
              <button
                type="button"
                className="text-muted-foreground opacity-0 hover:text-rose-500 group-hover:opacity-100"
                title={t("chart.removeIndicator")}
                onClick={() => update({ indicators: settings.indicators.filter((k) => k !== ind.key) })}
              >
                <X className="h-2.5 w-2.5" />
              </button>
            </span>
          ))}
      </div>

      {/* Chart */}
      <div className={cn("relative", fullscreen ? "min-h-0 flex-1" : "")}>
        {chartQ.isLoading ? (
          <div style={{ height: (paneHeight || 480) + separateCount * SUB_PANE_HEIGHT }}>
            <Skeleton className="h-full w-full" />
          </div>
        ) : chartQ.isError ? (
          <div className="flex items-center justify-center p-6 font-mono text-xs text-rose-500" style={{ height: paneHeight || 480 }}>{t("chart.cw.loadError", { message: (chartQ.error as Error).message })}</div>
        ) : bars.length === 0 ? (
          <div className="flex items-center justify-center p-6 text-center font-mono text-xs text-muted-foreground" style={{ height: paneHeight || 480 }}>{t("chart.cw.noBars", { symbol: symbol })}</div>
        ) : (
          <div className={fullscreen ? "absolute inset-0" : "relative"}>
            <PriceChart
              bars={bars}
              indicators={comparing ? NO_INDICATORS : indicators}
              colors={colors}
              style={settings.style}
              showVolume={settings.showVolume}
              compare={compare}
              events={comparing ? NO_EVENTS : events}
              dark={dark}
              height={paneHeight}
              onHover={setHover}
              onEvents={onEvents}
              onReady={setHandle}
            />
            {!comparing && !intraday && (
              <DrawingLayer
                handle={handle}
                drawings={drawings}
                tool={tool}
                color={drawColor}
                onCreate={(d) => saveDrawing.mutate(d)}
                onDelete={onDeleteDrawing}
                onToolDone={() => setTool(null)}
              />
            )}
            {evHover && (
              <div
                className="absolute top-2 z-30"
                style={{ left: Math.max(4, Math.min(evHover.x + 12, (handle?.chart.paneSize(0).width ?? 600) - 310)) }}
              >
                <EventCard events={evHover.events} pinned={evHover.pinned} onClose={() => setEvHover(null)} />
              </div>
            )}
            {tool && (
              <div className="pointer-events-none absolute bottom-2 left-2 z-20 border border-amber-500/40 bg-card/90 px-2 py-0.5 font-mono text-[10px] text-amber-600 dark:text-amber-400">
                {t("chart.toolHint", { tool: tDynamic(`chart.tool.${tool}`, TOOLS.find((tl) => tl.id === tool)?.label ?? "") })}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Footer: provenance */}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 border-t border-border/60 px-2 py-1 font-mono text-[10px] text-muted-foreground">
        {comparing ? (
          <span>{currentLang() === "en" && compare?.note ? compare.note : t("chart.compareNote")}</span>
        ) : meta ? (
          <>
            <span>
              {t("chart.barsStored", { count: meta.dailyBars })}{meta.historyFrom ? ` · ${meta.historyFrom} → ${meta.historyTo}` : ""}
            </span>
            <span>
              {t("chart.opens", { detail: meta.openCoverage === "all" ? t("chart.opensAll") : meta.openCoverage === "partial" ? t("chart.opensPartial", { count: meta.barsWithOpen }) : t("chart.opensNone") })}
            </span>
            <span>{t("chart.source", { source: meta.source })}</span>
            {compact
              ? (meta.notes ?? []).length > 0 && (
                  <span className="cursor-help underline decoration-dotted" title={(meta.notes ?? []).join("\n\n")}>
                    {t("chart.dataNotes")}
                  </span>
                )
              : (meta.notes ?? []).map((n) => (
                  <span key={n} className="basis-full">
                    {n}
                  </span>
                ))}
          </>
        ) : null}
        {drawingsQ.data && !drawingsQ.data.personal && drawings.length === 0 && !compact && (
          <span className="ml-auto">{t("chart.drawSession")}</span>
        )}
        {(saveDrawing.isError || deleteDrawing.isError) && (
          <span className="ml-auto text-rose-500">
            {t("chart.drawNotSaved")}{((saveDrawing.error || deleteDrawing.error) as Error).message}
          </span>
        )}
      </div>
    </div>
  );

  if (compact || fullscreen) return body;
  return (
    <div className="space-y-3">
      {body}
      {settings.showEvents && (
        <ChartEventList
          events={events}
          loading={eventsQ.isLoading}
          error={eventsQ.isError}
          notes={eventsQ.data?.notes}
          onSelect={(ev) => {
            setEvHover({ events: [ev], x: 8, pinned: true });
            bodyRef.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
          }}
        />
      )}
    </div>
  );
}
