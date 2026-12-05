import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  ArrowLeftRight,
  BarChart3,
  ExternalLink,
  Flame,
  Layers,
  Newspaper,
  Search,
  Sparkles,
  Users,
} from "lucide-react";
import { api } from "@/lib/api";
import { formatCompact, formatLKR, formatPct, formatPrice } from "@/lib/format";
import { InvestorLink } from "@/components/InvestorLink";
import { TickerLink } from "@/components/TickerLink";
import { useT } from "@/lib/i18n";
import { Skeleton } from "@/components/ui/skeleton";
import { MarketInternalsView, TurnoverFlowsView } from "@/components/internals/MarketInternalsView";
import { SectorFundamentalsTable } from "@/components/internals/SectorFundamentalsTable";

interface MarketInsightsViewProps {
  onSelectStock: (symbol: string) => void;
  onSelectInvestor?: (investorName: string) => void;
}

type InsightTab =
  | "smart"
  | "surge"
  | "crossings"
  | "shareholders"
  | "sentiment"
  | "internals"
  | "flows"
  | "sectors";

// Tabs that load their own data instead of the insights payload.
const SELF_LOADING: InsightTab[] = ["shareholders", "internals", "flows", "sectors"];

export function MarketInsightsView({
  onSelectStock,
  onSelectInvestor,
}: MarketInsightsViewProps) {
  const t = useT();
  const [tab, setTab] = useState<InsightTab>("smart");
  const [shInput, setShInput] = useState("");
  const [shQuery, setShQuery] = useState("");

  const insightsQuery = useQuery({
    queryKey: ["market-insights"],
    queryFn: api.marketInsights,
    staleTime: 60_000,
  });

  const shSearchQuery = useQuery({
    queryKey: ["insights-shareholders", shQuery],
    queryFn: () => api.searchShareholders(shQuery, 80),
    enabled: tab === "shareholders",
    staleTime: 60_000,
  });

  const data = insightsQuery.data;

  return (
    <div className="flex h-full min-h-0 flex-col border border-border bg-card">
      {/* Sub-navigation bar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-2.5 py-1.5">
        <div className="flex flex-wrap items-center gap-1">
          {(
            [
              { id: "smart", label: t("markets.insights.tab.smart"), icon: Sparkles },
              { id: "surge", label: t("markets.insights.tab.surge"), icon: Flame },
              { id: "crossings", label: t("markets.insights.tab.crossings"), icon: ArrowLeftRight },
              { id: "shareholders", label: t("markets.insights.tab.shareholders"), icon: Users },
              { id: "sentiment", label: t("markets.insights.tab.sentiment"), icon: Newspaper },
              { id: "internals", label: t("markets.insights.tab.internals"), icon: Activity },
              { id: "flows", label: t("markets.insights.tab.flows"), icon: BarChart3 },
              { id: "sectors", label: t("markets.insights.tab.sectors"), icon: Layers },
            ] as const
          ).map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              onClick={() => setTab(id)}
              className={`inline-flex items-center gap-1.5 border px-2.5 py-1 font-mono text-[10.5px] transition-colors ${
                tab === id
                  ? "border-amber-500/60 bg-amber-500/15 font-semibold text-amber-600 dark:text-amber-400"
                  : "border-transparent text-muted-foreground hover:border-border hover:text-foreground"
              }`}
            >
              <Icon className="h-3 w-3" />
              <span>{label}</span>
            </button>
          ))}
        </div>

        <span className="font-mono text-[9.5px] uppercase text-muted-foreground">
          {t("markets.insights.free")}
        </span>
      </div>

      {/* Main Content */}
      <div className="min-h-0 flex-1 overflow-auto p-2.5">
        {insightsQuery.isLoading && !SELF_LOADING.includes(tab) ? (
          <div className="space-y-2">
            {Array.from({ length: 8 }).map((_, i) => (
              <Skeleton key={i} className="h-9 w-full" />
            ))}
          </div>
        ) : null}

        {/* 1. SMART SORT */}
        {tab === "smart" && data && (
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2 py-1.5">{t("markets.insights.col.score")}</th>
                <th className="px-2 py-1.5">{t("markets.insights.col.tickerCompany")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.price")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.chg")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.turnover")}</th>
                <th className="px-2 py-1.5">{t("markets.insights.col.drivers")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {data.smartLeaders.map((st) => (
                <tr
                  key={st.symbol}
                  onClick={() => onSelectStock(st.symbol)}
                  className="cursor-pointer hover:bg-muted/40"
                >
                  <td className="px-2 py-1.5">
                    <span
                      className={`inline-flex border px-1.5 py-0.5 text-[10px] font-bold ${
                        st.smartScore >= 68
                          ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-500"
                          : st.smartScore <= 40
                            ? "border-rose-500/40 bg-rose-500/15 text-rose-500"
                            : "border-amber-500/40 bg-amber-500/15 text-amber-500"
                      }`}
                    >
                      {st.smartScore}
                    </span>
                  </td>
                  <td className="px-2 py-1.5">
                    <div className="font-semibold text-foreground">{st.shortSymbol}</div>
                    <div className="max-w-[180px] truncate font-sans text-[10px] text-muted-foreground">
                      {st.name}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 text-right font-semibold">{formatPrice(st.price)}</td>
                  <td
                    className={`px-2 py-1.5 text-right font-semibold ${
                      st.pct >= 0 ? "text-emerald-500" : "text-rose-500"
                    }`}
                  >
                    {formatPct(st.pct)}
                  </td>
                  <td className="px-2 py-1.5 text-right">{formatLKR(st.turnover)}</td>
                  <td className="px-2 py-1.5">
                    <div className="flex flex-wrap gap-1">
                      {(st.factors || []).slice(0, 3).map((f, i) => (
                        <span
                          key={i}
                          className="border border-border bg-background px-1.5 py-0.5 font-sans text-[9.5px] text-muted-foreground"
                        >
                          {f}
                        </span>
                      ))}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}

        {/* 2. TURNOVER SURGE */}
        {tab === "surge" && data && (
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2 py-1.5">{t("markets.insights.col.tickerCompany")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.surge")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.todayTo")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.avgTo")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.price")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.chg")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {data.turnoverSurge.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-3 py-8 text-center text-xs text-muted-foreground">
                    {t("markets.insights.noSurge")}
                  </td>
                </tr>
              ) : (
                data.turnoverSurge.map((it) => (
                  <tr
                    key={it.symbol}
                    onClick={() => onSelectStock(it.symbol)}
                    className="cursor-pointer hover:bg-muted/40"
                  >
                    <td className="px-2 py-1.5">
                      <div className="font-semibold text-foreground">{it.shortSymbol}</div>
                      <div className="max-w-[200px] truncate font-sans text-[10px] text-muted-foreground">
                        {it.name}
                      </div>
                    </td>
                    <td className="px-2 py-1.5 text-right">
                      <span className="border border-amber-500/50 bg-amber-500/15 px-1.5 py-0.5 font-bold text-amber-500">
                        {it.surgeRatio.toFixed(2)}x
                      </span>
                    </td>
                    <td className="px-2 py-1.5 text-right font-semibold">
                      {formatLKR(it.turnover)}
                    </td>
                    <td className="px-2 py-1.5 text-right text-muted-foreground">
                      {formatLKR(it.avgTurnover20)}
                    </td>
                    <td className="px-2 py-1.5 text-right">{formatPrice(it.price)}</td>
                    <td
                      className={`px-2 py-1.5 text-right font-semibold ${
                        it.pct >= 0 ? "text-emerald-500" : "text-rose-500"
                      }`}
                    >
                      {formatPct(it.pct)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        )}

        {/* 3. CROSSINGS HISTORY */}
        {tab === "crossings" && data && (
          <>
          <div className="border-b border-border px-2 py-1.5 font-sans text-[10.5px] text-muted-foreground">
            {t("markets.insights.crossingsNote")}
          </div>
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="sticky top-0 border-b border-border bg-card text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2 py-1.5">{t("markets.insights.col.date")}</th>
                <th className="px-2 py-1.5">{t("markets.insights.col.tickerCompany")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.crossVol")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.blocks")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.price")}</th>
                <th className="px-2 py-1.5 text-right">{t("markets.insights.col.valueLkr")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {data.crossings.length === 0 && (
                <tr>
                  <td colSpan={6} className="px-2 py-6 text-center font-sans text-xs text-muted-foreground">
                    {t("markets.insights.noCrossings")}
                  </td>
                </tr>
              )}
              {data.crossings.map((c, idx) => (
                <tr
                  key={`${c.tradeDate}-${c.symbol}-${idx}`}
                  onClick={() => onSelectStock(c.symbol)}
                  className="cursor-pointer hover:bg-muted/40"
                >
                  <td className="px-2 py-1.5 text-muted-foreground">{c.tradeDate}</td>
                  <td className="px-2 py-1.5">
                    <div className="font-semibold text-foreground">{c.symbol}</div>
                    <div className="max-w-[190px] truncate font-sans text-[10px] text-muted-foreground">
                      {c.name}
                    </div>
                  </td>
                  <td className="px-2 py-1.5 text-right">{formatCompact(c.crossingVolume)}</td>
                  <td className="px-2 py-1.5 text-right">{c.crossingTrades}</td>
                  <td className="px-2 py-1.5 text-right">{formatPrice(c.price)}</td>
                  <td className="px-2 py-1.5 text-right font-semibold text-amber-500">
                    {formatLKR(c.crossingValue)}
                    <span
                      className="ml-1 text-[9px] font-normal text-muted-foreground"
                      title={
                        c.valueSource === "detailedTrades"
                          ? t("markets.insights.exactTitle")
                          : t("markets.insights.estTitle")
                      }
                    >
                      {c.valueSource === "detailedTrades" ? t("markets.insights.exact") : t("markets.insights.est")}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          </>
        )}

        {/* 4. SHAREHOLDER SEARCH */}
        {tab === "shareholders" && (
          <div className="space-y-2.5">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setShQuery(shInput);
              }}
              className="flex flex-wrap items-center gap-2"
            >
              <div className="flex flex-1 items-center gap-1.5 border border-border bg-background px-2.5 py-1.5">
                <Search className="h-3.5 w-3.5 text-muted-foreground" />
                <input
                  value={shInput}
                  onChange={(e) => setShInput(e.target.value)}
                  placeholder={t("markets.insights.shPlaceholder")}
                  className="w-full bg-transparent font-mono text-xs text-foreground outline-none"
                />
              </div>
              <button
                type="submit"
                className="bg-amber-500 px-3 py-1.5 font-mono text-xs font-bold text-black"
              >
                {t("markets.insights.shSearch")}
              </button>
              {["EPF", "HWIC", "Melstacorp", "Bank of Ceylon"].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => {
                    setShInput(preset);
                    setShQuery(preset);
                  }}
                  className="border border-border bg-background px-2 py-1 font-mono text-[10px] text-muted-foreground hover:text-foreground"
                >
                  {preset}
                </button>
              ))}
            </form>

            <table className="w-full text-left font-mono text-[11px] tabular">
              <thead className="border-b border-border bg-muted/40 text-[9.5px] uppercase text-muted-foreground">
                <tr>
                  <th className="px-2 py-1.5">{t("markets.insights.col.shareholder")}</th>
                  <th className="px-2 py-1.5">{t("markets.insights.col.company")}</th>
                  <th className="px-2 py-1.5 text-right">{t("markets.insights.col.rank")}</th>
                  <th className="px-2 py-1.5 text-right">{t("markets.insights.col.shares")}</th>
                  <th className="px-2 py-1.5 text-right">{t("markets.insights.col.stake")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/40">
                {(shSearchQuery.data?.results || []).length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-3 py-8 text-center text-xs text-muted-foreground">
                      {t("markets.insights.shEmpty")}
                    </td>
                  </tr>
                ) : (
                  (shSearchQuery.data?.results || []).map((r, i) => (
                    <tr
                      key={`${r.symbol}-${r.rank}-${i}`}
                      className="hover:bg-muted/40"
                    >
                      <td className="px-2 py-1.5 font-sans text-xs font-medium">
                        <InvestorLink
                          name={r.shareholderName}
                          onNavigate={onSelectInvestor}
                          className="text-sky-600 dark:text-sky-400"
                        >
                          {r.shareholderName}
                        </InvestorLink>
                      </td>
                      <td className="px-2 py-1.5 font-semibold">
                        <TickerLink
                          symbol={r.symbol}
                          onNavigate={onSelectStock}
                          className="text-amber-500"
                        >
                          {r.symbol}
                        </TickerLink>
                      </td>
                      <td className="px-2 py-1.5 text-right text-muted-foreground">#{r.rank}</td>
                      <td className="px-2 py-1.5 text-right">{r.shares.toLocaleString()}</td>
                      <td className="px-2 py-1.5 text-right font-semibold text-emerald-500">
                        {r.pctHolding.toFixed(2)}%
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}

        {/* 5. MEDIA SENTIMENT */}
        {tab === "sentiment" && data && (
          <div className="space-y-3">
            <p className="font-mono text-[10px] text-muted-foreground">
              {t("markets.insights.sentimentNote")}
            </p>
            <div className="grid grid-cols-3 gap-2 font-mono">
              <div className="border border-emerald-500/35 bg-emerald-500/8 p-2.5">
                <div className="text-[9.5px] uppercase text-emerald-500">{t("markets.insights.positive")}</div>
                <div className="text-lg font-bold text-foreground tabular">
                  {data.sentimentDist.positive}
                </div>
              </div>
              <div className="border border-border bg-muted/30 p-2.5">
                <div className="text-[9.5px] uppercase text-muted-foreground">{t("markets.insights.neutral")}</div>
                <div className="text-lg font-bold text-foreground tabular">
                  {data.sentimentDist.neutral}
                </div>
              </div>
              <div className="border border-rose-500/35 bg-rose-500/8 p-2.5">
                <div className="text-[9.5px] uppercase text-rose-500">{t("markets.insights.negative")}</div>
                <div className="text-lg font-bold text-foreground tabular">
                  {data.sentimentDist.negative}
                </div>
              </div>
            </div>

            <div className="space-y-1.5">
              {data.mediaFeed.map((n, i) => (
                <a
                  key={i}
                  href={n.link}
                  target="_blank"
                  rel="noreferrer"
                  className="flex items-start justify-between gap-3 border border-border bg-background/60 p-2.5 hover:border-amber-500/40"
                >
                  <div className="min-w-0">
                    <div className="text-xs font-semibold text-foreground">{n.title}</div>
                    <div className="mt-1 flex flex-wrap items-center gap-2 font-mono text-[10px]">
                      <span
                        className={`border px-1.5 py-0.5 font-semibold ${
                          n.sentiment === "POSITIVE"
                            ? "border-emerald-500/40 bg-emerald-500/12 text-emerald-500"
                            : n.sentiment === "NEGATIVE"
                              ? "border-rose-500/40 bg-rose-500/12 text-rose-500"
                              : "border-border bg-muted text-muted-foreground"
                        }`}
                      >
                        {n.sentiment} ({n.sentimentScore >= 0 ? "+" : ""}
                        {n.sentimentScore.toFixed(2)})
                      </span>
                      <span className="text-muted-foreground">
                        {n.source} · {n.dateIso || n.date}
                      </span>
                    </div>
                  </div>
                  <ExternalLink className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                </a>
              ))}
            </div>
          </div>
        )}
        {tab === "internals" && <MarketInternalsView />}
        {tab === "flows" && <TurnoverFlowsView />}
        {tab === "sectors" && <SectorFundamentalsTable className="h-full" />}
      </div>
    </div>
  );
}
