import { useCallback, useEffect, useState } from "react";

const DEFAULT_WATCHLIST = [
  "JKH.N0000",
  "COMB.N0000",
  "HNB.N0000",
  "SAMP.N0000",
  "LOLC.N0000",
  "AEL.N0000",
];

export function useWatchlist() {
  const [symbols, setSymbols] = useState<string[]>(() => {
    try {
      const raw = localStorage.getItem("cse-watchlist");
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed)) return parsed;
      }
    } catch {
      // ignore storage errors
    }
    return DEFAULT_WATCHLIST;
  });

  useEffect(() => {
    try {
      localStorage.setItem("cse-watchlist", JSON.stringify(symbols));
    } catch {
      // ignore storage errors
    }
  }, [symbols]);

  const toggle = useCallback((symbol: string) => {
    setSymbols((prev) =>
      prev.includes(symbol) ? prev.filter((s) => s !== symbol) : [...prev, symbol]
    );
  }, []);

  const has = useCallback((symbol: string) => symbols.includes(symbol), [symbols]);

  return { symbols, toggle, has };
}
