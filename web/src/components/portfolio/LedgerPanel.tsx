import { useMemo, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, RotateCcw, Trash2, Undo2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
  actionLabel,
  portfolioApi,
  type ActionInput,
  type ActionKind,
  type LedgerEntry,
  type PortfolioSummary,
} from "@/lib/api/portfolio";
import { deltaTone, fmtNum, fmtSign } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Basis, EmptyState, ErrorLine, fieldLabel, invalidateBooks, selectClass, short } from "./common";
import { t } from "@/lib/i18n";

const today = () => new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Colombo" });

type Filter = "all" | "trades" | "actions";

export function LedgerTable({ s, className }: { s: PortfolioSummary; className?: string }) {
  const qc = useQueryClient();
  const pid = s.portfolio.id;
  const [filter, setFilter] = useState<Filter>("all");
  const [sym, setSym] = useState("");
  const onDone = () => invalidateBooks(qc);
  const delTrade = useMutation({ mutationFn: (tid: number) => portfolioApi.deleteTrade(pid, tid), onSuccess: onDone });
  const setStatus = useMutation({
    mutationFn: ({ aid, status }: { aid: number; status: "applied" | "reversed" }) => portfolioApi.setActionStatus(pid, aid, status),
    onSuccess: onDone,
  });
  const delAction = useMutation({ mutationFn: (aid: number) => portfolioApi.deleteAction(pid, aid), onSuccess: onDone });
  const setWHT = useMutation({
    mutationFn: ({ aid, wht }: { aid: number; wht: number | null }) => portfolioApi.setActionWHT(pid, aid, wht),
    onSuccess: onDone,
  });
  const [whtEdit, setWhtEdit] = useState<{ aid: number; text: string } | null>(null);

  const rows = useMemo(() => {
    const q = sym.trim().toUpperCase();
    return s.ledger.filter((e) => {
      if (filter === "trades" && e.tradeId === undefined) return false;
      if (filter === "actions" && e.actionId === undefined) return false;
      return !q || e.symbol.includes(q);
    });
  }, [s.ledger, filter, sym]);

  const statusBadge = (e: LedgerEntry) => {
    if (e.actionId === undefined) return null;
    if (e.status === "reversed") return <Badge variant="outline">{t("portfolio.lg.reversed")}</Badge>;
    if (!e.entitled) return <Badge variant="outline">{t("portfolio.lg.notEntitled")}</Badge>;
    if (e.pending) return <Badge variant="sky">{t("portfolio.lg.due", { date: e.payDate })}</Badge>;
    return <Badge variant="positive">{e.auto ? t("portfolio.lg.auto") : t("portfolio.lg.recorded")}</Badge>;
  };

  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle>{t("portfolio.lg.title", { ledgerCount: s.ledger.length })}</CardTitle>
        <div className="flex items-center gap-1 font-mono text-[10px]">
          {(["all", "trades", "actions"] as const).map((f) => (
            <button
              key={f}
              type="button"
              onClick={() => setFilter(f)}
              className={cn(
                "border px-1.5 py-0.5 uppercase cursor-pointer",
                filter === f ? "border-amber-500/60 bg-amber-500/15 text-amber-600 dark:text-amber-400" : "border-transparent text-muted-foreground"
              )}
            >
              {f === "actions" ? t("portfolio.lg.corpActions") : f === "trades" ? t("portfolio.lg.trades") : t("alerts.all")}
            </button>
          ))}
          <input
            value={sym}
            onChange={(e) => setSym(e.target.value)}
            placeholder={t("common.symbol")}
            className="ml-1 h-6 w-20 border border-input bg-background px-1.5 uppercase outline-none focus:border-primary"
          />
        </div>
      </CardHeader>
      <div className="flex-1 overflow-x-auto">
        {rows.length === 0 ? (
          <div className="p-3">
            <EmptyState>{s.ledger.length === 0 ? t("portfolio.lg.noTrades") : t("portfolio.lg.noMatch")}</EmptyState>
          </div>
        ) : (
          <table className="w-full border-collapse text-xs">
            <thead>
              <tr className="border-b border-border bg-secondary/50 font-mono text-[10px] uppercase text-muted-foreground">
                <th className="px-2.5 py-1.5 text-left">{t("calendar.date")}</th>
                <th className="px-2 py-1.5 text-left">{t("common.type")}</th>
                <th className="px-2 py-1.5 text-left">{t("common.symbol")}</th>
                <th className="px-2 py-1.5 text-right">{t("investors.col.shares")}</th>
                <th className="px-2 py-1.5 text-right">{t("common.price")}</th>
                <th className="px-2 py-1.5 text-right">{t("portfolio.st.gross")}</th>
                <th className="px-2 py-1.5 text-right">{t("portfolio.lg.feesWht")}</th>
                <th className="px-2 py-1.5 text-right">{t("portfolio.lg.cash")}</th>
                <th className="px-2 py-1.5 text-right">{t("portfolio.st.realised")}</th>
                <th className="px-2 py-1.5 text-left">{t("common.status")}</th>
                <th className="px-2 py-1.5" />
              </tr>
            </thead>
            <tbody>
              {rows.map((e) => {
                const reversed = e.status === "reversed";
                const isDiv = e.type === "cash_dividend";
                return (
                  <tr
                    key={`${e.tradeId ?? "a"}-${e.actionId ?? "t"}`}
                    className={cn("border-b border-border/50 align-top", reversed && "opacity-50")}
                    title={[e.note, e.warning].filter(Boolean).join(" · ")}
                  >
                    <td className="whitespace-nowrap px-2.5 py-1 font-mono">{e.date}</td>
                    <td className="whitespace-nowrap px-2 py-1">
                      <span className={cn("font-semibold", e.type === "BUY" ? "text-emerald-600 dark:text-emerald-400" : e.type === "SELL" ? "text-rose-600 dark:text-rose-400" : "text-sky-600 dark:text-sky-400")}>
                        {actionLabel(e.type)}
                      </span>
                      {e.source && e.source !== "manual" && <span className="ml-1 font-mono text-[10px] text-muted-foreground">{e.source}</span>}
                    </td>
                    <td className="px-2 py-1 font-mono font-semibold">{short(e.symbol)}</td>
                    <td className="px-2 py-1 text-right tabular">
                      {e.tradeId !== undefined
                        ? fmtNum(Math.abs(e.sharesDelta), 0)
                        : e.sharesDelta !== 0
                          ? fmtSign(e.sharesDelta, 0)
                          : isDiv && e.entitled
                            ? t("portfolio.lg.on", { shares: fmtNum(e.sharesBefore, 0) })
                            : "—"}
                    </td>
                    <td className="px-2 py-1 text-right tabular">{e.price ? fmtNum(e.price, isDiv ? 4 : 2) : "—"}</td>
                    <td className="px-2 py-1 text-right tabular">{e.gross ? fmtNum(e.gross, 0) : "—"}</td>
                    <td className="px-2 py-1 text-right tabular text-muted-foreground">
                      {isDiv && e.actionId !== undefined ? (
                        whtEdit?.aid === e.actionId ? (
                          <form
                            onSubmit={(ev) => {
                              ev.preventDefault();
                              const t = whtEdit.text.trim();
                              setWHT.mutate({ aid: e.actionId!, wht: t === "" ? null : Number(t) });
                              setWhtEdit(null);
                            }}
                          >
                            <input
                              autoFocus
                              value={whtEdit.text}
                              onChange={(ev) => setWhtEdit({ aid: e.actionId!, text: ev.target.value })}
                              onBlur={() => setWhtEdit(null)}
                              placeholder={t("portfolio.lg.portfolioPct")}
                              className="h-5 w-16 border border-input bg-background px-1 text-right text-[10.5px]"
                            />
                          </form>
                        ) : (
                          <button
                            type="button"
                            title={t("portfolio.lg.whtOverride")}
                            onClick={() => setWhtEdit({ aid: e.actionId!, text: "" })}
                            className="underline decoration-dotted cursor-pointer"
                          >
                            {e.entitled ? `${fmtNum(e.wht ?? 0, 0)} (${fmtNum(e.whtPct ?? 0, 0)}%)` : "—"}
                          </button>
                        )
                      ) : e.fees ? (
                        fmtNum(e.fees, 2)
                      ) : (
                        "—"
                      )}
                    </td>
                    <td className={cn("px-2 py-1 text-right tabular", deltaTone(e.net))}>{e.net ? fmtSign(e.net, 0) : "—"}</td>
                    <td className={cn("px-2 py-1 text-right tabular", deltaTone(e.realised))}>{e.type === "SELL" ? fmtSign(e.realised ?? 0, 0) : ""}</td>
                    <td className="px-2 py-1">
                      {statusBadge(e)}
                      {e.warning && <div className="max-w-[180px] font-mono text-[10px] text-amber-600">{e.warning}</div>}
                    </td>
                    <td className="whitespace-nowrap px-2 py-1 text-right">
                      {e.tradeId !== undefined && (
                        <button
                          type="button"
                          aria-label={t("portfolio.lg.deleteTrade")}
                          onClick={() => delTrade.mutate(e.tradeId!)}
                          className="p-1 text-muted-foreground hover:text-rose-500 cursor-pointer"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      )}
                      {e.actionId !== undefined && (
                        <>
                          <button
                            type="button"
                            title={reversed ? t("portfolio.lg.applyAgain") : t("portfolio.lg.reverse")}
                            onClick={() => setStatus.mutate({ aid: e.actionId!, status: reversed ? "applied" : "reversed" })}
                            className="p-1 text-muted-foreground hover:text-foreground cursor-pointer"
                          >
                            {reversed ? <RotateCcw className="h-3.5 w-3.5" /> : <Undo2 className="h-3.5 w-3.5" />}
                          </button>
                          {!e.auto && (
                            <button
                              type="button"
                              aria-label={t("portfolio.lg.deleteAction")}
                              onClick={() => delAction.mutate(e.actionId!)}
                              className="p-1 text-muted-foreground hover:text-rose-500 cursor-pointer"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          )}
                        </>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
      <ErrorLine error={delTrade.error || setStatus.error || delAction.error || setWHT.error} />
      {s.warnings.length > 0 && (
        <div className="border-t border-border px-2.5 py-1 font-mono text-[10px] text-amber-600">{s.warnings.join(" · ")}</div>
      )}
      <Basis>{t("portfolio.lg.note", { defaultWhtPct: s.defaultWhtPct, whtSource: s.whtSource })}</Basis>
    </Card>
  );
}

export function TradeForm({ portfolioId, className }: { portfolioId: number; className?: string }) {
  const qc = useQueryClient();
  const [f, setF] = useState({ date: today(), symbol: "", side: "BUY" as "BUY" | "SELL", shares: "", price: "", fees: "", note: "" });
  const add = useMutation({
    mutationFn: () =>
      portfolioApi.addTrade(portfolioId, {
        date: f.date,
        symbol: f.symbol.trim(),
        side: f.side,
        shares: Number(f.shares),
        price: Number(f.price),
        fees: f.fees.trim() === "" ? null : Number(f.fees),
        note: f.note,
      }),
    onSuccess: () => {
      setF((x) => ({ ...x, symbol: "", shares: "", price: "", fees: "", note: "" }));
      invalidateBooks(qc);
    },
  });
  const est = Number(f.shares) * Number(f.price) * 0.0112;
  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle>{t("portfolio.lg.recordTrade")}</CardTitle>
      </CardHeader>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          add.mutate();
        }}
        className="grid grid-cols-2 gap-2 p-2.5"
      >
        <div>
          <label className={fieldLabel}>{t("calendar.date")}</label>
          <Input type="date" value={f.date} max={today()} onChange={(e) => setF({ ...f, date: e.target.value })} className="font-mono" />
        </div>
        <div>
          <label className={fieldLabel}>{t("backtest.col.side")}</label>
          <select value={f.side} onChange={(e) => setF({ ...f, side: e.target.value as "BUY" | "SELL" })} className={selectClass}>
            <option value="BUY">{t("common.buy")}</option>
            <option value="SELL">{t("common.sell")}</option>
          </select>
        </div>
        <div className="col-span-2">
          <label className={fieldLabel}>{t("common.symbol")}</label>
          <Input list="pf-stocks" value={f.symbol} onChange={(e) => setF({ ...f, symbol: e.target.value })} placeholder="JKH, COMB.N0000" className="font-mono uppercase" required />
        </div>
        <div>
          <label className={fieldLabel}>{t("investors.col.shares")}</label>
          <Input type="number" min="1" step="1" value={f.shares} onChange={(e) => setF({ ...f, shares: e.target.value })} className="font-mono" required />
        </div>
        <div>
          <label className={fieldLabel}>{t("quant.dca.priceLkr")}</label>
          <Input type="number" min="0.01" step="0.01" value={f.price} onChange={(e) => setF({ ...f, price: e.target.value })} className="font-mono" required />
        </div>
        <div className="col-span-2">
          <label className={fieldLabel}>{t("portfolio.lg.feesLabel", { est: est > 0 ? ` ≈ ${fmtNum(est, 2)}` : "" })}</label>
          <Input type="number" min="0" step="0.01" value={f.fees} onChange={(e) => setF({ ...f, fees: e.target.value })} className="font-mono" />
        </div>
        <Input className="col-span-2" value={f.note} maxLength={200} onChange={(e) => setF({ ...f, note: e.target.value })} placeholder={t("portfolio.lg.notePh")} />
        <div className="col-span-2">
          <ErrorLine error={add.error} />
          <Button type="submit" variant="default" className="w-full" disabled={add.isPending}>
            <Plus className="h-3.5 w-3.5" />{" "}{t("portfolio.lg.add", { f: f.side === "BUY" ? t("portfolio.lg.purchase") : t("portfolio.lg.sale") })}</Button>
        </div>
      </form>
    </Card>
  );
}

const KIND_HELP: Record<ActionKind, string> = {
  get cash_dividend() { return t("portfolio.lg.hint.cash_dividend"); },
  get scrip_dividend() { return t("portfolio.lg.hint.scrip_dividend"); },
  get split() { return t("portfolio.lg.hint.split"); },
  get bonus() { return t("portfolio.lg.hint.bonus"); },
  get rights() { return t("portfolio.lg.hint.rights"); },
};

export function ActionForm({ portfolioId, className }: { portfolioId: number; className?: string }) {
  const qc = useQueryClient();
  const [kind, setKind] = useState<ActionKind>("bonus");
  const [f, setF] = useState({ symbol: "", exDate: today(), payDate: "", dps: "", newShares: "1", heldShares: "10", price: "", shares: "", note: "" });
  const add = useMutation({
    mutationFn: () => {
      const n = (v: string) => (v.trim() === "" ? undefined : Number(v));
      const body: ActionInput = { symbol: f.symbol.trim(), kind, exDate: f.exDate, note: f.note };
      if (f.payDate) body.payDate = f.payDate;
      if (kind === "cash_dividend") body.dps = n(f.dps);
      if (kind === "scrip_dividend" || kind === "split" || kind === "bonus") {
        body.newShares = n(f.newShares);
        body.heldShares = n(f.heldShares);
      }
      if (kind === "scrip_dividend" || kind === "rights") body.price = n(f.price);
      if (kind === "rights") body.shares = n(f.shares);
      return portfolioApi.addAction(portfolioId, body);
    },
    onSuccess: () => {
      setF((x) => ({ ...x, symbol: "", note: "" }));
      invalidateBooks(qc);
    },
  });
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: e.target.value });
  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle>{t("portfolio.lg.recordAction")}</CardTitle>
      </CardHeader>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          add.mutate();
        }}
        className="grid grid-cols-2 gap-2 p-2.5"
      >
        <div className="col-span-2">
          <label className={fieldLabel}>{t("common.type")}</label>
          <select value={kind} onChange={(e) => setKind(e.target.value as ActionKind)} className={selectClass}>
            <option value="bonus">{t("portfolio.act.bonus")}</option>
            <option value="rights">{t("portfolio.act.rightsSub")}</option>
            <option value="cash_dividend">{t("portfolio.act.cash_dividend")}</option>
            <option value="scrip_dividend">{t("portfolio.act.scrip_dividend")}</option>
            <option value="split">{t("portfolio.act.split")}</option>
          </select>
          <p className="mt-1 font-mono text-[10px] text-muted-foreground">{KIND_HELP[kind]}</p>
        </div>
        <div className="col-span-2">
          <label className={fieldLabel}>{t("common.symbol")}</label>
          <Input list="pf-stocks" value={f.symbol} onChange={set("symbol")} className="font-mono uppercase" required />
        </div>
        <div>
          <label className={fieldLabel}>{kind === "split" ? t("portfolio.lg.effective") : t("portfolio.lg.xd")}</label>
          <Input type="date" value={f.exDate} onChange={set("exDate")} className="font-mono" required />
        </div>
        <div>
          <label className={fieldLabel}>{t("portfolio.lg.payDate")}</label>
          <Input type="date" value={f.payDate} onChange={set("payDate")} className="font-mono" disabled={kind === "split" || kind === "bonus"} />
        </div>
        {kind === "cash_dividend" && (
          <div className="col-span-2">
            <label className={fieldLabel}>{t("portfolio.lg.dps")}</label>
            <Input type="number" min="0" step="0.0001" value={f.dps} onChange={set("dps")} className="font-mono" required />
          </div>
        )}
        {(kind === "scrip_dividend" || kind === "split" || kind === "bonus") && (
          <>
            <div>
              <label className={fieldLabel}>{kind === "split" ? t("portfolio.lg.resulting") : t("portfolio.lg.newShares")}</label>
              <Input type="number" min="0" step="any" value={f.newShares} onChange={set("newShares")} className="font-mono" required />
            </div>
            <div>
              <label className={fieldLabel}>{kind === "split" ? t("portfolio.lg.perHeld") : t("portfolio.lg.forEvery")}</label>
              <Input type="number" min="0" step="any" value={f.heldShares} onChange={set("heldShares")} className="font-mono" required />
            </div>
          </>
        )}
        {(kind === "scrip_dividend" || kind === "rights") && (
          <div className={kind === "rights" ? "" : "col-span-2"}>
            <label className={fieldLabel}>{t("portfolio.lg.priceLkr", { kind: kind === "rights" ? t("portfolio.lg.subPrice") : t("portfolio.lg.issuePrice") })}</label>
            <Input type="number" min="0" step="0.01" value={f.price} onChange={set("price")} className="font-mono" required />
          </div>
        )}
        {kind === "rights" && (
          <div>
            <label className={fieldLabel}>{t("portfolio.lg.takenUp")}</label>
            <Input type="number" min="1" step="1" value={f.shares} onChange={set("shares")} className="font-mono" required />
          </div>
        )}
        <Input className="col-span-2" value={f.note} maxLength={200} onChange={set("note")} placeholder={t("portfolio.lg.notePh")} />
        <div className="col-span-2">
          <ErrorLine error={add.error} />
          <Button type="submit" variant="agent" className="w-full" disabled={add.isPending}>
            <Plus className="h-3.5 w-3.5" />{" "}{t("portfolio.lg.record", { kind: actionLabel(kind) })}</Button>
        </div>
      </form>
      <div className="flex-1" />
      <Basis>{t("portfolio.lg.autoNote")}</Basis>
    </Card>
  );
}
