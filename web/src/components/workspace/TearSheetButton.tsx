import { FileDown } from "lucide-react";
import { downloadUrl, reportsApi } from "@/lib/api/reports";
import { t } from "@/lib/i18n";

/** Downloads the stock's tear-sheet PDF (built on the server). */
export function TearSheetButton({ symbol }: { symbol: string }) {
  return (
    <button
      type="button"
      onClick={() => downloadUrl(reportsApi.tearSheetPdfUrl(symbol))}
      title={t("shell.ts.title")}
      className="inline-flex items-center gap-1.5 border border-border bg-background px-2.5 py-1 font-mono text-[10.5px] font-semibold text-muted-foreground transition-colors hover:border-primary/60 hover:text-foreground"
    >
      <FileDown className="h-3.5 w-3.5" />
      <span className="hidden sm:inline">{t("shell.ts.label")}</span>
    </button>
  );
}
