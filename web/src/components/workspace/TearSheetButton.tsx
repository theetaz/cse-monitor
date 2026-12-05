import { FileDown } from "lucide-react";
import { downloadUrl, reportsApi } from "@/lib/api/reports";

/** Downloads the stock's tear-sheet PDF (built on the server). */
export function TearSheetButton({ symbol }: { symbol: string }) {
  return (
    <button
      type="button"
      onClick={() => downloadUrl(reportsApi.tearSheetPdfUrl(symbol))}
      title="Download a two-page tear-sheet PDF: chart, key metrics, valuation, financial trends, dividends, ownership and announcements"
      className="inline-flex items-center gap-1.5 border border-border bg-background px-2.5 py-1 font-mono text-[10.5px] font-semibold text-muted-foreground transition-colors hover:border-primary/60 hover:text-foreground"
    >
      <FileDown className="h-3.5 w-3.5" />
      <span className="hidden sm:inline">Tear-sheet PDF</span>
    </button>
  );
}
