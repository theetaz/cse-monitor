import { ChartWorkspace } from "@/components/charts/ChartWorkspace";

interface TradingChartProps {
  symbol: string;
  /** Height of the price pane in px; indicator panes add to it. */
  height?: number;
  /** Fewer controls and no event list, for small panes. */
  compact?: boolean;
}

/**
 * Price chart for one security. Bars, indicators, comparisons and event
 * markers come from the chart API (/api/v1/charts), built on the server from
 * stored daily candles; see components/charts/ChartWorkspace.
 */
export function TradingChart({ symbol, height = 380, compact = false }: TradingChartProps) {
  return <ChartWorkspace symbol={symbol} height={height} compact={compact} />;
}
