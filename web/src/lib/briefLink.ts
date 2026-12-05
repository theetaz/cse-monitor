// Deep links to a stored morning brief or news digest ("/?desk=ai&brief=ID", used by brief
// notifications). Captured at start-up, from in-app link events and from service-worker
// notification clicks, so the AI desk (loaded lazily) can open the brief when it mounts.

let pendingBrief: number | null = null;
const listeners = new Set<(id: number) => void>();

function capture(url: string | null | undefined, fromLocation = false) {
  if (!url) return;
  try {
    const u = new URL(url, window.location.origin);
    if (u.origin !== window.location.origin) return;
    const id = Number(u.searchParams.get("brief"));
    if (!Number.isInteger(id) || id <= 0) return;
    pendingBrief = id;
    listeners.forEach((fn) => fn(id));
    if (fromLocation) {
      // Keep ?desk=ai for the app shell, but open the brief only once.
      u.searchParams.delete("brief");
      window.history.replaceState(window.history.state, "", u.toString());
    }
  } catch {
    // ignore malformed links
  }
}

if (typeof window !== "undefined") {
  capture(window.location.href, true);
  window.addEventListener("cse:open-url", (ev) => capture((ev as CustomEvent<string>).detail));
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.addEventListener("message", (ev: MessageEvent) => {
      const data = ev.data as { type?: string; url?: string } | null;
      if (data?.type === "open-url") capture(data.url);
    });
  }
}

/** Takes the brief id a link asked to open (once). */
export function takePendingBrief(): number | null {
  const id = pendingBrief;
  pendingBrief = null;
  return id;
}

/** Subscribes to brief links opened while the AI desk is mounted. */
export function onBriefLink(fn: (id: number) => void): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

/** Whether a brief link is waiting to be opened. */
export function hasPendingBrief(): boolean {
  return pendingBrief !== null;
}
