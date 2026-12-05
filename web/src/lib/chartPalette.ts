// Categorical series colours for the dark terminal surface, assigned in fixed order and by
// entity (never by rank), so filtering a series out does not repaint the others.
export const SERIES_COLORS = ["#338ced", "#e76624", "#00a888", "#d28e05", "#e24d8b", "#0aac23", "#9887ef", "#eb6263"];

export const chartTooltipStyle = {
  background: "var(--popover)",
  border: "1px solid var(--border)",
  borderRadius: "6px",
  fontSize: "11px",
  fontFamily: "var(--font-mono)",
} as const;

export const axisTick = { fontSize: 10, fill: "currentColor", opacity: 0.7 } as const;
