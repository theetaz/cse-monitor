// Workspace provider (roadmap 3.10): the active named layout, the user's
// saved layouts and role templates, shortcut bindings and pop-out windows.
//
// With a server session the layouts live on the backend
// (/api/v1/workspace) and the active one is saved as it changes. Without one
// (no database) a single layout is kept in localStorage. The one layout older
// versions kept in localStorage is migrated into a named layout on first load.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { openPopoutWindow } from "@/hooks/useTerminalSync";
import { workspaceApi, workspaceKeys, type LayoutTemplate, type SavedLayout, type WorkspaceResponse } from "@/lib/api/workspace";
import { ensureSession } from "@/lib/session";
import { effectiveBindings } from "@/lib/workspace/shortcuts";
import {
  clearLegacyMultiview,
  defaultState,
  loadLocalState,
  MAX_POPOUTS,
  normalizeState,
  readLegacyMultiview,
  saveLocalState,
  type PopoutConfig,
  type RoleId,
  type WorkspaceState,
} from "@/lib/workspace/state";
import { t } from "@/lib/i18n";

type SaveStatus = "idle" | "pending" | "saving" | "saved" | "error";

export interface WorkspaceContextValue {
  ready: boolean;
  /** Layouts are stored on the server for this session. */
  personal: boolean;
  layouts: SavedLayout[];
  activeId: number | null;
  active?: SavedLayout;
  templates: LayoutTemplate[];
  state: WorkspaceState;
  /** Increments whenever a layout is applied (load, switch, template). */
  applyVersion: number;
  saveStatus: SaveStatus;
  error: string | null;
  update: (patch: Partial<WorkspaceState> | ((s: WorkspaceState) => WorkspaceState)) => void;
  switchTo: (id: number) => Promise<void>;
  saveAs: (name: string, role?: RoleId) => Promise<void>;
  createFromTemplate: (role: string, name: string) => Promise<void>;
  applyTemplate: (role: string) => void;
  rename: (id: number, name: string) => Promise<void>;
  remove: (id: number) => Promise<void>;
  move: (id: number, dir: -1 | 1) => Promise<void>;
  /** Shortcut combinations by action id (defaults plus overrides). */
  bindings: Record<string, string>;
  overrides: Record<string, string>;
  saveOverrides: (o: Record<string, string>) => Promise<void>;
  openPopout: (p: PopoutConfig) => void;
  reopenPopout: (p: PopoutConfig) => void;
  /** UI flags shared between the shortcut handler and desks (not saved). */
  ui: { layoutMenuOpen: boolean; saveAsOpen: boolean; shortcutsOpen: boolean; dashboardEditing: boolean };
  setUi: (patch: Partial<WorkspaceContextValue["ui"]>) => void;
}

const Ctx = createContext<WorkspaceContextValue | null>(null);

const LOCAL_SHORTCUTS = "cse-shortcuts-local-v1";

function readLocalOverrides(): Record<string, string> {
  try {
    const raw = window.localStorage.getItem(LOCAL_SHORTCUTS);
    return raw ? (JSON.parse(raw) as Record<string, string>) : {};
  } catch {
    return {};
  }
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message.replace(/^API \d+: /, "") : String(e);
}

/** Pop-out windows read the workspace but never initialise or save it. */
const passive = typeof window !== "undefined" && new URLSearchParams(window.location.search).has("popout");

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const [sessionTried, setSessionTried] = useState(false);
  useEffect(() => {
    if (passive) return;
    void ensureSession().finally(() => setSessionTried(true));
  }, []);

  const wsQuery = useQuery({
    queryKey: workspaceKeys.workspace,
    queryFn: workspaceApi.get,
    enabled: sessionTried,
    retry: 1,
    staleTime: Infinity,
  });
  const tplQuery = useQuery({
    queryKey: workspaceKeys.templates,
    queryFn: workspaceApi.templates,
    staleTime: Infinity,
    retry: 1,
  });

  const [state, setState] = useState<WorkspaceState>(() => {
    const local = loadLocalState();
    const base = local ?? defaultState();
    const legacy = local ? null : readLegacyMultiview();
    return legacy ? { ...base, multiview: legacy } : base;
  });
  const [applyVersion, setApplyVersion] = useState(0);
  const [activeId, setActiveId] = useState<number | null>(null);
  const [saveStatus, setSaveStatus] = useState<SaveStatus>("idle");
  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [ui, setUiState] = useState({ layoutMenuOpen: false, saveAsOpen: false, shortcutsOpen: false, dashboardEditing: false });
  const setUi = useCallback((patch: Partial<typeof ui>) => setUiState((u) => ({ ...u, ...patch })), []);
  const [localOverrides, setLocalOverrides] = useState<Record<string, string>>(readLocalOverrides);

  const personal = Boolean(wsQuery.data?.personal);
  const layouts = useMemo(() => wsQuery.data?.layouts ?? [], [wsQuery.data]);
  const lastSaved = useRef<string>("");
  const initialised = useRef(false);

  const setWorkspace = useCallback(
    (fn: (d: WorkspaceResponse) => WorkspaceResponse) => qc.setQueryData<WorkspaceResponse>(workspaceKeys.workspace, (d) => (d ? fn(d) : d)),
    [qc]
  );

  const apply = useCallback((s: WorkspaceState, id: number | null) => {
    const n = normalizeState(s);
    lastSaved.current = JSON.stringify(n);
    setState(n);
    setActiveId(id);
    setApplyVersion((v) => v + 1);
  }, []);

  // First load: pick the active layout, or migrate the local one.
  useEffect(() => {
    if (initialised.current) return;
    if (!sessionTried) return;
    if (wsQuery.isLoading) return;
    const data = wsQuery.data;
    if (!data || !data.personal) {
      initialised.current = true;
      setApplyVersion((v) => v + 1);
      setReady(true);
      return;
    }
    initialised.current = true;
    if (data.layouts.length > 0) {
      const a = data.layouts.find((l) => l.id === data.activeId) ?? data.layouts[0];
      apply(a.state, a.id);
      setReady(true);
      return;
    }
    // No server layouts yet: save the current (possibly migrated) one.
    workspaceApi
      .create({ name: t("shell.ws.defaultName"), role: "custom", state, activate: true })
      .then((l) => {
        clearLegacyMultiview();
        setWorkspace((d) => ({ ...d, layouts: [l], activeId: l.id }));
        apply(l.state, l.id);
      })
      .catch((e) => setError(t("shell.ws.saveErr", { err: errText(e) })))
      .finally(() => setReady(true));
  }, [sessionTried, wsQuery.isLoading, wsQuery.data, apply, setWorkspace, state]);

  // Save changes: debounced to the server, or straight to localStorage.
  useEffect(() => {
    if (!ready) return;
    const body = JSON.stringify(state);
    if (!personal || activeId == null) {
      saveLocalState(state);
      return;
    }
    if (body === lastSaved.current) return;
    setSaveStatus("pending");
    const timer = window.setTimeout(() => {
      setSaveStatus("saving");
      workspaceApi
        .update(activeId, { state })
        .then((l) => {
          lastSaved.current = body;
          setWorkspace((d) => ({ ...d, layouts: d.layouts.map((x) => (x.id === l.id ? l : x)) }));
          setSaveStatus("saved");
        })
        .catch((e) => {
          setSaveStatus("error");
          setError(t("shell.ws.notSaved", { err: errText(e) }));
        });
    }, 1200);
    return () => window.clearTimeout(timer);
  }, [state, ready, personal, activeId, setWorkspace]);

  const update = useCallback<WorkspaceContextValue["update"]>((patch) => {
    setState((s) => {
      const next = typeof patch === "function" ? patch(s) : { ...s, ...patch };
      return JSON.stringify(next) === JSON.stringify(s) ? s : next;
    });
  }, []);

  const switchTo = useCallback(
    async (id: number) => {
      const l = layouts.find((x) => x.id === id);
      if (!l) return;
      apply(l.state, l.id);
      try {
        await workspaceApi.activate(id);
        setWorkspace((d) => ({ ...d, activeId: id }));
      } catch (e) {
        setError(errText(e));
      }
    },
    [layouts, apply, setWorkspace]
  );

  const saveAs = useCallback(
    async (name: string, role: RoleId = "custom") => {
      setError(null);
      if (!personal) {
        throw new Error(t("shell.ws.needSession"));
      }
      const l = await workspaceApi.create({ name, role, state, activate: true });
      setWorkspace((d) => ({ ...d, layouts: [...d.layouts, l], activeId: l.id }));
      apply(l.state, l.id);
    },
    [personal, state, apply, setWorkspace]
  );

  const templates = useMemo(() => tplQuery.data?.templates ?? [], [tplQuery.data]);

  const applyTemplate = useCallback(
    (role: string) => {
      const t = templates.find((x) => x.role === role);
      if (!t) return;
      // Keep the current symbol; a template sets desks and panes, not the stock.
      apply({ ...t.state, symbol: state.symbol, multiview: { ...t.state.multiview, panes: t.state.multiview.panes.map((p) => ({ ...p, symbol: state.symbol || p.symbol })) } }, null);
    },
    [templates, apply, state.symbol]
  );

  const createFromTemplate = useCallback(
    async (role: string, name: string) => {
      setError(null);
      const t = templates.find((x) => x.role === role);
      if (!t) return;
      if (!personal) {
        applyTemplate(role);
        return;
      }
      const s = normalizeState({ ...t.state, symbol: state.symbol, multiview: { ...t.state.multiview, panes: t.state.multiview.panes.map((p) => ({ ...p, symbol: state.symbol || p.symbol })) } });
      const l = await workspaceApi.create({ name, role: t.role, state: s, activate: true });
      setWorkspace((d) => ({ ...d, layouts: [...d.layouts, l], activeId: l.id }));
      apply(l.state, l.id);
    },
    [templates, personal, applyTemplate, state.symbol, apply, setWorkspace]
  );

  const rename = useCallback(
    async (id: number, name: string) => {
      const l = await workspaceApi.update(id, { name });
      setWorkspace((d) => ({ ...d, layouts: d.layouts.map((x) => (x.id === id ? l : x)) }));
    },
    [setWorkspace]
  );

  const remove = useCallback(
    async (id: number) => {
      await workspaceApi.remove(id);
      const rest = layouts.filter((x) => x.id !== id);
      setWorkspace((d) => ({ ...d, layouts: rest, activeId: d.activeId === id ? null : d.activeId }));
      if (activeId === id) {
        if (rest.length > 0) await switchTo(rest[0].id);
        else setActiveId(null);
      }
    },
    [layouts, activeId, switchTo, setWorkspace]
  );

  const move = useCallback(
    async (id: number, dir: -1 | 1) => {
      const ids = layouts.map((l) => l.id);
      const i = ids.indexOf(id);
      const j = i + dir;
      if (i < 0 || j < 0 || j >= ids.length) return;
      [ids[i], ids[j]] = [ids[j], ids[i]];
      setWorkspace((d) => ({ ...d, layouts: ids.map((x) => d.layouts.find((l) => l.id === x)!) }));
      try {
        await workspaceApi.reorder(ids);
      } catch (e) {
        setError(errText(e));
        void qc.invalidateQueries({ queryKey: workspaceKeys.workspace });
      }
    },
    [layouts, setWorkspace, qc]
  );

  const overrides = useMemo(
    () => (personal ? wsQuery.data?.shortcuts ?? {} : localOverrides),
    [personal, wsQuery.data, localOverrides]
  );
  const bindings = useMemo(() => effectiveBindings(overrides), [overrides]);

  const saveOverrides = useCallback(
    async (o: Record<string, string>) => {
      if (!personal) {
        try {
          window.localStorage.setItem(LOCAL_SHORTCUTS, JSON.stringify(o));
        } catch {
          // storage blocked; keep in memory
        }
        setLocalOverrides(o);
        return;
      }
      const res = await workspaceApi.saveShortcuts(o);
      setWorkspace((d) => ({ ...d, shortcuts: res.shortcuts }));
    },
    [personal, setWorkspace]
  );

  // Pop-out windows opened from this workspace are recorded in the layout
  // while they stay open, so switching back to the layout can reopen them.
  const windows = useRef<{ key: string; win: Window }[]>([]);
  const popKey = (p: PopoutConfig) => `${p.module}|${p.symbol ?? ""}|${p.investor ?? ""}|${p.group}`;
  const openPopout = useCallback(
    (p: PopoutConfig) => {
      const win = openPopoutWindow(p);
      if (win) windows.current.push({ key: popKey(p), win });
      update((s) => {
        if (s.popouts.some((x) => popKey(x) === popKey(p))) return s;
        return { ...s, popouts: [...s.popouts, p].slice(-MAX_POPOUTS) };
      });
    },
    [update]
  );
  const reopenPopout = useCallback((p: PopoutConfig) => {
    const win = openPopoutWindow(p);
    if (win) windows.current.push({ key: popKey(p), win });
  }, []);
  useEffect(() => {
    const id = window.setInterval(() => {
      const closed = windows.current.filter((w) => w.win.closed).map((w) => w.key);
      if (closed.length === 0) return;
      windows.current = windows.current.filter((w) => !w.win.closed);
      const stillOpen = new Set(windows.current.map((w) => w.key));
      update((s) => ({ ...s, popouts: s.popouts.filter((p) => !closed.includes(popKey(p)) || stillOpen.has(popKey(p))) }));
    }, 4000);
    return () => window.clearInterval(id);
  }, [update]);

  const value: WorkspaceContextValue = {
    ready,
    personal,
    layouts,
    activeId,
    active: layouts.find((l) => l.id === activeId),
    templates,
    state,
    applyVersion,
    saveStatus,
    error,
    update,
    switchTo,
    saveAs,
    createFromTemplate,
    applyTemplate,
    rename,
    remove,
    move,
    bindings,
    overrides,
    saveOverrides,
    openPopout,
    reopenPopout,
    ui,
    setUi,
  };
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useWorkspace(): WorkspaceContextValue {
  const v = useContext(Ctx);
  if (!v) throw new Error("useWorkspace must be used inside WorkspaceProvider");
  return v;
}

/** Like useWorkspace but returns null outside the provider (pop-out windows). */
export function useOptionalWorkspace(): WorkspaceContextValue | null {
  return useContext(Ctx);
}
