import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Globe2, Grid3x3, Info, PieChart as PieIcon, UserCheck } from "lucide-react";
import {
  CATEGORY_COLOR,
  CATEGORY_LABEL,
  holderCategoryLabel,
  ownershipApi,
  type CapitalLine,
  type Concentration,
  type ForeignHoldingPayload,
  type ForeignPoint,
  type MatrixCell,
  type MatrixHolder,
  type PublicHoldingPoint,
  type StockOwnershipPayload,
} from "@/lib/ownership";
import { formatCompact, formatLKR } from "@/lib/format";
import { InvestorLink } from "@/components/InvestorLink";
import { Skeleton } from "@/components/ui/skeleton";
import { DealingsTable } from "@/components/ownership/DirectorDealings";
import { t, currentLocale } from "@/lib/i18n";

const pct = (v: number | null | undefined, dec = 2) =>
  v === null || v === undefined || Number.isNaN(v) ? "n/a" : `${v.toFixed(dec)}%`;
const lkr = (v: number | null | undefined) =>
  v === null || v === undefined || Number.isNaN(v) ? "n/a" : formatLKR(v);

function shortDate(iso: string) {
  const d = new Date(`${iso}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(currentLocale(), { month: "short", year: "2-digit", timeZone: "UTC" });
}

function SectionTitle({ icon: Icon, children, right }: { icon: React.ComponentType<{ className?: string }>; children: React.ReactNode; right?: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-2.5 py-1.5 font-mono text-[10px] font-semibold uppercase">
      <span className="inline-flex items-center gap-1.5 text-muted-foreground">
        <Icon className="h-3.5 w-3.5 text-amber-500" />
        {children}
      </span>
      {right}
    </div>
  );
}

function Hint({ text }: { text: string }) {
  return (
    <span title={text} className="inline-flex cursor-help items-center text-muted-foreground">
      <Info className="h-3 w-3" />
    </span>
  );
}

/* ---------- Capital line ---------- */

function CapitalTiles({ c, latest }: { c: CapitalLine; latest?: Concentration }) {
  const floatEstimate = c.floatSource === "top20_estimate";
  const daily = c.foreignSource === "cse_daily";
  const flagged = daily && c.foreignPct === null && c.foreignQuality;
  const foreignTile = daily
    ? {
        label: t("ownership.fd.tile"),
        value: pct(c.foreignPct),
        sub: flagged ? t("ownership.fd.flagged", { quality: c.foreignQuality ?? "" }) : t("ownership.fd.srcDaily", { date: c.foreignAsOf ?? "" }),
        hint: `${c.foreignRule}\n\n${c.foreignNote}${
          c.top20ForeignPct !== undefined ? `\n\n${t("ownership.fd.top20Compare", { pct: pct(c.top20ForeignPct), date: c.top20ForeignAsOf ?? "" })}` : ""
        }`,
        tone: "text-rose-500",
      }
    : {
        label: t("ownership.foreignEst"),
        value: pct(c.foreignPct),
        sub: c.foreignAsOf ? t("ownership.cap.lowerBoundAsOf", { date: c.foreignAsOf }) : t("ownership.cap.lowerBound"),
        hint: `${c.foreignNote}\n\n${c.foreignRule}`,
        tone: "text-rose-500",
      };
  const foreignValueTile = daily
    ? {
        label: t("ownership.foreignValue"),
        value: lkr(c.foreignValueLkr),
        sub: c.foreignShares !== undefined ? t("ownership.fd.valueSub", { shares: formatCompact(c.foreignShares) }) : t("ownership.fd.valueSubPlain"),
        hint: t("ownership.fd.valueHint"),
        tone: "text-foreground",
      }
    : {
        label: t("ownership.foreignValue"),
        value: lkr(c.foreignValueLkr),
        sub: t("ownership.cap.mcapForeign"),
        hint: c.foreignHolders?.length ? t("ownership.cap.countedForeign", { holders: c.foreignHolders.join("; ") }) : t("ownership.cap.noForeign"),
        tone: "text-foreground",
      };
  const tiles = [
    {
      label: t("ownership.freeFloat"),
      value: pct(c.floatPct),
      sub: c.floatPct === null ? c.reason || t("ownership.cap.noFiling") : floatEstimate ? t("ownership.cap.estimate") : t("ownership.cap.filing", { date: c.floatAsOf ?? "" }),
      hint: floatEstimate ? c.floatRule || "" : c.publicLine || t("ownership.cap.publicHint"),
      tone: floatEstimate ? "text-amber-500" : "text-foreground",
    },
    {
      label: t("ownership.floatValue"),
      value: lkr(c.floatValueLkr),
      sub: t("ownership.cap.mcapFloat"),
      hint: t("ownership.cap.mcapFloatHint", { mcap: lkr(c.marketCapLkr), pct: pct(c.floatPct) }),
      tone: "text-foreground",
    },
    foreignTile,
    foreignValueTile,
    {
      label: t("ownership.top20Held"),
      value: pct(latest?.top20Pct),
      sub: latest ? t("ownership.cap.heuristic", { label: latest.label }) : t("ownership.cap.noTable"),
      hint: latest?.labelRule || "",
      tone: "text-sky-500",
    },
    {
      label: t("ownership.publicHolders"),
      value: c.publicHolders ? c.publicHolders.toLocaleString() : "n/a",
      sub: c.publicHolders ? t("ownership.cap.filing", { date: c.floatAsOf ?? "" }) : t("ownership.cap.notDisclosed"),
      hint: c.publicLine || "",
      tone: "text-foreground",
    },
  ];
  return (
    <div className="grid grid-cols-2 gap-2 font-mono @xl:grid-cols-3 @5xl:grid-cols-6">
      {tiles.map((t) => (
        <div key={t.label} className="border border-border bg-background/60 p-2.5" title={t.hint}>
          <div className="flex items-center justify-between text-[9.5px] uppercase text-muted-foreground">
            {t.label}
            {t.hint && <Hint text={t.hint} />}
          </div>
          <div className={`mt-0.5 text-sm font-bold tabular ${t.tone}`}>{t.value}</div>
          <div className="truncate text-[10px] text-muted-foreground">{t.sub}</div>
        </div>
      ))}
    </div>
  );
}

/* ---------- Concentration & holder-type split ---------- */

function ConcentrationCard({ latest, history }: { latest?: Concentration; history: Concentration[] }) {
  if (!latest) {
    return (
      <div className="flex h-full flex-col border border-border bg-background/50">
        <SectionTitle icon={PieIcon}>{t("ownership.concentration")}</SectionTitle>
        <div className="flex flex-1 items-center justify-center p-4 font-mono text-[11px] text-muted-foreground">
          {t("ownership.noTable")}
        </div>
      </div>
    );
  }
  const prev = history.length > 1 ? history[history.length - 2] : undefined;
  const bars = [
    { label: t("ownership.conc.top5"), v: latest.top5Pct, p: prev?.top5Pct },
    { label: t("workflows.def.top10"), v: latest.top10Pct, p: prev?.top10Pct },
    { label: t("ownership.conc.top20"), v: latest.top20Pct, p: prev?.top20Pct },
  ];
  const other = Math.max(0, 100 - latest.top20Pct);
  return (
    <div className="flex h-full flex-col border border-border bg-background/50">
      <SectionTitle
        icon={PieIcon}
        right={
          <span className="normal-case text-muted-foreground" title={latest.labelRule}>
            {t("ownership.asAt", { label: latest.label, date: latest.asOf })}
          </span>
        }
      >
        {t("ownership.concentration")}
      </SectionTitle>
      <div className="flex-1 space-y-3 p-3 font-mono text-[11px]">
        <div className="space-y-1.5">
          {bars.map((b) => (
            <div key={b.label} className="grid grid-cols-[52px_minmax(0,1fr)_96px] items-center gap-2">
              <span className="text-muted-foreground">{b.label}</span>
              <div className="h-2 overflow-hidden bg-border">
                <div className="h-full bg-sky-500" style={{ width: `${Math.min(100, b.v)}%` }} />
              </div>
              <span className="text-right tabular">
                <span className="font-semibold text-foreground">{b.v.toFixed(2)}%</span>
                {b.p !== undefined && (
                  <span className={`ml-1 text-[9.5px] ${b.v - b.p >= 0 ? "text-emerald-500" : "text-rose-500"}`}>
                    {b.v - b.p >= 0 ? "+" : ""}
                    {(b.v - b.p).toFixed(2)}
                  </span>
                )}
              </span>
            </div>
          ))}
        </div>

        <div>
          <div className="mb-1 flex items-center justify-between text-[9.5px] uppercase text-muted-foreground">
            <span>{t("ownership.shareByType")}</span>
            <Hint text={t("ownership.cat.hint")} />
          </div>
          <div className="flex h-3 w-full overflow-hidden bg-border">
            {latest.byCategory.map((c) => (
              <div
                key={c.category}
                title={t("ownership.cat.title", { label: holderCategoryLabel(c.category, c.label), pct: c.pct.toFixed(2), count: c.count })}
                style={{ width: `${c.pct}%`, backgroundColor: CATEGORY_COLOR[c.category] }}
              />
            ))}
            <div title={t("ownership.cat.outside", { pct: other.toFixed(2) })} style={{ width: `${other}%` }} className="bg-muted" />
          </div>
          <div className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1">
            {latest.byCategory.map((c) => (
              <div key={c.category} className="flex items-center justify-between gap-2">
                <span className="flex min-w-0 items-center gap-1.5">
                  <span className="h-2.5 w-2.5 shrink-0" style={{ backgroundColor: CATEGORY_COLOR[c.category] }} />
                  <span className="truncate font-sans text-foreground">{holderCategoryLabel(c.category, c.label)}</span>
                  <span className="text-[9.5px] text-muted-foreground">×{c.count}</span>
                </span>
                <span className="font-semibold tabular">{c.pct.toFixed(2)}%</span>
              </div>
            ))}
            <div className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-1.5">
                <span className="h-2.5 w-2.5 shrink-0 bg-muted ring-1 ring-border" />
                <span className="font-sans text-muted-foreground">{t("ownership.outsideTop20")}</span>
              </span>
              <span className="tabular text-muted-foreground">{other.toFixed(2)}%</span>
            </div>
          </div>
        </div>

        {history.length > 1 && (
          <div className="border-t border-border/60 pt-2">
            <div className="mb-1 text-[9.5px] uppercase text-muted-foreground">{t("ownership.byQuarter")}</div>
            <table className="w-full text-right text-[10.5px] tabular">
              <thead className="text-[9px] uppercase text-muted-foreground">
                <tr>
                  <th className="py-0.5 text-left font-normal">{t("ownership.table")}</th>
                  <th className="py-0.5 font-normal">{t("ownership.conc.top5")}</th>
                  <th className="py-0.5 font-normal">{t("workflows.def.top10")}</th>
                  <th className="py-0.5 font-normal">{t("ownership.conc.top20")}</th>
                  <th className="py-0.5 font-normal">{t("ownership.foreign")}</th>
                </tr>
              </thead>
              <tbody>
                {[...history].reverse().map((h) => (
                  <tr key={h.asOf} className="border-t border-border/30">
                    <td className="py-0.5 text-left text-muted-foreground">{h.asOf}</td>
                    <td className="py-0.5">{h.top5Pct.toFixed(2)}</td>
                    <td className="py-0.5">{h.top10Pct.toFixed(2)}</td>
                    <td className="py-0.5 font-semibold">{h.top20Pct.toFixed(2)}</td>
                    <td className="py-0.5 text-rose-500">{h.foreignPct.toFixed(2)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}

/* ---------- Foreign trend & public holding history ---------- */

type ForeignView = "daily" | "top20";

function ViewToggle({ value, onChange }: { value: ForeignView; onChange: (v: ForeignView) => void }) {
  const opts: { id: ForeignView; label: string }[] = [
    { id: "daily", label: t("ownership.fd.tabDaily") },
    { id: "top20", label: t("ownership.fd.tabTop20") },
  ];
  return (
    <div className="flex items-center border border-border bg-background normal-case">
      {opts.map((o) => (
        <button
          key={o.id}
          type="button"
          onClick={() => onChange(o.id)}
          className={`px-1.5 py-0.5 font-mono text-[9.5px] transition-colors ${
            value === o.id ? "bg-amber-500 font-semibold text-black" : "text-muted-foreground hover:text-foreground"
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

const signedLkr = (v: number | null | undefined) =>
  v === null || v === undefined || Number.isNaN(v) ? "n/a" : `${v > 0 ? "+" : ""}${formatLKR(v)}`;
const flowTone = (v: number | null | undefined) =>
  !v ? "text-muted-foreground" : v > 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400";

function dayShort(iso: string) {
  const d = new Date(`${iso}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(currentLocale(), { day: "2-digit", month: "short", timeZone: "UTC" });
}

/** CSE daily foreign holding: % line, daily net flow bars and 1D/5D/20D totals. */
function ForeignDaily({ symbol }: { symbol: string }) {
  const q = useQuery({
    queryKey: ["stock-foreign-holding", symbol],
    queryFn: () => ownershipApi.foreignHolding(symbol, 365),
    enabled: Boolean(symbol),
    staleTime: 10 * 60_000,
  });
  const v: ForeignHoldingPayload | undefined = q.data;
  const data = useMemo(
    () => (v?.points ?? []).map((p) => ({ ...p, label: dayShort(p.date), flow: p.netLkr ?? 0 })),
    [v]
  );
  if (q.isLoading) return <Skeleton className="h-[150px] w-full" />;
  if (q.isError || !v) {
    return <div className="font-mono text-[11px] text-rose-500">{t("ownership.loadError", { message: (q.error as Error)?.message ?? "" })}</div>;
  }
  if (!v.available || !v.latest) {
    return (
      <div className="flex h-[150px] items-center justify-center text-center font-mono text-[11px] text-muted-foreground">
        {t("ownership.fd.none")}
      </div>
    );
  }
  const l = v.latest;
  const flows = [
    { id: "1d", label: t("ownership.fd.net1d"), f: l.net1d },
    { id: "5d", label: t("ownership.fd.net5d"), f: l.net5d },
    { id: "20d", label: t("ownership.fd.net20d"), f: l.net20d },
  ];
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-baseline justify-between gap-1 font-mono text-[10px] text-muted-foreground">
        <span>{t("ownership.fd.srcDaily", { date: l.asOf })}</span>
        {v.top20Pct !== undefined && <span>{t("ownership.fd.top20Compare", { pct: pct(v.top20Pct), date: v.top20AsOf ?? "" })}</span>}
      </div>
      <div className="grid grid-cols-3 gap-1 font-mono">
        {flows.map(({ id, label, f }) => (
          <div
            key={id}
            className="border border-border bg-card px-1.5 py-1"
            title={f.shares !== null ? t("ownership.fd.flowHint", { shares: f.shares.toLocaleString(), days: f.days }) : t("ownership.fd.flowNone")}
          >
            <div className="text-[9px] uppercase text-muted-foreground">
              {t("ownership.fd.net")} {label}
            </div>
            <div className={`text-[11.5px] font-semibold tabular ${flowTone(f.lkr)}`}>{signedLkr(f.lkr)}</div>
          </div>
        ))}
      </div>
      {data.length < 2 ? (
        <div className="flex h-[110px] items-center justify-center text-center font-mono text-[11px] text-muted-foreground">
          {t("ownership.fd.one", { pct: pct(l.pct) })}
        </div>
      ) : (
        <div className="h-[150px] w-full">
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={data} margin={{ top: 6, right: 4, left: 0, bottom: 0 }}>
              <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
              <XAxis dataKey="label" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} minTickGap={12} />
              <YAxis yAxisId="flow" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} tickFormatter={(x) => formatCompact(Number(x))} width={58} />
              <YAxis
                yAxisId="pct"
                orientation="right"
                tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                tickFormatter={(x) => `${Number(x).toFixed(1)}%`}
                width={44}
                domain={["auto", "auto"]}
              />
              <Tooltip
                contentStyle={{ backgroundColor: "var(--card)", borderColor: "var(--border)", fontSize: "10.5px", fontFamily: "var(--font-mono)" }}
                formatter={(val, name) =>
                  name === "pct" ? [`${Number(val).toFixed(2)}%`, t("ownership.fd.pct")] : [signedLkr(Number(val)), t("ownership.fd.net")]
                }
              />
              <Bar yAxisId="flow" dataKey="flow" isAnimationActive={false}>
                {data.map((d, i) => (
                  <Cell key={i} fill={d.corporateAction ? "#a1a1aa" : d.flow >= 0 ? "#10b981" : "#f43f5e"} fillOpacity={0.7} />
                ))}
              </Bar>
              <Line yAxisId="pct" type="monotone" dataKey="pct" stroke="#f43f5e" strokeWidth={2} dot={{ r: 2 }} connectNulls isAnimationActive={false} />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      )}
      <div className="font-mono text-[9.5px] leading-snug text-muted-foreground" title={v.note}>
        {t("ownership.fd.foot")} {v.collectedSince ? t("ownership.fd.since", { date: v.collectedSince }) : ""}
      </div>
    </div>
  );
}

function ForeignCard({
  symbol,
  capital,
  points,
  note,
  publicHoldings,
}: {
  symbol: string;
  capital: CapitalLine;
  points: ForeignPoint[];
  note: string;
  publicHoldings: PublicHoldingPoint[];
}) {
  const hasDaily = capital.foreignSource === "cse_daily";
  const [pick, setPick] = useState<ForeignView | null>(null);
  const view: ForeignView = pick ?? (hasDaily ? "daily" : "top20");
  const data = points.map((p) => ({ ...p, label: shortDate(p.asOf), flow: p.estFlowLkr ?? 0 }));
  return (
    <div className="flex h-full flex-col border border-border bg-background/50">
      <SectionTitle
        icon={Globe2}
        right={
          <span className="inline-flex items-center gap-1.5">
            <ViewToggle value={view} onChange={setPick} />
            <Hint text={view === "daily" ? capital.foreignNote : note} />
          </span>
        }
      >
        {t("ownership.fd.title")}
      </SectionTitle>
      <div className="flex-1 space-y-2 p-3">
        {view === "daily" ? (
          <ForeignDaily symbol={symbol} />
        ) : (
          <>
            <div className="font-mono text-[10px] text-muted-foreground">{t("ownership.fd.srcTop20")}</div>
            {data.length < 2 ? (
              <div className="flex h-[150px] items-center justify-center text-center font-mono text-[11px] text-muted-foreground">
                {data.length === 0
                  ? t("ownership.noTableEst")
                  : t("ownership.oneQuarter", { pct: pct(data[0].pct) })}
              </div>
            ) : (
              <div className="h-[150px] w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <ComposedChart data={data} margin={{ top: 6, right: 4, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="2 3" stroke="var(--border)" opacity={0.4} />
                    <XAxis dataKey="label" tick={{ fontSize: 10, fill: "var(--muted-foreground)" }} />
                    <YAxis
                      yAxisId="flow"
                      tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                      tickFormatter={(v) => formatCompact(Number(v))}
                      width={58}
                    />
                    <YAxis
                      yAxisId="pct"
                      orientation="right"
                      tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                      tickFormatter={(v) => `${Number(v).toFixed(0)}%`}
                      width={36}
                      domain={[0, "auto"]}
                    />
                    <Tooltip
                      contentStyle={{ backgroundColor: "var(--card)", borderColor: "var(--border)", fontSize: "10.5px", fontFamily: "var(--font-mono)" }}
                      formatter={(val, name) =>
                        name === "pct" ? [`${Number(val).toFixed(2)}%`, t("ownership.fx.pct")] : [formatLKR(Number(val)), t("ownership.fx.flow")]
                      }
                    />
                    <Bar yAxisId="flow" dataKey="flow" isAnimationActive={false}>
                      {data.map((d, i) => (
                        <Cell key={i} fill={d.flow >= 0 ? "#10b981" : "#f43f5e"} fillOpacity={0.7} />
                      ))}
                    </Bar>
                    <Line yAxisId="pct" type="monotone" dataKey="pct" stroke="#f43f5e" strokeWidth={2} dot={{ r: 2 }} isAnimationActive={false} />
                  </ComposedChart>
                </ResponsiveContainer>
              </div>
            )}
            <div className="font-mono text-[9.5px] leading-snug text-muted-foreground">{t("ownership.fx.foot")}</div>
          </>
        )}
        <div className="border-t border-border/60 pt-2">
          <div className="mb-1 font-mono text-[9.5px] uppercase text-muted-foreground">{t("ownership.publicDisclosed")}</div>
          {publicHoldings.length === 0 ? (
            <div className="font-mono text-[11px] text-muted-foreground">{t("ownership.pub.none")}</div>
          ) : (
            <div className="grid grid-cols-2 gap-1 font-mono text-[10.5px] sm:grid-cols-4">
              {publicHoldings
                .slice(-8)
                .reverse()
                .map((p) => (
                  <a
                    key={p.asOf}
                    href={p.sourcePdf}
                    target="_blank"
                    rel="noreferrer"
                    className="border border-border bg-card px-1.5 py-1 hover:border-amber-500/50"
                    title={p.holders ? t("ownership.pub.holders", { holders: p.holders.toLocaleString() }) : t("ownership.pub.notStated")}
                  >
                    <div className="text-[9px] text-muted-foreground">{p.asOf}</div>
                    <div className="font-semibold tabular text-foreground">{p.pct.toFixed(2)}%</div>
                  </a>
                ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

/* ---------- Quarter-by-quarter matrix ---------- */

const MARKER_STYLE: Record<string, { text: string; cls: string; title: string }> = {
  entered: { get text() { return t("ownership.mx.new"); }, cls: "text-emerald-500", get title() { return t("ownership.mx.entered"); } },
  exited: { get text() { return t("ownership.mx.out"); }, cls: "text-rose-500", get title() { return t("ownership.mx.left"); } },
  increased: { text: "▲", cls: "text-emerald-500", get title() { return t("ownership.mx.increased"); } },
  decreased: { text: "▼", cls: "text-rose-500", get title() { return t("ownership.mx.decreased"); } },
  unchanged: { text: "", cls: "text-muted-foreground", get title() { return t("ownership.mx.unchanged"); } },
};

function MatrixCellView({ c }: { c: MatrixCell | null }) {
  if (!c) return <span className="text-muted-foreground/50">·</span>;
  const m = c.marker ? MARKER_STYLE[c.marker] : undefined;
  if (c.marker === "exited") {
    return (
      <span className="font-semibold text-rose-500" title={t("ownership.mx.leftWas", { shares: (-(c.deltaShares ?? 0)).toLocaleString() })}>{t("ownership.mx.out")}</span>
    );
  }
  const delta = c.deltaShares ? ` (${t("ownership.mx.shares", { n: `${c.deltaShares > 0 ? "+" : ""}${c.deltaShares.toLocaleString()}` })})` : "";
  return (
    <span title={`#${c.rank ?? "?"} · ${t("ownership.mx.shares", { n: c.shares.toLocaleString() })}${delta}${m ? ` · ${m.title}` : ""}`} className="whitespace-nowrap">
      <span className="font-semibold text-foreground">{c.pct ? c.pct.toFixed(2) : "n/a"}</span>
      {m?.text && <span className={`ml-1 text-[9px] font-bold ${m.cls}`}>{m.text}</span>}
    </span>
  );
}

function MatrixTable({
  periods,
  periodStatus,
  sources,
  holders,
  onSelectInvestor,
}: {
  periods: string[];
  periodStatus: string[];
  sources: string[];
  holders: MatrixHolder[];
  onSelectInvestor?: (name: string) => void;
}) {
  const [showFormer, setShowFormer] = useState(false);
  const current = holders.filter((h) => h.inLatest);
  const former = holders.filter((h) => !h.inLatest);
  const rows = showFormer ? holders : current;
  // Newest quarter first, so the latest table reads left to right like a filing.
  const order = periods.map((_, i) => periods.length - 1 - i);

  return (
    <div className="border border-border bg-background/50">
      <SectionTitle
        icon={Grid3x3}
        right={
          former.length > 0 ? (
            <button
              type="button"
              onClick={() => setShowFormer((v) => !v)}
              className={`cursor-pointer border px-1.5 py-0.5 text-[9.5px] normal-case ${
                showFormer ? "border-amber-500/60 bg-amber-500/15 text-amber-500" : "border-border text-muted-foreground hover:text-foreground"
              }`}
            >
              {t("ownership.formerToggle", { show: String(!showFormer), count: former.length })}
            </button>
          ) : undefined
        }
      >
        {t("ownership.matrixTitle")}
      </SectionTitle>
      {periods.length === 0 ? (
        <div className="p-4 text-center font-mono text-[11px] text-muted-foreground">{t("ownership.noTables")}</div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="border-b border-border bg-muted/20 text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="w-8 px-2 py-1.5">#</th>
                <th className="min-w-[220px] px-2 py-1.5">{t("ownership.holder")}</th>
                <th className="px-2 py-1.5">{t("ownership.type")}</th>
                {order.map((i) => (
                  <th key={periods[i]} className="whitespace-nowrap px-2 py-1.5 text-right">
                    {sources[i] ? (
                      <a href={sources[i]} target="_blank" rel="noreferrer" className="hover:text-amber-500 hover:underline" title={t("ownership.sourceFiling")}>
                        {periods[i]}
                      </a>
                    ) : (
                      periods[i]
                    )}
                    {periodStatus[i] === "needs_review" && (
                      <span className="ml-1 text-amber-500" title={t("ownership.incomplete")}>
                        ?
                      </span>
                    )}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {rows.map((h) => (
                <tr key={h.key} className={`hover:bg-muted/30 ${h.inLatest ? "" : "opacity-70"}`}>
                  <td className="px-2 py-1.5 text-muted-foreground">{h.inLatest ? h.latestRank : "—"}</td>
                  <td className="px-2 py-1.5 font-sans text-xs">
                    <InvestorLink name={h.name} onNavigate={onSelectInvestor} className="text-left font-medium text-sky-600 dark:text-sky-400">
                      {h.name}
                    </InvestorLink>
                  </td>
                  <td className="whitespace-nowrap px-2 py-1.5" title={t("ownership.hs.rule", { rule: h.rule })}>
                    <span className="inline-flex cursor-help items-center gap-1 text-[10px]">
                      <span className="h-2 w-2" style={{ backgroundColor: CATEGORY_COLOR[h.category] }} />
                      {CATEGORY_LABEL[h.category] ?? h.category}
                    </span>
                  </td>
                  {order.map((i) => (
                    <td key={periods[i]} className={`px-2 py-1.5 text-right ${i === periods.length - 1 ? "bg-amber-500/5" : ""}`}>
                      <MatrixCellView c={h.cells[i] ?? null} />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="flex flex-wrap gap-x-3 gap-y-1 border-t border-border/60 px-2.5 py-1.5 font-mono text-[9.5px] text-muted-foreground">
        <span>
          <span className="font-bold text-emerald-500">{t("ownership.mx.new")}</span>{t("ownership.enteredTop20")}
        </span>
        <span>
          <span className="font-bold text-rose-500">{t("ownership.mx.out")}</span>{t("ownership.leftTop20")}
        </span>
        <span>
          <span className="text-emerald-500">▲</span>/<span className="text-rose-500">▼</span>{t("ownership.moreFewer")}
        </span>
        <span>{t("ownership.notInTable")}</span>
        <span>{t("ownership.matrixHint")}</span>
      </div>
    </div>
  );
}

/* ---------- Panel ---------- */

export function OwnershipPanel({
  symbol,
  onSelectInvestor,
  onSelectSymbol,
}: {
  symbol: string;
  onSelectInvestor?: (name: string) => void;
  onSelectSymbol?: (symbol: string) => void;
}) {
  const q = useQuery({
    queryKey: ["stock-ownership", symbol],
    queryFn: () => ownershipApi.stockOwnership(symbol),
    enabled: Boolean(symbol),
    staleTime: 5 * 60_000,
  });
  const data: StockOwnershipPayload | undefined = q.data;
  const history = useMemo(() => data?.matrix.concentration ?? [], [data]);

  if (q.isError) {
    return (
      <div className="border border-rose-500/40 bg-rose-500/5 p-3 font-mono text-[11px] text-rose-500">{t("ownership.loadError", { message: (q.error as Error).message })}</div>
    );
  }
  if (q.isLoading || !data) {
    return (
      <div className="space-y-2">
        <div className="grid grid-cols-2 gap-2 @xl:grid-cols-3 @5xl:grid-cols-6">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-16 w-full" />
          ))}
        </div>
        <Skeleton className="h-52 w-full" />
        <Skeleton className="h-72 w-full" />
      </div>
    );
  }

  return (
    <div className="@container space-y-3">
      <CapitalTiles c={data.capital} latest={data.latest} />
      <div className="grid grid-cols-1 gap-3 @3xl:grid-cols-2">
        <ConcentrationCard latest={data.latest} history={history} />
        <ForeignCard
          symbol={symbol}
          capital={data.capital}
          points={data.foreignTrend}
          note={data.foreignTrendNote}
          publicHoldings={data.publicHoldings}
        />
      </div>
      <MatrixTable
        periods={data.matrix.periods}
        periodStatus={data.periodStatus}
        sources={data.matrix.sources}
        holders={data.matrix.holders}
        onSelectInvestor={onSelectInvestor}
      />
      <div className="border border-border bg-background/50">
        <SectionTitle icon={UserCheck}>{t("ownership.ddCount", { count: data.dealings.length })}</SectionTitle>
        <DealingsTable
          rows={data.dealings}
          onSelectSymbol={onSelectSymbol}
          emptyText={t("ownership.ddEmpty")}
        />
      </div>
    </div>
  );
}
