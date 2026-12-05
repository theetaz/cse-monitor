import { useEffect, useMemo, useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Crosshair, Maximize2, Network, Search, X } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { analyticsApi, focusParam, type GraphEdge, type GraphNode } from "@/lib/api/analytics";
import { CATEGORY_COLOR, CATEGORY_LABEL, CATEGORY_ORDER, type HolderCategory } from "@/lib/ownership";
import { formatLKR } from "@/lib/format";
import { layoutGraph, type Point } from "@/lib/graphLayout";
import { cn } from "@/lib/utils";

interface OwnershipGraphProps {
  onSelectStock: (symbol: string) => void;
  onSelectInvestor: (name: string) => void;
  /** Node id to focus first, e.g. "c:JKH.N0000". */
  initialFocus?: string;
}

const W = 1000;
const H = 640;
const DIRECTOR_COLOR = "#a78bfa";
const COMPANY_COLOR = "#fbbf24";

function nodeColor(n: GraphNode): string {
  if (n.kind === "company") return COMPANY_COLOR;
  if (n.kind === "director") return DIRECTOR_COLOR;
  return CATEGORY_COLOR[n.category as HolderCategory] ?? "#64748b";
}

function nodeRadius(n: GraphNode, maxVal: number): number {
  const base = n.kind === "company" ? 7 : n.kind === "director" ? 5 : 5;
  if (!n.valueLkr || maxVal <= 0) return base;
  return base + 9 * Math.sqrt(n.valueLkr / maxVal);
}

function NodeShape({ n, p, r, active, focus }: { n: GraphNode; p: Point; r: number; active: boolean; focus: boolean }) {
  const fill = nodeColor(n);
  const stroke = focus ? "#f8fafc" : active ? "#fde68a" : "rgba(15,23,42,0.85)";
  const sw = focus || active ? 2.2 : 1;
  if (n.kind === "company") {
    return <rect x={p.x - r} y={p.y - r} width={2 * r} height={2 * r} rx={2} fill={fill} stroke={stroke} strokeWidth={sw} />;
  }
  if (n.kind === "director") {
    const d = `M ${p.x} ${p.y - r - 1} L ${p.x + r + 1} ${p.y} L ${p.x} ${p.y + r + 1} L ${p.x - r - 1} ${p.y} Z`;
    return <path d={d} fill={fill} stroke={stroke} strokeWidth={sw} />;
  }
  return (
    <g>
      <circle cx={p.x} cy={p.y} r={r} fill={fill} stroke={stroke} strokeWidth={sw} />
      {n.isDirector && <circle cx={p.x} cy={p.y} r={r + 3} fill="none" stroke={DIRECTOR_COLOR} strokeWidth={1.5} />}
    </g>
  );
}

export function OwnershipGraph({ onSelectStock, onSelectInvestor, initialFocus }: OwnershipGraphProps) {
  const [focus, setFocus] = useState<string>(initialFocus ?? "");
  const [depth, setDepth] = useState(1);
  const [maxNodes, setMaxNodes] = useState(150);
  const [minPct, setMinPct] = useState(0);
  const [cats, setCats] = useState<string[]>([]);
  const [directors, setDirectors] = useState(true);
  const [holdersOn, setHoldersOn] = useState(true);
  const [selected, setSelected] = useState<string | null>(null);
  const [hover, setHover] = useState<string | null>(null);
  const [term, setTerm] = useState("");
  const [debounced, setDebounced] = useState("");
  const [view, setView] = useState({ k: 1, x: 0, y: 0 });
  const drag = useRef<{ x: number; y: number; vx: number; vy: number } | null>(null);
  const svgRef = useRef<SVGSVGElement>(null);

  useEffect(() => {
    const tx = setTimeout(() => setDebounced(term.trim()), 250);
    return () => clearTimeout(tx);
  }, [term]);

  const graphQuery = useQuery({
    queryKey: ["ownership-graph", focus, depth, maxNodes, minPct, cats.join(","), directors, holdersOn],
    queryFn: () =>
      analyticsApi.graph({
        focus: focus ? focusParam(focus) : undefined,
        depth,
        maxNodes,
        minPct: minPct || undefined,
        categories: cats,
        directors,
        holders: holdersOn,
      }),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
  const searchQuery = useQuery({
    queryKey: ["ownership-graph-search", debounced],
    queryFn: () => analyticsApi.graphSearch(debounced),
    enabled: debounced.length >= 2,
    staleTime: 60_000,
  });
  const interlocksQuery = useQuery({ queryKey: ["ownership-interlocks"], queryFn: analyticsApi.interlocks, staleTime: 300_000 });

  const data = graphQuery.data;
  const nodes = useMemo(() => data?.view.nodes ?? [], [data]);
  const edges = useMemo(() => data?.view.edges ?? [], [data]);
  const byId = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const maxVal = useMemo(() => Math.max(0, ...nodes.filter((n) => n.kind !== "company").map((n) => n.valueLkr)), [nodes]);
  const maxCap = useMemo(() => Math.max(0, ...nodes.filter((n) => n.kind === "company").map((n) => n.valueLkr)), [nodes]);
  const radius = (n: GraphNode) => nodeRadius(n, n.kind === "company" ? maxCap : maxVal);

  const positions = useMemo(
    () =>
      layoutGraph(
        nodes.map((n) => ({ id: n.id, depth: n.depth, size: nodeRadius(n, n.kind === "company" ? maxCap : maxVal) })),
        edges,
        { width: W, height: H, iterations: nodes.length > 250 ? 120 : 220 }
      ),
    [nodes, edges, maxCap, maxVal]
  );

  useEffect(() => setView({ k: 1, x: 0, y: 0 }), [data?.view.focus, nodes.length]);

  const neighbours = useMemo(() => {
    const id = hover ?? selected;
    const set = new Set<string>();
    if (!id) return set;
    set.add(id);
    for (const e of edges) {
      if (e.source === id) set.add(e.target);
      if (e.target === id) set.add(e.source);
    }
    return set;
  }, [hover, selected, edges]);

  const selNode = selected ? byId.get(selected) : undefined;
  const selEdges = useMemo(
    () => (selected ? edges.filter((e) => e.source === selected || e.target === selected) : []),
    [edges, selected]
  );
  const showLabels = nodes.length <= 70;

  const toSvg = (clientX: number, clientY: number) => {
    const rect = svgRef.current?.getBoundingClientRect();
    if (!rect) return { x: 0, y: 0 };
    return { x: ((clientX - rect.left) / rect.width) * W, y: ((clientY - rect.top) / rect.height) * H };
  };
  const onWheel = (e: React.WheelEvent) => {
    const pt = toSvg(e.clientX, e.clientY);
    const k = Math.min(4, Math.max(0.4, view.k * (e.deltaY < 0 ? 1.12 : 1 / 1.12)));
    setView({ k, x: pt.x - ((pt.x - view.x) * k) / view.k, y: pt.y - ((pt.y - view.y) * k) / view.k });
  };

  const focusOn = (id: string) => {
    setFocus(id);
    setSelected(id);
    setTerm("");
  };

  const edgeStroke = (e: GraphEdge) => {
    if (e.kind === "director") return DIRECTOR_COLOR;
    return "#94a3b8";
  };

  const stats = data?.stats;

  return (
    <div className="grid min-h-0 grid-cols-1 gap-2 xl:grid-cols-[minmax(0,1fr)_300px]">
      <div className="flex min-w-0 flex-col border border-border bg-card">
        {/* Controls */}
        <div className="flex flex-wrap items-center gap-2 border-b border-border bg-muted/30 px-2.5 py-1.5 font-mono text-[10px]">
          <div className="relative">
            <div className="flex items-center gap-1.5 border border-border bg-background px-2 py-1">
              <Search className="h-3 w-3 text-muted-foreground" />
              <input
                value={term}
                onChange={(e) => setTerm(e.target.value)}
                placeholder="Company, holder or director…"
                className="w-52 bg-transparent text-[11px] text-foreground outline-none"
              />
              {term && (
                <button type="button" onClick={() => setTerm("")} className="cursor-pointer text-muted-foreground hover:text-foreground">
                  <X className="h-3 w-3" />
                </button>
              )}
            </div>
            {debounced.length >= 2 && term && (
              <div className="absolute left-0 top-full z-20 mt-0.5 max-h-72 w-80 overflow-y-auto border border-border bg-popover shadow-lg">
                {searchQuery.isLoading && <div className="p-2 text-muted-foreground">Searching…</div>}
                {searchQuery.data?.results.length === 0 && <div className="p-2 text-muted-foreground">No match in the graph.</div>}
                {searchQuery.data?.results.map((n) => (
                  <button
                    key={n.id}
                    type="button"
                    onClick={() => focusOn(n.id)}
                    className="flex w-full cursor-pointer items-center justify-between gap-2 px-2 py-1 text-left hover:bg-muted/60"
                  >
                    <span className="flex min-w-0 items-center gap-1.5">
                      <span className="h-2 w-2 shrink-0" style={{ backgroundColor: nodeColor(n) }} />
                      <span className="truncate text-foreground">{n.kind === "company" ? `${n.label} · ${n.name ?? ""}` : n.label}</span>
                    </span>
                    <span className="shrink-0 text-muted-foreground">
                      {n.kind} · {n.degree}
                    </span>
                  </button>
                ))}
              </div>
            )}
          </div>
          <label className="flex items-center gap-1 text-muted-foreground">
            Depth
            {[1, 2, 3].map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => setDepth(d)}
                className={cn(
                  "cursor-pointer border px-1.5 py-0.5",
                  depth === d ? "border-amber-500/60 bg-amber-500/15 text-amber-500" : "border-border hover:text-foreground"
                )}
              >
                {d}
              </button>
            ))}
          </label>
          <label className="flex items-center gap-1 text-muted-foreground">
            Max nodes
            <select
              value={maxNodes}
              onChange={(e) => setMaxNodes(Number(e.target.value))}
              className="h-6 border border-border bg-background px-1 text-foreground"
            >
              {[60, 100, 150, 250, 400].map((n) => (
                <option key={n} value={n}>
                  {n}
                </option>
              ))}
            </select>
          </label>
          <label className="flex items-center gap-1 text-muted-foreground">
            Min stake
            <select
              value={minPct}
              onChange={(e) => setMinPct(Number(e.target.value))}
              className="h-6 border border-border bg-background px-1 text-foreground"
            >
              {[0, 1, 2, 5, 10, 20].map((n) => (
                <option key={n} value={n}>
                  {n === 0 ? "any" : `${n}%`}
                </option>
              ))}
            </select>
          </label>
          <label className="flex cursor-pointer items-center gap-1 text-muted-foreground">
            <input type="checkbox" checked={holdersOn} onChange={(e) => setHoldersOn(e.target.checked)} />
            Holders
          </label>
          <label className="flex cursor-pointer items-center gap-1 text-muted-foreground">
            <input type="checkbox" checked={directors} onChange={(e) => setDirectors(e.target.checked)} />
            Directors
          </label>
          {focus && (
            <button
              type="button"
              onClick={() => {
                setFocus("");
                setSelected(null);
              }}
              className="inline-flex cursor-pointer items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground"
            >
              <Network className="h-3 w-3" /> Market overview
            </button>
          )}
          <button
            type="button"
            onClick={() => setView({ k: 1, x: 0, y: 0 })}
            className="inline-flex cursor-pointer items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground"
            title="Reset zoom"
          >
            <Maximize2 className="h-3 w-3" />
          </button>
        </div>
        <div className="flex flex-wrap items-center gap-1 border-b border-border px-2.5 py-1 font-mono text-[9.5px]">
          <span className="text-muted-foreground">Holder types:</span>
          {CATEGORY_ORDER.map((c) => {
            const on = cats.includes(c);
            return (
              <button
                key={c}
                type="button"
                onClick={() => setCats(on ? cats.filter((x) => x !== c) : [...cats, c])}
                className={cn(
                  "inline-flex cursor-pointer items-center gap-1 border px-1.5 py-0.5",
                  on ? "border-amber-500/60 bg-amber-500/10 text-foreground" : "border-border text-muted-foreground hover:text-foreground"
                )}
              >
                <span className="h-1.5 w-1.5" style={{ backgroundColor: CATEGORY_COLOR[c] }} />
                {CATEGORY_LABEL[c]}
              </button>
            );
          })}
          {cats.length > 0 && (
            <button type="button" onClick={() => setCats([])} className="cursor-pointer text-muted-foreground underline">
              all
            </button>
          )}
          <span className="ml-auto flex items-center gap-2 text-muted-foreground">
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2" style={{ backgroundColor: COMPANY_COLOR }} /> company
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rotate-45" style={{ backgroundColor: DIRECTOR_COLOR }} /> director
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full border-2" style={{ borderColor: DIRECTOR_COLOR }} /> holder who is a director
            </span>
          </span>
        </div>

        {/* Canvas */}
        <div className="relative min-h-[420px] flex-1 bg-background">
          {graphQuery.isLoading && !data ? (
            <Skeleton className="absolute inset-2" />
          ) : graphQuery.isError && !data ? (
            <div className="p-4 font-mono text-[11px] text-rose-500">Could not load the graph: {(graphQuery.error as Error).message}</div>
          ) : nodes.length === 0 ? (
            <div className="p-4 font-mono text-[11px] text-muted-foreground">
              No holders or board members match these filters. Widen the holder types or lower the minimum stake.
            </div>
          ) : (
            <svg
              ref={svgRef}
              viewBox={`0 0 ${W} ${H}`}
              className={cn("h-full max-h-[640px] w-full select-none", graphQuery.isFetching && "opacity-60")}
              onWheel={onWheel}
              onMouseDown={(e) => {
                const pt = toSvg(e.clientX, e.clientY);
                drag.current = { x: pt.x, y: pt.y, vx: view.x, vy: view.y };
              }}
              onMouseMove={(e) => {
                if (!drag.current) return;
                const pt = toSvg(e.clientX, e.clientY);
                setView((v) => ({ ...v, x: drag.current!.vx + pt.x - drag.current!.x, y: drag.current!.vy + pt.y - drag.current!.y }));
              }}
              onMouseUp={() => (drag.current = null)}
              onMouseLeave={() => (drag.current = null)}
            >
              <g transform={`translate(${view.x} ${view.y}) scale(${view.k})`}>
                {edges.map((e) => {
                  const a = positions.get(e.source);
                  const b = positions.get(e.target);
                  if (!a || !b) return null;
                  const lit = neighbours.size > 0 && neighbours.has(e.source) && neighbours.has(e.target);
                  const dim = neighbours.size > 0 && !lit;
                  return (
                    <line
                      key={e.id}
                      x1={a.x}
                      y1={a.y}
                      x2={b.x}
                      y2={b.y}
                      stroke={edgeStroke(e)}
                      strokeOpacity={dim ? 0.08 : lit ? 0.9 : 0.35}
                      strokeWidth={e.kind === "holds" ? Math.max(0.6, Math.min(4, (e.pct ?? 0) / 6)) : 1.2}
                      strokeDasharray={e.kind === "director" ? "3 2" : undefined}
                    />
                  );
                })}
                {nodes.map((n) => {
                  const p = positions.get(n.id);
                  if (!p) return null;
                  const r = radius(n);
                  const dim = neighbours.size > 0 && !neighbours.has(n.id);
                  const isFocus = n.id === data?.view.focus;
                  const label = showLabels || isFocus || n.id === hover || n.id === selected || (neighbours.has(n.id) && neighbours.size < 40);
                  return (
                    <g
                      key={n.id}
                      className="cursor-pointer"
                      opacity={dim ? 0.25 : 1}
                      onMouseEnter={() => setHover(n.id)}
                      onMouseLeave={() => setHover(null)}
                      onClick={(e) => {
                        e.stopPropagation();
                        setSelected(n.id);
                      }}
                      onDoubleClick={() => focusOn(n.id)}
                    >
                      <NodeShape n={n} p={p} r={r} active={n.id === selected} focus={isFocus} />
                      {n.hidden > 0 && (
                        <text x={p.x + r + 1} y={p.y - r} fontSize={8} fill="#94a3b8" fontFamily="monospace">
                          +{n.hidden}
                        </text>
                      )}
                      {label && (
                        <text
                          x={p.x}
                          y={p.y + r + 10}
                          textAnchor="middle"
                          fontSize={n.kind === "company" ? 10 : 9}
                          fontWeight={n.kind === "company" ? 700 : 400}
                          fill="currentColor"
                          className="fill-foreground"
                          fontFamily="ui-monospace, monospace"
                          style={{ paintOrder: "stroke", stroke: "var(--background, #0b0f17)", strokeWidth: 3 }}
                        >
                          {n.label.length > 26 ? `${n.label.slice(0, 25)}…` : n.label}
                        </text>
                      )}
                    </g>
                  );
                })}
              </g>
            </svg>
          )}
          {hover && byId.get(hover) && (
            <div className="pointer-events-none absolute left-2 top-2 max-w-xs border border-border bg-popover/95 px-2 py-1 font-mono text-[10px] shadow">
              <div className="font-semibold text-foreground">{byId.get(hover)!.kind === "company" ? `${byId.get(hover)!.label} · ${byId.get(hover)!.name ?? ""}` : byId.get(hover)!.label}</div>
              <div className="text-muted-foreground">
                {byId.get(hover)!.kind === "company"
                  ? `${byId.get(hover)!.holders ?? 0} top-20 holders · ${byId.get(hover)!.directors ?? 0} directors`
                  : `${byId.get(hover)!.companies ?? 0} companies${byId.get(hover)!.valueLkr ? ` · est. ${formatLKR(byId.get(hover)!.valueLkr)}` : ""}`}
              </div>
              <div className="text-muted-foreground">Click for details · double-click to focus</div>
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border px-2.5 py-1 font-mono text-[9.5px] text-muted-foreground">
          <span>
            {nodes.length} nodes · {edges.length} links shown
            {data?.view.pruned ? ` · ${data.view.pruned} links pruned (strongest kept)` : ""}
            {data?.view.truncated ? " · node cap reached" : ""}
          </span>
          {stats && (
            <span>
              Market: {stats.companies} companies · {stats.holders} holders · {stats.directors} directors · {stats.edges} links
            </span>
          )}
        </div>
      </div>

      {/* Side panel */}
      <aside className="flex min-h-0 flex-col border border-border bg-card xl:max-h-[760px]">
        <div className="border-b border-border bg-muted/30 px-2.5 py-1.5 font-mono text-[10.5px] font-bold uppercase tracking-wider text-foreground">
          {selNode ? "Selected" : focus ? "Focus" : "Market overview"}
        </div>
        <div className="flex-1 space-y-3 overflow-y-auto p-2.5 font-mono text-[10.5px]">
          {selNode ? (
            <div className="space-y-1.5">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-[12px] font-bold text-foreground">{selNode.label}</div>
                  {selNode.name && <div className="text-muted-foreground">{selNode.name}</div>}
                  <div className="mt-0.5 flex flex-wrap gap-1">
                    <span className="border border-border px-1 text-muted-foreground">{selNode.kind}</span>
                    {selNode.category && (
                      <span className="border border-border px-1" style={{ color: nodeColor(selNode) }}>
                        {CATEGORY_LABEL[selNode.category as HolderCategory] ?? selNode.category}
                      </span>
                    )}
                    {selNode.isDirector && <span className="border border-violet-400/50 px-1 text-violet-400">also a director</span>}
                    {selNode.foreign && selNode.category !== "foreign" && <span className="border border-rose-500/40 px-1 text-rose-500">foreign</span>}
                  </div>
                </div>
                <button type="button" onClick={() => setSelected(null)} className="cursor-pointer text-muted-foreground hover:text-foreground">
                  <X className="h-3 w-3" />
                </button>
              </div>
              <div className="grid grid-cols-2 gap-1">
                <div className="border border-border p-1.5">
                  <div className="text-[9px] uppercase text-muted-foreground">{selNode.kind === "company" ? "Market cap" : "Top-20 est. value"}</div>
                  <div className="font-semibold text-amber-500">{selNode.valueLkr ? formatLKR(selNode.valueLkr) : "n/a"}</div>
                </div>
                <div className="border border-border p-1.5">
                  <div className="text-[9px] uppercase text-muted-foreground">Links</div>
                  <div className="font-semibold text-foreground">
                    {selNode.degree}
                    {selNode.hidden > 0 && <span className="font-normal text-muted-foreground"> ({selNode.hidden} hidden)</span>}
                  </div>
                </div>
              </div>
              <div className="flex flex-wrap gap-1">
                <button
                  type="button"
                  onClick={() => focusOn(selNode.id)}
                  className="inline-flex cursor-pointer items-center gap-1 border border-amber-500/50 bg-amber-500/10 px-1.5 py-0.5 text-amber-500"
                >
                  <Crosshair className="h-3 w-3" /> Focus here
                </button>
                {selNode.kind === "company" && selNode.symbol && (
                  <button type="button" onClick={() => onSelectStock(selNode.symbol!)} className="cursor-pointer border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground">
                    Stock profile →
                  </button>
                )}
                {selNode.kind === "holder" && (
                  <button type="button" onClick={() => onSelectInvestor(selNode.label)} className="cursor-pointer border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground">
                    Holder profile →
                  </button>
                )}
              </div>
              <div>
                <div className="mb-0.5 text-[9px] uppercase text-muted-foreground">Visible links</div>
                <div className="divide-y divide-border/40 border border-border">
                  {selEdges.length === 0 && <div className="p-1.5 text-muted-foreground">None in this view.</div>}
                  {selEdges.slice(0, 40).map((e) => {
                    const o = byId.get(e.source === selNode.id ? e.target : e.source);
                    if (!o) return null;
                    return (
                      <button
                        key={e.id}
                        type="button"
                        onClick={() => setSelected(o.id)}
                        className="flex w-full cursor-pointer items-center justify-between gap-2 px-1.5 py-1 text-left hover:bg-muted/50"
                      >
                        <span className="truncate text-foreground">{o.label}</span>
                        <span className="shrink-0 text-muted-foreground">
                          {e.kind === "director" ? (e.role || (e.via === "dealing" ? "dealing notice" : "director")) : `${(e.pct ?? 0).toFixed(2)}%`}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>
            </div>
          ) : (
            <p className="text-muted-foreground">
              {focus
                ? "Click a node for details; double-click to re-centre the graph on it."
                : "The overview shows the holders and directors linked to the most companies. Search or double-click a node to focus on it, then raise the depth to follow shared holders."}
            </p>
          )}

          {data?.related && data.related.length > 0 && (
            <div>
              <div className="mb-0.5 text-[9px] uppercase text-muted-foreground">
                {byId.get(data.view.focus ?? "")?.kind === "company" ? "Companies with shared holders or directors" : "Linked through shared companies"}
              </div>
              <div className="divide-y divide-border/40 border border-border">
                {data.related.map((r) => (
                  <button
                    key={r.id}
                    type="button"
                    onClick={() => focusOn(r.id)}
                    title={r.via.join("\n")}
                    className="flex w-full cursor-pointer items-center justify-between gap-2 px-1.5 py-1 text-left hover:bg-muted/50"
                  >
                    <span className="truncate text-foreground">{r.label}</span>
                    <span className="shrink-0 text-amber-500">{r.shared} shared</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          <div>
            <div className="mb-0.5 text-[9px] uppercase text-muted-foreground">Board interlocks (2+ boards)</div>
            {interlocksQuery.isLoading ? (
              <Skeleton className="h-16 w-full" />
            ) : (interlocksQuery.data?.interlocks.length ?? 0) === 0 ? (
              <div className="border border-border p-1.5 text-muted-foreground">
                None found yet. Board lists come from the weekly company-boards job and director dealing notices.
              </div>
            ) : (
              <div className="max-h-56 divide-y divide-border/40 overflow-y-auto border border-border">
                {interlocksQuery.data!.interlocks.slice(0, 60).map((il) => (
                  <button
                    key={il.id}
                    type="button"
                    onClick={() => focusOn(il.id)}
                    className="flex w-full cursor-pointer items-start justify-between gap-2 px-1.5 py-1 text-left hover:bg-muted/50"
                  >
                    <span className="min-w-0">
                      <span className="block truncate text-foreground">{il.name}</span>
                      <span className="block truncate text-muted-foreground">{il.companies.map((c) => c.split(".")[0]).join(" · ")}</span>
                    </span>
                    <span className="shrink-0 text-violet-400">{il.companies.length}</span>
                  </button>
                ))}
              </div>
            )}
          </div>

          {data && (
            <div className="space-y-1 border-t border-border pt-2 text-[9.5px] leading-snug text-muted-foreground">
              <p>{data.basis}</p>
              {data.notes.map((n) => (
                <p key={n}>· {n}</p>
              ))}
            </div>
          )}
        </div>
      </aside>
    </div>
  );
}
