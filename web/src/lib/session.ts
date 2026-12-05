// Server-side session bootstrap. The API keys watchlists, holdings, alerts,
// paper accounts, screener sections and workflows by user. Visitors who do not
// sign in with Google get an anonymous guest session (an HttpOnly cookie set
// by POST /api/v1/auth/guest), so the zero-login mode keeps working.

import { currentLang } from "@/lib/i18n";

export interface SessionInfo {
  active: boolean;
  kind?: "guest" | "google" | "legacy";
  userId?: string;
  /** True when this call created a new guest session. */
  created?: boolean;
}

let pending: Promise<SessionInfo> | null = null;

async function requestSession(): Promise<SessionInfo> {
  try {
    const res = await fetch("/api/v1/auth/guest", { method: "POST", credentials: "same-origin" });
    if (!res.ok) return { active: false };
    const body = (await res.json()) as { session?: SessionInfo; created?: boolean };
    return body.session ? { ...body.session, created: Boolean(body.created) } : { active: false };
  } catch {
    return { active: false };
  }
}

/** Ensures the browser holds a session cookie (guest or Google). Memoised. */
export function ensureSession(): Promise<SessionInfo> {
  if (!pending) {
    pending = requestSession().then((info) => {
      // Retry on the next call when the server could not create one.
      if (!info.active) pending = null;
      return info;
    });
  }
  return pending;
}

/** Forgets the memoised session, e.g. after logout. */
export function resetSession() {
  pending = null;
}

function isWrite(init?: RequestInit): boolean {
  const method = (init?.method ?? "GET").toUpperCase();
  return method !== "GET" && method !== "HEAD";
}

/**
 * fetch() for /api routes. Writes wait for the session first and are retried
 * once when the server reports that the session expired.
 */
export async function apiFetch(url: string, init?: RequestInit): Promise<Response> {
  // The UI language travels with every API request, so AI answers can be
  // written in it (the server reads X-UI-Language; see internal/prefs).
  const headers = new Headers(init?.headers);
  if (!headers.has("X-UI-Language")) headers.set("X-UI-Language", currentLang());
  const opts: RequestInit = { credentials: "same-origin", ...init, headers };
  if (!isWrite(init)) return fetch(url, opts);

  await ensureSession();
  const res = await fetch(url, opts);
  if (res.status !== 401) return res;

  let code = "";
  try {
    code = ((await res.clone().json()) as { code?: string }).code ?? "";
  } catch {
    // not JSON
  }
  if (code !== "session_required") return res;
  resetSession();
  const info = await ensureSession();
  if (!info.active) return res;
  return fetch(url, opts);
}

/** Extracts a readable message from an API error response body. */
export async function apiErrorMessage(res: Response): Promise<string> {
  const text = await res.text();
  try {
    const parsed = JSON.parse(text) as { error?: string };
    if (parsed.error) return `API ${res.status}: ${parsed.error}`;
  } catch {
    // not JSON
  }
  return `API ${res.status}: ${text}`;
}
