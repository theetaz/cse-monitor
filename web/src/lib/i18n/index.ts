// UI language layer (roadmap 3.13): English, Sinhala and Tamil.
//
// - Catalogues live in src/locales/<lang>/*.json. English is bundled and is
//   the fallback; Sinhala and Tamil are loaded on demand (one chunk each).
// - Keys are typed from the English catalogue (TKey), and
//   src/locales/check.ts makes the type check fail when a language is
//   missing a key or has an extra one. scripts/check-i18n.mjs checks the
//   placeholders and plural forms.
// - The choice is kept in localStorage (guests and first paint) and on the
//   server per user (lib/api/preferences.ts, LanguageSync).
// - Numbers, dates and currency go through lib/format.ts with the locale
//   from currentLocale(); digits stay Western in every language.
import { useMemo, useSyncExternalStore } from "react";
import en from "@/locales/en";
import { formatMessage, type MessageVars } from "./message";

export type { MessageVars } from "./message";

export type Lang = "en" | "si" | "ta";
export type Messages = typeof en;

/** Glossary translations: entry key → translated fields (lib/glossary.ts). */
export type GlossaryOverlay = Record<string, { term?: string; short?: string; definition?: string; formula?: string; read?: string }>;

export interface Catalogue {
  messages: Messages;
  glossary: GlossaryOverlay;
}

export interface LanguageInfo {
  id: Lang;
  /** Name in its own script, shown in the switcher. */
  native: string;
  english: string;
  /** Short code for the dense top bar. */
  code: string;
  /** BCP 47 locale for Intl. */
  locale: string;
  /** Machine-assisted catalogue awaiting native-speaker review. */
  beta: boolean;
}

export const LANGUAGES: LanguageInfo[] = [
  { id: "en", native: "English", english: "English", code: "EN", locale: "en-LK", beta: false },
  { id: "si", native: "සිංහල", english: "Sinhala", code: "සිං", locale: "si-LK", beta: true },
  { id: "ta", native: "தமிழ்", english: "Tamil", code: "தமி", locale: "ta-LK", beta: true },
];

export const STORAGE_KEY = "cse:lang";

export function isLang(v: unknown): v is Lang {
  return v === "en" || v === "si" || v === "ta";
}

export function languageInfo(lang: Lang): LanguageInfo {
  return LANGUAGES.find((l) => l.id === lang) ?? LANGUAGES[0];
}

// ---- typed keys ----

type Leaves<T, P extends string = ""> = {
  [K in keyof T & string]: T[K] extends string ? `${P}${K}` : Leaves<T[K], `${P}${K}.`>;
}[keyof T & string];

/** Every message key in the English catalogue, e.g. "shell.topbar.search". */
export type TKey = Leaves<Messages>;

// ---- store ----

interface State {
  lang: Lang;
  locale: string;
  catalogue: Catalogue;
}

const english: Catalogue = { messages: en, glossary: {} };
let state: State = { lang: "en", locale: "en-LK", catalogue: english };
const listeners = new Set<() => void>();
const loaded = new Map<Lang, Catalogue>([["en", english]]);

const loaders: Record<Exclude<Lang, "en">, () => Promise<{ default: Catalogue }>> = {
  si: () => import("@/locales/si"),
  ta: () => import("@/locales/ta"),
};

async function loadCatalogue(lang: Lang): Promise<Catalogue> {
  const hit = loaded.get(lang);
  if (hit) return hit;
  if (lang === "en") return english;
  const mod = await loaders[lang]();
  loaded.set(lang, mod.default);
  return mod.default;
}

function readStored(): Lang | null {
  try {
    const v = window.localStorage.getItem(STORAGE_KEY);
    return isLang(v) ? v : null;
  } catch {
    return null;
  }
}

function writeStored(lang: Lang) {
  try {
    window.localStorage.setItem(STORAGE_KEY, lang);
  } catch {
    /* storage unavailable */
  }
}

/** The language saved in this browser, if any. */
export function storedLang(): Lang | null {
  return readStored();
}

/** First visit: honour a browser that prefers Sinhala or Tamil. */
function browserLang(): Lang {
  const prefs = typeof navigator === "undefined" ? [] : navigator.languages ?? [navigator.language];
  for (const p of prefs) {
    const base = p.toLowerCase().split(/[-_]/)[0];
    if (isLang(base)) return base;
  }
  return "en";
}

const FONT_FILES: Partial<Record<Lang, string>> = {
  si: "/fonts/noto-sans-sinhala-wght.woff2",
  ta: "/fonts/noto-sans-tamil-wght.woff2",
};

function applyDocument(lang: Lang) {
  if (typeof document === "undefined") return;
  document.documentElement.lang = lang;
  const href = FONT_FILES[lang];
  if (href && !document.querySelector(`link[data-font="${lang}"]`)) {
    const link = document.createElement("link");
    link.rel = "preload";
    link.as = "font";
    link.type = "font/woff2";
    link.href = href;
    link.crossOrigin = "anonymous";
    link.dataset.font = lang;
    document.head.appendChild(link);
  }
}

function emit() {
  for (const l of listeners) l();
}

let seq = 0;

/**
 * Switches the UI language. Loads the catalogue first so the swap is atomic;
 * remembers the choice in this browser. Server sync is LanguageSync's job.
 */
export async function setLang(lang: Lang): Promise<void> {
  const mine = ++seq;
  const catalogue = await loadCatalogue(lang);
  if (mine !== seq) return; // a newer switch won
  writeStored(lang);
  if (state.lang === lang && state.catalogue === catalogue) return;
  state = { lang, locale: languageInfo(lang).locale, catalogue };
  applyDocument(lang);
  emit();
}

/** Called once before the first render: applies the stored or browser language. */
export async function initI18n(): Promise<void> {
  const lang = readStored() ?? browserLang();
  try {
    await setLang(lang);
  } catch {
    // A failed chunk load leaves English in place.
    applyDocument("en");
  }
}

export function currentLang(): Lang {
  return state.lang;
}

/** BCP 47 locale for Intl (en-LK, si-LK, ta-LK). */
export function currentLocale(): string {
  return state.locale;
}

/** Short month name for month 1–12 in the interface language ("" when out of range). */
export function monthShort(m: number): string {
  if (!(m >= 1 && m <= 12)) return "";
  return new Date(Date.UTC(2000, m - 1, 1)).toLocaleDateString(state.locale, { month: "short", timeZone: "UTC" });
}

/** Short weekday name for ISO weekday 1 (Monday) to 7 in the interface language. */
export function weekdayShort(d: number): string {
  if (!(d >= 1 && d <= 7)) return "";
  // 3 January 2000 was a Monday.
  return new Date(Date.UTC(2000, 0, 2 + d)).toLocaleDateString(state.locale, { weekday: "short", timeZone: "UTC" });
}

export function glossaryOverlay(): GlossaryOverlay {
  return state.catalogue.glossary;
}

function lookup(messages: unknown, key: string): string | undefined {
  let node: unknown = messages;
  for (const part of key.split(".")) {
    if (node === null || typeof node !== "object") return undefined;
    node = (node as Record<string, unknown>)[part];
  }
  return typeof node === "string" ? node : undefined;
}

/**
 * Translates a key for the current language, falling back to English.
 * Components should call useT() so they re-render when the language changes.
 */
export function t(key: TKey, vars?: MessageVars): string {
  const msg = lookup(state.catalogue.messages, key) ?? lookup(en, key) ?? key;
  return formatMessage(msg, vars, state.locale);
}

/** The English message for a key, whatever the UI language (e.g. speech read by an English voice). */
export function tEnglish(key: TKey, vars?: MessageVars): string {
  return formatMessage(lookup(en, key) ?? key, vars, "en-LK");
}

/** Like t() but for keys built at runtime; returns `fallback` when unknown. */
export function tDynamic(key: string, fallback: string, vars?: MessageVars): string {
  const msg = lookup(state.catalogue.messages, key) ?? lookup(en, key);
  return msg === undefined ? fallback : formatMessage(msg, vars, state.locale);
}

function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

const getSnapshot = () => state;

/** Re-renders the caller when the language changes; returns the language. */
export function useLang(): Lang {
  return useSyncExternalStore(subscribe, getSnapshot, getSnapshot).lang;
}

/** The translate function, re-rendering the caller on a language change. */
export function useT(): typeof t {
  const s = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  // A new function per language, so memoised callers recompute on a switch.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  return useMemo(() => ((key: TKey, vars?: MessageVars) => t(key, vars)) as typeof t, [s]);
}
