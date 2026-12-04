export function fmtNum(n: number | null | undefined, dec = 2): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  return n.toLocaleString("en-US", {
    minimumFractionDigits: dec,
    maximumFractionDigits: dec,
  });
}

export function fmtCompact(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  const abs = Math.abs(n);
  if (abs >= 1e12) return (n / 1e12).toFixed(2) + "T";
  if (abs >= 1e9) return (n / 1e9).toFixed(2) + "B";
  if (abs >= 1e6) return (n / 1e6).toFixed(2) + "M";
  if (abs >= 1e3) return (n / 1e3).toFixed(1) + "K";
  return Math.round(n).toLocaleString("en-US");
}

export function fmtSign(n: number | null | undefined, dec = 2): string {
  if (n === null || n === undefined || Number.isNaN(n)) return "—";
  return `${n > 0 ? "+" : ""}${fmtNum(n, dec)}`;
}

export function deltaTone(n: number | null | undefined): string {
  if (!n) return "text-muted-foreground";
  return n > 0 ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400";
}

export function deltaBg(n: number | null | undefined): string {
  if (!n) return "bg-muted text-muted-foreground";
  return n > 0
    ? "bg-emerald-500/12 text-emerald-700 dark:text-emerald-400 border-emerald-500/25"
    : "bg-rose-500/12 text-rose-700 dark:text-rose-400 border-rose-500/25";
}

export function fmtChartLabel(ms: number, period: string): string {
  if (!ms) return "";
  const d = new Date(ms);
  if (period === "1D") {
    return d.toLocaleTimeString("en-US", {
      timeZone: "Asia/Colombo",
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    });
  }
  return d.toLocaleDateString("en-US", {
    timeZone: "Asia/Colombo",
    month: "short",
    day: "numeric",
  });
}

export function rangePct(val: number, lo: number, hi: number): number {
  if (!hi || hi <= lo) return 50;
  return Math.max(2, Math.min(98, ((val - lo) / (hi - lo)) * 100));
}

export const formatPrice = (n: number | null | undefined) => fmtNum(n, 2);
export const formatCompact = fmtCompact;
export const formatLKR = (n: number | null | undefined) =>
  n === null || n === undefined || Number.isNaN(n) ? "—" : `LKR ${fmtCompact(n)}`;
export const formatPct = (n: number | null | undefined) =>
  n === null || n === undefined || Number.isNaN(n) ? "—" : `${fmtSign(n, 2)}%`;
