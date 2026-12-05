import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { researchApi, type Watchlist } from "@/lib/api/research";

const FALLBACK_WATCHLIST = [
  "JKH.N0000",
  "COMB.N0000",
  "HNB.N0000",
  "SAMP.N0000",
  "LOLC.N0000",
  "AEL.N0000",
];

const ACTIVE_KEY = "cse-monitor-active-watchlist";
const QK = ["watchlists"] as const;

function readActive(): number | null {
  try {
    const raw = localStorage.getItem(ACTIVE_KEY);
    return raw ? Number(raw) || null : null;
  } catch {
    return null;
  }
}

// The active list is shared by every component that uses the hook.
let activeStore: number | null = readActive();
const listeners = new Set<() => void>();
function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}
function writeActive(id: number | null) {
  activeStore = id;
  try {
    if (id) localStorage.setItem(ACTIVE_KEY, String(id));
    else localStorage.removeItem(ACTIVE_KEY);
  } catch {
    // storage unavailable
  }
  listeners.forEach((l) => l());
}

/**
 * Named watchlists of the session user. The star toggles used across the
 * app (`has` / `toggle` / `symbols`) act on the active list, which defaults
 * to the user's default list and is remembered per browser.
 */
export function useWatchlist() {
  const queryClient = useQueryClient();
  const activeId = useSyncExternalStore(subscribe, () => activeStore, () => null);

  const query = useQuery({
    queryKey: QK,
    queryFn: researchApi.watchlists,
    retry: false,
    staleTime: 60_000,
  });

  const lists: Watchlist[] = useMemo(
    () => query.data?.watchlists ?? [],
    [query.data]
  );
  const active = useMemo(
    () => lists.find((l) => l.id === activeId) ?? lists.find((l) => l.isDefault) ?? lists[0],
    [lists, activeId]
  );

  useEffect(() => {
    // Forget a remembered list that no longer exists.
    if (activeId && !query.isFetching && lists.length > 0 && !lists.some((l) => l.id === activeId)) writeActive(null);
  }, [lists, activeId, query.isFetching]);

  const setActive = useCallback((id: number | null) => writeActive(id), []);

  const symbols = active?.symbols ?? (query.isError ? FALLBACK_WATCHLIST : []);
  const personal = Boolean(query.data?.personal);

  const patch = (fn: (ls: Watchlist[]) => Watchlist[]) => {
    const prev = queryClient.getQueryData<{ watchlists: Watchlist[]; personal: boolean }>(QK);
    if (prev) queryClient.setQueryData(QK, { ...prev, watchlists: fn(prev.watchlists) });
    return prev;
  };
  const invalidate = () => void queryClient.invalidateQueries({ queryKey: QK });

  const addMut = useMutation({
    mutationFn: ({ id, symbol }: { id: number; symbol: string }) => researchApi.addToWatchlist(id, symbol),
    onMutate: async ({ id, symbol }) => {
      await queryClient.cancelQueries({ queryKey: QK });
      return {
        prev: patch((ls) =>
          ls.map((l) => (l.id === id && !l.symbols.includes(symbol) ? { ...l, symbols: [...l.symbols, symbol] } : l))
        ),
      };
    },
    onError: (_e, _v, ctx) => ctx?.prev && queryClient.setQueryData(QK, ctx.prev),
    onSettled: invalidate,
  });

  const removeMut = useMutation({
    mutationFn: ({ id, symbol }: { id: number; symbol: string }) => researchApi.removeFromWatchlist(id, symbol),
    onMutate: async ({ id, symbol }) => {
      await queryClient.cancelQueries({ queryKey: QK });
      return {
        prev: patch((ls) => ls.map((l) => (l.id === id ? { ...l, symbols: l.symbols.filter((s) => s !== symbol) } : l))),
      };
    },
    onError: (_e, _v, ctx) => ctx?.prev && queryClient.setQueryData(QK, ctx.prev),
    onSettled: invalidate,
  });

  const createMut = useMutation({
    mutationFn: ({ name, symbols }: { name: string; symbols?: string[] }) => researchApi.createWatchlist(name, symbols),
    onSuccess: (wl) => {
      patch((ls) => [...ls, { ...wl, symbols: wl.symbols ?? [] }]);
      setActive(wl.id);
      invalidate();
    },
  });
  const updateMut = useMutation({
    mutationFn: ({ id, name, makeDefault }: { id: number; name?: string; makeDefault?: boolean }) =>
      researchApi.updateWatchlist(id, { name, makeDefault }),
    onSettled: invalidate,
  });
  const deleteMut = useMutation({
    mutationFn: (id: number) => researchApi.deleteWatchlist(id),
    onSuccess: (_d, id) => {
      if (id === activeId) setActive(null);
    },
    onSettled: invalidate,
  });

  const has = useCallback((symbol: string) => symbols.includes(symbol), [symbols]);

  const toggle = useCallback(
    (symbol: string) => {
      if (!active) return;
      if (active.symbols.includes(symbol)) removeMut.mutate({ id: active.id, symbol });
      else addMut.mutate({ id: active.id, symbol });
    },
    [active, addMut, removeMut]
  );

  const listsContaining = useCallback(
    (symbol: string) => lists.filter((l) => l.symbols.includes(symbol)).map((l) => l.id),
    [lists]
  );

  return {
    symbols,
    toggle,
    has,
    persisted: personal,
    loading: query.isLoading,
    error: query.error as Error | null,
    lists,
    active,
    setActive,
    listsContaining,
    addTo: (id: number, symbol: string) => addMut.mutate({ id, symbol }),
    removeFrom: (id: number, symbol: string) => removeMut.mutate({ id, symbol }),
    createList: (name: string, syms?: string[]) => createMut.mutateAsync({ name, symbols: syms }),
    renameList: (id: number, name: string) => updateMut.mutateAsync({ id, name }),
    makeDefault: (id: number) => updateMut.mutate({ id, makeDefault: true }),
    deleteList: (id: number) => deleteMut.mutateAsync(id),
    mutationError: (createMut.error || updateMut.error || deleteMut.error || addMut.error || removeMut.error) as Error | null,
  };
}

export type WatchlistState = ReturnType<typeof useWatchlist>;
