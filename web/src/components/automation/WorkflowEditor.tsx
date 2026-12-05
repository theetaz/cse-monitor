import { memo, useCallback, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Background,
  Controls,
  Handle,
  Position,
  ReactFlow,
  addEdge,
  useEdgesState,
  useNodesState,
  type Connection,
  type Edge,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Download, FlaskConical, Play, Plus, Save, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { chartsApi } from "@/lib/api/charts";
import { portfolioApi } from "@/lib/api/portfolio";
import {
  quantApi,
  type NodeKind,
  type NodeLog,
  type NodeSpec,
  type Operand,
  type PresetRef,
  type Rule,
  type ScannerCatalog,
  type WfGraph,
  type Workflow,
  type WorkflowRun,
} from "@/lib/api/quant";
import { researchApi } from "@/lib/api/research";
import { fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { EmptyState, ErrorLine, selectClass, short } from "@/components/portfolio/common";
import { Field } from "@/components/quant/shared";
import { OperandEditor, RULE_TEMPLATES, RuleBuilder, describeOperand } from "./RuleBuilder";
import { currentLocale, t } from "@/lib/i18n";

type Params = Record<string, unknown>;
type NodeData = { kind: NodeKind; label: string; params: Params; log?: NodeLog; spec?: NodeSpec; summary: string };
type WfFlowNode = Node<NodeData, "wf">;

const GROUP_COLOR: Record<string, string> = {
  source: "#38bdf8",
  filter: "#f59e0b",
  transform: "#a78bfa",
  output: "#10b981",
};

const DEFAULT_PARAMS: Record<NodeKind, Params> = {
  "source.universe": { scope: "all" },
  "source.watchlist": { id: 0 },
  "source.portfolio": { id: 0 },
  "source.screener": { preset: "" },
  "source.symbols": { symbols: [] },
  "filter.rule": { rule: RULE_TEMPLATES[0].rule },
  "transform.rank": { by: { type: "indicator", field: "turnover" }, dir: "desc" },
  "transform.top": { n: 10 },
  "transform.combine": { mode: "union" },
  "output.watchlist": { id: 0, mode: "replace" },
  "output.alert": { push: true, channels: [] },
  "output.notification": {},
  "output.report": { title: "" },
};

const NEW_GRAPH: WfGraph = {
  version: 2,
  nodes: [
    { id: "src", kind: "source.universe", get label() { return t("workflows.scope.all"); }, params: { scope: "all" }, position: { x: 0, y: 60 } },
    { id: "rule", kind: "filter.rule", get label() { return t("workflows.def.rsiRebound"); }, params: { rule: RULE_TEMPLATES[0].rule }, position: { x: 230, y: 60 } },
    { id: "rank", kind: "transform.rank", get label() { return t("workflows.def.rankTurnover"); }, params: { by: { type: "indicator", field: "turnover" }, dir: "desc" }, position: { x: 460, y: 60 } },
    { id: "top", kind: "transform.top", get label() { return t("workflows.def.top10"); }, params: { n: 10 }, position: { x: 690, y: 60 } },
    { id: "report", kind: "output.report", get label() { return t("workflows.def.report"); }, params: { get title() { return t("workflows.def.rsiRebounds"); } }, position: { x: 920, y: 0 } },
    { id: "notify", kind: "output.notification", get label() { return t("workflows.def.inbox"); }, params: {}, position: { x: 920, y: 120 } },
  ],
  edges: [
    { source: "src", target: "rule" },
    { source: "rule", target: "rank" },
    { source: "rank", target: "top" },
    { source: "top", target: "report" },
    { source: "top", target: "notify" },
  ],
};

const when = (iso?: string) => (iso ? new Date(iso).toLocaleString(currentLocale(), { dateStyle: "medium", timeStyle: "short" }) : t("workflows.never"));

function summarise(kind: NodeKind, p: Params, catalog?: ScannerCatalog): string {
  switch (kind) {
    case "source.universe":
      return p.scope === "sector" ? t("workflows.sum.sector", { sector: String(p.sector ?? "?") }) : p.scope === "sl20" ? "S&P SL20" : t("workflows.scope.all");
    case "source.watchlist":
    case "source.portfolio":
    case "output.watchlist":
      return p.id ? `#${String(p.id)}${kind === "output.watchlist" ? ` · ${String(p.mode)}` : ""}` : t("workflows.sum.notSet");
    case "source.screener":
      return catalog?.presets.find((x) => x.id === p.preset)?.label ?? (p.preset ? String(p.preset) : t("workflows.sum.notSet"));
    case "source.symbols":
      return `${(p.symbols as string[] | undefined)?.length ?? 0} symbols`;
    case "filter.rule": {
      if (p.scannerId) return t("workflows.sum.savedRule", { scannerId: String(p.scannerId) });
      const r = p.rule as Rule | undefined;
      return r ? r.conditions.map((c) => `${describeOperand(c.left, catalog)} ${c.op.replace("_", " ")} ${describeOperand(c.right, catalog)}`).join(r.combine === "all" ? t("workflows.sum.and") : t("workflows.sum.or")) : t("workflows.sum.noRule");
    }
    case "transform.rank":
      return `${describeOperand(p.by as Operand, catalog)} ${p.dir === "asc" ? "↑" : "↓"}`;
    case "transform.top":
      return `first ${String(p.n ?? 10)}`;
    case "transform.combine":
      return String(p.mode ?? "union");
    case "output.alert":
      return p.push ? t("workflows.sum.inboxPushChannels") : t("workflows.sum.inboxChannels");
    case "output.notification":
      return t("workflows.sum.inboxOnly");
    case "output.report":
      return p.title ? String(p.title) : t("workflows.sum.runReport");
  }
}

const WfNodeView = memo(function WfNodeView({ data, selected }: NodeProps<WfFlowNode>) {
  const group = data.kind.split(".")[0];
  const color = GROUP_COLOR[group];
  const log = data.log;
  return (
    <div
      className={cn("w-[200px] rounded-[2px] border bg-card font-mono text-[10.5px] shadow-sm", selected ? "ring-1 ring-amber-500" : "")}
      style={{ borderColor: color }}
    >
      {group !== "source" && <Handle type="target" position={Position.Left} style={{ background: color }} />}
      <div className="flex items-center justify-between gap-1 border-b px-2 py-1" style={{ borderColor: `${color}55`, background: `${color}18` }}>
        <span className="truncate font-semibold text-foreground">{data.label}</span>
        <span className="shrink-0 text-[9px] uppercase" style={{ color }}>
          {group}
        </span>
      </div>
      <div className="line-clamp-2 px-2 py-1 text-[10px] leading-snug text-muted-foreground">{data.summary}</div>
      {log && (
        <div
          className={cn(
            "border-t px-2 py-0.5 text-[10px]",
            log.status === "failed" ? "border-rose-500/40 text-rose-500" : log.status === "skipped" ? "text-muted-foreground" : "text-emerald-600 dark:text-emerald-400"
          )}
          title={log.message}
        >{t("workflows.nodeLog", { status: log.status, in: log.in, out: log.out })}</div>
      )}
      {group !== "output" && <Handle type="source" position={Position.Right} style={{ background: color }} />}
    </div>
  );
});

const nodeTypes = { wf: WfNodeView };

function toFlow(g: WfGraph, catalog: ScannerCatalog | undefined, specs: NodeSpec[], logs?: NodeLog[]): { nodes: WfFlowNode[]; edges: Edge[] } {
  return {
    nodes: g.nodes.map((n, i) => {
      const spec = specs.find((s) => s.kind === n.kind);
      const params = (n.params as Params) ?? { ...DEFAULT_PARAMS[n.kind] };
      return {
        id: n.id,
        type: "wf",
        position: n.position ?? { x: i * 230, y: 60 },
        data: { kind: n.kind, label: n.label || spec?.label || n.kind, params, spec, summary: summarise(n.kind, params, catalog), log: logs?.find((l) => l.nodeId === n.id) },
      };
    }),
    edges: g.edges.map((e, i) => ({ id: e.id || `e${i}-${e.source}-${e.target}`, source: e.source, target: e.target, animated: true, style: { stroke: "#f59e0b" } })),
  };
}

function fromFlow(nodes: WfFlowNode[], edges: Edge[]): WfGraph {
  return {
    version: 2,
    nodes: nodes.map((n) => ({ id: n.id, kind: n.data.kind, label: n.data.label, params: n.data.params, position: { x: Math.round(n.position.x), y: Math.round(n.position.y) } })),
    edges: edges.map((e) => ({ id: e.id, source: e.source, target: e.target })),
  };
}

/** Server-side workflow editor: the graph drives the result (U14). */
export function WorkflowEditor({ catalog, onInspectStock }: { catalog: ScannerCatalog; onInspectStock: (s: string) => void }) {
  const qc = useQueryClient();
  const nodeCat = useQuery({ queryKey: ["workflow-catalog"], queryFn: quantApi.workflowCatalog, staleTime: 10 * 60_000 });
  const list = useQuery({ queryKey: ["workflows"], queryFn: quantApi.workflows, staleTime: 30_000 });
  const specs = useMemo(() => nodeCat.data?.nodes ?? [], [nodeCat.data]);
  const workflows = list.data?.workflows ?? [];

  const [current, setCurrent] = useState<Workflow | null>(null);
  const [name, setName] = useState("New workflow");
  const [schedule, setSchedule] = useState<Workflow["schedule"]>("manual");
  const [nodes, setNodes, onNodesChange] = useNodesState<WfFlowNode>([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([]);
  const [selId, setSelId] = useState<string | null>(null);
  const [lastRun, setLastRun] = useState<WorkflowRun | null>(null);
  const [dirty, setDirty] = useState(false);

  const open = useCallback(
    (w: Workflow | null, g: WfGraph = NEW_GRAPH) => {
      setCurrent(w);
      setName(w?.name ?? t("workflows.newWorkflow"));
      setSchedule(w?.schedule ?? "manual");
      const f = toFlow(w?.graph ?? g, catalog, specs);
      setNodes(f.nodes);
      setEdges(f.edges);
      setSelId(null);
      setLastRun(null);
      setDirty(false);
    },
    [catalog, specs, setNodes, setEdges]
  );

  // Open the first workflow (or a new one) once the lists load.
  const [booted, setBooted] = useState(false);
  useEffect(() => {
    if (booted || !list.data || !nodeCat.data) return;
    setBooted(true);
    open(workflows[0] ?? null);
  }, [booted, list.data, nodeCat.data, workflows, open]);

  const onConnect = useCallback(
    (c: Connection) => {
      setEdges((eds) => addEdge({ ...c, animated: true, style: { stroke: "#f59e0b" } }, eds));
      setDirty(true);
    },
    [setEdges]
  );

  const addNode = (spec: NodeSpec) => {
    const id = `${spec.kind.split(".")[1]}-${Date.now().toString(36)}`;
    const params = structuredClone(DEFAULT_PARAMS[spec.kind]);
    const maxX = nodes.reduce((m, n) => Math.max(m, n.position.x), -230);
    setNodes((ns) => [
      ...ns,
      { id, type: "wf", position: { x: maxX + 230, y: 60 + (ns.length % 3) * 40 }, data: { kind: spec.kind, label: spec.label, params, spec, summary: summarise(spec.kind, params, catalog) } },
    ]);
    setSelId(id);
    setDirty(true);
  };

  const updateNode = (id: string, patch: Partial<Pick<NodeData, "label" | "params">>) => {
    setNodes((ns) =>
      ns.map((n) => {
        if (n.id !== id) return n;
        const data = { ...n.data, ...patch };
        data.summary = summarise(data.kind, data.params, catalog);
        return { ...n, data };
      })
    );
    setDirty(true);
  };

  const removeNode = (id: string) => {
    setNodes((ns) => ns.filter((n) => n.id !== id));
    setEdges((es) => es.filter((e) => e.source !== id && e.target !== id));
    setSelId(null);
    setDirty(true);
  };

  const applyLog = (run: WorkflowRun) => {
    setNodes((ns) => ns.map((n) => ({ ...n, data: { ...n.data, log: run.log.find((l) => l.nodeId === n.id) } })));
  };

  const save = useMutation({
    mutationFn: () => quantApi.saveWorkflow({ name, graph: fromFlow(nodes, edges), schedule }, current?.id),
    onSuccess: (w) => {
      void qc.invalidateQueries({ queryKey: ["workflows"] });
      setCurrent(w);
      setDirty(false);
    },
  });
  const run = useMutation({
    mutationFn: async (dry: boolean) => {
      let id = current?.id;
      if (!id || dirty) {
        const w = await quantApi.saveWorkflow({ name, graph: fromFlow(nodes, edges), schedule }, current?.id);
        setCurrent(w);
        setDirty(false);
        id = w.id;
      }
      return quantApi.runWorkflow(id, dry);
    },
    onSuccess: (out) => {
      const r: WorkflowRun = { ...out.run, log: out.result.log, outputs: out.result.outputs, status: out.result.status === "ok" ? "ok" : "failed", error: out.result.error };
      setLastRun(r);
      applyLog(r);
      void qc.invalidateQueries({ queryKey: ["workflows"] });
      void qc.invalidateQueries({ queryKey: ["workflow-runs"] });
      void qc.invalidateQueries({ queryKey: ["watchlists"] });
    },
  });
  const del = useMutation({
    mutationFn: (id: number) => quantApi.deleteWorkflow(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["workflows"] });
      open(null);
    },
  });

  const selected = nodes.find((n) => n.id === selId);
  const groups = ["source", "filter", "transform", "output"] as const;

  if (nodeCat.isLoading || list.isLoading) return <Skeleton className="h-[560px] w-full" />;
  if (nodeCat.isError) return <Card className="p-3 font-mono text-xs text-rose-500">{(nodeCat.error as Error).message}</Card>;

  return (
    <div className="flex flex-col gap-2.5">
      <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[240px_minmax(0,1fr)_320px]">
        <Card>
          <CardHeader>
            <CardTitle>{t("workflows.tab.workflows")}</CardTitle>
            <Button size="xs" onClick={() => open(null)}>
              <Plus className="mr-1 h-3 w-3" />{" "}{t("workflows.new")}</Button>
          </CardHeader>
          <div className="flex-1 overflow-y-auto">
            <ErrorLine error={list.error} />
            {list.data && workflows.length === 0 && (
              <EmptyState className="m-2.5 min-h-[70px]">{list.data.personal ? t("workflows.noSaved") : t("workflows.savedPerSession")}</EmptyState>
            )}
            {workflows.map((w) => (
              <button
                key={w.id}
                type="button"
                onClick={() => open(w)}
                className={cn("block w-full border-b border-border/50 px-2.5 py-1.5 text-left font-mono text-[11px] hover:bg-accent/40", current?.id === w.id && "bg-amber-500/10")}
              >
                <div className="truncate font-semibold">{w.name}</div>
                <div className="text-[10px] text-muted-foreground">
                  {w.schedule === "after_close" ? t("workflows.afterClose") : t("workflows.manual")} · {w.lastStatus || t("workflows.notRun")} · {when(w.lastRunAt)}
                </div>
                {w.invalid && <div className="text-[10px] text-rose-500">{w.invalid}</div>}
              </button>
            ))}
          </div>
        </Card>

        <Card className="min-h-[520px]">
          <CardHeader>
            <Input className="h-6 max-w-[16rem] text-xs font-semibold" value={name} maxLength={60} onChange={(e) => (setName(e.target.value), setDirty(true))} />
            <div className="flex flex-wrap items-center gap-1.5">
              <label className="flex items-center gap-1 font-mono text-[10px] text-muted-foreground">
                <input type="checkbox" checked={schedule === "after_close"} onChange={(e) => (setSchedule(e.target.checked ? "after_close" : "manual"), setDirty(true))} />{t("workflows.afterClose1600")}</label>
              <Button size="xs" onClick={() => save.mutate()} disabled={save.isPending || !name.trim()}>
                <Save className="mr-1 h-3 w-3" /> {dirty ? t("workflows.saveDirty") : t("common.save")}
              </Button>
              <Button size="xs" title={t("workflows.testTitle")} onClick={() => run.mutate(true)} disabled={run.isPending}>
                <FlaskConical className="mr-1 h-3 w-3" />{" "}{t("workflows.test")}</Button>
              <Button variant="default" size="xs" onClick={() => run.mutate(false)} disabled={run.isPending}>
                <Play className="mr-1 h-3 w-3" /> {run.isPending ? t("workflows.running") : t("workflows.run")}
              </Button>
              {current && (
                <Button size="xs" variant="ghost" className="text-rose-500" title={t("workflows.deleteWorkflow")} onClick={() => del.mutate(current.id)} disabled={del.isPending}>
                  <Trash2 className="h-3 w-3" />
                </Button>
              )}
            </div>
          </CardHeader>
          <div className="flex flex-wrap gap-x-3 gap-y-1 border-b border-border px-2.5 py-1 font-mono text-[10px]">
            {groups.map((g) => (
              <div key={g} className="flex flex-wrap items-center gap-1">
                <span className="uppercase" style={{ color: GROUP_COLOR[g] }}>
                  {g}
                </span>
                {specs
                  .filter((s) => s.group === g)
                  .map((s) => (
                    <button
                      key={s.kind}
                      type="button"
                      title={s.description}
                      onClick={() => addNode(s)}
                      className="border border-border px-1.5 py-0.5 text-muted-foreground hover:border-amber-500/60 hover:text-foreground"
                    >
                      + {s.label}
                    </button>
                  ))}
              </div>
            ))}
          </div>
          <div className="relative min-h-[440px] flex-1">
            <ReactFlow<WfFlowNode, Edge>
              nodes={nodes}
              edges={edges}
              nodeTypes={nodeTypes}
              onNodesChange={(c) => {
                onNodesChange(c);
                if (c.toArray().some((x) => x.type === "position" || x.type === "remove")) setDirty(true);
              }}
              onEdgesChange={(c) => {
                onEdgesChange(c);
                if (c.toArray().some((x) => x.type === "remove")) setDirty(true);
              }}
              onConnect={onConnect}
              onNodeClick={(_, n) => setSelId(n.id)}
              onPaneClick={() => setSelId(null)}
              fitView
              fitViewOptions={{ padding: 0.15 }}
              forceColorMode={typeof document !== "undefined" && document.documentElement.classList.contains("dark") ? "dark" : "light"}
              proOptions={{ hideAttribution: true }}
              deleteKeyCode={["Delete", "Backspace"]}
            >
              <Background gap={16} size={1} />
              <Controls showInteractive={false} />
            </ReactFlow>
          </div>
          <ErrorLine error={save.error ?? run.error ?? del.error} />
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{selected ? t("workflows.node") : t("workflows.howItWorks")}</CardTitle>
            {selected && (
              <Button size="xs" variant="ghost" className="text-rose-500" onClick={() => removeNode(selected.id)}>
                <Trash2 className="h-3 w-3" />
              </Button>
            )}
          </CardHeader>
          <div className="flex-1 overflow-y-auto p-2.5">
            {selected ? (
              <NodeForm
                key={selected.id}
                node={selected}
                catalog={catalog}
                presets={nodeCat.data?.presets ?? []}
                onChange={(patch) => updateNode(selected.id, patch)}
              />
            ) : (
              <div className="space-y-2 font-mono text-[10.5px] leading-relaxed text-muted-foreground">
                <p>{t("workflows.help.graph")}</p>
                <p>
                  <span className="text-foreground">{t("workflows.test")}</span>{" "}{t("workflows.help.test")}{" "}<span className="text-foreground">{t("workflows.run")}</span>{" "}{t("workflows.help.run")}</p>
                <p>{t("workflows.help.notAdvice")}</p>
              </div>
            )}
          </div>
        </Card>
      </div>
      <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[minmax(0,1fr)_420px]">
        <RunView run={lastRun} onInspectStock={onInspectStock} />
        <RunHistory workflow={current} onOpen={(r) => (setLastRun(r), applyLog(r))} />
      </div>
    </div>
  );
}

function NodeForm({
  node,
  catalog,
  presets,
  onChange,
}: {
  node: WfFlowNode;
  catalog: ScannerCatalog;
  presets: PresetRef[];
  onChange: (patch: Partial<Pick<NodeData, "label" | "params">>) => void;
}) {
  const { kind, params: p } = node.data;
  const set = (patch: Params) => onChange({ params: { ...p, ...patch } });
  const needsWatchlists = kind === "source.watchlist" || kind === "output.watchlist";
  const watchlists = useQuery({ queryKey: ["watchlists"], queryFn: researchApi.watchlists, staleTime: 60_000, enabled: needsWatchlists });
  const portfolios = useQuery({ queryKey: ["portfolios"], queryFn: portfolioApi.list, staleTime: 30_000, enabled: kind === "source.portfolio" });
  const indices = useQuery({ queryKey: ["chart-indices"], queryFn: chartsApi.indices, staleTime: 10 * 60_000, enabled: kind === "source.universe" });
  const rules = useQuery({ queryKey: ["scanner-rules"], queryFn: quantApi.scannerRules, staleTime: 30_000, enabled: kind === "filter.rule" });
  const [symText, setSymText] = useState(((p.symbols as string[]) ?? []).map(short).join(", "));

  return (
    <div className="space-y-2">
      <div className="font-mono text-[10px] text-muted-foreground">{node.data.spec?.description}</div>
      <Field label={t("workflows.f.label")}>
        <Input className="h-7 text-xs" value={node.data.label} maxLength={40} onChange={(e) => onChange({ label: e.target.value })} />
      </Field>
      {kind === "source.universe" && (
        <>
          <Field label={t("workflows.f.scope")}>
            <select className={selectClass} value={String(p.scope ?? "all")} onChange={(e) => set({ scope: e.target.value })}>
              <option value="all">{t("workflows.scope.all")}</option>
              <option value="sl20">S&amp;P SL20</option>
              <option value="sector">{t("workflows.scope.sector")}</option>
            </select>
          </Field>
          {p.scope === "sector" && (
            <Field label={t("common.sector")}>
              <select className={selectClass} value={String(p.sector ?? "")} onChange={(e) => set({ sector: e.target.value })}>
                <option value="">{t("workflows.f.pickSector")}</option>
                {(indices.data?.indices ?? [])
                  .filter((i) => i.kind === "sector")
                  .map((i) => (
                    <option key={i.code} value={i.name}>
                      {i.name}
                    </option>
                  ))}
              </select>
            </Field>
          )}
        </>
      )}
      {needsWatchlists && (
        <Field label={t("common.watchlist")}>
          <select className={selectClass} value={String(p.id ?? 0)} onChange={(e) => set({ id: Number(e.target.value) })}>
            <option value={0}>{watchlists.isLoading ? t("common.loading") : t("workflows.f.pickWatchlist")}</option>
            {(watchlists.data?.watchlists ?? []).map((w) => (
              <option key={w.id} value={w.id}>
                {w.name} ({w.symbols.length})
              </option>
            ))}
          </select>
        </Field>
      )}
      {kind === "output.watchlist" && (
        <Field label={t("workflows.f.mode")}>
          <select className={selectClass} value={String(p.mode ?? "replace")} onChange={(e) => set({ mode: e.target.value })}>
            <option value="replace">{t("workflows.f.replace")}</option>
            <option value="add">{t("workflows.f.addTo")}</option>
          </select>
        </Field>
      )}
      {kind === "source.portfolio" && (
        <Field label={t("workflows.f.portfolio")}>
          <select className={selectClass} value={String(p.id ?? 0)} onChange={(e) => set({ id: Number(e.target.value) })}>
            <option value={0}>{portfolios.isLoading ? t("common.loading") : t("workflows.f.pickPortfolio")}</option>
            {(portfolios.data?.portfolios ?? []).map((x) => (
              <option key={x.id} value={x.id}>
                {x.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      {kind === "source.screener" && (
        <Field label={t("workflows.f.preset")}>
          <select className={selectClass} value={String(p.preset ?? "")} onChange={(e) => set({ preset: e.target.value })}>
            <option value="">{t("workflows.f.pickPreset")}</option>
            {presets.map((x) => (
              <option key={x.id} value={x.id} title={x.description}>
                {x.label}
              </option>
            ))}
          </select>
        </Field>
      )}
      {kind === "source.symbols" && (
        <Field label={t("workflows.f.symbols")}>
          <textarea
            className="h-20 w-full resize-none rounded-[2px] border border-input bg-background px-2 py-1 font-mono text-[11px] uppercase outline-none focus:border-primary"
            value={symText}
            onChange={(e) => {
              setSymText(e.target.value);
              set({
                symbols: e.target.value
                  .split(/[\s,]+/)
                  .map((x) => x.trim().toUpperCase())
                  .filter(Boolean)
                  .map((x) => (x.includes(".") ? x : `${x}.N0000`)),
              });
            }}
            placeholder="JKH, COMB, HNB"
          />
        </Field>
      )}
      {kind === "filter.rule" && (
        <>
          <Field label={t("workflows.rule")}>
            <select
              className={selectClass}
              value={String(p.scannerId ?? 0)}
              onChange={(e) => {
                const id = Number(e.target.value);
                onChange({ params: id ? { scannerId: id } : { rule: RULE_TEMPLATES[0].rule } });
              }}
            >
              <option value={0}>{t("workflows.f.inlineRule")}</option>
              {(rules.data?.rules ?? []).map((r) => (
                <option key={r.id} value={r.id}>{t("workflows.f.saved", { name: r.name })}</option>
              ))}
            </select>
          </Field>
          {!p.scannerId && <RuleBuilder value={(p.rule as Rule) ?? RULE_TEMPLATES[0].rule} onChange={(r) => set({ rule: r })} catalog={catalog} />}
        </>
      )}
      {kind === "transform.rank" && (
        <>
          <Field label={t("workflows.f.rankBy")}>
            <OperandEditor value={(p.by as Operand) ?? { type: "indicator", field: "turnover" }} onChange={(o) => set({ by: o })} catalog={catalog} />
          </Field>
          <Field label={t("workflows.f.order")}>
            <select className={selectClass} value={String(p.dir ?? "desc")} onChange={(e) => set({ dir: e.target.value })}>
              <option value="desc">{t("workflows.f.highest")}</option>
              <option value="asc">{t("workflows.f.lowest")}</option>
            </select>
          </Field>
        </>
      )}
      {kind === "transform.top" && (
        <Field label={t("workflows.f.keepN")}>
          <Input type="number" className="h-7 text-xs" min={1} max={200} value={Number(p.n ?? 10)} onChange={(e) => set({ n: Number(e.target.value) })} />
        </Field>
      )}
      {kind === "transform.combine" && (
        <Field label={t("workflows.f.combine")}>
          <select className={selectClass} value={String(p.mode ?? "union")} onChange={(e) => set({ mode: e.target.value })}>
            <option value="union">{t("workflows.f.union")}</option>
            <option value="intersect">{t("workflows.f.intersection")}</option>
          </select>
        </Field>
      )}
      {kind === "output.alert" && (
        <label className="flex items-center gap-2 font-mono text-[10.5px]">
          <input type="checkbox" checked={Boolean(p.push)} onChange={(e) => set({ push: e.target.checked })} />{t("workflows.f.webPush")}</label>
      )}
      {kind === "output.report" && (
        <Field label={t("workflows.f.reportTitle")}>
          <Input className="h-7 text-xs" value={String(p.title ?? "")} maxLength={80} onChange={(e) => set({ title: e.target.value })} />
        </Field>
      )}
    </div>
  );
}

function RunView({ run, onInspectStock }: { run: WorkflowRun | null; onInspectStock: (s: string) => void }) {
  if (!run) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>{t("workflows.lastRun")}</CardTitle>
        </CardHeader>
        <EmptyState className="m-2.5 min-h-[160px] flex-1">{t("workflows.lastRunEmpty")}</EmptyState>
      </Card>
    );
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("workflows.runTitle", { id: run.id, trigger: run.dryRun ? t("workflows.testLower") : run.trigger })}</CardTitle>
        <div className="flex items-center gap-2 font-mono text-[10px]">
          <span className={run.status === "ok" ? "text-emerald-600 dark:text-emerald-400" : "text-rose-500"}>{run.status}</span>
          <span className="text-muted-foreground">{t("workflows.scanDate", { date: run.asOf ?? "n/a" })}</span>
          <a className="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground" href={quantApi.workflowReportUrl(run.id)} download>
            <Download className="h-3 w-3" /> CSV
          </a>
        </div>
      </CardHeader>
      {run.error && <div className="border-b border-border px-2.5 py-1 font-mono text-[10.5px] text-rose-500">{run.error}</div>}
      <div className="grid flex-1 grid-cols-1 gap-0 lg:grid-cols-2">
        <div className="border-border lg:border-r">
          <div className="px-2.5 py-1 font-mono text-[10px] uppercase text-muted-foreground">{t("workflows.outputs")}</div>
          {(run.outputs ?? []).length === 0 && <div className="px-2.5 pb-2 font-mono text-[10.5px] text-muted-foreground">{t("workflows.noOutputs")}</div>}
          {(run.outputs ?? []).map((o) => (
            <div key={o.nodeId} className="border-t border-border/60 px-2.5 py-1.5 font-mono text-[11px]">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold">{o.title || o.label}</span>
                <span className={cn("text-[10px]", o.applied ? "text-emerald-600 dark:text-emerald-400" : "text-muted-foreground")}>
                  {o.applied ? t("workflows.applied") : run.dryRun ? t("workflows.dryRun") : t("workflows.notApplied")} · {o.items.length}
                </span>
              </div>
              {o.message && <div className="text-[10px] text-muted-foreground">{o.message}</div>}
              <div className="mt-1 flex flex-wrap gap-1">
                {o.items.slice(0, 40).map((it) => (
                  <button
                    key={it.symbol}
                    type="button"
                    onClick={() => onInspectStock(it.symbol)}
                    className="border border-border px-1 py-0.5 text-[10px] hover:border-amber-500/60"
                    title={(it.values ?? []).map((v) => `${v.label}: ${v.value === null ? "n/a" : fmtNum(v.value, 2)}`).join("\n")}
                  >
                    {short(it.symbol)}
                  </button>
                ))}
                {o.items.length > 40 && <span className="text-[10px] text-muted-foreground">+{o.items.length - 40} more</span>}
              </div>
            </div>
          ))}
        </div>
        <div>
          <div className="px-2.5 py-1 font-mono text-[10px] uppercase text-muted-foreground">{t("workflows.log")}</div>
          <table className="w-full font-mono text-[10.5px] tabular">
            <tbody>
              {run.log.map((l) => (
                <tr key={l.nodeId} className="border-t border-border/60 align-top">
                  <td className="px-2.5 py-1">{l.label}</td>
                  <td className={cn("px-2 py-1", l.status === "failed" ? "text-rose-500" : l.status === "ok" ? "text-emerald-600 dark:text-emerald-400" : "text-muted-foreground")}>{l.status}</td>
                  <td className="px-2 py-1 text-right">
                    {l.in}→{l.out}
                  </td>
                  <td className="px-2 py-1 text-right text-muted-foreground">{l.ms}ms</td>
                  <td className="px-2.5 py-1 text-[10px] text-muted-foreground">{l.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </Card>
  );
}

function RunHistory({ workflow, onOpen }: { workflow: Workflow | null; onOpen: (r: WorkflowRun) => void }) {
  const runs = useQuery({
    queryKey: ["workflow-runs", workflow?.id],
    queryFn: () => quantApi.workflowRuns(workflow!.id),
    enabled: !!workflow,
    staleTime: 30_000,
  });
  const open = useMutation({ mutationFn: (id: number) => quantApi.workflowRun(id), onSuccess: onOpen });
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("workflows.runHistory")}</CardTitle>
      </CardHeader>
      {!workflow ? (
        <EmptyState className="m-2.5 min-h-[120px] flex-1">{t("workflows.saveForHistory")}</EmptyState>
      ) : runs.isLoading ? (
        <Skeleton className="m-2.5 h-20" />
      ) : (runs.data?.runs.length ?? 0) === 0 ? (
        <EmptyState className="m-2.5 min-h-[120px] flex-1">{t("workflows.noRuns")}</EmptyState>
      ) : (
        <div className="relative min-h-[180px] flex-1">
          <div className="absolute inset-0 overflow-auto">
          <table className="w-full font-mono text-[11px] tabular">
            <thead className="sticky top-0 bg-card">
              <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1 text-left font-normal">{t("workflows.started")}</th>
                <th className="px-2 py-1 text-left font-normal">{t("workflows.trigger")}</th>
                <th className="px-2 py-1 text-left font-normal">{t("common.status")}</th>
                <th className="px-2.5 py-1 text-left font-normal">{t("workflows.scanDateCol")}</th>
              </tr>
            </thead>
            <tbody>
              {runs.data!.runs.map((r) => (
                <tr key={r.id} className="cursor-pointer border-b border-border/50 hover:bg-accent/30" onClick={() => open.mutate(r.id)}>
                  <td className="px-2.5 py-1">{when(r.startedAt)}</td>
                  <td className="px-2 py-1 text-muted-foreground">{r.dryRun ? t("workflows.testLower") : r.trigger}</td>
                  <td className={cn("px-2 py-1", r.status === "ok" ? "text-emerald-600 dark:text-emerald-400" : r.status === "failed" ? "text-rose-500" : "text-muted-foreground")} title={r.error}>
                    {r.status}
                  </td>
                  <td className="px-2.5 py-1">{r.asOf ?? "n/a"}</td>
                </tr>
              ))}
            </tbody>
          </table>
          </div>
        </div>
      )}
      <ErrorLine error={runs.error ?? open.error} />
    </Card>
  );
}
