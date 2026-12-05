import { useEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from "react";
import type { Logical } from "lightweight-charts";
import { X } from "lucide-react";
import type { ChartDrawing, DrawingKind, DrawingPoint } from "@/lib/api/charts";
import type { ChartHandle } from "./PriceChart";
import { dateToLogical, logicalToDate } from "./chartUtils";
import { t } from "@/lib/i18n";

export type NewDrawing = { kind: DrawingKind; points: DrawingPoint[]; text?: string; color: string };

interface DrawingLayerProps {
  handle: ChartHandle | null;
  drawings: ChartDrawing[];
  tool: DrawingKind | null;
  color: string;
  onCreate: (d: NewDrawing) => void;
  onDelete: (id: number) => void;
  onToolDone: () => void;
}

type XY = { x: number; y: number };

/**
 * SVG overlay on the price pane for horizontal lines, trend lines,
 * rectangles and text notes. Drawings are anchored to dates and prices, so
 * they stay in place across zoom, intervals and reloads.
 */
export function DrawingLayer({ handle, drawings, tool, color, onCreate, onDelete, onToolDone }: DrawingLayerProps) {
  const [, setTick] = useState(0);
  const [draft, setDraft] = useState<{ a: DrawingPoint; b: DrawingPoint } | null>(null);
  const [textAt, setTextAt] = useState<{ pt: DrawingPoint; xy: XY } | null>(null);
  const [selected, setSelected] = useState<number | null>(null);
  const boxRef = useRef<HTMLDivElement | null>(null);

  // Redraw whenever the chart scrolls, zooms, resizes or rescales.
  useEffect(() => {
    if (!handle) return;
    const ts = handle.chart.timeScale();
    let raf = 0;
    const bump = () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => setTick((tx) => tx + 1));
    };
    const clearSel = () => setSelected(null);
    ts.subscribeVisibleLogicalRangeChange(bump);
    ts.subscribeSizeChange(bump);
    handle.chart.subscribeCrosshairMove(bump);
    handle.chart.subscribeClick(clearSel);
    bump();
    return () => {
      cancelAnimationFrame(raf);
      try {
        ts.unsubscribeVisibleLogicalRangeChange(bump);
        ts.unsubscribeSizeChange(bump);
        handle.chart.unsubscribeCrosshairMove(bump);
        handle.chart.unsubscribeClick(clearSel);
      } catch {
        /* chart already removed */
      }
    };
  }, [handle]);

  useEffect(() => {
    setDraft(null);
    setTextAt(null);
  }, [tool]);

  useEffect(() => {
    if (selected === null) return;
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA")) return;
      if (e.key === "Delete" || e.key === "Backspace") {
        onDelete(selected);
        setSelected(null);
      } else if (e.key === "Escape") {
        setSelected(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [selected, onDelete]);

  if (!handle || handle.bars.length === 0) return null;
  const { chart, series, bars } = handle;
  const ts = chart.timeScale();
  let size: { width: number; height: number };
  try {
    size = chart.paneSize(0);
  } catch {
    return null;
  }
  if (size.width <= 0 || size.height <= 0) return null;

  const toXY = (pt: DrawingPoint): XY | null => {
    const l = dateToLogical(bars, pt.t);
    if (l === null) return null;
    const x = ts.logicalToCoordinate(l as Logical);
    const y = series.priceToCoordinate(pt.p);
    if (x === null || y === null) return null;
    return { x, y };
  };
  const fromEvent = (e: ReactMouseEvent): { pt: DrawingPoint; xy: XY } | null => {
    const box = boxRef.current?.getBoundingClientRect();
    if (!box) return null;
    const x = e.clientX - box.left;
    const y = e.clientY - box.top;
    const l = ts.coordinateToLogical(x);
    const p = series.coordinateToPrice(y);
    if (l === null || p === null || !(p > 0)) return null;
    const tx = logicalToDate(bars, l);
    if (!tx) return null;
    return { pt: { t: tx, p: roundPrice(p) }, xy: { x, y } };
  };

  const handleClick = (e: ReactMouseEvent) => {
    if (!tool) return;
    const hit = fromEvent(e);
    if (!hit) return;
    if (tool === "hline") {
      onCreate({ kind: "hline", points: [hit.pt], color });
      onToolDone();
    } else if (tool === "text") {
      setTextAt(hit);
    } else if (!draft) {
      setDraft({ a: hit.pt, b: hit.pt });
    } else {
      if (draft.a.t !== hit.pt.t || draft.a.p !== hit.pt.p) {
        onCreate({ kind: tool, points: [draft.a, hit.pt], color });
      }
      setDraft(null);
      onToolDone();
    }
  };
  const handleMove = (e: ReactMouseEvent) => {
    if (!draft) return;
    const hit = fromEvent(e);
    if (hit) setDraft({ a: draft.a, b: hit.pt });
  };

  const shapes = [...drawings];
  const preview: ChartDrawing | null =
    draft && tool && (tool === "trend" || tool === "rect")
      ? { id: -1, symbol: "", kind: tool, points: [draft.a, draft.b], color }
      : null;
  if (preview) shapes.push(preview);

  const selectedDrawing = drawings.find((d) => d.id === selected);
  const selXY = selectedDrawing ? anchorFor(selectedDrawing, toXY, size.width) : null;

  return (
    <div
      ref={boxRef}
      className="absolute left-0 top-0 z-10"
      style={{ width: size.width, height: size.height, pointerEvents: tool ? "auto" : "none", cursor: tool ? "crosshair" : undefined }}
      onClick={handleClick}
      onMouseMove={handleMove}
    >
      <svg width={size.width} height={size.height} className="absolute inset-0 overflow-visible">
        {shapes.map((d) => {
          const c = d.color || color;
          const isSel = d.id === selected;
          const select = (e: ReactMouseEvent) => {
            if (tool || d.id < 0) return;
            e.stopPropagation();
            setSelected(d.id);
          };
          const hitProps = {
            style: { pointerEvents: tool || d.id < 0 ? ("none" as const) : ("stroke" as const), cursor: "pointer" },
            onClick: select,
          };
          if (d.kind === "hline") {
            const y = series.priceToCoordinate(d.points[0]?.p ?? 0);
            if (y === null) return null;
            return (
              <g key={d.id}>
                <line x1={0} x2={size.width} y1={y} y2={y} stroke="transparent" strokeWidth={9} {...hitProps} />
                <line x1={0} x2={size.width} y1={y} y2={y} stroke={c} strokeWidth={isSel ? 2 : 1} strokeDasharray="6 3" pointerEvents="none" />
                <text x={size.width - 4} y={y - 3} textAnchor="end" fontSize={10} fontFamily="monospace" fill={c} pointerEvents="none">
                  {d.points[0].p.toFixed(2)}
                </text>
              </g>
            );
          }
          if (d.kind === "text") {
            const p = d.points[0] ? toXY(d.points[0]) : null;
            if (!p) return null;
            const label = d.text || "";
            const w = Math.min(260, label.length * 6.2 + 10);
            return (
              <g key={d.id} onClick={select} style={{ pointerEvents: tool ? "none" : "all", cursor: "pointer" }}>
                <rect x={p.x} y={p.y - 16} width={w} height={16} fill="rgba(13,17,23,0.82)" stroke={c} strokeWidth={isSel ? 1.5 : 0.75} />
                <text x={p.x + 5} y={p.y - 4.5} fontSize={10.5} fontFamily="monospace" fill={c}>
                  {label.length > 40 ? label.slice(0, 39) + "…" : label}
                </text>
                <circle cx={p.x} cy={p.y} r={2} fill={c} />
              </g>
            );
          }
          const a = d.points[0] ? toXY(d.points[0]) : null;
          const b = d.points[1] ? toXY(d.points[1]) : null;
          if (!a || !b) return null;
          if (d.kind === "trend") {
            return (
              <g key={d.id}>
                <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke="transparent" strokeWidth={9} {...hitProps} />
                <line x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke={c} strokeWidth={isSel ? 2.5 : 1.5} pointerEvents="none" />
                <circle cx={a.x} cy={a.y} r={2.5} fill={c} pointerEvents="none" />
                <circle cx={b.x} cy={b.y} r={2.5} fill={c} pointerEvents="none" />
              </g>
            );
          }
          const x = Math.min(a.x, b.x);
          const y = Math.min(a.y, b.y);
          return (
            <g key={d.id}>
              <rect
                x={x}
                y={y}
                width={Math.abs(a.x - b.x)}
                height={Math.abs(a.y - b.y)}
                fill={c}
                fillOpacity={0.1}
                stroke={c}
                strokeWidth={isSel ? 2 : 1}
                style={{ pointerEvents: tool || d.id < 0 ? "none" : "all", cursor: "pointer" }}
                onClick={select}
              />
            </g>
          );
        })}
      </svg>
      {selectedDrawing && selXY && !tool && (
        <button
          type="button"
          title={t("chart.draw.delete")}
          className="absolute z-20 flex h-5 w-5 items-center justify-center border border-rose-500/60 bg-card text-rose-500 hover:bg-rose-500/15"
          style={{ left: Math.min(size.width - 22, selXY.x + 4), top: Math.max(0, selXY.y - 24), pointerEvents: "auto" }}
          onClick={(e) => {
            e.stopPropagation();
            onDelete(selectedDrawing.id);
            setSelected(null);
          }}
        >
          <X className="h-3 w-3" />
        </button>
      )}
      {textAt && (
        <TextNoteInput
          xy={textAt.xy}
          maxX={size.width}
          onCancel={() => setTextAt(null)}
          onSubmit={(text) => {
            onCreate({ kind: "text", points: [textAt.pt], text, color });
            setTextAt(null);
            onToolDone();
          }}
        />
      )}
    </div>
  );
}

function TextNoteInput({
  xy,
  maxX,
  onSubmit,
  onCancel,
}: {
  xy: XY;
  maxX: number;
  onSubmit: (text: string) => void;
  onCancel: () => void;
}) {
  const [val, setVal] = useState("");
  return (
    <input
      autoFocus
      maxLength={280}
      value={val}
      placeholder={t("chart.draw.notePh")}
      onClick={(e) => e.stopPropagation()}
      onChange={(e) => setVal(e.currentTarget.value)}
      onKeyDown={(e) => {
        if (e.key === "Enter" && val.trim()) onSubmit(val.trim());
        if (e.key === "Escape") onCancel();
      }}
      onBlur={() => (val.trim() ? onSubmit(val.trim()) : onCancel())}
      className="absolute z-30 h-6 w-52 border border-amber-500/60 bg-card px-1.5 font-mono text-[11px] text-foreground outline-none"
      style={{ left: Math.min(maxX - 210, xy.x), top: Math.max(0, xy.y - 24) }}
    />
  );
}

function anchorFor(d: ChartDrawing, toXY: (p: DrawingPoint) => XY | null, width: number): XY | null {
  if (d.kind === "hline") {
    const p = d.points[0] ? toXY({ t: d.points[0].t, p: d.points[0].p }) : null;
    return p ? { x: width - 60, y: p.y } : null;
  }
  const pts = d.points.map(toXY).filter((p): p is XY => p !== null);
  if (pts.length === 0) return null;
  return { x: Math.max(...pts.map((p) => p.x)), y: Math.min(...pts.map((p) => p.y)) };
}

function roundPrice(p: number): number {
  if (p >= 100) return Math.round(p * 10) / 10;
  if (p >= 1) return Math.round(p * 100) / 100;
  return Math.round(p * 1000) / 1000;
}
