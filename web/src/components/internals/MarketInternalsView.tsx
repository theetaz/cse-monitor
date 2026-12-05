import { BreadthPanel } from "./BreadthPanel";
import { ForeignFlowsPanel } from "./ForeignFlowsPanel";
import { LiquidityPanel, RotationPanel, VolatilityPanel } from "./InternalsPanels";
import { MarketStatsPanel } from "./MarketStatsPanel";
import { SentimentGaugePanel } from "./SentimentGaugePanel";
import { TurnoverPanel } from "./TurnoverPanel";

/**
 * Market internals dashboard: sentiment (MA5), breadth (M5), sector rotation,
 * volatility and liquidity (MA8). Each row's cards stretch to the same height.
 */
export function MarketInternalsView() {
  return (
    <div className="@container flex flex-col gap-2">
      <div className="grid grid-cols-1 gap-2 @3xl:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]">
        <SentimentGaugePanel />
        <BreadthPanel />
      </div>
      <RotationPanel />
      <div className="grid grid-cols-1 gap-2 @3xl:grid-cols-2">
        <VolatilityPanel />
        <LiquidityPanel />
      </div>
    </div>
  );
}

/**
 * Turnover (MA6) beside CSE daily market statistics and foreign flow (MA9),
 * then per-stock net foreign buyers and sellers (O3) across the full width.
 */
export function TurnoverFlowsView() {
  return (
    <div className="@container flex flex-col gap-2">
      <div className="grid grid-cols-1 gap-2 @5xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]">
        <TurnoverPanel />
        <MarketStatsPanel />
      </div>
      <ForeignFlowsPanel />
    </div>
  );
}
