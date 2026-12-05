import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { NotebookPen } from "lucide-react";
import { researchApi } from "@/lib/api/research";
import { cn } from "@/lib/utils";
import { WatchlistPicker } from "@/components/watchlist/WatchlistPicker";
import { Popover } from "@/components/watchlist/Popover";
import { t, currentLocale } from "@/lib/i18n";

const MAX_CHARS = 20_000;

/** Private note on one stock, saved automatically a moment after typing stops. */
export function StockNotesEditor({ symbol, rows = 10 }: { symbol: string; rows?: number }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["note", symbol], queryFn: () => researchApi.note(symbol), staleTime: 30_000 });
  const [text, setText] = useState("");
  const [dirty, setDirty] = useState(false);
  const loadedFor = useRef<string | null>(null);

  useEffect(() => {
    if (q.data && loadedFor.current !== symbol) {
      setText(q.data.body);
      setDirty(false);
      loadedFor.current = symbol;
    }
  }, [q.data, symbol]);

  const save = useMutation({
    mutationFn: (body: string) => researchApi.saveNote(symbol, body),
    onSuccess: (n) => {
      qc.setQueryData(["note", symbol], n);
      void qc.invalidateQueries({ queryKey: ["notes"] });
      setDirty(false);
    },
  });

  useEffect(() => {
    if (!dirty) return;
    const tx = window.setTimeout(() => save.mutate(text), 1200);
    return () => window.clearTimeout(tx);
  }, [text, dirty]);

  const personal = q.data?.personal !== false;
  const status = q.isLoading
    ? t("alerts.loading")
    : q.isError
      ? t("research.notes.loadErr")
      : save.isError
        ? t("research.notes.notSaved", { message: (save.error as Error).message })
        : save.isPending
          ? t("common.saving")
          : dirty
            ? t("research.notes.unsaved")
            : q.data?.updatedAt
              ? t("research.notes.saved", { when: new Date(q.data.updatedAt).toLocaleString(currentLocale(), { dateStyle: "medium", timeStyle: "short" }) })
              : t("research.notes.private");

  return (
    <div className="flex flex-col gap-1">
      <textarea
        value={text}
        disabled={q.isLoading || !personal}
        onChange={(e) => {
          setText(e.target.value.slice(0, MAX_CHARS));
          setDirty(true);
        }}
        onBlur={() => dirty && save.mutate(text)}
        rows={rows}
        placeholder={personal ? t("research.notes.placeholder") : t("research.notes.needSession")}
        className="w-full resize-y border border-input bg-background p-2 font-mono text-[11.5px] leading-relaxed outline-none focus:border-primary"
      />
      <div className="flex items-center justify-between font-mono text-[10px] text-muted-foreground">
        <span className={cn(save.isError || q.isError ? "text-rose-500" : "")}>{status}</span>
        <span>
          {text.length.toLocaleString()} / {MAX_CHARS.toLocaleString()}
        </span>
      </div>
    </div>
  );
}

/** Watchlist membership and private note for a stock, for any stock header. */
export function StockResearchActions({ symbol }: { symbol: string }) {
  const [open, setOpen] = useState(false);
  const q = useQuery({ queryKey: ["note", symbol], queryFn: () => researchApi.note(symbol), staleTime: 30_000 });
  const has = Boolean(q.data?.exists);
  return (
    <div className="flex items-center gap-1">
      <WatchlistPicker symbol={symbol} />
      <div className="relative inline-flex">
        <button
          type="button"
          onClick={() => setOpen((o) => !o)}
          title={has ? t("research.notes.edit") : t("research.notes.add")}
          className={cn(
            "inline-flex items-center gap-1 border px-1.5 py-1 font-mono text-[10px] transition-colors cursor-pointer",
            has
              ? "border-sky-500/50 bg-sky-500/10 text-sky-600 dark:text-sky-400"
              : "border-border text-muted-foreground hover:text-foreground"
          )}
        >
          <NotebookPen className="h-3.5 w-3.5" />
          <span>{t("portfolio.pp.note")}</span>
        </button>
        <Popover open={open} onClose={() => setOpen(false)} className="w-[min(360px,90vw)]">
          <div className="border-b border-border bg-secondary/70 px-2.5 py-1.5 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">{t("research.notes.title", { symbol: symbol.replace(/\.N0000$/, "") })}</div>
          <div className="p-2">
            <StockNotesEditor symbol={symbol} />
          </div>
        </Popover>
      </div>
    </div>
  );
}
