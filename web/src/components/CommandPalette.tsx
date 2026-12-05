import { useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowUpRight,
  Building2,
  ExternalLink,
  FileText,
  Layers,
  Megaphone,
  Search,
  Terminal,
  Users,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { api, type SectorQuote, type StockQuote } from "@/lib/api";
import { deltaTone, fmtCompact, fmtNum, fmtSign, lkrSymbol } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useT } from "@/lib/i18n";
import { chooseLanguage } from "@/lib/i18n/sync";
import type { ScreenerPreset } from "./FilterSidebar";
import type { DeskId } from "./DeskRail";
import { sectorLabel } from "@/lib/i18n/serverLabels";

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  stocks: StockQuote[];
  sectors?: SectorQuote[];
  onSelectStock: (sym: string) => void;
  onSelectInvestor?: (investorName: string) => void;
  onSelectSector?: (sectorName: string) => void;
  onSelectASPI: () => void;
  onSelectPreset: (p: ScreenerPreset) => void;
  onSelectDesk: (desk: DeskId) => void;
  onToggleTheme: () => void;
  onOpenContext: () => void;
}

interface PaletteEntry {
  id: string;
  kind: "stock" | "sector" | "shareholder" | "command" | "filing" | "announcement";
  run: () => void;
}

export function CommandPalette({
  open,
  onOpenChange,
  stocks,
  sectors = [],
  onSelectStock,
  onSelectInvestor,
  onSelectSector,
  onSelectASPI,
  onSelectPreset,
  onSelectDesk,
  onToggleTheme,
  onOpenContext,
}: CommandPaletteProps) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [activeIdx, setActiveIdx] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (document.activeElement as HTMLElement | null)?.tagName;
      const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        onOpenChange(!open);
      } else if (!typing && e.key === "/") {
        e.preventDefault();
        onOpenChange(true);
      } else if (e.key === "Escape" && open) {
        onOpenChange(false);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onOpenChange]);

  useEffect(() => {
    if (open) {
      setQuery("");
      setDebounced("");
      setActiveIdx(0);
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  }, [open]);

  useEffect(() => {
    const id = setTimeout(() => setDebounced(query.trim()), 140);
    return () => clearTimeout(id);
  }, [query]);

  // Live backend universal search (shareholders, announcements, filings, news + all CSE symbols).
  const remoteQuery = useQuery({
    queryKey: ["universal-search", debounced],
    queryFn: () => api.universalSearch(debounced),
    enabled: open && debounced.length >= 2,
    staleTime: 30_000,
  });

  const commands = useMemo(
    () => [
      { code: "MKT", label: t("shell.palette.cmd.MKT"), keywords: "markets screener tape equities", run: () => onSelectDesk("markets") },
      { code: "DES", label: t("shell.palette.cmd.DES"), keywords: "equity profile financials shareholders peers", run: () => onSelectDesk("explorer") },
      { code: "OWN", label: t("shell.palette.cmd.OWN"), keywords: "investors shareholders wealth epf hwic ownership", run: () => onSelectDesk("investors") },
      { code: "QUAD", label: t("shell.palette.cmd.QUAD"), keywords: "multiview multi monitor split quad windows", run: () => onSelectDesk("multiview") },
      { code: "GEO", label: t("shell.palette.cmd.GEO"), keywords: "geopolitics shock map lanka", run: () => onSelectDesk("geopolitics") },
      { code: "ECST", label: t("shell.palette.cmd.ECST"), keywords: "economics cbsl tbill yield gdp inflation", run: () => onSelectDesk("economics") },
      { code: "RSCH", label: t("shell.palette.cmd.RSCH"), keywords: "research seasonality reaction earnings scenario stress regime garp", run: () => onSelectDesk("research") },
      { code: "CAL", label: t("shell.palette.cmd.CAL"), keywords: "calendar dividends agm predictions earnings", run: () => onSelectDesk("calendar") },
      { code: "PORT", label: t("shell.palette.cmd.PORT"), keywords: "portfolio paper trading atrad alerts", run: () => onSelectDesk("portfolio") },
      { code: "ALRT", label: t("shell.palette.cmd.ALRT"), keywords: "alerts notifications push price rsi graham filings topics", run: () => onSelectDesk("alerts") },
      { code: "ASK", label: t("shell.palette.cmd.ASK"), keywords: "ai chat analyst research", run: () => onSelectDesk("ai") },
      { code: "BTST", label: t("shell.palette.cmd.BTST"), keywords: "backtest strategy sma rsi", run: () => onSelectDesk("backtest") },
      { code: "FLOW", label: t("shell.palette.cmd.FLOW"), keywords: "nodes workflow graph pipeline", run: () => onSelectDesk("workflows") },
      { code: "ASPI", label: t("shell.palette.cmd.ASPI"), keywords: "aspi index benchmark", run: onSelectASPI },
      { code: "MOST", label: t("shell.palette.cmd.MOST"), keywords: "turnover active liquid", run: () => { onSelectDesk("markets"); onSelectPreset("active"); } },
      { code: "GAIN", label: t("shell.palette.cmd.GAIN"), keywords: "gainers movers up", run: () => { onSelectDesk("markets"); onSelectPreset("gainers"); } },
      { code: "LOSE", label: t("shell.palette.cmd.LOSE"), keywords: "losers movers down", run: () => { onSelectDesk("markets"); onSelectPreset("losers"); } },
      { code: "CROSS", label: t("shell.palette.cmd.CROSS"), keywords: "crossings block trades negotiated", run: () => { onSelectDesk("markets"); onSelectPreset("crossings"); } },
      { code: "THEME", label: t("shell.palette.cmd.THEME"), keywords: "theme dark light mode", run: onToggleTheme },
      { code: "CTX", label: t("shell.palette.cmd.CTX"), keywords: "context export mcp llm json", run: onOpenContext },
      { code: "ENG", label: t("shell.palette.cmd.ENG"), keywords: "language english lang en", run: () => void chooseLanguage("en") },
      { code: "SIN", label: t("shell.palette.cmd.SIN"), keywords: "language sinhala lang si සිංහල", run: () => void chooseLanguage("si") },
      { code: "TAM", label: t("shell.palette.cmd.TAM"), keywords: "language tamil lang ta தமிழ்", run: () => void chooseLanguage("ta") },
    ],
    [onSelectDesk, onSelectASPI, onSelectPreset, onToggleTheme, onOpenContext, t]
  );

  const qLow = query.trim().toLowerCase();

  // Instant client-side ranked search across ALL 288+ CSE equities (never pre-sliced!).
  const matchedStocks = useMemo(() => {
    if (!qLow) {
      // Show top 12 by market cap + turnover blend when search box is empty.
      return [...stocks]
        .sort((a, b) => (b.turnover * 30 + b.marketCap) - (a.turnover * 30 + a.marketCap))
        .slice(0, 12);
    }
    const scored: { s: StockQuote; score: number }[] = [];
    for (const s of stocks) {
      const shortL = s.shortSymbol.toLowerCase();
      const symL = s.symbol.toLowerCase();
      const nameL = s.name.toLowerCase();
      const secL = (s.sector || "").toLowerCase();
      let score = 0;
      if (shortL === qLow || symL === qLow) score = 100;
      else if (shortL.startsWith(qLow) || symL.startsWith(qLow)) score = 85;
      else if (nameL.startsWith(qLow)) score = 70;
      else if (symL.includes(qLow)) score = 60;
      else if (nameL.includes(qLow)) score = 45;
      else if (secL.includes(qLow)) score = 25;
      if (score > 0) scored.push({ s, score });
    }
    scored.sort((a, b) => {
      if (b.score !== a.score) return b.score - a.score;
      return (b.s.turnover * 20 + b.s.marketCap) - (a.s.turnover * 20 + a.s.marketCap);
    });
    return scored.slice(0, 24).map((x) => x.s);
  }, [stocks, qLow]);

  const matchedSectors = useMemo(() => {
    if (!qLow) return [];
    return sectors
      .filter(
        (sec) =>
          sec.name.toLowerCase().includes(qLow) || sec.symbol.toLowerCase().includes(qLow)
      )
      .slice(0, 6);
  }, [sectors, qLow]);

  const matchedCommands = useMemo(() => {
    if (!qLow) return commands.slice(0, 8);
    return commands.filter(
      (c) =>
        c.code.toLowerCase().includes(qLow) ||
        c.label.toLowerCase().includes(qLow) ||
        c.keywords.includes(qLow)
    );
  }, [commands, qLow]);

  const matchedShareholders = remoteQuery.data?.shareholders || [];
  const matchedFilings = remoteQuery.data?.filings || [];
  const matchedAnnouncements = remoteQuery.data?.announcements || [];

  // Flat list of selectable items for flawless Up/Down/Enter keyboard navigation.
  const flatEntries = useMemo<PaletteEntry[]>(() => {
    const out: PaletteEntry[] = [];
    for (const s of matchedStocks) {
      out.push({
        id: `stock:${s.symbol}`,
        kind: "stock",
        run: () => onSelectStock(s.symbol),
      });
    }
    for (const sec of matchedSectors) {
      out.push({
        id: `sector:${sec.name}`,
        kind: "sector",
        run: () => {
          onSelectDesk("markets");
          onSelectSector?.(sec.name);
        },
      });
    }
    for (const sh of matchedShareholders) {
      out.push({
        id: `sh:${sh.symbol}:${sh.rank}`,
        kind: "shareholder",
        run: () => {
          if (onSelectInvestor) onSelectInvestor(sh.shareholderName);
          else onSelectStock(sh.symbol);
        },
      });
    }
    for (const f of matchedFilings) {
      out.push({
        id: `filing:${f.pdfUrl}`,
        kind: "filing",
        run: () => {
          if (f.symbol) onSelectStock(f.symbol);
          else if (f.pdfUrl) window.open(f.pdfUrl, "_blank", "noopener,noreferrer");
        },
      });
    }
    for (const a of matchedAnnouncements) {
      out.push({
        id: `annc:${a.announcementId || a.id}:${a.date}`,
        kind: "announcement",
        run: () => {
          if (a.symbol) onSelectStock(a.symbol);
          else onSelectDesk("calendar");
        },
      });
    }
    for (const c of matchedCommands) {
      out.push({
        id: `cmd:${c.code}`,
        kind: "command",
        run: c.run,
      });
    }
    return out;
  }, [
    matchedStocks,
    matchedSectors,
    matchedShareholders,
    matchedFilings,
    matchedAnnouncements,
    matchedCommands,
    onSelectStock,
    onSelectInvestor,
    onSelectSector,
    onSelectDesk,
  ]);

  useEffect(() => {
    setActiveIdx(0);
  }, [query]);

  const executeEntry = (entry: PaletteEntry | undefined) => {
    if (!entry) return;
    entry.run();
    onOpenChange(false);
  };

  if (!open) return null;

  let runningIndex = -1;
  const nextIndex = () => {
    runningIndex += 1;
    return runningIndex;
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/70 pt-[9vh] backdrop-blur-xs px-3"
      onClick={() => onOpenChange(false)}
    >
      <div
        className="terminal-modal w-full max-w-2xl overflow-hidden border border-amber-500/40 bg-popover shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Universal Search Input */}
        <div className="flex items-center gap-2.5 border-b border-border bg-background px-3.5 py-2.5">
          <Terminal className="h-4 w-4 text-amber-500 shrink-0" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown") {
                e.preventDefault();
                setActiveIdx((i) => Math.min(flatEntries.length - 1, i + 1));
              } else if (e.key === "ArrowUp") {
                e.preventDefault();
                setActiveIdx((i) => Math.max(0, i - 1));
              } else if (e.key === "Enter") {
                e.preventDefault();
                executeEntry(flatEntries[activeIdx]);
              }
            }}
            placeholder={t("shell.palette.placeholder", { count: stocks.length })}
            className="w-full bg-transparent font-mono text-sm text-foreground placeholder:text-muted-foreground outline-none"
          />
          {remoteQuery.isFetching && (
            <span className="font-mono text-[10px] text-amber-500 shrink-0">{t("shell.palette.sync")}</span>
          )}
          <kbd className="border border-input bg-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
            ESC
          </kbd>
        </div>

        {/* Results List */}
        <div className="max-h-[460px] overflow-y-auto p-2 space-y-2">
          {flatEntries.length === 0 ? (
            <div className="flex flex-col items-center justify-center gap-1 py-10 text-center">
              <Search className="h-5 w-5 text-muted-foreground" />
              <div className="font-mono text-xs text-muted-foreground">
                {t("shell.palette.noMatch", { query })}
              </div>
            </div>
          ) : (
            <>
              {/* 1. CSE EQUITIES (ALL 288+ SEARCHABLE!) */}
              {matchedStocks.length > 0 && (
                <div>
                  <div className="flex items-center justify-between px-2 py-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                    <span className="inline-flex items-center gap-1.5">
                      <Building2 className="h-3 w-3 text-amber-500" />
                      {t("shell.palette.equities")} ({qLow ? t("shell.palette.equitiesMatches", { count: matchedStocks.length, total: stocks.length }) : t("shell.palette.equitiesTop", { total: stocks.length })})
                    </span>
                    <span>{t("shell.palette.openProfile")}</span>
                  </div>
                  <div className="space-y-0.5">
                    {matchedStocks.map((s) => {
                      const idx = nextIndex();
                      const active = idx === activeIdx;
                      return (
                        <a
                          key={s.symbol}
                          href={`/?stock=${encodeURIComponent(s.symbol)}`}
                          onMouseEnter={() => setActiveIdx(idx)}
                          onClick={(e) => {
                            if (e.metaKey || e.ctrlKey || e.shiftKey) return;
                            e.preventDefault();
                            executeEntry(flatEntries[idx]);
                          }}
                          className={cn(
                            "flex items-center justify-between gap-2 px-2.5 py-1.5 text-xs transition-colors",
                            active ? "bg-amber-500/15 text-foreground" : "hover:bg-accent/60"
                          )}
                        >
                          <div className="flex items-center gap-2.5 min-w-0">
                            <span className="min-w-[82px] font-mono font-bold text-amber-600 dark:text-amber-400">
                              {s.symbol}
                            </span>
                            <span className="truncate font-medium text-foreground">{s.name}</span>
                            {s.sector && (
                              <span className="hidden shrink-0 border border-border bg-background px-1.5 py-0.5 font-mono text-[9px] text-muted-foreground sm:inline">
                                {sectorLabel(s.sector)}
                              </span>
                            )}
                          </div>
                          <div className="flex shrink-0 items-center gap-2.5 font-mono text-[11px] tabular">
                            <span className="font-semibold text-foreground">{fmtNum(s.price)}</span>
                            <span className={cn("min-w-[54px] text-right font-semibold", deltaTone(s.pct))}>
                              {fmtSign(s.pct)}%
                            </span>
                            <ArrowUpRight className="h-3 w-3 text-muted-foreground" />
                          </div>
                        </a>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* 2. GICS SECTORS */}
              {matchedSectors.length > 0 && (
                <div>
                  <div className="px-2 py-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground inline-flex items-center gap-1.5">
                    <Layers className="h-3 w-3 text-sky-500" /> {t("shell.palette.sectors")}
                  </div>
                  <div className="space-y-0.5">
                    {matchedSectors.map((sec) => {
                      const idx = nextIndex();
                      const active = idx === activeIdx;
                      return (
                        <button
                          key={sec.name}
                          type="button"
                          onMouseEnter={() => setActiveIdx(idx)}
                          onClick={() => executeEntry(flatEntries[idx])}
                          className={cn(
                            "flex w-full items-center justify-between px-2.5 py-1.5 text-left text-xs",
                            active ? "bg-amber-500/15" : "hover:bg-accent/60"
                          )}
                        >
                          <span className="flex items-center gap-2">
                            <Badge variant="sky">{sec.symbol}</Badge>
                            <span className="font-medium text-foreground">{sectorLabel(sec.name)}</span>
                          </span>
                          <span className={cn("font-mono text-[11px] tabular", deltaTone(sec.pct))}>
                            {fmtSign(sec.pct)}% · {t("shell.turnoverShort")} {lkrSymbol()} {fmtCompact(sec.turnover)}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* 3. MAJOR SHAREHOLDERS (CROSS-CSE GRAPH) */}
              {matchedShareholders.length > 0 && (
                <div>
                  <div className="px-2 py-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground inline-flex items-center gap-1.5">
                    <Users className="h-3 w-3 text-emerald-500" /> {t("shell.palette.shareholders")}
                  </div>
                  <div className="space-y-0.5">
                    {matchedShareholders.map((sh) => {
                      const idx = nextIndex();
                      const active = idx === activeIdx;
                      return (
                        <button
                          key={`${sh.symbol}-${sh.rank}`}
                          type="button"
                          onMouseEnter={() => setActiveIdx(idx)}
                          onClick={() => executeEntry(flatEntries[idx])}
                          className={cn(
                            "flex w-full items-center justify-between px-2.5 py-1.5 text-left text-xs",
                            active ? "bg-amber-500/15" : "hover:bg-accent/60"
                          )}
                        >
                          <div className="min-w-0 pr-2">
                            <span className="font-medium text-foreground">{sh.shareholderName}</span>
                            <span className="ml-2 font-mono text-[10.5px] text-amber-500">
                              → {sh.symbol} (#{sh.rank})
                            </span>
                          </div>
                          <span className="shrink-0 font-mono text-[11px] font-semibold text-emerald-500 tabular">
                            {fmtNum(sh.pctHolding, 2)}%
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* 4. FINANCIAL PDF FILINGS */}
              {matchedFilings.length > 0 && (
                <div>
                  <div className="px-2 py-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground inline-flex items-center gap-1.5">
                    <FileText className="h-3 w-3 text-amber-500" /> {t("shell.palette.filings")}
                  </div>
                  <div className="space-y-0.5">
                    {matchedFilings.map((f) => {
                      const idx = nextIndex();
                      const active = idx === activeIdx;
                      return (
                        <button
                          key={f.pdfUrl}
                          type="button"
                          onMouseEnter={() => setActiveIdx(idx)}
                          onClick={() => executeEntry(flatEntries[idx])}
                          className={cn(
                            "flex w-full items-center justify-between gap-2 px-2.5 py-1.5 text-left text-xs",
                            active ? "bg-amber-500/15" : "hover:bg-accent/60"
                          )}
                        >
                          <span className="truncate text-foreground">
                            <span className="mr-1.5 font-mono font-semibold text-amber-500">
                              {f.symbol || f.company}
                            </span>
                            {f.title}
                          </span>
                          <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground" />
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* 5. ANNOUNCEMENTS */}
              {matchedAnnouncements.length > 0 && (
                <div>
                  <div className="px-2 py-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground inline-flex items-center gap-1.5">
                    <Megaphone className="h-3 w-3 text-sky-500" /> {t("shell.palette.disclosures")}
                  </div>
                  <div className="space-y-0.5">
                    {matchedAnnouncements.map((a) => {
                      const idx = nextIndex();
                      const active = idx === activeIdx;
                      return (
                        <button
                          key={`${a.announcementId || a.id}-${a.date}`}
                          type="button"
                          onMouseEnter={() => setActiveIdx(idx)}
                          onClick={() => executeEntry(flatEntries[idx])}
                          className={cn(
                            "flex w-full items-center justify-between gap-2 px-2.5 py-1.5 text-left text-xs",
                            active ? "bg-amber-500/15" : "hover:bg-accent/60"
                          )}
                        >
                          <span className="truncate text-foreground">
                            <span className="mr-1.5 font-mono font-semibold text-sky-500">
                              {a.company}
                            </span>
                            {a.category}
                          </span>
                          <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
                            {a.date}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* 6. TERMINAL COMMANDS & DESKS */}
              {matchedCommands.length > 0 && (
                <div>
                  <div className="px-2 py-1 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                    {t("shell.palette.commands")}
                  </div>
                  <div className="space-y-0.5">
                    {matchedCommands.map((c) => {
                      const idx = nextIndex();
                      const active = idx === activeIdx;
                      return (
                        <button
                          key={c.code}
                          type="button"
                          onMouseEnter={() => setActiveIdx(idx)}
                          onClick={() => executeEntry(flatEntries[idx])}
                          className={cn(
                            "flex w-full items-center justify-between gap-2 px-2.5 py-1.5 text-left text-xs",
                            active ? "bg-amber-500/15" : "hover:bg-accent/60"
                          )}
                        >
                          <span className="flex items-center gap-2">
                            <Badge variant="amber">{c.code}</Badge>
                            <span className="text-foreground">{c.label}</span>
                          </span>
                          <kbd className="border border-border bg-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                            {t("shell.palette.go")}
                          </kbd>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}
            </>
          )}
        </div>

        {/* Footer keyboard hints */}
        <div className="flex items-center justify-between border-t border-border bg-muted/30 px-3 py-1.5 font-mono text-[10px] text-muted-foreground">
          <span>{t("shell.palette.footerKeys")}</span>
          <span>{t("shell.palette.footerScope", { count: stocks.length })}</span>
        </div>
      </div>
    </div>
  );
}
