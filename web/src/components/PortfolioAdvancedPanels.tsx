import { useRef, useState } from "react";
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
import { Bot, Send, TrendingUp, Upload } from "lucide-react";
import { api } from "@/lib/api";
import { aiErrorText, aiReplyText } from "@/lib/aiReply";
import { requestLLMConfig } from "@/lib/llmConfig";
import { formatLKR, formatPct, formatPrice } from "@/lib/format";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

// The same model settings as every other AI caller: BYOK when set, else the server's model.
const loadBYOKConfig = requestLLMConfig;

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
