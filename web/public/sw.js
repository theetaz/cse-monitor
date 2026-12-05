/* CSE Monitor service worker: offline app shell and Web Push notifications.
 * Market data (/api) is never cached here: offline, the app opens and shows
 * its own "unavailable" states instead of stale prices. */

const VERSION = "v1";
const SHELL_CACHE = `cse-shell-${VERSION}`;
const ASSET_CACHE = `cse-assets-${VERSION}`;
const SHELL = [
  "/",
  "/manifest.webmanifest",
  "/icons/icon.svg",
  "/icons/icon-192.png",
  "/icons/icon-512.png",
  "/icons/badge-72.png",
];

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(SHELL_CACHE)
      .then((cache) => Promise.all(SHELL.map((url) => cache.add(url).catch(() => undefined))))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((k) => k.startsWith("cse-") && k !== SHELL_CACHE && k !== ASSET_CACHE)
            .map((k) => caches.delete(k))
        )
      )
      .then(() => self.clients.claim())
  );
});

async function networkFirstShell(request) {
  const cache = await caches.open(SHELL_CACHE);
  try {
    const res = await fetch(request);
    if (res.ok) cache.put("/", res.clone());
    return res;
  } catch {
    const cached = (await cache.match("/")) || (await cache.match(request));
    if (cached) return cached;
    return new Response(
      "<!doctype html><meta name=viewport content='width=device-width'><title>CSE Monitor</title>" +
        "<body style='background:#000;color:#e6e8ec;font:14px system-ui;padding:24px'>" +
        "<h1 style='color:#ff8800;font-size:16px'>CSE Monitor is offline</h1>" +
        "<p>Reconnect to load live market data.</p>",
      { headers: { "Content-Type": "text/html; charset=utf-8" } }
    );
  }
}

async function cacheFirst(request) {
  const cache = await caches.open(ASSET_CACHE);
  const hit = await cache.match(request);
  if (hit) return hit;
  const res = await fetch(request);
  if (res.ok) cache.put(request, res.clone());
  return res;
}

async function staleWhileRevalidate(request) {
  const cache = await caches.open(SHELL_CACHE);
  const hit = await cache.match(request);
  const refresh = fetch(request)
    .then((res) => {
      if (res.ok) cache.put(request, res.clone());
      return res;
    })
    .catch(() => hit);
  return hit || refresh;
}

self.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith("/api/")) return; // live data: network only
  // Server-rendered public pages must never be cached as the app shell.
  if (url.pathname.startsWith("/c/") || url.pathname === "/sitemap.xml" || url.pathname === "/robots.txt") return;
  if (req.mode === "navigate") {
    event.respondWith(networkFirstShell(req));
    return;
  }
  if (url.pathname.startsWith("/assets/")) {
    // Vite emits content-hashed file names, so a cached copy never goes stale.
    event.respondWith(cacheFirst(req));
    return;
  }
  if (url.pathname.startsWith("/icons/") || url.pathname === "/manifest.webmanifest") {
    event.respondWith(staleWhileRevalidate(req));
  }
});

self.addEventListener("push", (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {
    data = { title: "CSE Monitor", body: event.data ? event.data.text() : "" };
  }
  const title = data.title || "CSE Monitor alert";
  const options = {
    body: data.body || "",
    tag: data.tag || undefined,
    renotify: Boolean(data.tag),
    icon: "/icons/icon-192.png",
    badge: "/icons/badge-72.png",
    timestamp: data.ts || Date.now(),
    data: { url: data.url || "/?desk=alerts", eventId: data.eventId },
  };
  event.waitUntil(
    self.registration.showNotification(title, options).then(() =>
      self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
        clients.forEach((c) => c.postMessage({ type: "push-received", eventId: data.eventId }));
      })
    )
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const target = (event.notification.data && event.notification.data.url) || "/";
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if (new URL(client.url).origin === self.location.origin && "focus" in client) {
          client.postMessage({ type: "open-url", url: target });
          return client.focus();
        }
      }
      return self.clients.openWindow(target);
    })
  );
});

// The browser rotated the subscription: register the new one with the server.
self.addEventListener("pushsubscriptionchange", (event) => {
  const old = event.oldSubscription;
  const options = old ? old.options : event.newSubscription && event.newSubscription.options;
  event.waitUntil(
    (event.newSubscription
      ? Promise.resolve(event.newSubscription)
      : options
        ? self.registration.pushManager.subscribe(options)
        : Promise.reject(new Error("no subscription options"))
    )
      .then((sub) =>
        fetch("/api/v1/push/subscriptions", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(sub.toJSON()),
        })
      )
      .catch(() => undefined)
  );
});
