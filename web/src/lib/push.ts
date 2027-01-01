// Notifications: permission, service worker and the subscription of this browser.
import { post } from "./api";
import { getLang, t } from "./i18n";

const isApple = () => /iPhone|iPad/.test(navigator.userAgent) || (/Mac OS/.test(navigator.userAgent) && navigator.maxTouchPoints > 1);
export const installed = () => matchMedia("(display-mode: standalone)").matches;
/** iPhone and iPad only deliver notifications to apps on the home screen. */
export const needsInstall = () => isApple() && !installed();
export const pushSupported = () => "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
export const pushBlocked = () => "Notification" in window && Notification.permission === "denied";

// Trusted Types are enforced: this policy lets exactly one script address through.
type Policy = { createScriptURL: (s: string) => string };
const factory = (window as { trustedTypes?: { createPolicy: (name: string, rules: Policy) => Policy } }).trustedTypes;
const policy = factory?.createPolicy("coverstack-sw", {
  createScriptURL: (s) => { if (s !== "/sw.js") throw new TypeError("unexpected script"); return s; },
});

const current = async () => (pushSupported() ? (await (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription()) ?? null : null);

/** How the server knows this browser, or "" without a subscription. */
export async function deviceId(): Promise<string> {
  const sub = await current();
  if (!sub) return "";
  const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(sub.endpoint));
  return [...new Uint8Array(hash)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

export function keyBytes(key: string): Uint8Array<ArrayBuffer> {
  return Uint8Array.from(atob(key.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
}

export async function enablePush(key: string) {
  // First of all, while the browser still counts this as the user's click.
  if ((await Notification.requestPermission()) !== "granted") throw new Error(t("push.blocked"));
  await navigator.serviceWorker.register(policy ? policy.createScriptURL("/sw.js") : "/sw.js");
  const reg = await navigator.serviceWorker.ready;
  await (await reg.pushManager.getSubscription())?.unsubscribe(); // it may belong to an earlier server key
  let sub: PushSubscription;
  try {
    sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) });
  } catch {
    throw new Error(t("push.failed"));
  }
  const { endpoint, keys } = sub.toJSON();
  await post("/me/push", { endpoint, p256dh: keys?.p256dh ?? "", auth: keys?.auth ?? "", lang: getLang() });
}

export async function disablePush() {
  const sub = await current();
  if (!sub) return;
  await post("/me/push/remove", { endpoint: sub.endpoint });
  await sub.unsubscribe();
}

/** A tap on a notification while the app is open. */
export function followNotifications() {
  if (!("serviceWorker" in navigator)) return;
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent<{ go?: string }>) => {
    const to = e.data?.go;
    if (to?.startsWith("/") && !to.startsWith("//")) location.assign(to);
  });
  navigator.serviceWorker.startMessages();
}
