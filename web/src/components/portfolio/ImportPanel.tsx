import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Download, FileUp, RotateCcw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { IMPORT_FORMATS, portfolioApi, type ImportPreview } from "@/lib/api/portfolio";
import { fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, ErrorLine, fieldLabel, invalidateBooks, selectClass, short } from "./common";

const STATUS_STYLE: Record<string, string> = {
  new: "text-emerald-600 dark:text-emerald-400",
  update: "text-amber-600 dark:text-amber-400",
  duplicate: "text-muted-foreground",
  add: "text-emerald-600 dark:text-emerald-400",
  increase: "text-emerald-600 dark:text-emerald-400",
  decrease: "text-rose-600 dark:text-rose-400",
  remove: "text-rose-600 dark:text-rose-400",
  unchanged: "text-muted-foreground",
};

const today = () => new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Colombo" });

/**
 * Broker file import: parse, show what would change (new, already imported,
 * updated order fills; or a holdings diff), then apply on confirmation.
 */
export function ImportPanel({ portfolioId, portfolioName }: { portfolioId: number; portfolioName: string }) {
  const qc = useQueryClient();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [format, setFormat] = useState("auto");
  const [syncDate, setSyncDate] = useState(today());
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [result, setResult] = useState<ImportPreview | null>(null);

  const doPreview = useMutation({
    mutationFn: ({ f, fmt }: { f: File; fmt: string }) => portfolioApi.importPreview(portfolioId, f, fmt),
    onSuccess: (p) => {
      setPreview(p);
      setResult(null);
    },
  });
  const doApply = useMutation({
    mutationFn: () => portfolioApi.importApply(portfolioId, file!, format, preview?.kind === "holdings" ? syncDate : undefined),
    onSuccess: (r) => {
      setResult(r);
      setPreview(null);
      invalidateBooks(qc);
    },
  });

  const pick = (f: File | null) => {
    setFile(f);
    setPreview(null);
    setResult(null);
    if (f) doPreview.mutate({ f, fmt: format });
  };
  const reset = () => {
    pick(null);
    if (input.current) input.current.value = "";
  };

  const c = preview?.counts ?? {};
  const changes = preview
    ? preview.kind === "trades"
      ? (c.new ?? 0) + (c.update ?? 0)
      : (c.add ?? 0) + (c.increase ?? 0) + (c.decrease ?? 0) + (c.remove ?? 0)
    : 0;

  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[320px_minmax(0,1fr)]">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <FileUp className="h-3.5 w-3.5 text-amber-500" />
            <CardTitle>Import into “{portfolioName}”</CardTitle>
          </div>
        </CardHeader>
        <div className="space-y-2.5 p-2.5">
          <div>
            <label className={fieldLabel}>File format</label>
            <select
              value={format}
              onChange={(e) => {
                setFormat(e.target.value);
                if (file) doPreview.mutate({ f: file, fmt: e.target.value });
              }}
              className={selectClass}
            >
              {IMPORT_FORMATS.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.label}
                </option>
              ))}
            </select>
          </div>
          <label
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              pick(e.dataTransfer.files?.[0] ?? null);
            }}
            className="flex cursor-pointer flex-col items-center justify-center gap-1 border border-dashed border-border bg-background px-3 py-5 text-center font-mono text-[11px] text-muted-foreground hover:border-primary"
          >
            <FileUp className="h-5 w-5" />
            {file ? <span className="text-foreground">{file.name}</span> : <span>Drop a CSV or XLSX export, or click to choose</span>}
            <input
              ref={input}
              type="file"
              accept=".csv,.tsv,.txt,.xlsx"
              className="hidden"
              onChange={(e) => pick(e.target.files?.[0] ?? null)}
            />
          </label>
          <div className="flex flex-wrap gap-1.5 font-mono text-[10.5px]">
            <a href={portfolioApi.templateUrl("trades")} className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground">
              <Download className="h-3 w-3" /> Trades template
            </a>
            <a href={portfolioApi.templateUrl("holdings")} className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-muted-foreground hover:text-foreground">
              <Download className="h-3 w-3" /> Holdings template
            </a>
          </div>
          <ul className="space-y-1 font-mono text-[10.5px] leading-relaxed text-muted-foreground">
            <li>
              <span className="text-foreground">ATrad blotter</span>: Security ID, Side, Filled Qty, Gross Average Price, dates. Status rows of
              one order merge into its latest fill; re-importing updates it.
            </li>
            <li>
              <span className="text-foreground">CSE trade history</span>: Date, Security, Description (Purchase / Sale), Number of shares,
              Price. Fees estimated at 1.12%.
            </li>
            <li>
              <span className="text-foreground">ATrad portfolio, JBS, holdings template</span>: a holdings snapshot; the preview shows the
              adjustment trades that make this portfolio match it.
            </li>
            <li>Day/month order is read from the file; ambiguous or unreadable dates are reported, never replaced with today.</li>
          </ul>
        </div>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{result ? "Imported" : "Preview"}</CardTitle>
          {preview && (
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge variant="sky">{preview.formatLabel || preview.format}</Badge>
              {preview.dateOrder && <Badge variant="outline">dates {preview.dateOrder === "dmy" ? "day/month" : "month/day"}</Badge>}
              {Object.entries(c).map(([k, v]) => (
                <span key={k} className={cn("font-mono text-[10.5px]", STATUS_STYLE[k])}>
                  {v} {k}
                </span>
              ))}
            </div>
          )}
        </CardHeader>
        <div className="flex flex-1 flex-col gap-2 p-2.5">
          {doPreview.isPending ? (
            <EmptyState className="flex-1">Reading the file…</EmptyState>
          ) : doPreview.isError ? (
            <EmptyState className="flex-1 text-rose-500">{(doPreview.error as Error).message}</EmptyState>
          ) : result ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-2 border border-border p-4 text-center font-mono text-xs">
              <CheckCircle2 className="h-6 w-6 text-emerald-500" />
              {result.applied?.adjustments !== undefined ? (
                <span>
                  {result.applied.adjustments} adjustment trade{result.applied.adjustments === 1 ? "" : "s"} recorded on {result.applied.date}.
                </span>
              ) : (
                <span>
                  {result.applied?.inserted ?? 0} new, {result.applied?.updated ?? 0} updated, {result.applied?.duplicates ?? 0} already
                  imported.
                </span>
              )}
              <Button variant="outline" size="xs" onClick={reset}>
                <RotateCcw className="h-3 w-3" /> Import another file
              </Button>
            </div>
          ) : !preview ? (
            <EmptyState className="flex-1">Choose a file to see what would change before anything is saved.</EmptyState>
          ) : (
            <>
              {(preview.warnings.length > 0 || preview.unknownSymbols.length > 0) && (
                <div className="border border-amber-500/40 bg-amber-500/10 px-2 py-1 font-mono text-[10.5px] text-amber-700 dark:text-amber-400">
                  {preview.warnings.map((w) => (
                    <div key={w}>{w}</div>
                  ))}
                  {preview.unknownSymbols.length > 0 && (
                    <div>Not in today's CSE list (check the symbol): {preview.unknownSymbols.map(short).join(", ")}</div>
                  )}
                </div>
              )}
              <div className="max-h-[420px] flex-1 overflow-auto border border-border">
                {preview.kind === "trades" ? (
                  <table className="w-full border-collapse text-xs">
                    <thead className="sticky top-0 bg-secondary">
                      <tr className="font-mono text-[10px] uppercase text-muted-foreground">
                        <th className="px-2 py-1 text-left">Line</th>
                        <th className="px-2 py-1 text-left">Date</th>
                        <th className="px-2 py-1 text-left">Symbol</th>
                        <th className="px-2 py-1 text-left">Side</th>
                        <th className="px-2 py-1 text-right">Shares</th>
                        <th className="px-2 py-1 text-right">Price</th>
                        <th className="px-2 py-1 text-right">Fees</th>
                        <th className="px-2 py-1 text-left">Result</th>
                      </tr>
                    </thead>
                    <tbody>
                      {preview.trades.map((t) => (
                        <tr key={`${t.line}-${t.ref}`} className="border-t border-border/50">
                          <td className="px-2 py-0.5 font-mono text-muted-foreground">{t.line}</td>
                          <td className="px-2 py-0.5 font-mono">{t.date}</td>
                          <td className="px-2 py-0.5 font-mono font-semibold">{short(t.symbol)}</td>
                          <td className="px-2 py-0.5">{t.side}</td>
                          <td className="px-2 py-0.5 text-right tabular">{fmtNum(t.shares, 0)}</td>
                          <td className="px-2 py-0.5 text-right tabular">{fmtNum(t.price)}</td>
                          <td className="px-2 py-0.5 text-right tabular" title={t.feesEstimated ? "estimated at 1.12%" : undefined}>
                            {fmtNum(t.fees)}
                            {t.feesEstimated ? "*" : ""}
                          </td>
                          <td className={cn("px-2 py-0.5 font-mono text-[10.5px]", STATUS_STYLE[t.status])}>{t.status}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                ) : (
                  <table className="w-full border-collapse text-xs">
                    <thead className="sticky top-0 bg-secondary">
                      <tr className="font-mono text-[10px] uppercase text-muted-foreground">
                        <th className="px-2 py-1 text-left">Symbol</th>
                        <th className="px-2 py-1 text-right">Now</th>
                        <th className="px-2 py-1 text-right">File</th>
                        <th className="px-2 py-1 text-right">Change</th>
                        <th className="px-2 py-1 text-right">Adjust at</th>
                        <th className="px-2 py-1 text-left">Action</th>
                      </tr>
                    </thead>
                    <tbody>
                      {preview.sync.map((l) => (
                        <tr key={l.symbol} className="border-t border-border/50" title={l.note}>
                          <td className="px-2 py-0.5 font-mono font-semibold">{short(l.symbol)}</td>
                          <td className="px-2 py-0.5 text-right tabular">{fmtNum(l.currentShares, 0)}</td>
                          <td className="px-2 py-0.5 text-right tabular">{fmtNum(l.fileShares, 0)}</td>
                          <td className="px-2 py-0.5 text-right tabular">{l.delta ? fmtSign(l.delta, 0) : "—"}</td>
                          <td className="px-2 py-0.5 text-right tabular">{l.price ? fmtNum(l.price) : "—"}</td>
                          <td className={cn("px-2 py-0.5 font-mono text-[10.5px]", STATUS_STYLE[l.action])}>
                            {l.action}
                            {l.note && <span className="ml-1 text-muted-foreground">· {l.note}</span>}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
              {preview.skipped.length > 0 && (
                <details className="font-mono text-[10.5px] text-muted-foreground">
                  <summary className="cursor-pointer">{preview.skipped.length} row(s) skipped</summary>
                  <ul className="mt-1 max-h-32 overflow-auto">
                    {preview.skipped.map((s, i) => (
                      <li key={i}>
                        line {s.line}: {s.reason}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
              <div className="flex flex-wrap items-end justify-between gap-2">
                {preview.kind === "holdings" ? (
                  <div>
                    <label className={fieldLabel}>Date the adjustments</label>
                    <input
                      type="date"
                      value={syncDate}
                      max={today()}
                      onChange={(e) => setSyncDate(e.target.value)}
                      className="h-7 border border-input bg-background px-2 font-mono text-xs"
                    />
                  </div>
                ) : (
                  <span className="font-mono text-[10.5px] text-muted-foreground">* fees estimated at 1.12% where the file has none</span>
                )}
                <div className="flex gap-1.5">
                  <Button variant="outline" onClick={reset}>
                    Cancel
                  </Button>
                  <Button variant="default" disabled={changes === 0 || doApply.isPending} onClick={() => doApply.mutate()}>
                    {changes === 0 ? "Nothing to change" : `Apply ${changes} change${changes === 1 ? "" : "s"}`}
                  </Button>
                </div>
              </div>
              <ErrorLine error={doApply.error} />
            </>
          )}
        </div>
        <Basis>
          Nothing is saved until you apply. Re-importing the same file never duplicates trades: each row keeps its broker reference (ATrad
          execution or order id, or a fingerprint of the row).
        </Basis>
      </Card>
    </div>
  );
}
