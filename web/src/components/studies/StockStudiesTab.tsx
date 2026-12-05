import { FilingReactionsPanel } from "./FilingReactionsPanel";
import { SeasonalityPanel } from "./SeasonalityPanel";

/** Stock profile "Studies" tab: price reaction (F8) and seasonality (C9). */
export function StockStudiesTab({ symbol }: { symbol: string }) {
  return (
    <div className="flex flex-col gap-3">
      <FilingReactionsPanel symbol={symbol} />
      <SeasonalityPanel target={symbol} />
    </div>
  );
}
