import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Play, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { quantApi, type Rule, type ScanResult, type ScannerCatalog, type ScannerRule, type ScanUniverse } from "@/lib/api/quant";
import { fmtCompact, fmtNum } from "@/lib/format";
import { cn } from "@/lib/utils";
import { EmptyState, ErrorLine, short } from "@/components/portfolio/common";
import { Assumptions, Field, UniversePicker, cleanUniverse, signed, tone } from "@/components/quant/shared";
import { RULE_TEMPLATES, RuleBuilder } from "./RuleBuilder";

const when = (iso?: string) => (iso ? new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" }) : "never");

/** End-of-day technical scanner: build rules, run them, save and schedule them (S13). */
export function ScannerTab({ catalog, onInspectStock }: { catalog: ScannerCatalog; onInspectStock: (s: string) => void }) {
  const qc = useQueryClient();
  const rulesQ = useQuery({ queryKey: ["scanner-rules"], queryFn: quantApi.scannerRules, staleTime: 30_000 });
  const rules = rulesQ.data?.rules ?? [];
  const [rule, setRule] = useState<Rule>(RULE_TEMPLATES[0].rule);
  const [universe, setUniverse] = useState<ScanUniverse>({ scope: "all" });
  const [editing, setEditing] = useState<ScannerRule | null>(null);
  const [name, setName] = useState("");
  const [schedule, setSchedule] = useState<"manual" | "after_close">("after_close");
  const [alert, setAlert] = useState(true);
  const [push, setPush] = useState(true);
  const [result, setResult] = useState<{ res: ScanResult; label: string } | null>(null);

  const load = (r: ScannerRule) => {
    setEditing(r);
    setRule(r.rule);
    setUniverse(r.universe);
    setName(r.name);
    setSchedule(r.schedule);
    setAlert(r.alert);
    setPush(r.push);
  };
  const reset = () => {
    setEditing(null);
    setName("");
  };

  const scan = useMutation({
    mutationFn: () => quantApi.scan(rule, cleanUniverse(universe)),
    onSuccess: (res) => setResult({ res, label: "Ad hoc scan" }),
  });
  const save = useMutation({
    mutationFn: () => quantApi.saveScannerRule({ name, rule, universe: cleanUniverse(universe), schedule, alert, push, channels: editing?.channels ?? [] }, editing?.id),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["scanner-rules"] });
      setEditing(r);
    },
  });
  const runSaved = useMutation({
    mutationFn: (id: number) => quantApi.runScannerRule(id),
    onSuccess: (out, id) => {
      setResult({ res: out.result, label: rules.find((r) => r.id === id)?.name ?? "Saved rule" });
      void qc.invalidateQueries({ queryKey: ["scanner-rules"] });
      void qc.invalidateQueries({ queryKey: ["scanner-runs", id] });
    },
  });
  const del = useMutation({
    mutationFn: (id: number) => quantApi.deleteScannerRule(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["scanner-rules"] });
      reset();
    },
  });

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[400px_minmax(0,1fr)]">
      <div className="flex min-w-0 flex-col gap-2.5">
        <Card>
          <CardHeader>
            <CardTitle>{editing ? `Rule: ${editing.name}` : "Rule"}</CardTitle>
            <select
              className="h-6 rounded-[2px] border border-input bg-background px-1 font-mono text-[10.5px]"
              value=""
              onChange={(e) => {
                const t = RULE_TEMPLATES.find((x) => x.id === e.target.value);
                if (t) setRule(t.rule);
              }}
            >
              <option value="">Templates…</option>
              {RULE_TEMPLATES.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.label}
                </option>
              ))}
            </select>
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <RuleBuilder value={rule} onChange={setRule} catalog={catalog} />
            <UniversePicker value={universe} onChange={setUniverse} />
            <Button variant="default" size="sm" className="w-full" onClick={() => scan.mutate()} disabled={scan.isPending}>
              <Play className="mr-1 h-3 w-3" /> {scan.isPending ? "Scanning…" : "Scan latest session"}
            </Button>
            <ErrorLine error={scan.error} />
          </div>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{editing ? "Saved rule" : "Save & schedule"}</CardTitle>
            {editing && (
              <Button size="xs" variant="ghost" onClick={reset}>
                New
              </Button>
            )}
          </CardHeader>
          <div className="space-y-2 p-2.5">
            <Field label="Name">
              <Input className="h-7 text-xs" value={name} maxLength={60} onChange={(e) => setName(e.target.value)} placeholder="RSI rebound" />
            </Field>
            <div className="grid grid-cols-2 gap-2 font-mono text-[10.5px]">
              <label className="flex items-center gap-1.5">
                <input type="checkbox" checked={schedule === "after_close"} onChange={(e) => setSchedule(e.target.checked ? "after_close" : "manual")} />
                Run after each close (16:00)
              </label>
              <label className={cn("flex items-center gap-1.5", schedule !== "after_close" && "opacity-50")}>
                <input type="checkbox" checked={alert} disabled={schedule !== "after_close"} onChange={(e) => setAlert(e.target.checked)} />
                Alert on new matches
              </label>
              <label className={cn("flex items-center gap-1.5", (!alert || schedule !== "after_close") && "opacity-50")}>
                <input type="checkbox" checked={push} disabled={!alert || schedule !== "after_close"} onChange={(e) => setPush(e.target.checked)} />
                Push to my devices
              </label>
            </div>
            <Button size="sm" className="w-full" onClick={() => save.mutate()} disabled={save.isPending || !name.trim()}>
              {save.isPending ? "Saving…" : editing ? "Save changes" : "Save rule"}
            </Button>
            <ErrorLine error={save.error} />
            <p className="font-mono text-[10px] leading-relaxed text-muted-foreground">
              Scheduled rules run once per trading day on the stored daily bars. Alerts go to the notification inbox (and push or linked channels)
              only for stocks that did not match the previous session.
            </p>
          </div>
        </Card>
        <Card className="flex-1">
          <CardHeader>
            <CardTitle>Saved rules</CardTitle>
            <span className="font-mono text-[10px] text-muted-foreground">{rules.length}</span>
          </CardHeader>
          <div className="min-h-[80px]">
            {rulesQ.isLoading && <Skeleton className="m-2.5 h-14" />}
            <ErrorLine error={rulesQ.error ?? runSaved.error ?? del.error} />
            {rulesQ.data && rules.length === 0 && <EmptyState className="m-2.5 min-h-[70px]">No saved rules yet.</EmptyState>}
            {rules.map((r) => (
              <div key={r.id} className={cn("flex items-center gap-2 border-b border-border/50 px-2.5 py-1.5 font-mono text-[11px]", editing?.id === r.id && "bg-amber-500/10")}>
                <button type="button" className="min-w-0 flex-1 text-left" onClick={() => load(r)}>
                  <div className="truncate font-semibold">{r.name}</div>
                  <div className="text-[10px] text-muted-foreground">
                    {r.schedule === "after_close" ? `after close${r.alert ? " · alerts" : ""}` : "manual"} · last {when(r.lastRunAt)}
                    {r.lastMatched !== undefined && ` · ${r.lastMatched} matched`}
                  </div>
                </button>
                <Button size="xs" title="Run now" onClick={() => runSaved.mutate(r.id)} disabled={runSaved.isPending}>
                  <Play className="h-3 w-3" />
                </Button>
                <Button size="xs" variant="ghost" title="Delete" className="text-rose-500" onClick={() => del.mutate(r.id)} disabled={del.isPending}>
                  <Trash2 className="h-3 w-3" />
                </Button>
              </div>
            ))}
          </div>
        </Card>
      </div>
      <div className="flex min-w-0 flex-col gap-2.5">
        {scan.isPending || runSaved.isPending ? (
          <Skeleton className="h-[420px] w-full" />
        ) : result ? (
          <ScanResultCard result={result.res} label={result.label} onInspectStock={onInspectStock} />
        ) : (
          <Card className="flex-1">
            <EmptyState className="m-2.5 min-h-[300px] flex-1">
              Build a rule over technical indicators and screener metrics, then scan the latest stored session. Matches list here with the values that
              triggered them.
            </EmptyState>
          </Card>
        )}
        {editing && <RunHistory rule={editing} onShow={(res, label) => setResult({ res, label })} />}
      </div>
    </div>
  );
}

function ScanResultCard({ result, label, onInspectStock }: { result: ScanResult; label: string; onInspectStock: (s: string) => void }) {
  const cols = result.hits[0]?.values.map((v) => v.label) ?? [];
  return (
    <Card className="flex-1">
      <CardHeader>
        <CardTitle>
          {label}: {result.matched} match{result.matched === 1 ? "" : "es"}
        </CardTitle>
        <span className="font-mono text-[10px] text-muted-foreground">
          {result.asOf || "n/a"} · universe {result.universe} · evaluated {result.evaluated} · no trade {result.stale} · short history {result.noHistory}
        </span>
      </CardHeader>
      <div className="border-b border-border px-2.5 py-1 font-mono text-[10.5px] text-muted-foreground">{result.rule}</div>
      {result.hits.length === 0 ? (
        <EmptyState className="m-2.5 min-h-[160px] flex-1">No stock matched on {result.asOf || "the latest session"}.</EmptyState>
      ) : (
        <div className="relative min-h-[320px] flex-1">
          <div className="absolute inset-0 overflow-auto">
          <table className="w-full font-mono text-[11px] tabular">
            <thead className="sticky top-0 bg-card">
              <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1 text-left font-normal">Stock</th>
                <th className="px-2 py-1 text-right font-normal">Close</th>
                <th className="px-2 py-1 text-right font-normal">Chg</th>
                <th className="px-2 py-1 text-right font-normal">Volume</th>
                {cols.map((c) => (
                  <th key={c} className="px-2 py-1 text-right font-normal">
                    {c}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {result.hits.map((h) => (
                <tr key={h.symbol} className="border-b border-border/50 hover:bg-accent/30">
                  <td className="px-2.5 py-1">
                    <button type="button" className="cursor-pointer text-left hover:text-primary" onClick={() => onInspectStock(h.symbol)}>
                      <span className="font-semibold">{short(h.symbol)}</span>
                      {h.name && <span className="ml-1.5 font-sans text-[10px] text-muted-foreground">{h.name}</span>}
                    </button>
                  </td>
                  <td className="px-2 py-1 text-right">{fmtNum(h.close, 2)}</td>
                  <td className={cn("px-2 py-1 text-right", tone(h.changePct))}>{signed(h.changePct)}</td>
                  <td className="px-2 py-1 text-right">{fmtCompact(h.volume)}</td>
                  {h.values.map((v, i) => (
                    <td key={i} className="px-2 py-1 text-right">
                      {v.value === null ? "n/a" : fmtNum(v.value, Math.abs(v.value) >= 1000 ? 0 : 2)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          </div>
        </div>
      )}
      <Assumptions title="Notes" items={result.notes} />
    </Card>
  );
}

function RunHistory({ rule, onShow }: { rule: ScannerRule; onShow: (r: ScanResult, label: string) => void }) {
  const runs = useQuery({ queryKey: ["scanner-runs", rule.id], queryFn: () => quantApi.scannerRuns(rule.id), staleTime: 30_000 });
  const open = useMutation({
    mutationFn: (id: number) => quantApi.scannerRun(id),
    onSuccess: (run) => run.result && onShow(run.result, `${rule.name} · ${run.asOf ?? ""}`),
  });
  return (
    <Card>
      <CardHeader>
        <CardTitle>Run history: {rule.name}</CardTitle>
      </CardHeader>
      {runs.isLoading ? (
        <Skeleton className="m-2.5 h-16" />
      ) : (runs.data?.runs.length ?? 0) === 0 ? (
        <EmptyState className="m-2.5 min-h-[60px]">No runs yet.</EmptyState>
      ) : (
        <div className="max-h-[200px] overflow-auto">
          <table className="w-full font-mono text-[11px] tabular">
            <thead className="sticky top-0 bg-card">
              <tr className="border-b border-border text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1 text-left font-normal">Run</th>
                <th className="px-2 py-1 text-left font-normal">Trigger</th>
                <th className="px-2 py-1 text-left font-normal">Session</th>
                <th className="px-2 py-1 text-right font-normal">Matched</th>
                <th className="px-2 py-1 text-left font-normal">New</th>
                <th className="px-2.5 py-1 text-right font-normal">Alerted</th>
              </tr>
            </thead>
            <tbody>
              {runs.data!.runs.map((r) => (
                <tr key={r.id} className="cursor-pointer border-b border-border/50 hover:bg-accent/30" onClick={() => open.mutate(r.id)}>
                  <td className="px-2.5 py-1">{when(r.createdAt)}</td>
                  <td className="px-2 py-1 text-muted-foreground">{r.trigger}</td>
                  <td className="px-2 py-1">{r.asOf ?? "n/a"}</td>
                  <td className="px-2 py-1 text-right">
                    {r.matched}/{r.evaluated}
                  </td>
                  <td className="max-w-[16rem] truncate px-2 py-1" title={r.newSymbols.join(", ")}>
                    {r.newSymbols.length ? r.newSymbols.map(short).join(", ") : "–"}
                  </td>
                  <td className="px-2.5 py-1 text-right">{r.alerted ? "yes" : "–"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <ErrorLine error={runs.error ?? open.error} />
    </Card>
  );
}
