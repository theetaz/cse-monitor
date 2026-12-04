import { useCallback, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Background,
  Controls,
  MiniMap,
  ReactFlow,
  addEdge,
  useEdgesState,
  useNodesState,
  type Connection,
  type Edge,
  type Node,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Play, Save, Trash2, Workflow } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { api, type StockQuote } from "@/lib/api";
import { deltaBg, fmtCompact, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";

interface PipelineParams {
  minTurnoverM: number;
  minMarketCapB: number;
  minPct: string;
  maxPct: string;
  maxRsi: string;
  minDy: string;
}

const TEMPLATES: { id: string; name: string; desc: string; params: PipelineParams }[] = [
  {
    id: "momentum",
    name: "High-Turnover Breakout",
    desc: "Active CSE equities trading >= LKR 5M turnover and gaining >= +1.0% today",
    params: { minTurnoverM: 5, minMarketCapB: 0, minPct: "1", maxPct: "", maxRsi: "", minDy: "" },
  },
  {
    id: "oversold",
    name: "Oversold Blue-Chip Scan",
    desc: "Large-cap CSE stocks (>= LKR 15B Mkt Cap) with RSI-14 <= 50",
    params: { minTurnoverM: 1, minMarketCapB: 15, minPct: "", maxPct: "", maxRsi: "50", minDy: "" },
  },
  {
    id: "income",
    name: "High-Yield Value Filter",
    desc: "Dividend yield >= 4% with active session liquidity",
    params: { minTurnoverM: 0.5, minMarketCapB: 0, minPct: "", maxPct: "", maxRsi: "", minDy: "4" },
  },
];

interface WorkflowsDeskProps {
  stocks: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

const BASE_EDGES: Edge[] = [
  { id: "e1-2", source: "n-source", target: "n-liquidity", animated: true, style: { stroke: "#f59e0b" } },
  { id: "e2-3", source: "n-liquidity", target: "n-momentum", animated: true, style: { stroke: "#38bdf8" } },
  { id: "e3-4", source: "n-momentum", target: "n-value", animated: true, style: { stroke: "#10b981" } },
  { id: "e4-5", source: "n-value", target: "n-output", animated: true, style: { stroke: "#10b981" } },
];

export function WorkflowsDesk({ stocks, onInspectStock }: WorkflowsDeskProps) {
  const qc = useQueryClient();
  const [activeTpl, setActiveTpl] = useState("momentum");
  const [params, setParams] = useState<PipelineParams>(TEMPLATES[0].params);
  const [saveName, setSaveName] = useState("");
  const [ranCount, setRanCount] = useState(1);

  const savedQuery = useQuery({
    queryKey: ["saved-workflows"],
    queryFn: api.workflows,
    staleTime: 60_000,
  });

  const saveMut = useMutation({
    mutationFn: () =>
      api.saveWorkflow({
        name: saveName.trim(),
        description: `T/O >= ${params.minTurnoverM}M, Cap >= ${params.minMarketCapB}B`,
        graph: { params, nodes, edges },
      }),
    onSuccess: () => {
      setSaveName("");
      qc.invalidateQueries({ queryKey: ["saved-workflows"] });
    },
  });

  const delMut = useMutation({
    mutationFn: api.deleteWorkflow,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["saved-workflows"] }),
  });

  // Compute stage-by-stage funnel counts so every ReactFlow node shows live throughput!
  const stages = useMemo(() => {
    const minTurn = (params.minTurnoverM || 0) * 1e6;
    const minCap = (params.minMarketCapB || 0) * 1e9;
    const minP = params.minPct.trim() === "" ? null : Number(params.minPct);
    const maxP = params.maxPct.trim() === "" ? null : Number(params.maxPct);
    const maxR = params.maxRsi.trim() === "" ? null : Number(params.maxRsi);
    const minD = params.minDy.trim() === "" ? null : Number(params.minDy);

    const s1 = stocks;
    const s2 = s1.filter((s) => s.turnover >= minTurn && s.marketCap >= minCap);
    const s3 = s2.filter((s) => {
      if (minP !== null && !Number.isNaN(minP) && s.pct < minP) return false;
      if (maxP !== null && !Number.isNaN(maxP) && s.pct > maxP) return false;
      if (maxR !== null && !Number.isNaN(maxR) && (s.rsi14 === undefined || s.rsi14 > maxR)) return false;
      return true;
    });
    const s4 = s3
      .filter((s) => {
        if (minD !== null && !Number.isNaN(minD)) {
          if (s.dividendYield === undefined || s.dividendYield < minD) return false;
        }
        return true;
      })
      .sort((a, b) => b.turnover - a.turnover);

    return { s1Count: s1.length, s2Count: s2.length, s3Count: s3.length, results: s4 };
  }, [stocks, params, ranCount]);

  const buildNodes = useCallback(
    (): Node[] => [
      {
        id: "n-source",
        position: { x: 20, y: 75 },
        data: { label: `1. CSE LIVE TAPE\n${stages.s1Count} equities` },
        style: {
          background: "#111827",
          color: "#f8fafc",
          border: "1px solid #f59e0b",
          borderRadius: 4,
          fontSize: 11,
          fontFamily: "var(--font-mono)",
          whiteSpace: "pre-line",
          width: 170,
        },
      },
      {
        id: "n-liquidity",
        position: { x: 230, y: 30 },
        data: {
          label: `2. LIQUIDITY & CAP\nT/O >= ${params.minTurnoverM}M · Cap >= ${params.minMarketCapB}B\n→ ${stages.s2Count} passed`,
        },
        style: {
          background: "#111827",
          color: "#f8fafc",
          border: "1px solid #38bdf8",
          borderRadius: 4,
          fontSize: 10.5,
          fontFamily: "var(--font-mono)",
          whiteSpace: "pre-line",
          width: 210,
        },
      },
      {
        id: "n-momentum",
        position: { x: 485, y: 105 },
        data: {
          label: `3. MOMENTUM / RSI\nChg [${params.minPct || "any"}..${params.maxPct || "any"}]% · RSI <= ${params.maxRsi || "any"}\n→ ${stages.s3Count} passed`,
        },
        style: {
          background: "#111827",
          color: "#f8fafc",
          border: "1px solid #a855f7",
          borderRadius: 4,
          fontSize: 10.5,
          fontFamily: "var(--font-mono)",
          whiteSpace: "pre-line",
          width: 225,
        },
      },
      {
        id: "n-value",
        position: { x: 750, y: 35 },
        data: {
          label: `4. DIVIDEND / VALUE\nMin DY >= ${params.minDy || "0"}%\n→ ${stages.results.length} passed`,
        },
        style: {
          background: "#111827",
          color: "#f8fafc",
          border: "1px solid #10b981",
          borderRadius: 4,
          fontSize: 10.5,
          fontFamily: "var(--font-mono)",
          whiteSpace: "pre-line",
          width: 185,
        },
      },
      {
        id: "n-output",
        position: { x: 975, y: 80 },
        data: { label: `5. SIGNAL SINK\n${stages.results.length} CSE Matches` },
        style: {
          background: "#064e3b",
          color: "#ecfdf5",
          border: "1px solid #10b981",
          borderRadius: 4,
          fontSize: 11,
          fontWeight: 700,
          fontFamily: "var(--font-mono)",
          whiteSpace: "pre-line",
          width: 165,
        },
      },
    ],
    [stages, params]
  );

  const [nodes, setNodes, onNodesChange] = useNodesState<Node>(buildNodes());
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>(BASE_EDGES);

  // Sync live node labels when parameters or stock counts update while preserving user drag positions.
  useEffect(() => {
    const fresh = buildNodes();
    setNodes((prev) =>
      prev.map((n) => {
        const match = fresh.find((f) => f.id === n.id);
        return match ? { ...n, data: match.data } : n;
      })
    );
  }, [buildNodes, setNodes]);

  const onConnect = useCallback(
    (c: Connection) => setEdges((eds) => addEdge({ ...c, animated: true }, eds)),
    [setEdges]
  );

  const applyTemplate = (id: string) => {
    const found = TEMPLATES.find((t) => t.id === id);
    if (!found) return;
    setActiveTpl(id);
    setParams(found.params);
    setRanCount((c) => c + 1);
  };

  return (
    <div className="flex flex-col gap-2">
      {/* Top Pipeline Toolbar */}
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-2">
            <Workflow className="h-3.5 w-3.5 text-primary" />
            <CardTitle>Interactive Visual Node Editor (@xyflow/react)</CardTitle>
            <Badge variant="sky">{stages.results.length} SIGNALS MATCHED</Badge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {TEMPLATES.map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => applyTemplate(t.id)}
                className={cn(
                  "rounded-[2px] border px-2 py-1 font-mono text-[10.5px] transition-colors cursor-pointer",
                  activeTpl === t.id
                    ? "border-primary/60 bg-primary/15 text-primary font-semibold"
                    : "border-border bg-secondary/40 text-muted-foreground hover:text-foreground"
                )}
              >
                {t.name}
              </button>
            ))}
            <Button size="sm" variant="agent" onClick={() => setRanCount((c) => c + 1)}>
              <Play className="h-3 w-3" /> Execute
            </Button>
          </div>
        </CardHeader>

        {/* Parameter Controls + Save to PostgreSQL */}
        <div className="flex flex-wrap items-center gap-2 border-t border-border bg-muted/20 px-3 py-2 font-mono text-[10.5px]">
          <label className="flex items-center gap-1">
            Min T/O (M)
            <Input
              type="number"
              value={params.minTurnoverM}
              onChange={(e) => setParams((p) => ({ ...p, minTurnoverM: Number(e.target.value) || 0 }))}
              className="h-7 w-16 font-mono text-xs"
            />
          </label>
          <label className="flex items-center gap-1">
            Min Cap (B)
            <Input
              type="number"
              value={params.minMarketCapB}
              onChange={(e) => setParams((p) => ({ ...p, minMarketCapB: Number(e.target.value) || 0 }))}
              className="h-7 w-16 font-mono text-xs"
            />
          </label>
          <label className="flex items-center gap-1">
            Min Chg%
            <Input
              value={params.minPct}
              onChange={(e) => setParams((p) => ({ ...p, minPct: e.target.value }))}
              placeholder="any"
              className="h-7 w-16 font-mono text-xs"
            />
          </label>
          <label className="flex items-center gap-1">
            Max RSI
            <Input
              value={params.maxRsi}
              onChange={(e) => setParams((p) => ({ ...p, maxRsi: e.target.value }))}
              placeholder="any"
              className="h-7 w-16 font-mono text-xs"
            />
          </label>
          <label className="flex items-center gap-1">
            Min DY%
            <Input
              value={params.minDy}
              onChange={(e) => setParams((p) => ({ ...p, minDy: e.target.value }))}
              placeholder="0"
              className="h-7 w-16 font-mono text-xs"
            />
          </label>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (saveName.trim()) saveMut.mutate();
            }}
            className="ml-auto flex items-center gap-1.5"
          >
            <Input
              value={saveName}
              onChange={(e) => setSaveName(e.target.value)}
              placeholder="Save workflow name..."
              className="h-7 w-40 font-mono text-xs"
            />
            <Button size="sm" variant="outline" type="submit" disabled={!saveName.trim() || saveMut.isPending}>
              <Save className="h-3 w-3" /> Save Graph
            </Button>
          </form>
        </div>

        {/* Saved Workflows Pills */}
        {(savedQuery.data?.workflows || []).length > 0 && (
          <div className="flex flex-wrap items-center gap-1.5 border-t border-border px-3 py-1.5 font-mono text-[10px]">
            <span className="text-muted-foreground">SAVED GRAPHS:</span>
            {(savedQuery.data?.workflows || []).map((w) => (
              <div
                key={w.id}
                className="inline-flex items-center border border-sky-500/40 bg-sky-500/10 text-sky-600 dark:text-sky-400"
              >
                <button
                  type="button"
                  onClick={() => {
                    const g = w.graph as { params?: PipelineParams; nodes?: Node[]; edges?: Edge[] };
                    if (g?.params) setParams(g.params);
                    if (g?.nodes) setNodes(g.nodes);
                    if (g?.edges) setEdges(g.edges);
                  }}
                  className="px-2 py-0.5 hover:underline"
                >
                  {w.name}
                </button>
                <button
                  type="button"
                  onClick={() => delMut.mutate(w.id)}
                  className="border-l border-sky-500/30 px-1 py-0.5 hover:text-rose-500"
                >
                  <Trash2 className="h-2.5 w-2.5" />
                </button>
              </div>
            ))}
          </div>
        )}
      </Card>

      {/* Drag-and-Drop ReactFlow Canvas */}
      <Card className="overflow-hidden">
        <div className="h-[280px] w-full bg-[#090d14]">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            onNodesChange={onNodesChange}
            onEdgesChange={onEdgesChange}
            onConnect={onConnect}
            fitView
            proOptions={{ hideAttribution: true }}
          >
            <Background color="#334155" gap={18} />
            <Controls />
            <MiniMap
              nodeColor="#f59e0b"
              maskColor="rgba(9, 13, 20, 0.7)"
              style={{ background: "#0f172a" }}
            />
          </ReactFlow>
        </div>
      </Card>

      {/* Pipeline Output Signal Table */}
      <Card>
        <CardHeader>
          <CardTitle>Pipeline Output ({stages.results.length} CSE Equities)</CardTitle>
        </CardHeader>
        <div className="max-h-[340px] overflow-auto">
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-3 py-1.5">Symbol / Company</th>
                <th className="px-2 py-1.5 text-right">Price</th>
                <th className="px-2 py-1.5 text-right">Chg %</th>
                <th className="px-2 py-1.5 text-right">RSI-14</th>
                <th className="px-2 py-1.5 text-right">DY %</th>
                <th className="px-2 py-1.5 text-right">Turnover</th>
                <th className="px-3 py-1.5 text-right">Mkt Cap</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {stages.results.map((s) => (
                <tr
                  key={s.symbol}
                  onClick={() => onInspectStock(s.symbol)}
                  className="cursor-pointer hover:bg-muted/40"
                >
                  <td className="px-3 py-1.5">
                    <div className="font-semibold text-foreground">{s.shortSymbol}</div>
                    <div className="max-w-[200px] truncate font-sans text-[10px] text-muted-foreground">
                      {s.name}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 text-right font-semibold">{fmtNum(s.price)}</td>
                  <td className="px-2 py-1.5 text-right">
                    <span className={cn("border px-1.5 py-0.5 text-[10px] font-semibold", deltaBg(s.pct))}>
                      {fmtSign(s.pct)}%
                    </span>
                  </td>
                  <td className="px-2 py-1.5 text-right">
                    {s.rsi14 !== undefined ? s.rsi14.toFixed(0) : "—"}
                  </td>
                  <td className="px-2 py-1.5 text-right text-emerald-500">
                    {s.dividendYield !== undefined ? `${s.dividendYield.toFixed(2)}%` : "—"}
                  </td>
                  <td className="px-2 py-1.5 text-right">LKR {fmtCompact(s.turnover)}</td>
                  <td className="px-3 py-1.5 text-right">LKR {fmtCompact(s.marketCap)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
