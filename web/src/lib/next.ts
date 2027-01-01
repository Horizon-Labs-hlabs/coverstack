// Where to go after the sign-in, e.g. from a notification. Kept in the tab, so
// that it survives the way to the identity provider and back.
const KEY = "cs.next";
export const remember = () => { const p = location.pathname + location.search; if (p !== "/" && !p.startsWith("/login") && !p.startsWith("/register")) sessionStorage.setItem(KEY, p); };
export const nextPath = () => { const p = sessionStorage.getItem(KEY) ?? "/"; return /^\/(?![/\\])/.test(p) ? p : "/"; };
export const forget = () => sessionStorage.removeItem(KEY);
