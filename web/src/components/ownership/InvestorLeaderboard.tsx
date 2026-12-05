import { useEffect, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ArrowDown, Info, Search } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { analyticsApi, type LeaderboardSort } from "@/lib/api/analytics";
import { CATEGORY_COLOR, CATEGORY_LABEL, CATEGORY_ORDER, type HolderCategory } from "@/lib/ownership";
import { formatLKR, formatPct } from "@/lib/format";
import { cn } from "@/lib/utils";
import { t, tDynamic } from "@/lib/i18n";

interface InvestorLeaderboardProps {
  onSelectInvestor: (name: string) => void;
  onSelectStock: (symbol: string) => void;
}

const PAGE = 50;

const SORTS: { id: LeaderboardSort; label: string; title: string }[] = [
  { id: "value", label: "Est. value", title: "Estimated value of top-20 stakes at the latest price" },
  { id: "companies", label: "Companies", title: "Number of companies whose current top-20 table lists the holder" },
  { id: "qoq", label: "QoQ added", title: "Largest increase in shares since the previous tables, valued at today's price" },
  { id: "qoqDown", label: "QoQ reduced", title: "Largest decrease in shares since the previous tables, valued at today's price" },
  { id: "qoqPct", label: "QoQ %", title: "Change in shares as a share of the previous position value" },
  { id: "today", label: "Today P&L", title: "Session price change on the disclosed stakes" },
];

export function InvestorLeaderboard({ onSelectInvestor, onSelectStock }: InvestorLeaderboardProps) {
  const [sort, setSort] = useState<LeaderboardSort>("value");
  const [cats, setCats] = useState<string[]>([]);
  const [foreign, setForeign] = useState(false);
  const [minCompanies, setMinCompanies] = useState(1);
  const [text, setText] = useState("");
  const [q, setQ] = useState("");
  const [limit, setLimit] = useState(PAGE);

  useEffect(() => {
    const t = setTimeout(() => setQ(text), 250);
    return () => clearTimeout(t);
  }, [text]);
  useEffect(() => setLimit(PAGE), [sort, cats, foreign, minCompanies, q]);

  const query = useQuery({
    queryKey: ["investor-ranking", sort, cats.join(","), foreign, minCompanies, q, limit],
    queryFn: () => analyticsApi.leaderboard({ sort, categories: cats, foreign, minCompanies, q, limit }),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
  const data = query.data;

  const toggleCat = (c: string) => setCats(cats.includes(c) ? cats.filter((x) => x !== c) : [...cats, c]);

  return (
    <div className="flex min-h-0 flex-col gap-2">
      <div className="flex items-start gap-2 border border-amber-500/40 bg-amber-500/5 px-2.5 py-1.5 font-mono text-[10px] text-amber-700 dark:text-amber-300">
        <Info className="mt-0.5 h-3 w-3 shrink-0" />
        <span>
          Values are top-20 based estimates, not holdings: {data?.valueBasis ?? "shares printed in each company's current top-20 table times the latest price."}{" "}
          {data ? t("investors.lb.indexed", { count: data.companiesIndexed }) : ""}
        </span>
      </div>

      <div className="flex flex-wrap items-center gap-2 border border-border bg-card px-2.5 py-1.5 font-mono text-[10px]">
        <div className="flex items-center gap-1.5 border border-border bg-background px-2 py-1">
          <Search className="h-3 w-3 text-muted-foreground" />
          <input
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={t("investors.lb.placeholder")}
            className="w-44 bg-transparent text-[11px] text-foreground outline-none"
          />
        </div>
        <div className="flex flex-wrap items-center gap-1">
          {SORTS.map((s) => (
            <button
              key={s.id}
              type="button"
              title={s.title}
              onClick={() => setSort(s.id)}
              className={cn(
                "cursor-pointer border px-1.5 py-0.5",
                sort === s.id ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-500" : "border-border text-muted-foreground hover:text-foreground"
              )}
            >
              {tDynamic(`investors.sort.${s.id}`, s.label)}
            </button>
          ))}
        </div>
        <label className="flex items-center gap-1 text-muted-foreground">
          {t("investors.lb.minCompanies")}
          <select value={minCompanies} onChange={(e) => setMinCompanies(Number(e.target.value))} className="h-6 border border-border bg-background px-1 text-foreground">
            {[1, 2, 3, 5, 10].map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <label className="flex cursor-pointer items-center gap-1 text-muted-foreground">
          <input type="checkbox" checked={foreign} onChange={(e) => setForeign(e.target.checked)} />
          {t("investors.lb.foreignOnly")}
        </label>
      </div>
      <div className="flex flex-wrap items-center gap-1 font-mono text-[9.5px]">
        {CATEGORY_ORDER.map((c) => (
          <button
            key={c}
            type="button"
            onClick={() => toggleCat(c)}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1 border px-1.5 py-0.5",
              cats.includes(c) ? "border-amber-500/60 bg-amber-500/10 text-foreground" : "border-border text-muted-foreground hover:text-foreground"
            )}
          >
            <span className="h-1.5 w-1.5" style={{ backgroundColor: CATEGORY_COLOR[c] }} />
            {CATEGORY_LABEL[c]}
            <span className="opacity-60">{data?.categories?.[c] ?? 0}</span>
          </button>
        ))}
        {cats.length > 0 && (
          <button type="button" onClick={() => setCats([])} className="cursor-pointer text-muted-foreground underline">
            all types
          </button>
        )}
        <span className="ml-auto text-muted-foreground">{data ? `${data.total.toLocaleString()} holders` : ""}</span>
      </div>

      <div className="min-h-0 flex-1 overflow-auto border border-border bg-card">
        {query.isLoading && !data ? (
          <div className="space-y-1.5 p-2">
            {Array.from({ length: 10 }).map((_, i) => (
              <Skeleton key={i} className="h-7 w-full" />
            ))}
          </div>
        ) : query.isError && !data ? (
          <div className="p-3 font-mono text-[11px] text-rose-500">Could not load the leaderboard: {(query.error as Error).message}</div>
        ) : !data || data.investors.length === 0 ? (
          <div className="p-3 font-mono text-[11px] text-muted-foreground">{t("investors.lb.noMatch")}</div>
        ) : (
          <table className={cn("w-full font-mono text-[10.5px] tabular [&_td]:whitespace-nowrap [&_th]:whitespace-nowrap", query.isFetching && "opacity-70")}>
            <thead className="sticky top-0 z-10 bg-muted/90 text-[9.5px] uppercase text-muted-foreground backdrop-blur">
              <tr>
                <th className="px-2 py-1.5 text-left">#</th>
                <th className="px-2 py-1.5 text-left">{t("investors.lb.holder")}</th>
                <th className="px-2 py-1.5 text-left">{t("investors.lb.type")}</th>
                <th className="px-2 py-1.5 text-right" title="Estimated value of top-20 stakes">
                  Est. value {sort === "value" && <ArrowDown className="inline h-2.5 w-2.5" />}
                </th>
                <th className="px-2 py-1.5 text-right">{t("investors.lb.cos")}</th>
                <th className="px-2 py-1.5 text-right" title={data.qoqBasis}>
                  {t("investors.lb.qoqChange")}
                </th>
                <th className="px-2 py-1.5 text-right">QoQ %</th>
                <th className="px-2 py-1.5 text-left" title="Companies where the holder increased / decreased its continuing position">
                  ↑ · ↓
                </th>
                <th className="px-2 py-1.5 text-right" title="New top-20 lines (often renamed or re-registered accounts) and dropped lines, valued at today's price">
                  {t("investors.lb.newDropped")}
                </th>
                <th className="px-2 py-1.5 text-right">{t("investors.lb.today")}</th>
                <th className="px-2 py-1.5 text-left">{t("investors.lb.largest")}</th>
                <th className="px-2 py-1.5 text-left">{t("investors.lb.tables")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {data.investors.map((inv) => (
                <tr key={inv.key} className="hover:bg-muted/40">
                  <td className="px-2 py-1 text-muted-foreground">{inv.rank}</td>
                  <td className="max-w-[260px] px-2 py-1">
                    <button type="button" onClick={() => onSelectInvestor(inv.name)} className="block max-w-full cursor-pointer truncate text-left font-semibold text-foreground hover:text-amber-500">
                      {inv.name}
                    </button>
                  </td>
                  <td className="px-2 py-1">
                    <span className="inline-flex items-center gap-1" style={{ color: CATEGORY_COLOR[inv.category as HolderCategory] ?? undefined }}>
                      <span className="h-1.5 w-1.5" style={{ backgroundColor: CATEGORY_COLOR[inv.category as HolderCategory] ?? "#64748b" }} />
                      {inv.investorType}
                      {inv.foreign && inv.category !== "foreign" ? " · F" : ""}
                    </span>
                  </td>
                  <td className="px-2 py-1 text-right font-semibold text-amber-600 dark:text-amber-400">{formatLKR(inv.totalWealthLkr)}</td>
                  <td className="px-2 py-1 text-right">{inv.companyCount}</td>
                  <td className={cn("px-2 py-1 text-right", (inv.qoqChangeLkr ?? 0) > 0 ? "text-emerald-500" : (inv.qoqChangeLkr ?? 0) < 0 ? "text-rose-500" : "text-muted-foreground")}>
                    {inv.qoqChangeLkr === null ? "n/a" : `${inv.qoqChangeLkr > 0 ? "+" : ""}${formatLKR(inv.qoqChangeLkr)}`}
                  </td>
                  <td className={cn("px-2 py-1 text-right", (inv.qoqChangePct ?? 0) > 0 ? "text-emerald-500" : (inv.qoqChangePct ?? 0) < 0 ? "text-rose-500" : "text-muted-foreground")}>
                    {inv.qoqChangePct === null ? "n/a" : formatPct(inv.qoqChangePct)}
                  </td>
                  <td className="px-2 py-1 text-muted-foreground" title={`${inv.qoqCompared} companies list the holder in both of their last two tables`}>
                    {inv.qoqCompared === 0 ? (
                      "n/a"
                    ) : (
                      <>
                        <span className="text-emerald-500">{inv.increased}</span> · <span className="text-rose-400">{inv.decreased}</span>
                      </>
                    )}
                  </td>
                  <td className="px-2 py-1 text-right text-muted-foreground">
                    {inv.entered > 0 ? <span className="text-sky-500">{inv.entered} · {formatLKR(inv.enteredLkr)}</span> : "—"}
                    {" / "}
                    {inv.exited > 0 ? <span className="text-rose-500">{inv.exited} · {formatLKR(inv.exitedLkr)}</span> : "—"}
                  </td>
                  <td className={cn("px-2 py-1 text-right", inv.todayPnlLkr >= 0 ? "text-emerald-500" : "text-rose-500")}>{formatPct(inv.todayPnlPct)}</td>
                  <td className="px-2 py-1">
                    <button type="button" onClick={() => onSelectStock(inv.topSymbol)} className="cursor-pointer text-sky-500 hover:underline">
                      {inv.topSymbol.split(".")[0]}
                    </button>
                  </td>
                  <td className="whitespace-nowrap px-2 py-1 text-muted-foreground">
                    {inv.asOfOldest === inv.asOfNewest ? inv.asOfNewest : `${inv.asOfOldest} → ${inv.asOfNewest}`}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      {data && data.investors.length < data.total && (
        <button
          type="button"
          onClick={() => setLimit(limit + PAGE)}
          disabled={query.isFetching}
          className="cursor-pointer border border-border bg-card py-1 font-mono text-[10.5px] text-muted-foreground hover:text-foreground disabled:opacity-50"
        >
          {query.isFetching ? t("investors.lb.loading") : t("investors.lb.more", { count: Math.min(PAGE, data.total - data.investors.length), rest: data.total - data.investors.length })}
        </button>
      )}
      {data && <p className="font-mono text-[9.5px] text-muted-foreground">QoQ: {data.qoqBasis}</p>}
    </div>
  );
}
