import { useEffect, useMemo, useRef, useState } from "react";
import { BookOpen, Keyboard, Map as MapIcon, Search, Smartphone, X } from "lucide-react";
import { DESKS, type DeskId } from "@/components/DeskRail";
import { Input } from "@/components/ui/input";
import { GLOSSARY, searchGlossary, type GlossaryGroup } from "@/lib/glossary";
import { onHelpRequest, startTour, type HelpTab } from "@/lib/help";
import { useInstallPrompt } from "@/lib/pwa";
import { cn } from "@/lib/utils";
import { GlossaryCard } from "./MetricInfo";
import { ShortcutTable } from "@/components/workspace/ShortcutsOverlay";
import { useOptionalWorkspace } from "@/hooks/useWorkspace";
import { effectiveBindings } from "@/lib/workspace/shortcuts";

function HelpShortcuts() {
  const ws = useOptionalWorkspace();
  return (
    <div className="space-y-2">
      <p className="text-[11px] text-muted-foreground">
        Press ? anywhere for this list with remapping. Also: Ctrl/⌘ + click a ticker opens it in a new tab.
      </p>
      <ShortcutTable bindings={ws?.bindings ?? effectiveBindings({})} />
      {ws && (
        <button
          type="button"
          onClick={() => ws.setUi({ shortcutsOpen: true })}
          className="h-7 rounded-[2px] border border-input px-3 text-xs hover:bg-accent"
        >
          Change shortcuts
        </button>
      )}
    </div>
  );
}

const DESK_GUIDE: Record<DeskId, string> = {
  dashboard:
    "Your own grid of widgets (indices, movers, watchlist, portfolio, chart, heatmap, macro, sentiment, notifications, news, events), saved with the active layout. Press E to edit.",
  reports: "Company tear-sheets and the weekly market wrap as PDF, built on the server from stored data with sources and as-of dates.",
  markets:
    "Live tape of every CSE share with filters, sector heat map, the screener (filters, presets, saved sections, CSV) and market insights. Click a row to load the stock in the side panel.",
  explorer:
    "Full stock profile: chart, parsed financial statements, ratios, Graham and DCF valuation, dividends, announcements, shareholders and peers.",
  investors: "Who owns what: top-20 shareholder records across listed companies, by investor.",
  multiview: "Four linked panes on one screen, for multi-monitor setups and side-by-side comparison.",
  geopolitics: "News and geopolitical risk context mapped to sectors and listed companies.",
  news: "Clustered stories across outlets with heuristic sentiment, velocity spikes, triangulation, the sentiment trend by topic or sector, and your own RSS/Atom feeds.",
  economics: "CBSL rates, Treasury yields, inflation, FX and other macro series that drive CSE valuations.",
  research:
    "Studies on stored data: price reaction to quarterly results, sector P/E vs earnings growth regimes, seasonality, and the scenario engine with measured sensitivities and portfolio impact.",
  calendar: "Upcoming dividends (XD dates), AGMs, rights issues and other corporate events.",
  compare: "Two stocks side by side: rebased prices, returns, valuation, fundamentals and correlation.",
  portfolio: "Holdings, cost basis, P&L, allocation and risk, plus paper trading and the watchlist.",
  alerts:
    "Price, technical, valuation and filing alerts for one stock, your watchlist or portfolio, public topic feeds, notification history and push to your devices.",
  ai: "Ask questions about the market in plain language; answers cite the terminal's own data.",
  backtest: "Test simple rule-based strategies on stored daily candles.",
  workflows: "Node-based workflows that chain screens, alerts and reports.",
};

const GROUP_ORDER: GlossaryGroup[] = [
  "Price & trading",
  "Valuation",
  "Per share",
  "Profitability",
  "Balance sheet",
  "Cash flow",
  "Growth",
  "Dividends",
  "Technical",
  "Risk",
  "Intrinsic value",
  "Ownership",
  "Market",
];

const TABS: { id: HelpTab; label: string; icon: typeof BookOpen }[] = [
  { id: "guide", label: "Guide", icon: MapIcon },
  { id: "glossary", label: "Glossary", icon: BookOpen },
  { id: "shortcuts", label: "Keys", icon: Keyboard },
  { id: "app", label: "App", icon: Smartphone },
];

function Glossary({ query, setQuery }: { query: string; setQuery: (q: string) => void }) {
  const results = useMemo(() => searchGlossary(query), [query]);
  const grouped = useMemo(() => {
    if (query.trim()) return null;
    const m = new Map<GlossaryGroup, typeof GLOSSARY>();
    for (const g of GROUP_ORDER) m.set(g, []);
    for (const e of GLOSSARY) m.get(e.group)?.push(e);
    return m;
  }, [query]);
  return (
    <div className="space-y-2">
      <div className="relative">
        <Search className="pointer-events-none absolute left-2 top-1/2 h-3 w-3 -translate-y-1/2 text-muted-foreground" />
        <Input
          autoFocus
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={`Search ${GLOSSARY.length} terms: P/E, RSI, crossing…`}
          className="h-7 pl-7"
        />
      </div>
      {grouped ? (
        [...grouped.entries()]
          .filter(([, list]) => list.length > 0)
          .map(([group, list]) => (
            <section key={group}>
              <h3 className="mb-1 mt-2 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">{group}</h3>
              <div className="space-y-1.5">
                {list.map((e) => (
                  <div key={e.key} className="border border-border bg-background/60 p-2">
                    <GlossaryCard entry={e} />
                  </div>
                ))}
              </div>
            </section>
          ))
      ) : results.length === 0 ? (
        <p className="text-[11px] text-muted-foreground">No term matches “{query}”.</p>
      ) : (
        <div className="space-y-1.5">
          {results.map((e) => (
            <div key={e.key} className="border border-border bg-background/60 p-2">
              <GlossaryCard entry={e} />
            </div>
          ))}
        </div>
      )}
      <p className="pt-1 text-[10px] text-muted-foreground">
        Definitions are educational. Heuristics such as verdict chips, scores and intrinsic values are not investment advice.
      </p>
    </div>
  );
}

function AppTab({ close }: { close: () => void }) {
  const install = useInstallPrompt();
  return (
    <div className="space-y-3 text-[11.5px]">
      <section className="space-y-1">
        <h3 className="font-semibold text-foreground">Install on your phone or desktop</h3>
        {install.installed ? (
          <p className="text-muted-foreground">You are using the installed app.</p>
        ) : install.available ? (
          <button
            type="button"
            onClick={() => void install.install()}
            className="h-7 rounded-[2px] bg-primary px-3 text-xs font-medium text-primary-foreground hover:bg-primary/90"
          >
            Install CSE Terminal
          </button>
        ) : install.ios ? (
          <p className="text-muted-foreground">In Safari, tap the Share button, then “Add to Home Screen”.</p>
        ) : (
          <p className="text-muted-foreground">Use your browser's “Install app” or “Add to Home screen” menu item.</p>
        )}
        <p className="text-muted-foreground">
          The installed app opens full screen with shortcuts to the screener, portfolio and alerts. Its shell loads offline; market data always comes live from the server.
        </p>
      </section>
      <section className="space-y-1">
        <h3 className="font-semibold text-foreground">Notifications</h3>
        <p className="text-muted-foreground">
          Set alerts in the Alerts desk. Fired alerts appear in the bell at the top, as toasts while the app is open, and as push notifications on devices you enable.
        </p>
      </section>
      <section className="space-y-1">
        <h3 className="font-semibold text-foreground">Where the data comes from</h3>
        <p className="text-muted-foreground">
          Prices and announcements are polled from the Colombo Stock Exchange by this terminal's server, about every 15 seconds while the market is open (Mon–Fri 09:30–14:30 Colombo time). Ratios come from parsed CSE filings; when a value cannot be computed honestly the terminal shows “n/a” with the reason.
        </p>
      </section>
      <button
        type="button"
        onClick={() => {
          close();
          startTour();
        }}
        className="h-7 rounded-[2px] border border-input px-3 text-xs hover:bg-accent"
      >
        Replay the welcome tour
      </button>
    </div>
  );
}

/** Slide-over help: desk guide, searchable glossary, keyboard shortcuts and app notes. */
export function HelpPanel() {
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<HelpTab>("guide");
  const [query, setQuery] = useState("");
  const body = useRef<HTMLDivElement>(null);

  useEffect(
    () =>
      onHelpRequest((req) => {
        setOpen(true);
        if (req.tab) setTab(req.tab);
        if (req.query !== undefined) setQuery(req.query);
      }),
    []
  );

  useEffect(() => {
    // "?" opens the shortcut overlay and "h" this panel; both are bound in
    // the workspace shortcut map (components/workspace).
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && open) setOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  useEffect(() => {
    body.current?.scrollTo({ top: 0 });
  }, [tab]);

  if (!open) return null;
  return (
    <div className="fixed inset-0 z-[90] flex justify-end">
      <button type="button" aria-label="Close help" className="absolute inset-0 bg-black/40" onClick={() => setOpen(false)} />
      <aside
        role="dialog"
        aria-label="Help"
        className="relative flex h-full w-full max-w-[440px] flex-col border-l border-border bg-card shadow-2xl"
        style={{ paddingTop: "env(safe-area-inset-top)", paddingBottom: "env(safe-area-inset-bottom)" }}
      >
        <header className="flex items-center justify-between border-b border-border px-3 py-2">
          <span className="font-mono text-[11px] font-bold uppercase tracking-wider text-primary">Help & glossary</span>
          <button type="button" onClick={() => setOpen(false)} aria-label="Close" className="text-muted-foreground hover:text-foreground">
            <X className="h-4 w-4" />
          </button>
        </header>
        <nav className="flex border-b border-border">
          {TABS.map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => setTab(t.id)}
              className={cn(
                "flex flex-1 items-center justify-center gap-1 border-r border-border py-1.5 font-mono text-[10.5px] font-semibold uppercase tracking-wider last:border-r-0",
                tab === t.id ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:bg-accent hover:text-foreground"
              )}
            >
              <t.icon className="h-3 w-3" /> {t.label}
            </button>
          ))}
        </nav>
        <div ref={body} className="min-h-0 flex-1 overflow-y-auto p-3">
          {tab === "guide" && (
            <div className="space-y-2">
              <p className="text-[11.5px] text-muted-foreground">
                CSE Terminal is a research monitor for the Colombo Stock Exchange. Desks are the tabs along the top; each is a workspace.
              </p>
              <ul className="space-y-1.5">
                {DESKS.map((d) => (
                  <li key={d.id} className="flex gap-2 border border-border bg-background/60 p-2">
                    <d.icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-primary" />
                    <div>
                      <div className="text-[11.5px] font-semibold text-foreground">
                        {d.label} <span className="font-mono text-[9.5px] font-normal text-muted-foreground">{d.code}</span>
                      </div>
                      <p className="text-[11px] text-muted-foreground">{DESK_GUIDE[d.id]}</p>
                    </div>
                  </li>
                ))}
              </ul>
              <p className="text-[11px] text-muted-foreground">
                Look for the small <span className="text-primary">ⓘ</span> next to column headers and KPI cards: it explains each metric and how it is calculated.
              </p>
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  startTour();
                }}
                className="h-7 rounded-[2px] border border-input px-3 text-xs hover:bg-accent"
              >
                Take the tour
              </button>
            </div>
          )}
          {tab === "glossary" && <Glossary query={query} setQuery={setQuery} />}
          {tab === "shortcuts" && <HelpShortcuts />}
          {tab === "app" && <AppTab close={() => setOpen(false)} />}
        </div>
      </aside>
    </div>
  );
}
