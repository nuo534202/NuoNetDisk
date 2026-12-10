const APP_SHELL = ["/", "/offline", "/manifest.webmanifest", "/favicon.svg"];
const CACHE_NAME = "nuonetdisk-shell-v1";

self.addEventListener("install", event => {
  event.waitUntil(
    caches.open(CACHE_NAME).then(cache => cache.addAll(APP_SHELL)).then(() => self.skipWaiting())
  );
});

self.addEventListener("activate", event => {
  event.waitUntil(
    caches.keys().then(keys => Promise.all(keys.filter(key => key !== CACHE_NAME).map(key => caches.delete(key)))).then(() => self.clients.claim())
  );
});

function isPrivatePath(pathname) {
  return pathname.startsWith("/api/") || pathname.startsWith("/s/") ||
    pathname.startsWith("/r/") || pathname.startsWith("/webdav/");
}

self.addEventListener("fetch", event => {
  const request = event.request;
  if (request.method !== "GET" || isPrivatePath(new URL(request.url).pathname)) return;

  if (request.mode === "navigate") {
    event.respondWith(
      fetch(request).catch(() => caches.match("/").then(response => response || caches.match("/offline")))
    );
    return;
  }

  if (new URL(request.url).origin !== self.location.origin) return;
  event.respondWith(
    caches.open(CACHE_NAME).then(async cache => {
      const cached = await cache.match(request);
      const network = fetch(request).then(response => {
        if (response.ok) cache.put(request, response.clone());
        return response;
      }).catch(() => cached);
      return cached || network;
    })
  );
});
