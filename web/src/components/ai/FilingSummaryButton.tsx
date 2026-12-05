import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Sparkles, X } from "lucide-react";
import { aiApi } from "@/lib/api/ai";
import { requestLLMConfig } from "@/lib/llmConfig";
import { SummaryBody, SummaryMeta } from "@/components/ai/AISummaryPanel";
import { t } from "@/lib/i18n";

/** AI summary of one parsed filing (I10), from its parsed figures and the pages they came from. */
export function FilingSummaryButton({ symbol, pdfUrl }: { symbol: string; pdfUrl: string }) {
  const [open, setOpen] = useState(false);
  const m = useMutation({ mutationFn: () => aiApi.filingSummary(symbol, pdfUrl, requestLLMConfig()) });
  const s = m.data;
  return (
    <div className="mt-1.5">
      <button
        type="button"
        onClick={() => {
          setOpen((v) => !v);
          if (!m.data && !m.isPending) m.mutate();
        }}
        className="inline-flex items-center gap-1 border border-sky-500/40 bg-sky-500/10 px-1.5 py-0.5 font-mono text-[9.5px] text-sky-600 hover:bg-sky-500/20 dark:text-sky-400"
      >
        <Sparkles className={`h-2.5 w-2.5 ${m.isPending ? "animate-spin" : ""}`} />
        {open ? t("ai.fs.hide") : t("ai.fs.show")}
      </button>
      {open && (
        <div className="mt-1.5 space-y-1.5 border border-border bg-card p-2">
          <div className="flex items-start justify-between gap-1">
            {s ? <SummaryMeta s={s} /> : <span className="font-mono text-[10px] text-muted-foreground">{t("ai.fs.reading")}</span>}
            <button type="button" onClick={() => setOpen(false)} className="text-muted-foreground hover:text-foreground">
              <X className="h-3 w-3" />
            </button>
          </div>
          {m.isError && <div className="font-mono text-[10.5px] text-rose-500">{(m.error as Error).message}</div>}
          {s && (
            <>
              <div className="font-mono text-[9.5px] text-muted-foreground">
                {s.pages ? t("ai.fs.pages", { pages: s.pages }) : ""}
                {s.pagesRead && s.pagesRead.length > 0
                  ? t("ai.fs.read", { pages: s.pagesRead.join(", ") })
                  : t("ai.fs.none")}
              </div>
              <SummaryBody s={s} compact />
            </>
          )}
        </div>
      )}
    </div>
  );
}
