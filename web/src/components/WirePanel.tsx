import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardHeader, CardTitle } from "@/components/ui/card";
import { TickerLink } from "@/components/TickerLink";
import { api, type Announcement, type FinancialReport, type NewsItem, type StockQuote } from "@/lib/api";
import { cn } from "@/lib/utils";

interface WirePanelProps {
  announcements: Announcement[];
  financials: FinancialReport[];
  news: NewsItem[];
  stocks?: StockQuote[];
  onOpenProfile?: (symbol: string) => void;
}

export function WirePanel({
  announcements,
  financials,
  news,
  stocks = [],
  onOpenProfile,
}: WirePanelProps) {
  const [tab, setTab] = useState<"announcements" | "financials" | "news">("announcements");
  // Same query key as the App-level wire query, so this reuses its cache and
  // only adds the per-source health that the news list itself does not carry.
  const newsQuery = useQuery({ queryKey: ["wire-news"], queryFn: api.wireNews, refetchInterval: 300_000 });
  const sources = newsQuery.data?.sources || [];
  const sourcesUp = sources.filter((src) => src.ok).length;

  const symByCompany = useMemo(() => {
    const m = new Map<string, string>();
    for (const s of stocks) {
      m.set(s.name.toUpperCase().trim(), s.symbol);
    }
    return m;
  }, [stocks]);

  const resolveSymbol = (sym?: string, company?: string) => {
    if (sym && sym.trim()) return sym.trim().toUpperCase();
    if (company) return symByCompany.get(company.toUpperCase().trim()) || "";
    return "";
  };

  return (
    <Card className="flex-1 min-h-[260px] lg:min-h-0">
      <CardHeader>
        <div className="flex items-center gap-2">
          <Badge variant="amber">WIRE · CN</Badge>
          <CardTitle>Market Disclosures &amp; News</CardTitle>
        </div>
        <div className="inline-flex rounded-md border border-border bg-background p-0.5">
          {(
            [
              { id: "announcements", label: "Filings" },
              { id: "financials", label: "PDFs" },
              { id: "news", label: "News" },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setTab(t.id)}
              className={cn(
                "rounded px-2 py-0.5 text-[11px] font-medium cursor-pointer",
                tab === t.id
                  ? "bg-secondary text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              )}
            >
              {t.label}
            </button>
          ))}
        </div>
      </CardHeader>

      <div className="flex-1 min-h-0 divide-y divide-border/60 overflow-y-auto">
        {tab === "announcements" &&
          announcements.slice(0, 18).map((a) => {
            const sym = resolveSymbol(a.symbol, a.company);
            return (
              <div key={a.id} className="px-3 py-2 hover:bg-accent/50">
                <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
                  <span className="truncate font-semibold text-amber-600 dark:text-amber-400">
                    {a.category}
                  </span>
                  <span className="shrink-0 text-muted-foreground">{a.date}</span>
                </div>
                <div className="mt-0.5 text-xs font-medium">
                  {sym ? (
                    <TickerLink symbol={sym} onNavigate={onOpenProfile} className="text-foreground">
                      {a.company}
                      <span className="ml-1.5 font-mono text-[10px] text-amber-500">
                        ({sym.split(".")[0]})
                      </span>
                    </TickerLink>
                  ) : (
                    a.company
                  )}
                </div>
              </div>
            );
          })}

        {tab === "financials" &&
          financials.slice(0, 15).map((f) => (
            <a
              key={f.id}
              href={f.pdfUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="block px-3 py-2 hover:bg-accent/50"
            >
              <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
                <span className="font-semibold text-amber-600 dark:text-amber-400">
                  {f.symbol || "CSE"} · PDF
                </span>
                <span className="text-muted-foreground">{f.uploadedDate}</span>
              </div>
              <div className="mt-0.5 text-xs font-medium">{f.company}</div>
              <div className="mt-0.5 flex items-center gap-1 text-[11px] text-muted-foreground">
                <span className="truncate">{f.title}</span>
                <ExternalLink className="h-3 w-3 shrink-0" />
              </div>
            </a>
          ))}

        {tab === "news" && sources.length > 0 && (
          <div
            className="px-3 py-1.5 font-mono text-[10px] text-muted-foreground"
            title={sources
              .map(
                (src) =>
                  `${src.name}: ${src.ok ? "ok" : `failing (${src.lastError || "error"})`}${
                    src.stale ? ", showing last-known-good items" : ""
                  }${src.lastSuccess ? `, last success ${src.lastSuccess}` : ""}`
              )
              .join("\n")}
          >
            Sources {sourcesUp}/{sources.length} up:{" "}
            {sources.map((src, i) => (
              <span key={src.id} className={src.ok ? "" : "text-amber-600 dark:text-amber-400"}>
                {i > 0 ? " · " : ""}
                {src.name}
                {src.ok ? "" : src.stale ? " (cached)" : " (down)"}
              </span>
            ))}
          </div>
        )}
        {tab === "news" && news.length === 0 && (
          <div className="px-3 py-6 text-center text-xs text-muted-foreground">
            No news items available. {sources.length > 0 && sourcesUp === 0 ? "All news sources are failing." : ""}
          </div>
        )}
        {tab === "news" &&
          news.map((n, idx) => (
            <a
              key={idx}
              href={n.link}
              target="_blank"
              rel="noopener noreferrer"
              className="block px-3 py-2 hover:bg-accent/50"
            >
              <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
                <span className="text-sky-600 dark:text-sky-400">
                  {n.source} · {n.category || "Market"}
                </span>
                <span className="text-muted-foreground">{n.dateIso || n.date}</span>
              </div>
              <div className="mt-0.5 flex items-start justify-between gap-2 text-xs font-medium">
                <span>{n.title}</span>
                <ExternalLink className="mt-0.5 h-3 w-3 shrink-0 text-muted-foreground" />
              </div>
            </a>
          ))}
      </div>
    </Card>
  );
}
