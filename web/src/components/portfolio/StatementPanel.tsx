import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Download, FileSpreadsheet } from "lucide-react";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { actionLabel, portfolioApi, type HoldingLine, type LedgerEntry } from "@/lib/api/portfolio";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, bookKey, short } from "./common";
import { t } from "@/lib/i18n";

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div>
      <div className="bg-muted/40 px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">{title}</div>
      {children}
    </div>
  );
}

const th = "px-2 py-1 font-mono text-[10px] uppercase text-muted-foreground";

function EntryTable({ rows, kind }: { rows: LedgerEntry[]; kind: "trades" | "dividends" | "actions" }) {
  if (rows.length === 0) return <div className="px-2.5 py-2 font-mono text-[11px] text-muted-foreground">{t("portfolio.st.none")}</div>;
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-xs">
        <thead>
          <tr className="border-b border-border">
            <th className={cn(th, "text-left")}>{kind === "dividends" ? t("portfolio.st.xdDate") : t("calendar.date")}</th>
            <th className={cn(th, "text-left")}>{t("common.symbol")}</th>
            <th className={cn(th, "text-left")}>{t("common.type")}</th>
            <th className={cn(th, "text-right")}>{t("investors.col.shares")}</th>
            <th className={cn(th, "text-right")}>{kind === "dividends" ? t("portfolio.st.dpsPrice") : t("common.price")}</th>
            <th className={cn(th, "text-right")}>{t("portfolio.st.gross")}</th>
            <th className={cn(th, "text-right")}>{kind === "dividends" ? t("portfolio.st.wht") : t("backtest.col.fees")}</th>
            <th className={cn(th, "text-right")}>{t("portfolio.st.net")}</th>
            {kind === "trades" && <th className={cn(th, "text-right")}>{t("portfolio.st.realised")}</th>}
            {kind === "dividends" && <th className={cn(th, "text-left")}>{t("portfolio.st.paid")}</th>}
          </tr>
        </thead>
        <tbody>
          {rows.map((e, i) => (
            <tr key={i} className="border-b border-border/40">
              <td className="px-2 py-0.5 font-mono">{e.date}</td>
              <td className="px-2 py-0.5 font-mono font-semibold">{short(e.symbol)}</td>
              <td className="px-2 py-0.5">{actionLabel(e.type)}</td>
              <td className="px-2 py-0.5 text-right tabular">
                {fmtNum(kind === "dividends" && e.type === "cash_dividend" ? e.sharesBefore : Math.abs(e.sharesDelta), 0)}
              </td>
              <td className="px-2 py-0.5 text-right tabular">{e.price ? fmtNum(e.price, 4) : "—"}</td>
              <td className="px-2 py-0.5 text-right tabular">{fmtNum(e.gross)}</td>
              <td className="px-2 py-0.5 text-right tabular">{fmtNum(kind === "dividends" ? (e.wht ?? 0) : (e.fees ?? 0))}</td>
              <td className={cn("px-2 py-0.5 text-right tabular", deltaTone(e.net))}>{fmtSign(e.net)}</td>
              {kind === "trades" && (
                <td className={cn("px-2 py-0.5 text-right tabular", deltaTone(e.realised))}>{e.type === "SELL" ? fmtSign(e.realised ?? 0) : ""}</td>
              )}
              {kind === "dividends" && <td className="px-2 py-0.5 font-mono">{e.payDate || e.date}</td>}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Holdings({ rows }: { rows: HoldingLine[] }) {
  if (rows.length === 0) return <div className="px-2.5 py-2 font-mono text-[11px] text-muted-foreground">{t("portfolio.st.noHoldings")}</div>;
  return (
    <div className="divide-y divide-border/40">
      {rows.map((h) => (
        <div key={h.symbol} className="grid grid-cols-[minmax(0,1fr)_auto_auto] gap-3 px-2.5 py-0.5 text-xs">
          <span className="font-mono font-semibold">{short(h.symbol)}</span>
          <span className="tabular">{fmtNum(h.shares, 0)} sh</span>
          <span className="w-28 text-right tabular text-muted-foreground">cost {fmtNum(h.cost, 0)}</span>
        </div>
      ))}
    </div>
  );
}

/** Activity statement for a Sri Lankan year of assessment (1 April to 31 March). */
export function StatementPanel({ portfolioId }: { portfolioId: number }) {
  const [year, setYear] = useState<string>("");
  const q = useQuery({
    queryKey: bookKey(portfolioId, "statement", year),
    queryFn: () => portfolioApi.statement(portfolioId, year || undefined),
    staleTime: 60_000,
  });
  if (q.isLoading) return <Skeleton className="h-[420px] w-full" />;
  if (q.isError) return <Card className="p-4 font-mono text-xs text-rose-500">{(q.error as Error).message}</Card>;
  const { statement: st, years } = q.data!;
  const tot = st.totals;
  const startYear = st.period.from.slice(0, 4);
  const totals: [string, number, boolean?][] = [
    [t("portfolio.st.purchases"), tot.bought],
    [t("portfolio.st.sales"), tot.sold],
    [t("backtest.col.fees"), tot.fees],
    [t("portfolio.st.realisedGain"), tot.realisedGain, true],
    [t("portfolio.st.divGross"), tot.dividendsGross],
    [t("portfolio.st.whtLong"), tot.wht],
    [t("portfolio.st.divNet"), tot.dividendsNet],
    [t("portfolio.st.scrip"), tot.scripValue],
    [t("portfolio.st.rights"), tot.rightsPaid],
  ];
  return (
    <div className="grid grid-cols-1 items-stretch gap-2.5 xl:grid-cols-[300px_minmax(0,1fr)]">
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="h-3.5 w-3.5 text-amber-500" />
            <CardTitle>{t("portfolio.tab.statement")}</CardTitle>
          </div>
        </CardHeader>
        <div className="space-y-2 p-2.5">
          <select
            value={year || startYear}
            onChange={(e) => setYear(e.target.value)}
            className="h-7 w-full border border-input bg-background px-2 font-mono text-xs"
          >
            {(years.length ? years : [st.period]).map((y) => (
              <option key={y.label} value={y.from.slice(0, 4)}>
                {y.label} ({y.from} to {y.to})
              </option>
            ))}
          </select>
          <a
            href={portfolioApi.statementCsvUrl(portfolioId, startYear)}
            className="flex h-7 items-center justify-center gap-1.5 border border-border bg-primary text-xs font-medium text-primary-foreground hover:bg-primary/90"
          >
            <Download className="h-3.5 w-3.5" />{" "}{t("portfolio.st.csv")}</a>
        </div>
        <div className="divide-y divide-border/50 border-t border-border">
          {totals.map(([label, v, signed]) => (
            <div key={label} className="flex justify-between px-2.5 py-1 text-xs">
              <span className="text-muted-foreground">{label}</span>
              <span className={cn("tabular font-semibold", signed && deltaTone(v))}>{signed ? fmtSign(v) : fmtNum(v)}</span>
            </div>
          ))}
        </div>
        <div className="flex-1" />
        <Basis>
          {st.notes.map((n) => (
            <div key={n}>{n}</div>
          ))}
        </Basis>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>{t("portfolio.st.yoa", { label: st.period.label, trades: st.trades.length, dividends: st.dividends.length })}</CardTitle>
        </CardHeader>
        <div className="flex-1 overflow-y-auto">
          {st.trades.length + st.dividends.length + st.actions.length + st.opening.length + st.closing.length === 0 ? (
            <div className="p-3">
              <EmptyState>{t("portfolio.st.noActivity")}</EmptyState>
            </div>
          ) : (
            <>
              <Section title={t("portfolio.st.tradesTitle")}>
                <EntryTable rows={st.trades} kind="trades" />
              </Section>
              <Section title={t("calendar.type.dividend")}>
                <EntryTable rows={st.dividends} kind="dividends" />
              </Section>
              <Section title={t("portfolio.st.actionsTitle")}>
                <EntryTable rows={st.actions} kind="actions" />
              </Section>
              <div className="grid grid-cols-1 md:grid-cols-2">
                <Section title={t("portfolio.st.holdingsAt", { date: st.period.from })}>
                  <Holdings rows={st.opening} />
                </Section>
                <Section title={t("portfolio.st.holdingsAt", { date: st.period.to })}>
                  <Holdings rows={st.closing} />
                </Section>
              </div>
            </>
          )}
        </div>
      </Card>
    </div>
  );
}
