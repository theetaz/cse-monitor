import { useQuery } from "@tanstack/react-query";
import { Info } from "lucide-react";
import { financialsApi, type GrahamView, type SafetyView, type ValuationSnapshot } from "@/lib/api/financials";
import { Badge } from "@/components/ui/badge";
import { fmtNum } from "@/lib/format";
import { DCFCalculator } from "./DCFCalculator";
import { EmptyBlock, ErrorBlock, LoadingBlock, NA, Notes, Panel, changeTone, fmtChange, fmtValue } from "./shared";
import { t } from "@/lib/i18n";

export function ValuationPanel({ symbol }: { symbol: string }) {
  const q = useQuery({
    queryKey: ["valuation-view", symbol],
    queryFn: () => financialsApi.valuation(symbol),
    staleTime: 5 * 60_000,
    enabled: !!symbol,
  });
  if (q.isLoading) return <LoadingBlock />;
  if (q.isError) return <ErrorBlock error={q.error} what="valuation" />;
  const v = q.data;
  if (!v) return null;
  const rf = v.riskFree;

  return (
    <div className="@container space-y-2.5">
      <div className="flex items-start gap-2 border border-sky-500/40 bg-sky-500/10 px-2.5 py-1.5 font-mono text-[10.5px] text-sky-700 dark:text-sky-300">
        <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
        <div>
          <div>{v.disclaimer}</div>
          <div className="text-[10px] opacity-80">
            {t("financials.val.riskFree", { value: rf.pct !== null ? `${fmtNum(rf.pct, 2)}% ${rf.label ?? ""}` : "n/a" })}
            {rf.asOf ? ` · ${t("chart.sig.asOf", { date: rf.asOf })}` : ""} {rf.basis ? `· ${rf.basis}` : ""}
          </div>
        </div>
      </div>
      <Notes notes={v.notes} />

      <div className="grid grid-cols-1 gap-2 @5xl:grid-cols-2">
        <SnapshotPanel snap={v.snapshot} />
        <GrahamPanel g={v.graham} />
        <div className="@5xl:col-span-2">
          <DCFCalculator key={symbol} dcf={v.dcf} />
        </div>
        <div className="@5xl:col-span-2">
          <SafetyPanel s={v.safety} />
        </div>
      </div>
    </div>
  );
}

function SnapshotPanel({ snap }: { snap: ValuationSnapshot | null }) {
  if (!snap) {
    return (
      <Panel title={t("financials.val.title")}>
        <EmptyBlock>{t("financials.val.noSector")}</EmptyBlock>
      </Panel>
    );
  }
  return (
    <Panel
      title={t("financials.val.title")}
      right={
        <span className="font-mono text-[10px] text-muted-foreground">{t("financials.val.lines", { sector: snap.sector, members: snap.members })}</span>
      }
    >
      <table className="w-full text-right font-mono text-[11px] tabular">
        <thead className="border-b border-border text-[9.5px] uppercase text-muted-foreground">
          <tr>
            <th className="py-1 pr-2 text-left">{t("financials.metricCol")}</th>
            <th className="px-2 py-1">{t("financials.val.thisStock")}</th>
            <th className="px-2 py-1">{t("financials.val.median")}</th>
            <th className="px-2 py-1">{t("financials.val.vsMedian")}</th>
            <th className="w-[34%] px-2 py-1 text-left" title={t("financials.val.rankTitle")}>
              {t("financials.val.rank")}
            </th>
          </tr>
        </thead>
        <tbody>
          {snap.metrics.map((m) => (
            <tr key={m.key} className="border-b border-border/30 hover:bg-muted/30">
              <td className="py-1.5 pr-2 text-left font-sans text-foreground" title={m.formula}>
                {m.label}
              </td>
              <td className="px-2 py-1.5 font-semibold text-foreground">
                {m.value === null ? <NA reason={m.reason} /> : fmtValue(m.value, m.unit)}
              </td>
              <td className="px-2 py-1.5" title={t("financials.val.peersWith", { peers: m.peers })}>
                {m.median === null ? <NA reason={m.reason} /> : fmtValue(m.median, m.unit)}
              </td>
              <td className={`px-2 py-1.5 ${changeTone(m.vsMedianPct)}`}>
                {m.vsMedianPct === null ? "—" : fmtChange(m.vsMedianPct)}
              </td>
              <td className="px-2 py-1.5 text-left">
                {m.percentile === null ? (
                  <span className="text-muted-foreground/60">—</span>
                ) : (
                  <div className="flex items-center gap-1.5" title={t("financials.val.pctLower", { pct: fmtNum(m.percentile, 0), peers: m.peers })}>
                    <div className="relative h-1.5 flex-1 bg-muted">
                      <div className="absolute inset-y-0 left-1/2 w-px bg-muted-foreground/50" />
                      <div
                        className="absolute top-1/2 h-2.5 w-1.5 -translate-x-1/2 -translate-y-1/2 bg-amber-500"
                        style={{ left: `${Math.max(2, Math.min(98, m.percentile))}%` }}
                      />
                    </div>
                    <span className="w-8 text-right text-[10px] text-muted-foreground">{fmtNum(m.percentile, 0)}%</span>
                  </div>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="mt-2 font-mono text-[10px] text-muted-foreground">{snap.basis}</p>
    </Panel>
  );
}

function MOS({ v }: { v: number | null }) {
  if (v === null) return <span className="text-muted-foreground">n/a</span>;
  return <span className={changeTone(v)}>{fmtChange(v)}</span>;
}

function GrahamPanel({ g }: { g: GrahamView }) {
  return (
    <Panel title={t("financials.val.graham")} right={<Badge variant="outline">{g.label}</Badge>}>
      <div className="grid grid-cols-3 gap-2 border-b border-border pb-2 font-mono text-[11px]">
        <Stat label={t("financials.val.ttmEps")} value={g.eps === null ? "n/a" : fmtNum(g.eps, 2)} />
        <Stat label={t("financials.val.navShare")} value={g.navps === null ? "n/a" : fmtNum(g.navps, 2)} />
        <Stat label={t("financials.val.price")} value={g.price === null ? "n/a" : fmtNum(g.price, 2)} />
      </div>
      <div className="mt-2 grid grid-cols-1 gap-2 @lg:grid-cols-2">
        <div className="border border-border p-2">
          <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{t("financials.val.grahamNumber")}</div>
          <div className="mt-0.5 font-mono text-lg font-bold text-foreground">
            {g.grahamNumber === null ? "n/a" : fmtNum(g.grahamNumber, 2)}
          </div>
          <div className="font-mono text-[10px]">
            {t("financials.mos")} <MOS v={g.grahamNumberMarginOfSafety} />
          </div>
          <div className="mt-1 font-mono text-[10px] text-muted-foreground">{g.grahamNumberFormula}</div>
        </div>
        <div className="border border-border p-2">
          <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{t("financials.val.grahamFormula")}</div>
          <div className="mt-0.5 font-mono text-lg font-bold text-foreground">
            {g.intrinsicValue === null ? "n/a" : fmtNum(g.intrinsicValue, 2)}
          </div>
          <div className="font-mono text-[10px]">
            {t("financials.mos")} <MOS v={g.intrinsicMarginOfSafety} />
          </div>
          <div className="mt-1 font-mono text-[10px] text-muted-foreground">{g.intrinsicFormula}</div>
          <div className="mt-1 font-mono text-[10px] text-muted-foreground">
            g = {fmtNum(g.growth.pct, 2)}% ({g.growth.basis}); Y = {g.yieldPct === null ? "n/a" : `${fmtNum(g.yieldPct, 2)}%`}
          </div>
        </div>
      </div>
      <p className="mt-2 font-mono text-[10px] text-muted-foreground">
        {t("financials.mosNote")}
      </p>
      <Notes notes={g.reasons} />
    </Panel>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div className="text-[9.5px] uppercase text-muted-foreground">{label}</div>
      <div className="font-semibold text-foreground">{value}</div>
    </div>
  );
}

function SafetyPanel({ s }: { s: SafetyView }) {
  return (
    <Panel title={t("financials.val.safety")} right={<Badge variant="outline">{s.label}</Badge>}>
      <div className="grid grid-cols-2 gap-2 @2xl:grid-cols-4">
        {s.metrics.map((m) => (
          <div key={m.key} className="border border-border p-2" title={m.detail || m.reason}>
            <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{m.label}</div>
            <div className="mt-0.5 font-mono text-base font-bold text-foreground">
              {m.value === null ? <NA reason={m.reason} /> : fmtValue(m.value, m.unit)}
            </div>
            <div className="line-clamp-2 font-mono text-[9.5px] text-muted-foreground">
              {m.value === null ? m.reason : m.detail}
              {m.sample > 0 ? ` (n=${m.sample})` : ""}
            </div>
          </div>
        ))}
      </div>
    </Panel>
  );
}
