// Plain share links (no third-party scripts): WhatsApp, X, Telegram and
// LinkedIn open their own share pages in a new tab with the text and link
// prefilled. Nothing is sent until the user confirms on that site.
import type { ScreenerSpec } from "@/lib/api/screener";

export type ShareTarget = "whatsapp" | "x" | "telegram" | "linkedin";

export const SHARE_TARGETS: { id: ShareTarget; label: string }[] = [
  { id: "whatsapp", label: "WhatsApp" },
  { id: "x", label: "X" },
  { id: "telegram", label: "Telegram" },
  { id: "linkedin", label: "LinkedIn" },
];

export function shareHref(target: ShareTarget, url: string, text: string): string {
  const u = encodeURIComponent(url);
  const t = encodeURIComponent(text);
  switch (target) {
    case "whatsapp":
      return `https://wa.me/?text=${encodeURIComponent(`${text} ${url}`)}`;
    case "x":
      return `https://x.com/intent/tweet?text=${t}&url=${u}`;
    case "telegram":
      return `https://t.me/share/url?url=${u}&text=${t}`;
    case "linkedin":
      return `https://www.linkedin.com/sharing/share-offsite/?url=${u}`;
  }
}

function origin(): string {
  return typeof window !== "undefined" ? window.location.origin : "";
}

/** Link that opens a stock in the terminal, optionally on a profile tab. */
export function stockAppLink(symbol: string, tab?: string): string {
  const p = new URLSearchParams({ stock: symbol });
  if (tab) p.set("tab", tab);
  return `${origin()}/?${p.toString()}`;
}

/** Public summary page of a stock (served when PUBLIC_PAGES is on). */
export function stockPublicLink(symbol: string): string {
  return `${origin()}/c/${encodeURIComponent(symbol)}`;
}

let publicPagesProbe: Promise<boolean> | null = null;

/** Whether this deployment serves public company pages (probed once). */
export function publicPagesAvailable(): Promise<boolean> {
  if (!publicPagesProbe) {
    publicPagesProbe = fetch("/robots.txt", { method: "GET", credentials: "omit" })
      .then(async (r) => r.ok && (await r.text()).includes("Allow: /c/"))
      .catch(() => false);
  }
  return publicPagesProbe;
}

function toBase64Url(s: string): string {
  const bytes = new TextEncoder().encode(s);
  let bin = "";
  bytes.forEach((b) => (bin += String.fromCharCode(b)));
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function fromBase64Url(s: string): string {
  const b64 = s.replace(/-/g, "+").replace(/_/g, "/");
  const bin = atob(b64 + "===".slice((b64.length + 3) % 4));
  return new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)));
}

/** Link that reopens the custom screener with the given filters. */
export function screenerLink(spec: ScreenerSpec): string {
  const p = new URLSearchParams({ view: "screener", screen: toBase64Url(JSON.stringify(spec)) });
  return `${origin()}/?${p.toString()}`;
}

/** Reads (and removes from the address bar) a screener spec shared by link. */
export function takeSharedScreen(): ScreenerSpec | null {
  if (typeof window === "undefined") return null;
  const url = new URL(window.location.href);
  const raw = url.searchParams.get("screen");
  if (!raw) return null;
  url.searchParams.delete("screen");
  window.history.replaceState({}, "", url.toString());
  try {
    const spec = JSON.parse(fromBase64Url(raw)) as unknown;
    if (!spec || typeof spec !== "object" || Array.isArray(spec)) return null;
    return spec as ScreenerSpec;
  } catch {
    return null;
  }
}

/** Copies text to the clipboard; falls back to a hidden textarea. */
export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // fall through
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}
