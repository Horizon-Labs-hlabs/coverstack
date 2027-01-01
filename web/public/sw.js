// Shows notifications, nothing else. Deliberately no offline cache: nothing
// decrypted is ever stored on the device.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("push", (e) => {
  let n = {};
  try { n = e.data.json(); } catch { /* browsers insist on a notification for every message */ }
  e.waitUntil(self.registration.showNotification(n.title || "Coverstack", {
    body: n.body || "", icon: "/icon-192.png", badge: "/badge.png", tag: "coverstack", data: { url: n.url || "/" },
  }));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const url = new URL(e.notification.data?.url || "/", self.location.origin);
  if (url.origin !== self.location.origin) return;
  e.waitUntil((async () => {
    const open = await self.clients.matchAll({ type: "window" });
    if (!open.length) return self.clients.openWindow(url.href);
    await open[0].focus();
    open[0].postMessage({ go: url.pathname + url.search });
  })());
});
