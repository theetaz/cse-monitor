import { useEffect, useState } from "react";

// Progressive Web App plumbing: service worker registration (offline shell and
// Web Push, see public/sw.js), the install prompt and messages from the worker
// when a notification is clicked.

let registration: Promise<ServiceWorkerRegistration | undefined> | null = null;

export function serviceWorkerSupported(): boolean {
  return typeof navigator !== "undefined" && "serviceWorker" in navigator;
}

/** Registers /sw.js once; resolves to undefined where unsupported or on failure. */
export function registerServiceWorker(): Promise<ServiceWorkerRegistration | undefined> {
  if (!registration) {
    registration = serviceWorkerSupported()
      ? navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch((err) => {
          console.warn("service worker registration failed", err);
          return undefined;
        })
      : Promise.resolve(undefined);
  }
  return registration;
}

/** Resolves once the worker controlling push is active. */
export async function readyRegistration(): Promise<ServiceWorkerRegistration | undefined> {
  const reg = await registerServiceWorker();
  if (!reg) return undefined;
  return navigator.serviceWorker.ready;
}

/** True when running as an installed app (home-screen / standalone window). */
export function isStandalone(): boolean {
  if (typeof window === "undefined") return false;
  const nav = navigator as Navigator & { standalone?: boolean };
  return window.matchMedia?.("(display-mode: standalone)").matches || nav.standalone === true;
}

export function isIOS(): boolean {
  if (typeof navigator === "undefined") return false;
  return /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
}

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
}

let deferredPrompt: BeforeInstallPromptEvent | null = null;
const installListeners = new Set<() => void>();

if (typeof window !== "undefined") {
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault();
    deferredPrompt = e as BeforeInstallPromptEvent;
    installListeners.forEach((l) => l());
  });
  window.addEventListener("appinstalled", () => {
    deferredPrompt = null;
    installListeners.forEach((l) => l());
  });
}

/** Install-app state: whether the browser offered an install prompt, and a trigger. */
export function useInstallPrompt() {
  const [available, setAvailable] = useState(Boolean(deferredPrompt));
  const [installed, setInstalled] = useState(isStandalone());
  useEffect(() => {
    const update = () => {
      setAvailable(Boolean(deferredPrompt));
      setInstalled(isStandalone());
    };
    installListeners.add(update);
    return () => {
      installListeners.delete(update);
    };
  }, []);
  const install = async () => {
    if (!deferredPrompt) return false;
    await deferredPrompt.prompt();
    const choice = await deferredPrompt.userChoice;
    deferredPrompt = null;
    setAvailable(false);
    return choice.outcome === "accepted";
  };
  return { available, installed, install, ios: isIOS() };
}

export interface OpenTarget {
  stock?: string;
  desk?: string;
}

/** Parses an in-app link such as "/?stock=JKH.N0000" or "/?desk=alerts". */
export function parseAppLink(url: string | undefined | null): OpenTarget {
  if (!url) return {};
  try {
    const u = new URL(url, window.location.origin);
    if (u.origin !== window.location.origin) return {};
    const stock = u.searchParams.get("stock") || u.searchParams.get("symbol") || undefined;
    const desk = u.searchParams.get("desk") || (u.searchParams.get("alerts") ? "alerts" : undefined);
    return { stock: stock?.toUpperCase(), desk };
  } catch {
    return {};
  }
}

const OPEN_EVENT = "cse:open-url";

/** Asks the app shell to open an in-app link (used by toasts and the bell). */
export function openAppLink(url: string) {
  try {
    const u = new URL(url, window.location.origin);
    if (u.origin !== window.location.origin) {
      if (u.protocol === "https:") window.open(u.toString(), "_blank", "noopener,noreferrer");
      return;
    }
  } catch {
    return;
  }
  window.dispatchEvent(new CustomEvent<string>(OPEN_EVENT, { detail: url }));
}

/**
 * Calls onOpen when a notification is clicked (message from the service
 * worker) or when an in-app component asks to open a link.
 */
export function useServiceWorkerMessages(onOpen: (target: OpenTarget) => void) {
  useEffect(() => {
    const local = (ev: Event) => onOpen(parseAppLink((ev as CustomEvent<string>).detail));
    window.addEventListener(OPEN_EVENT, local);
    const handler = (ev: MessageEvent) => {
      const data = ev.data as { type?: string; url?: string } | null;
      if (data?.type === "open-url") onOpen(parseAppLink(data.url));
    };
    if (serviceWorkerSupported()) navigator.serviceWorker.addEventListener("message", handler);
    return () => {
      window.removeEventListener(OPEN_EVENT, local);
      if (serviceWorkerSupported()) navigator.serviceWorker.removeEventListener("message", handler);
    };
  }, [onOpen]);
}
