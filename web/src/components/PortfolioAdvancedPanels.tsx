import { useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Bot, RotateCcw, Send, TrendingUp, Upload } from "lucide-react";
import { api, type StockQuote } from "@/lib/api";
import { aiErrorText, aiReplyText } from "@/lib/aiReply";
import { formatLKR, formatPct, formatPrice } from "@/lib/format";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

function loadBYOKConfig() {
  try {
    const raw = localStorage.getItem("cse-monitor-llm-cfg");
    if (raw) return JSON.parse(raw);
  } catch {
    // ignore
  }
  return undefined;
}

/** 400-Day Actual Portfolio Value History Chart powered by TimescaleDB historical candles */
export function PortfolioHistoryChart({ account = "real" }: { account?: "real" | "paper" }) {
  const histQuery = useQuery({
    queryKey: ["portfolio-history", account, 400],
    queryFn: () => api.portfolioHistory(account, 400),
    staleTime: 60_000,
  });

  const series = histQuery.data?.series || [];
  const latest = series[series.length - 1];
  const first = series[0];
  const isUp = (latest?.returnPct ?? 0) >= 0;

  return (
    <Card>
      <CardHeader className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <TrendingUp className="h-4 w-4 text-amber-500" />
          <CardTitle>
            400-Day Actual {account === "paper" ? "Paper" : "Portfolio"} Value History
          </CardTitle>
          {histQuery.data?.syntheticStatic && (
            <span className="border border-border bg-muted px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground">
              Back-projected from live holdings × TimescaleDB candles
            </span>
          )}
        </div>
        {latest && first && (
          <div className="flex items-center gap-3 font-mono text-xs tabular">
            <span className="text-muted-foreground">
              {first.date} → {latest.date} ({series.length} sessions)
            </span>
            <span className="font-bold text-foreground">{formatLKR(latest.totalValue)}</span>
            <span className={isUp ? "font-semibold text-emerald-500" : "font-semibold text-rose-500"}>
              {formatPct(latest.returnPct)}
            </span>
          </div>
        )}
      </CardHeader>

      <div className="h-[220px] w-full p-2.5">
        {histQuery.isLoading ? (
          <Skeleton className="h-full w-full" />
        ) : series.length < 2 ? (
          <div className="flex h-full items-center justify-center border border-dashed border-border font-mono text-xs text-muted-foreground">
            Add holdings, place a paper trade, or import ATrad transactions to generate your 400-day
            actual valuation curve.
          </div>
        ) : (
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={series} margin={{ top: 6, right: 12, left: 4, bottom: 0 }}>
              <defs>
                <linearGradient id="portValGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop
                    offset="5%"
                    stopColor={isUp ? "#10b981" : "#f43f5e"}
                    stopOpacity={0.28}
                  />
                  <stop offset="95%" stopColor={isUp ? "#10b981" : "#f43f5e"} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" opacity={0.5} />
              <XAxis
                dataKey="date"
                tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                minTickGap={36}
              />
              <YAxis
                tick={{ fontSize: 10, fill: "var(--muted-foreground)" }}
                tickFormatter={(v) => `${(Number(v) / 1e6).toFixed(2)}M`}
                width={58}
                domain={["auto", "auto"]}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: "var(--card)",
                  borderColor: "var(--border)",
                  fontSize: "11px",
                  fontFamily: "var(--font-mono)",
                }}
                formatter={(val) => [formatLKR(Number(val)), "Portfolio Value"]}
              />
              <Area
                type="monotone"
                dataKey="totalValue"
                stroke={isUp ? "#10b981" : "#f43f5e"}
                strokeWidth={2}
                fill="url(#portValGrad)"
                isAnimationActive={false}
              />
            </AreaChart>
          </ResponsiveContainer>
        )}
      </div>
    </Card>
  );
}

/** Paper Trading Simulator with realistic 1.12% CSE statutory fees */
export function PaperTradingDeskPanel({
  stocks,
  onInspectStock,
}: {
  stocks: StockQuote[];
  onInspectStock: (sym: string) => void;
}) {
  const qc = useQueryClient();
  const [symbol, setSymbol] = useState("JKH.N0000");
  const [side, setSide] = useState<"BUY" | "SELL">("BUY");
  const [shares, setShares] = useState("1000");
  const [limitPrice, setLimitPrice] = useState("");
  const [note, setNote] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const paperQuery = useQuery({
    queryKey: ["paper-summary"],
    queryFn: api.paperSummary,
    staleTime: 15_000,
  });

  const orderMut = useMutation({
    mutationFn: api.placePaperOrder,
    onSuccess: () => {
      setErrorMsg(null);
      setNote("");
      qc.invalidateQueries({ queryKey: ["paper-summary"] });
      qc.invalidateQueries({ queryKey: ["portfolio-history", "paper"] });
    },
    onError: (err) => setErrorMsg((err as Error).message),
  });

  const resetMut = useMutation({
    mutationFn: () => api.resetPaperAccount(1_000_000),
    onSuccess: () => {
      setErrorMsg(null);
      qc.invalidateQueries({ queryKey: ["paper-summary"] });
      qc.invalidateQueries({ queryKey: ["portfolio-history", "paper"] });
    },
  });

  const selectedQuote = useMemo(
    () => stocks.find((s) => s.symbol === symbol || s.shortSymbol === symbol.split(".")[0]),
    [stocks, symbol]
  );

  const qtyNum = Number(shares) || 0;
  // Paper orders have no order book: they fill at the last traded price, and a
  // limit only decides whether the order may fill (the server enforces this).
  const pxNum = selectedQuote?.price || 0;
  const estGross = qtyNum * pxNum;
  const estFees = estGross * 0.0112;
  const estNet = side === "BUY" ? estGross + estFees : Math.max(0, estGross - estFees);

  const data = paperQuery.data;

  return (
    <div className="space-y-3">
      {/* KPI Strip */}
      <div className="grid grid-cols-2 gap-2 md:grid-cols-5">
        {[
          { label: "Total Account Value", val: data ? formatLKR(data.totalValue) : "—" },
          { label: "Available Cash (LKR)", val: data ? formatLKR(data.account.cashLkr) : "—" },
          { label: "Equity Market Value", val: data ? formatLKR(data.equityValue) : "—" },
          {
            label: "Unrealized / Realized P&L",
            val: data
              ? `${formatLKR(data.unrealizedPnl)} / ${formatLKR(data.realizedPnl)}`
              : "—",
          },
          {
            label: "Total Return (CSE Fees Paid)",
            val: data ? `${formatPct(data.totalRetPct)} (${formatLKR(data.totalFees)})` : "—",
          },
        ].map((k) => (
          <div key={k.label} className="border border-border bg-card p-2.5">
            <div className="font-mono text-[9.5px] uppercase text-muted-foreground">{k.label}</div>
            <div className="mt-0.5 font-mono text-xs font-bold text-foreground tabular">
              {k.val}
            </div>
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 gap-3 lg:grid-cols-[330px_minmax(0,1fr)]">
        {/* Order Ticket */}
        <Card className="p-3">
          <div className="mb-2 flex items-center justify-between">
            <span className="font-mono text-[11px] font-bold uppercase tracking-wider text-amber-500">
              CSE Paper Order Ticket
            </span>
            <button
              type="button"
              onClick={() => resetMut.mutate()}
              className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
            >
              <RotateCcw className="h-2.5 w-2.5" /> Reset 1M
            </button>
          </div>

          <div className="mb-2.5 grid grid-cols-2 gap-1">
            {(["BUY", "SELL"] as const).map((s) => (
              <button
                key={s}
                type="button"
                onClick={() => setSide(s)}
                className={`py-1.5 font-mono text-xs font-bold ${
                  side === s
                    ? s === "BUY"
                      ? "bg-emerald-600 text-white"
                      : "bg-rose-600 text-white"
                    : "border border-border bg-background text-muted-foreground"
                }`}
              >
                {s}
              </button>
            ))}
          </div>

          <div className="space-y-2 font-mono text-xs">
            <div>
              <label className="text-[10px] uppercase text-muted-foreground">CSE Symbol</label>
              <select
                value={symbol}
                onChange={(e) => setSymbol(e.target.value)}
                className="mt-0.5 w-full border border-border bg-background px-2 py-1.5 text-xs text-foreground"
              >
                {stocks.slice(0, 120).map((st) => (
                  <option key={st.symbol} value={st.symbol}>
                    {st.symbol} — {st.name.slice(0, 26)} (LKR {formatPrice(st.price)})
                  </option>
                ))}
              </select>
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="text-[10px] uppercase text-muted-foreground">Quantity</label>
                <input
                  type="number"
                  min="1"
                  step="1"
                  value={shares}
                  onChange={(e) => setShares(e.target.value)}
                  className="mt-0.5 w-full border border-border bg-background px-2 py-1.5 text-xs"
                />
              </div>
              <div>
                <label className="text-[10px] uppercase text-muted-foreground">
                  Limit (Blank = Mkt)
                </label>
                <input
                  type="number"
                  step="0.1"
                  value={limitPrice}
                  onChange={(e) => setLimitPrice(e.target.value)}
                  placeholder={selectedQuote ? selectedQuote.price.toFixed(2) : "Market"}
                  className="mt-0.5 w-full border border-border bg-background px-2 py-1.5 text-xs"
                />
              </div>
            </div>
            <p className="text-[10px] text-muted-foreground">
              Fills immediately at the last traded price. A buy limit below it, or a sell limit above it, is rejected.
            </p>

            <div>
              <label className="text-[10px] uppercase text-muted-foreground">Trade Thesis Note</label>
              <input
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="e.g. Q2 earnings breakout"
                className="mt-0.5 w-full border border-border bg-background px-2 py-1.5 text-xs"
              />
            </div>

            <div className="space-y-1 border border-border bg-muted/30 p-2 text-[10.5px] tabular">
              <div className="flex justify-between">
                <span className="text-muted-foreground">Gross Value</span>
                <span>{formatLKR(estGross)}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-muted-foreground">CSE Statutory Fees (1.12%)</span>
                <span>{formatLKR(estFees)}</span>
              </div>
              <div className="flex justify-between border-t border-border pt-1 font-bold text-foreground">
                <span>{side === "BUY" ? "Total Debit" : "Net Proceeds"}</span>
                <span>{formatLKR(estNet)}</span>
              </div>
            </div>

            {errorMsg && (
              <div className="border border-rose-500/40 bg-rose-500/10 p-2 text-[10.5px] text-rose-500">
                {errorMsg}
              </div>
            )}

            <button
              type="button"
              disabled={orderMut.isPending || qtyNum <= 0}
              onClick={() =>
                orderMut.mutate({
                  symbol,
                  side,
                  shares: qtyNum,
                  limitPrice: Number(limitPrice) > 0 ? Number(limitPrice) : undefined,
                  note,
                })
              }
              className={`w-full py-2 font-mono text-xs font-bold text-white disabled:opacity-50 ${
                side === "BUY" ? "bg-emerald-600 hover:bg-emerald-700" : "bg-rose-600 hover:bg-rose-700"
              }`}
            >
              {orderMut.isPending ? "Executing…" : `EXECUTE PAPER ${side} (${symbol.split(".")[0]})`}
            </button>
          </div>
        </Card>

        {/* Open Positions + Blotter */}
        <div className="space-y-3">
          <Card>
            <CardHeader>
              <CardTitle>Open Paper Positions ({data?.positions.length ?? 0})</CardTitle>
            </CardHeader>
            <div className="overflow-x-auto">
              <table className="w-full text-left font-mono text-[11px] tabular">
                <thead className="border-b border-border bg-muted/30 text-[9.5px] uppercase text-muted-foreground">
                  <tr>
                    <th className="px-2.5 py-1.5">Symbol</th>
                    <th className="px-2 py-1.5 text-right">Shares</th>
                    <th className="px-2 py-1.5 text-right">Avg Cost</th>
                    <th className="px-2 py-1.5 text-right">LTP</th>
                    <th className="px-2 py-1.5 text-right">Mkt Value</th>
                    <th className="px-2.5 py-1.5 text-right">Unrealized P&amp;L</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/40">
                  {(data?.positions || []).length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-3 py-5 text-center text-xs text-muted-foreground">
                        No open paper positions yet. Execute a simulated CSE buy order on the left.
                      </td>
                    </tr>
                  ) : (
                    (data?.positions || []).map((p) => (
                      <tr
                        key={p.symbol}
                        onClick={() => onInspectStock(p.symbol)}
                        className="cursor-pointer hover:bg-muted/30"
                      >
                        <td className="px-2.5 py-1.5 font-semibold text-amber-500">{p.symbol}</td>
                        <td className="px-2 py-1.5 text-right">{p.shares.toLocaleString()}</td>
                        <td className="px-2 py-1.5 text-right">{formatPrice(p.avgCost)}</td>
                        <td className="px-2 py-1.5 text-right">{formatPrice(p.lastPrice)}</td>
                        <td className="px-2 py-1.5 text-right font-semibold">
                          {formatLKR(p.marketValue)}
                        </td>
                        <td
                          className={`px-2.5 py-1.5 text-right font-semibold ${
                            p.unrealizedPnl >= 0 ? "text-emerald-500" : "text-rose-500"
                          }`}
                        >
                          {formatLKR(p.unrealizedPnl)} ({formatPct(p.unrealizedPct)})
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Order Blotter ({data?.orders.length ?? 0})</CardTitle>
            </CardHeader>
            <div className="max-h-52 overflow-auto">
              <table className="w-full text-left font-mono text-[10.5px] tabular">
                <thead className="border-b border-border bg-muted/30 text-[9.5px] uppercase text-muted-foreground">
                  <tr>
                    <th className="px-2.5 py-1.5">Date</th>
                    <th className="px-2 py-1.5">Side</th>
                    <th className="px-2 py-1.5">Symbol</th>
                    <th className="px-2 py-1.5 text-right">Qty</th>
                    <th className="px-2 py-1.5 text-right">Price</th>
                    <th className="px-2.5 py-1.5 text-right">CSE Fees</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border/40">
                  {(data?.orders || [])
                    .slice()
                    .reverse()
                    .map((o) => (
                      <tr key={o.id}>
                        <td className="px-2.5 py-1 text-muted-foreground">{o.tradeDate}</td>
                        <td
                          className={`px-2 py-1 font-bold ${
                            o.side === "BUY" ? "text-emerald-500" : "text-rose-500"
                          }`}
                        >
                          {o.side}
                        </td>
                        <td className="px-2 py-1 font-semibold">{o.symbol}</td>
                        <td className="px-2 py-1 text-right">{o.shares.toLocaleString()}</td>
                        <td className="px-2 py-1 text-right">{formatPrice(o.price)}</td>
                        <td className="px-2.5 py-1 text-right text-muted-foreground">
                          {formatLKR(o.feesLkr)}
                        </td>
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
      </div>

      <PortfolioHistoryChart account="paper" />
    </div>
  );
}

/** ATrad CSV/TSV Importer + Real Transaction Ledger */
export function ATradImportPanel() {
  const qc = useQueryClient();
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [rawText, setRawText] = useState(
    "Date,Symbol,Side,Quantity,Price,Fees\n2026-06-15,JKH.N0000,BUY,5000,19.40,1086.40\n2026-08-20,COMB.N0000,BUY,1000,118.50,1327.20"
  );
  const [status, setStatus] = useState<string | null>(null);

  const txQuery = useQuery({
    queryKey: ["portfolio-transactions", "real"],
    queryFn: () => api.portfolioTransactions("real"),
    staleTime: 30_000,
  });

  const importMut = useMutation({
    mutationFn: api.importATrad,
    onSuccess: (res) => {
      const extra = [
        res.duplicateTransactions ? `${res.duplicateTransactions} already imported (skipped)` : "",
        res.skippedRows ? `${res.skippedRows} unreadable rows skipped` : "",
      ]
        .filter(Boolean)
        .join("; ");
      setStatus(
        `Imported ${res.importedTransactions} new ATrad transactions and rebuilt ${res.syncedHoldings} imported holdings.${extra ? ` ${extra}.` : ""}`
      );
      qc.invalidateQueries({ queryKey: ["portfolio"] });
      qc.invalidateQueries({ queryKey: ["portfolio-transactions", "real"] });
      qc.invalidateQueries({ queryKey: ["portfolio-history", "real"] });
    },
    onError: (err) => setStatus(`Import error: ${(err as Error).message}`),
  });

  const handleFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const txt = await file.text();
    setRawText(txt);
  };

  return (
    <div className="space-y-3">
      <Card className="p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-bold text-foreground">
              Import Transactions from ATrad (CSV / TSV / Copy-Paste)
            </h3>
            <p className="font-mono text-[10.5px] text-muted-foreground">
              Auto-detects Date, Symbol/Security, Side (BUY/SELL), Quantity, Price &amp; CSE Fees
              (auto-calculates 1.12% if fees omitted)
            </p>
          </div>
          <div className="flex items-center gap-2">
            <input
              ref={fileRef}
              type="file"
              accept=".csv,.tsv,.txt"
              onChange={(e) => void handleFile(e)}
              className="hidden"
            />
            <button
              type="button"
              onClick={() => fileRef.current?.click()}
              className="inline-flex items-center gap-1.5 border border-border bg-background px-2.5 py-1 font-mono text-xs hover:border-amber-500/50"
            >
              <Upload className="h-3.5 w-3.5" /> Load ATrad CSV
            </button>
            <button
              type="button"
              disabled={importMut.isPending || !rawText.trim()}
              onClick={() => importMut.mutate(rawText)}
              className="bg-amber-500 px-3 py-1 font-mono text-xs font-bold text-black disabled:opacity-50"
            >
              {importMut.isPending ? "Importing…" : "Import & Sync Holdings"}
            </button>
          </div>
        </div>

        <textarea
          rows={6}
          value={rawText}
          onChange={(e) => setRawText(e.target.value)}
          className="mt-2.5 w-full border border-border bg-background p-2 font-mono text-xs text-foreground outline-none focus:border-amber-500"
        />

        {status && (
          <div className="mt-2 border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-1.5 font-mono text-xs text-emerald-500">
            {status}
          </div>
        )}
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>
            Imported &amp; Recorded Ledger ({txQuery.data?.transactions.length ?? 0})
          </CardTitle>
        </CardHeader>
        <div className="max-h-64 overflow-auto">
          <table className="w-full text-left font-mono text-[11px] tabular">
            <thead className="border-b border-border bg-muted/30 text-[9.5px] uppercase text-muted-foreground">
              <tr>
                <th className="px-2.5 py-1.5">Date</th>
                <th className="px-2 py-1.5">Source</th>
                <th className="px-2 py-1.5">Side</th>
                <th className="px-2 py-1.5">Symbol</th>
                <th className="px-2 py-1.5 text-right">Shares</th>
                <th className="px-2 py-1.5 text-right">Price</th>
                <th className="px-2.5 py-1.5 text-right">Fees</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/40">
              {(txQuery.data?.transactions || []).map((t) => (
                <tr key={t.id}>
                  <td className="px-2.5 py-1.5 text-muted-foreground">{t.tradeDate}</td>
                  <td className="px-2 py-1.5 uppercase text-sky-500">{t.source}</td>
                  <td
                    className={`px-2 py-1.5 font-bold ${
                      t.side === "BUY" ? "text-emerald-500" : "text-rose-500"
                    }`}
                  >
                    {t.side}
                  </td>
                  <td className="px-2 py-1.5 font-semibold">{t.symbol}</td>
                  <td className="px-2 py-1.5 text-right">{t.shares.toLocaleString()}</td>
                  <td className="px-2 py-1.5 text-right">{formatPrice(t.price)}</td>
                  <td className="px-2.5 py-1.5 text-right text-muted-foreground">
                    {formatLKR(t.feesLkr)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}

/** Portfolio Analysis AI Chat */
export function PortfolioAIChatPanel({
  summaryText,
  topSymbol,
}: {
  summaryText: string;
  topSymbol: string;
}) {
  const [input, setInput] = useState("");
  const [messages, setMessages] = useState<{ role: "user" | "assistant"; text: string }[]>([]);

  const chatMut = useMutation({
    mutationFn: (q: string) =>
      api.aiChat({
        persona: "portfolio_manager",
        symbol: topSymbol || "JKH.N0000",
        prompt: `Portfolio Context:\n${summaryText}\n\nQuestion: ${q}`,
        llm: loadBYOKConfig(),
      }),
    onSuccess: (res) => {
      setMessages((prev) => [...prev, { role: "assistant", text: aiReplyText(res) }]);
    },
    onError: (err) => {
      setMessages((prev) => [...prev, { role: "assistant", text: aiErrorText(err) }]);
    },
  });

  const send = (preset?: string) => {
    const q = (preset ?? input).trim();
    if (!q || chatMut.isPending) return;
    setMessages((prev) => [...prev, { role: "user", text: q }]);
    if (!preset) setInput("");
    chatMut.mutate(q);
  };

  return (
    <Card className="flex h-[420px] flex-col">
      <CardHeader className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Bot className="h-4 w-4 text-sky-500" />
          <CardTitle>Portfolio Analysis AI Chat</CardTitle>
        </div>
        <div className="flex flex-wrap gap-1">
          {[
            "Analyze my sector concentration & Sri Lanka macro risk",
            "Which position has the weakest risk/reward?",
            "Suggest rebalancing ideas for CSE dividend income",
          ].map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => send(p)}
              className="border border-border bg-background px-2 py-0.5 font-mono text-[10px] text-muted-foreground hover:text-foreground"
            >
              {p}
            </button>
          ))}
        </div>
      </CardHeader>
      <div className="flex-1 space-y-2 overflow-y-auto p-3 text-xs">
        {messages.length === 0 ? (
          <div className="font-mono text-xs text-muted-foreground">
            Ask the Portfolio Risk Manager to audit your CSE holdings, concentration, dividend
            yield, FX/rate exposure, or rebalancing options.
          </div>
        ) : (
          messages.map((m, i) => (
            <div
              key={i}
              className={`max-w-[90%] whitespace-pre-line border p-2.5 ${
                m.role === "user"
                  ? "ml-auto border-amber-500/40 bg-amber-500/10"
                  : "border-border bg-background"
              }`}
            >
              {m.text}
            </div>
          ))
        )}
      </div>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
        className="flex items-center gap-2 border-t border-border p-2"
      >
        <input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Ask about your portfolio allocation, P&L drivers, or CSE hedges..."
          className="flex-1 border border-border bg-background px-2.5 py-1.5 font-mono text-xs outline-none focus:border-sky-500"
        />
        <button
          type="submit"
          disabled={chatMut.isPending || !input.trim()}
          className="inline-flex items-center gap-1 bg-sky-500 px-3 py-1.5 font-mono text-xs font-semibold text-white disabled:opacity-50"
        >
          <Send className="h-3.5 w-3.5" /> Analyze
        </button>
      </form>
    </Card>
  );
}
