// Named workspace layouts, role templates and shortcut overrides
// (backend: internal/api/workspace_handlers.go).
import { fetchJSON } from "@/lib/api";
import { apiErrorMessage, apiFetch } from "@/lib/session";
import type { RoleId, WorkspaceState } from "@/lib/workspace/state";

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export interface SavedLayout {
  id: number;
  name: string;
  role: RoleId;
  position: number;
  state: WorkspaceState;
  createdAt: string;
  updatedAt: string;
}

export interface WorkspaceResponse {
  personal: boolean;
  layouts: SavedLayout[];
  activeId: number | null;
  shortcuts: Record<string, string>;
  limits: { maxLayouts: number; maxNameLength: number; maxWidgets: number };
}

export interface LayoutTemplate {
  role: Exclude<RoleId, "" | "custom">;
  name: string;
  description: string;
  state: WorkspaceState;
}

export interface TemplatesResponse {
  templates: LayoutTemplate[];
  reserved: Record<string, string>;
}

export const workspaceKeys = {
  workspace: ["workspace"] as const,
  templates: ["workspace-templates"] as const,
};

export const workspaceApi = {
  get: () => fetchJSON<WorkspaceResponse>("/api/v1/workspace"),
  templates: () => fetchJSON<TemplatesResponse>("/api/v1/workspace/templates"),
  create: (body: { name: string; role?: RoleId; state?: WorkspaceState; template?: string; activate?: boolean }) =>
    fetchJSON<SavedLayout>("/api/v1/workspace/layouts", json("POST", body)),
  update: (id: number, body: { name?: string; state?: WorkspaceState }) =>
    fetchJSON<SavedLayout>(`/api/v1/workspace/layouts/${id}`, json("POST", body)),
  activate: (id: number) => fetchJSON<{ activeId: number }>(`/api/v1/workspace/layouts/${id}/activate`, json("POST", {})),
  reorder: (ids: number[]) => fetchJSON<{ order: number[] }>("/api/v1/workspace/layouts/order", json("POST", { ids })),
  remove: async (id: number) => {
    const res = await apiFetch(`/api/v1/workspace/layouts/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(await apiErrorMessage(res));
  },
  saveShortcuts: (bindings: Record<string, string>) =>
    fetchJSON<{ shortcuts: Record<string, string> }>("/api/v1/workspace/shortcuts", json("POST", { bindings })),
};
