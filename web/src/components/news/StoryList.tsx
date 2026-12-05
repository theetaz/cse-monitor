import { useState } from "react";
import { ChevronDown, ChevronRight, ExternalLink, X } from "lucide-react";
import { TickerLink } from "@/components/TickerLink";
import type { StoryView, StorySentiment } from "@/lib/api/newsStore";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

const SENT_CLS: Record<string, string> = {
  positive: "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400",
  negative: "border-rose-500/40 bg-rose-500/10 text-rose-700 dark:text-rose-400",
  neutral: "border-border bg-muted/40 text-muted-foreground",
};

/** Sentiment chip that always says where the value came from (heuristic lexicon or AI label). */
export function SentimentChip({ s, compact = false }: { s: StorySentiment; compact?: boolean }) {
  const ai = s.ai;
  const label = ai ? ai.label : s.label;
  const score = ai ? ai.score : s.score;
  const hits = (s.hits ?? []).map((h) => `${h.term} ${h.weight > 0 ? "+" : ""}${h.weight.toFixed(1)}`).join(", ");
  const title = ai
    ? `${t("news.sl.aiLabel", { model: ai.model, label: ai.label, score: ai.score.toFixed(2), rationale: ai.rationale })}\n${t("news.sl.lexicon", { label: s.label, score: s.score.toFixed(2) })}`
    : `${t("news.sl.lexiconScore", { score: s.score.toFixed(2), method: s.method })}${hits ? `\n${t("news.sl.terms", { hits })}` : ""}`;
  return (
    <span
      title={title}
      className={cn("inline-flex items-center gap-1 border px-1 font-mono text-[9.5px] uppercase", SENT_CLS[label] ?? SENT_CLS.neutral)}
    >
      {label === "positive" ? t("news.sl.pos") : label === "negative" ? t("news.sl.neg") : t("news.sl.neu")}
      {!compact && <span className="opacity-80">{score > 0 ? "+" : ""}{score.toFixed(2)}</span>}
      <span className="opacity-60">{ai ? "AI" : t("news.sl.heur")}</span>
    </span>
  );
}

function flagLabel(f: string): { text: string; title: string } {
  if (f === "triangulated") return { text: "TRI", title: t("news.sl.triTitle") };
  if (f.startsWith("spike:")) {
    const key = f.slice(6);
    return { text: `SPIKE ${key.split(".")[0]}`, title: t("news.sl.spikeTitle", { key }) };
  }
  return { text: f, title: f };
}

function ago(iso: string): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return "";
  const m = Math.max(0, Math.round((Date.now() - t) / 60_000));
  if (m < 60) return `${m}m`;
  const h = Math.round(m / 60);
  if (h < 48) return `${h}h`;
  return `${Math.round(h / 24)}d`;
}

function StoryRow({
  st,
  onOpenProfile,
  onFilterSymbol,
  dense,
}: {
  st: StoryView;
  onOpenProfile?: (s: string) => void;
  onFilterSymbol?: (s: string) => void;
  dense?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const extra = st.sources.length - 1;
  return (
    <div className="px-3 py-2 hover:bg-accent/40">
      <div className="flex items-center justify-between gap-2 font-mono text-[10px]">
        <span className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-sky-600 dark:text-sky-400">
            {st.source} · {st.theme || st.topic}
          </span>
          {st.flags.map((f) => {
            const l = flagLabel(f);
            return (
              <span key={f} title={l.title} className="shrink-0 border border-amber-500/50 bg-amber-500/10 px-1 text-[9px] text-amber-600 dark:text-amber-400">
                {l.text}
              </span>
            );
          })}
        </span>
        <span className="flex shrink-0 items-center gap-1.5 text-muted-foreground">
          <SentimentChip s={st.sentiment} compact={dense} />
          <span title={t("news.sl.seen", { first: st.firstSeen, last: st.lastSeen })}>{ago(st.lastSeen)}</span>
        </span>
      </div>
      <a
        href={st.link}
        target="_blank"
        rel="noopener noreferrer"
        className="mt-0.5 flex items-start justify-between gap-2 text-xs font-medium hover:text-amber-600 dark:hover:text-amber-400"
      >
        <span>{st.title}</span>
        <ExternalLink className="mt-0.5 h-3 w-3 shrink-0 text-muted-foreground" />
      </a>
      {(st.tickers.length > 0 || extra > 0) && (
        <div className="mt-1 flex flex-wrap items-center gap-1">
          {st.tickers.map((tg) => (
            <span key={tg.symbol} className="inline-flex items-center border border-amber-500/45 bg-amber-500/10 font-mono text-[9.5px]">
              <TickerLink symbol={tg.symbol} onNavigate={onOpenProfile} className="px-1 text-amber-600 dark:text-amber-400">
                {tg.symbol.split(".")[0]}
              </TickerLink>
              {onFilterSymbol && (
                <button
                  type="button"
                  onClick={() => onFilterSymbol(tg.symbol)}
                  title={t("news.tag.only", { company: tg.company })}
                  className="border-l border-border px-0.5 text-muted-foreground hover:text-foreground"
                >
                  ⌕
                </button>
              )}
            </span>
          ))}
          {extra > 0 && (
            <button
              type="button"
              onClick={() => setOpen((v) => !v)}
              className="inline-flex items-center gap-0.5 font-mono text-[9.5px] text-muted-foreground hover:text-foreground"
              title={t("news.story.others")}
            >
              {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
              {t("news.sl.reports", { items: st.items, count: st.independent })}
            </button>
          )}
        </div>
      )}
      {open && (
        <ul className="mt-1 space-y-0.5 border-l border-border pl-2">
          {st.sources.map((src, i) => (
            <li key={`${src.link}-${i}`} className="text-[11px]">
              <a href={src.link} target="_blank" rel="noopener noreferrer" className="hover:text-amber-600 dark:hover:text-amber-400">
                <span className="font-mono text-[9.5px] text-sky-600 dark:text-sky-400">{src.source}</span>{" "}
                <span className="text-muted-foreground">{src.title}</span>
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** Clustered stories (N6): one row per story with its outlets, heuristic/AI sentiment and signal flags. */
export function StoryList({
  stories,
  loading,
  error,
  emptyText = "No stories in this window.",
  onOpenProfile,
  symbol,
  onSymbolChange,
  dense = false,
}: {
  stories: StoryView[] | undefined;
  loading?: boolean;
  error?: string;
  emptyText?: string;
  onOpenProfile?: (s: string) => void;
  symbol?: string | null;
  onSymbolChange?: (s: string | null) => void;
  dense?: boolean;
}) {
  return (
    <>
      {symbol && onSymbolChange && (
        <div className="px-3 py-1.5">
          <button
            type="button"
            onClick={() => onSymbolChange(null)}
            className="inline-flex items-center gap-0.5 border border-primary bg-primary px-1 font-mono text-[9.5px] font-semibold text-primary-foreground"
          >
            {symbol.split(".")[0]} <X className="h-2.5 w-2.5" />
          </button>
        </div>
      )}
      {loading && !stories ? (
        <div className="px-3 py-4 font-mono text-[11px] text-muted-foreground">{t("news.story.clustering")}</div>
      ) : error && !stories ? (
        <div className="px-3 py-4 font-mono text-[11px] text-amber-600 dark:text-amber-400">{t("news.sl.unavailable", { error })}</div>
      ) : !stories || stories.length === 0 ? (
        <div className="px-3 py-6 text-center text-xs text-muted-foreground">{emptyText}</div>
      ) : (
        stories.map((st) => (
          <StoryRow
            key={st.key}
            st={st}
            dense={dense}
            onOpenProfile={onOpenProfile}
            onFilterSymbol={onSymbolChange ? (s) => onSymbolChange(s) : undefined}
          />
        ))
      )}
    </>
  );
}
