// Per-user interface preferences (backend: internal/api/preferences_handlers.go).
import { fetchJSON } from "@/lib/api";
import type { Lang } from "@/lib/i18n";

export interface PreferencesResponse {
  /** False when there is no session or no database: nothing is stored. */
  personal: boolean;
  language: Lang;
  /** When the user last saved; null when never. */
  updatedAt: string | null;
  languages: Lang[];
}

export const preferencesApi = {
  get: () => fetchJSON<PreferencesResponse>("/api/v1/preferences"),
  setLanguage: (language: Lang) =>
    fetchJSON<PreferencesResponse>("/api/v1/preferences", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ language }),
    }),
};
