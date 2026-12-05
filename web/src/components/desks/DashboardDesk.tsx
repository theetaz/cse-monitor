import { useEffect, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { ArrowLeft, ArrowRight, GripVertical, LayoutDashboard, Minus, Pencil, Plus, RotateCcw, X } from "lucide-react";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { Button } from "@/components/ui/button";
import { renderWidget, SELF_FRAMED, type WidgetContext } from "@/components/dashboard/widgets";
import { useWorkspace } from "@/hooks/useWorkspace";
import type { MarketOverview, StockQuote } from "@/lib/api";
import { packGrid } from "@/lib/workspace/gridPack";
import { prettyCombo } from "@/lib/workspace/shortcuts";
import {
  GRID_COLUMNS,
  MAX_WIDGET_HEIGHT,
  MAX_WIDGETS,
  WIDGET_CATALOGUE,
  type WidgetSpec,
  type WidgetType,
} from "@/lib/workspace/state";
import { cn } from "@/lib/utils";
import { t, tDynamic } from "@/lib/i18n";

const ROW_PX = 76;
const GAP_PX = 6;
const WIDTH_STEPS = [2, 3, 4, 6, 8, 9, 12];

interface DashboardDeskProps {
  stocks: StockQuote[];
  stocksLoading: boolean;
  overview?: MarketOverview;
  selectedSymbol: string;
  onSelectStock: (symbol: string) => void;
}

function labelOf(t: WidgetType) {
  return tDynamic(`dashboard.widget.${t}`, WIDGET_CATALOGUE.find((c) => c.type === t)?.label ?? t);
}

function newId(widgets: WidgetSpec[]) {
  for (let i = 1; ; i++) {
    const id = `w${i}`;
    if (!widgets.some((w) => w.id === id)) return id;
  }
}

function stepWidth(w: number, dir: 1 | -1) {
  if (dir > 0) return WIDTH_STEPS.find((s) => s > w) ?? GRID_COLUMNS;
  return [...WIDTH_STEPS].reverse().find((s) => s < w) ?? WIDTH_STEPS[0];
}

/** Customisable widget grid (row U9), saved with the active layout. */
export function DashboardDesk({ stocks, stocksLoading, overview, selectedSymbol, onSelectStock }: DashboardDeskProps) {
  const ws = useWorkspace();
  const widgets = ws.state.dashboard.widgets;
  const editing = ws.ui.dashboardEditing;
  const setEditing = (v: boolean) => ws.setUi({ dashboardEditing: v });
  const gridRef = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(1200);
  const [adding, setAdding] = useState<WidgetType>("movers");
  const [dragId, setDragId] = useState<string | null>(null);
  const [announce, setAnnounce] = useState("");

  useEffect(() => {
    const el = gridRef.current;
    if (!el) return;
    const ro = new ResizeObserver((entries) => setWidth(entries[0].contentRect.width));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const cols = width >= 1024 ? GRID_COLUMNS : width >= 640 ? 6 : 1;
  const pack = useMemo(() => packGrid(widgets.map((w) => ({ id: w.id, w: w.w, h: w.h })), cols), [widgets, cols]);
  const pos = useMemo(() => new Map(pack.placements.map((p) => [p.id, p])), [pack]);
  const colPx = (width - GAP_PX * (cols - 1)) / cols;

  const setWidgets = (fn: (ws: WidgetSpec[]) => WidgetSpec[]) =>
    ws.update((s) => ({ ...s, dashboard: { widgets: fn(s.dashboard.widgets) } }));
  const patch = (id: string, p: Partial<WidgetSpec>) => setWidgets((list) => list.map((w) => (w.id === id ? { ...w, ...p } : w)));
  const moveBy = (id: string, dir: -1 | 1) =>
    setWidgets((list) => {
      const i = list.findIndex((w) => w.id === id);
      const j = i + dir;
      if (i < 0 || j < 0 || j >= list.length) return list;
      const next = [...list];
      [next[i], next[j]] = [next[j], next[i]];
      return next;
    });
  const remove = (id: string) => {
    setWidgets((list) => list.filter((w) => w.id !== id));
    setAnnounce(t("dashboard.d.removed", { label: labelOf(widgets.find((w) => w.id === id)?.type ?? "indices") }));
  };
  const add = () => {
    const c = WIDGET_CATALOGUE.find((x) => x.type === adding)!;
    setWidgets((list) => [...list, { id: newId(list), type: c.type, w: c.w, h: c.h, config: c.modes ? { mode: c.modes[0].id } : {} }]);
    setAnnounce(t("dashboard.d.added", { label: labelOf(c.type) }));
  };
  const resetToTemplate = () => {
    const role = ws.active?.role;
    const t = ws.templates.find((x) => x.role === role) ?? ws.templates[0];
    if (t) setWidgets(() => t.state.dashboard.widgets);
  };

  const onKeyDown = (w: WidgetSpec) => (e: ReactKeyboardEvent<HTMLDivElement>) => {
    if (!editing || e.target !== e.currentTarget) return;
    let handled = true;
    if (e.shiftKey && e.key === "ArrowRight") patch(w.id, { w: stepWidth(w.w, 1) });
    else if (e.shiftKey && e.key === "ArrowLeft") patch(w.id, { w: stepWidth(w.w, -1) });
    else if (e.shiftKey && e.key === "ArrowDown") patch(w.id, { h: Math.min(MAX_WIDGET_HEIGHT, w.h + 1) });
    else if (e.shiftKey && e.key === "ArrowUp") patch(w.id, { h: Math.max(1, w.h - 1) });
    else if (e.key === "ArrowLeft" || e.key === "ArrowUp") moveBy(w.id, -1);
    else if (e.key === "ArrowRight" || e.key === "ArrowDown") moveBy(w.id, 1);
    else if (e.key === "Delete" || e.key === "Backspace") remove(w.id);
    else handled = false;
    if (handled) {
      e.preventDefault();
      e.stopPropagation();
    }
  };

  // Pointer resize from the bottom-right corner, in grid steps.
  const startResize = (w: WidgetSpec) => (e: ReactPointerEvent<HTMLButtonElement>) => {
    e.preventDefault();
    const sx = e.clientX;
    const sy = e.clientY;
    const p = pos.get(w.id);
    if (!p) return;
    const startW = p.w;
    const startH = w.h;
    const onMove = (ev: PointerEvent) => {
      const dc = Math.round((ev.clientX - sx) / (colPx + GAP_PX));
      const dr = Math.round((ev.clientY - sy) / (ROW_PX + GAP_PX));
      const cw = Math.min(cols, Math.max(1, startW + dc));
      const nw = cols === GRID_COLUMNS ? cw : Math.min(GRID_COLUMNS, Math.max(1, Math.round((cw * GRID_COLUMNS) / cols)));
      patch(w.id, { w: cols === 1 ? w.w : nw, h: Math.min(MAX_WIDGET_HEIGHT, Math.max(1, startH + dr)) });
    };
    const onUp = () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onUp);
    };
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
  };

  const ctxBase: Omit<WidgetContext, "bodyHeight"> = { stocks, stocksLoading, overview, selectedSymbol, onSelectStock };

  return (
    <div className="flex min-h-full flex-col gap-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2 border border-border bg-card px-2.5 py-1.5">
        <span className="inline-flex items-center gap-1.5 font-mono text-[10.5px] font-bold uppercase tracking-wider text-primary">
          <LayoutDashboard className="h-3.5 w-3.5" /> {t("dashboard.title")}
          <span className="font-normal normal-case tracking-normal text-muted-foreground">
            {t("dashboard.summary", { name: ws.active?.name ?? t("dashboard.thisBrowser"), count: widgets.length })}
          </span>
        </span>
        <div className="flex flex-wrap items-center gap-1.5">
          {editing && (
            <>
              <select
                value={adding}
                onChange={(e) => setAdding(e.target.value as WidgetType)}
                aria-label={t("dashboard.widgetToAdd")}
                className="h-6 border border-input bg-background px-1.5 text-[11px]"
              >
                {WIDGET_CATALOGUE.map((c) => (
                  <option key={c.type} value={c.type}>
                    {labelOf(c.type)}
                  </option>
                ))}
              </select>
              <Button size="xs" disabled={widgets.length >= MAX_WIDGETS} onClick={add} className="h-6 rounded-[2px] text-[11px]">
                <Plus className="h-3 w-3" /> {t("dashboard.add")}
              </Button>
              <Button variant="outline" size="xs" onClick={resetToTemplate} disabled={ws.templates.length === 0} className="h-6 rounded-[2px] text-[11px]" title={t("dashboard.templateTitle")}>
                <RotateCcw className="h-3 w-3" /> {t("dashboard.template")}
              </Button>
            </>
          )}
          <Button variant={editing ? "default" : "outline"} size="xs" onClick={() => setEditing(!editing)} className="h-6 rounded-[2px] text-[11px]" aria-pressed={editing}>
            <Pencil className="h-3 w-3" /> {editing ? t("dashboard.done") : t("dashboard.edit")}
            <span className="hidden font-mono text-[9.5px] opacity-70 sm:inline">{prettyCombo(ws.bindings["dashboard.edit"] ?? "")}</span>
          </Button>
        </div>
      </div>
      {editing && (
        <p className="border border-dashed border-border px-2.5 py-1 text-[10.5px] text-muted-foreground">
          {t("dashboard.editHint")}
        </p>
      )}
      <span className="sr-only" role="status" aria-live="polite">
        {announce}
      </span>

      <div ref={gridRef} className="min-w-0">
        {widgets.length === 0 ? (
          <div className="flex flex-col items-center gap-2 border border-dashed border-border py-12 text-center text-[12px] text-muted-foreground">
            <span>{t("dashboard.empty")}</span>
            <Button size="xs" onClick={() => setEditing(true)} className="h-6 rounded-[2px] text-[11px]">
              <Plus className="h-3 w-3" /> {t("dashboard.addWidgets")}
            </Button>
          </div>
        ) : (
          <div
            role="list"
            aria-label={t("dashboard.widgets")}
            className="grid"
            style={{
              gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`,
              gridAutoRows: `${ROW_PX}px`,
              gap: `${GAP_PX}px`,
            }}
          >
            {widgets.map((w, idx) => {
              const p = pos.get(w.id);
              if (!p) return null;
              const bodyHeight = p.h * ROW_PX + (p.h - 1) * GAP_PX - (editing || !SELF_FRAMED.has(w.type) ? 24 : 0);
              const showHeader = editing || !SELF_FRAMED.has(w.type);
              const cat = WIDGET_CATALOGUE.find((c) => c.type === w.type);
              return (
                <div
                  key={w.id}
                  role="listitem"
                  tabIndex={editing ? 0 : -1}
                  aria-label={t("dashboard.d.aria", { label: labelOf(w.type), w: p.w, cols: cols, h: p.h })}
                  onKeyDown={onKeyDown(w)}
                  onDragOver={(e) => editing && dragId && e.preventDefault()}
                  onDrop={(e) => {
                    e.preventDefault();
                    if (!dragId || dragId === w.id) return;
                    setWidgets((list) => {
                      const from = list.findIndex((x) => x.id === dragId);
                      const to = list.findIndex((x) => x.id === w.id);
                      const next = [...list];
                      const [m] = next.splice(from, 1);
                      next.splice(to, 0, m);
                      return next;
                    });
                    setDragId(null);
                  }}
                  style={{ gridColumn: `${p.x + 1} / span ${p.w}`, gridRow: `${p.y + 1} / span ${p.h}` }}
                  className={cn(
                    "relative flex min-h-0 min-w-0 flex-col overflow-hidden border border-border bg-card outline-none",
                    editing && "ring-offset-background focus-visible:ring-2 focus-visible:ring-primary",
                    dragId === w.id && "opacity-50"
                  )}
                >
                  {showHeader && (
                    <div
                      draggable={editing}
                      onDragStart={(e) => {
                        setDragId(w.id);
                        e.dataTransfer.effectAllowed = "move";
                        e.dataTransfer.setData("text/plain", w.id);
                      }}
                      onDragEnd={() => setDragId(null)}
                      className={cn(
                        "flex h-6 shrink-0 items-center justify-between gap-1 border-b border-border bg-muted/40 px-1.5 font-mono text-[10px]",
                        editing && "cursor-grab"
                      )}
                    >
                      <span className="flex min-w-0 items-center gap-1 font-semibold uppercase tracking-wider text-muted-foreground">
                        {editing && <GripVertical className="h-3 w-3 shrink-0" />}
                        <span className="truncate">
                          {labelOf(w.type)}
                          {w.type === "movers" && cat?.modes && ` · ${tDynamic(`dashboard.mode.${w.config.mode}`, cat.modes.find((m) => m.id === w.config.mode)?.label ?? "")}`}
                          {w.type === "minichart" && ` · ${w.config.symbol || selectedSymbol}`}
                        </span>
                      </span>
                      {editing && (
                        <span className="flex shrink-0 items-center gap-0.5">
                          {cat?.modes && (
                            <select
                              value={w.config.mode}
                              onChange={(e) => patch(w.id, { config: { ...w.config, mode: e.target.value } })}
                              aria-label={t("dashboard.widgetMode")}
                              className="h-5 border border-input bg-background px-1 text-[10px]"
                            >
                              {cat.modes.map((m) => (
                                <option key={m.id} value={m.id}>
                                  {tDynamic(`dashboard.mode.${m.id}`, m.label)}
                                </option>
                              ))}
                            </select>
                          )}
                          {w.type === "minichart" && (
                            <input
                              defaultValue={w.config.symbol ?? ""}
                              placeholder="linked"
                              aria-label={t("dashboard.d.chartSymbol")}
                              onBlur={(e) => patch(w.id, { config: { ...w.config, symbol: e.target.value.trim().toUpperCase() || undefined } })}
                              className="h-5 w-20 border border-input bg-background px-1 text-[10px] uppercase"
                            />
                          )}
                          <button type="button" disabled={idx === 0} onClick={() => moveBy(w.id, -1)} className="p-0.5 enabled:hover:text-foreground disabled:opacity-30" aria-label={t("dashboard.moveEarlier")}>
                            <ArrowLeft className="h-3 w-3" />
                          </button>
                          <button type="button" disabled={idx === widgets.length - 1} onClick={() => moveBy(w.id, 1)} className="p-0.5 enabled:hover:text-foreground disabled:opacity-30" aria-label={t("dashboard.d.moveLater")}>
                            <ArrowRight className="h-3 w-3" />
                          </button>
                          <button type="button" onClick={() => patch(w.id, { w: stepWidth(w.w, -1) })} className="p-0.5 hover:text-foreground" aria-label={t("dashboard.narrower")}>
                            <Minus className="h-3 w-3" />
                          </button>
                          <span className="w-8 text-center tabular text-muted-foreground" title={t("dashboard.d.wxh")}>
                            {w.w}×{w.h}
                          </span>
                          <button type="button" onClick={() => patch(w.id, { w: stepWidth(w.w, 1) })} className="p-0.5 hover:text-foreground" aria-label={t("dashboard.wider")}>
                            <Plus className="h-3 w-3" />
                          </button>
                          <button type="button" onClick={() => patch(w.id, { h: Math.max(1, w.h - 1) })} className="px-0.5 hover:text-foreground" aria-label={t("dashboard.shorter")}>
                            ▴
                          </button>
                          <button type="button" onClick={() => patch(w.id, { h: Math.min(MAX_WIDGET_HEIGHT, w.h + 1) })} className="px-0.5 hover:text-foreground" aria-label={t("dashboard.taller")}>
                            ▾
                          </button>
                          <button type="button" onClick={() => remove(w.id)} className="p-0.5 hover:text-rose-500" aria-label={t("dashboard.d.remove", { label: labelOf(w.type) })}>
                            <X className="h-3 w-3" />
                          </button>
                        </span>
                      )}
                    </div>
                  )}
                  <div className={cn("min-h-0 flex-1 overflow-auto", editing && "pointer-events-none select-none opacity-80")}>
                    <ErrorBoundary resetKey={`${w.id}-${w.type}`}>{renderWidget(w, { ...ctxBase, bodyHeight })}</ErrorBoundary>
                  </div>
                  {editing && cols > 1 && (
                    <button
                      type="button"
                      onPointerDown={startResize(w)}
                      aria-label={t("dashboard.d.resize")}
                      tabIndex={-1}
                      className="absolute bottom-0 right-0 h-3 w-3 cursor-se-resize border-b-2 border-r-2 border-primary/70"
                    />
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
