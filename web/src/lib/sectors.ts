// Sector label helpers. The backend maps every CSE company-profile label to one
// of the 20 official industry groups (spelled as CSE's allSectors index names),
// but labels from older payloads, heuristics or other screens can still differ
// in case, punctuation or "&" versus "and". Compare through sectorKey.

/** Normalised comparison key: "Food, Beverage & Tobacco" === "FOOD BEVERAGE AND TOBACCO". */
export function sectorKey(label: string | null | undefined): string {
  if (!label) return "";
  return label
    .toLowerCase()
    .replace(/\(\s*\d+\s*\)|^\s*\d+\s*/g, " ")
    .replace(/&/g, " and ")
    .replace(/healthcare/g, "health care")
    .replace(/[^a-z0-9 ]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/** Whether a stock's sector label belongs to the named official sector. */
export function sameSector(a: string | null | undefined, b: string | null | undefined): boolean {
  const ka = sectorKey(a);
  return ka !== "" && ka === sectorKey(b);
}

/**
 * Counts stocks per official sector name. Keys are the names in `officialNames`
 * (as the sidebar renders them); stocks whose label matches none are counted
 * under their own label.
 */
export function countBySector(
  stocks: { sector?: string | null }[],
  officialNames: string[]
): Record<string, number> {
  const nameByKey = new Map<string, string>();
  officialNames.forEach((n) => nameByKey.set(sectorKey(n), n));
  const out: Record<string, number> = {};
  for (const s of stocks) {
    if (!s.sector) continue;
    const name = nameByKey.get(sectorKey(s.sector)) ?? s.sector;
    out[name] = (out[name] || 0) + 1;
  }
  return out;
}

// CSE's allSectors feed also carries the two broad market indices; they are
// not industry groups and must not appear in sector lists or counts.
const BROAD_INDEX_KEYS = new Set([sectorKey("ALL SHARE PRICE INDEX"), sectorKey("S&P SL20")]);
const BROAD_INDEX_SYMBOLS = new Set(["ASI", "ASPI", "S&P SL20", "SL20", "SNP", "SPSL20"]);

/** Whether an allSectors row is a broad market index rather than an industry group. */
export function isBroadMarketIndex(s: { name?: string | null; symbol?: string | null }): boolean {
  return BROAD_INDEX_KEYS.has(sectorKey(s.name)) || BROAD_INDEX_SYMBOLS.has((s.symbol || "").trim().toUpperCase());
}

/** The official industry groups of an allSectors list, without the broad indices. */
export function industryGroups<T extends { name?: string | null; symbol?: string | null }>(rows: T[]): T[] {
  return rows.filter((r) => !isBroadMarketIndex(r));
}
