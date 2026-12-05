// Keeps the UI language in step between this browser and the user's server
// preferences. The most recent choice wins: a choice made on another device
// (server newer) is applied here; a choice made here while offline or before
// a session existed (browser newer) is pushed to the server.
import { preferencesApi } from "@/lib/api/preferences";
import { currentLang, setLang, storedLang, type Lang } from "./index";

const CHOSEN_AT_KEY = "cse:lang:at";

function readChosenAt(): number {
  try {
    return Number(window.localStorage.getItem(CHOSEN_AT_KEY)) || 0;
  } catch {
    return 0;
  }
}

function writeChosenAt(ms: number) {
  try {
    window.localStorage.setItem(CHOSEN_AT_KEY, String(ms));
  } catch {
    /* storage unavailable */
  }
}

export type SaveTarget = "account" | "browser";

/**
 * The user picked a language: apply it, remember it here, and save it to the
 * server. Resolves to where it was saved.
 */
export async function chooseLanguage(lang: Lang): Promise<SaveTarget> {
  await setLang(lang);
  writeChosenAt(Date.now());
  try {
    const res = await preferencesApi.setLanguage(lang);
    return res.personal ? "account" : "browser";
  } catch {
    return "browser";
  }
}

/** Reconciles the browser and server choices; call on load and after sign-in changes. */
export async function syncLanguage(): Promise<void> {
  let server;
  try {
    server = await preferencesApi.get();
  } catch {
    return; // offline or no backend: the browser choice stands
  }
  if (!server.personal) return;
  const serverAt = server.updatedAt ? Date.parse(server.updatedAt) : 0;
  const localAt = readChosenAt();
  const local = storedLang();
  if (serverAt > 0 && serverAt >= localAt) {
    if (server.language !== currentLang()) await setLang(server.language);
    writeChosenAt(serverAt);
    return;
  }
  if (local && localAt > serverAt) {
    try {
      await preferencesApi.setLanguage(local);
    } catch {
      /* try again on the next load */
    }
  }
}
