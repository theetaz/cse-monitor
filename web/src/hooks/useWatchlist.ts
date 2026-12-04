import { useCallback } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";

const FALLBACK_WATCHLIST = [
  "JKH.N0000",
  "COMB.N0000",
  "HNB.N0000",
  "SAMP.N0000",
  "LOLC.N0000",
  "AEL.N0000",
];

export function useWatchlist() {
  const queryClient = useQueryClient();

  const wlQuery = useQuery({
    queryKey: ["watchlist"],
    queryFn: api.watchlist,
    retry: false,
    staleTime: 60_000,
  });

  const symbols = wlQuery.data?.symbols ?? FALLBACK_WATCHLIST;

  const addMut = useMutation({
    mutationFn: (symbol: string) => api.addWatchlist(symbol),
    onMutate: async (symbol) => {
      await queryClient.cancelQueries({ queryKey: ["watchlist"] });
      const prev = queryClient.getQueryData<{ symbols: string[] }>(["watchlist"]);
      const next = Array.from(new Set([...(prev?.symbols ?? symbols), symbol]));
      queryClient.setQueryData(["watchlist"], { symbols: next });
      return { prev };
    },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ["watchlist"] }),
  });

  const removeMut = useMutation({
    mutationFn: (symbol: string) => api.removeWatchlist(symbol),
    onMutate: async (symbol) => {
      await queryClient.cancelQueries({ queryKey: ["watchlist"] });
      const prev = queryClient.getQueryData<{ symbols: string[] }>(["watchlist"]);
      const next = (prev?.symbols ?? symbols).filter((s) => s !== symbol);
      queryClient.setQueryData(["watchlist"], { symbols: next });
      return { prev };
    },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: ["watchlist"] }),
  });

  const has = useCallback((symbol: string) => symbols.includes(symbol), [symbols]);

  const toggle = useCallback(
    (symbol: string) => {
      if (symbols.includes(symbol)) {
        removeMut.mutate(symbol);
      } else {
        addMut.mutate(symbol);
      }
    },
    [symbols, addMut, removeMut]
  );

  return { symbols, toggle, has, persisted: Boolean(wlQuery.data) };
}
