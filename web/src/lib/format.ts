import { ApiError } from "./api";
import { getLang, t, tx } from "./i18n";

const locale = () => (getLang() === "de" ? "de-DE" : "en-GB");

/** 123456 → "1.234,56 €"; whole drops the cents (headline figures). */
export function money(cents: number, whole = false): string {
  return new Intl.NumberFormat(locale(), { style: "currency", currency: "EUR", minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: whole ? 0 : 2 }).format(cents / 100);
}

/**
 * Reads an amount as people type it: "1.234,56", "1,234.56", "49,9", "1200".
 * Returns cents, or null if it is not a clear amount. Works on digits only,
 * never on floats, so 0,29 stays 29 cents.
 */
export function parseMoney(input: string): number | null {
  const s = input.replace(/[\s€\u00a0]/g, "").replace(/^\u2212/, "-");
  const m = /^(-?)(\d{1,3}(?:([.,])\d{3})+|\d+)(?:([.,])(\d{1,2}))?$/.exec(s);
  if (!m || (m[3] && m[3] === m[4])) return null;
  const n = Number(m[2].replace(/[.,]/g, "") + (m[5] ?? "").padEnd(2, "0"));
  return Number.isSafeInteger(n) ? (m[1] && n ? -n : n) : null;
}

export const moneyInput = (cents: number) => {
  const s = String(Math.abs(cents)).padStart(3, "0");
  return (cents < 0 ? "-" : "") + s.slice(0, -2) + (getLang() === "de" ? "," : ".") + s.slice(-2);
};

// Dates are calendar days ("2027-01-31"). They are formatted in UTC, so no
// time zone can move them.
const utc = (d: string) => new Date(d.slice(0, 10) + "T00:00:00Z");
export const day = (d: string | null) => (d ? utc(d).toLocaleDateString(locale(), { timeZone: "UTC", day: "2-digit", month: "2-digit", year: "numeric" }) : "–");
export const dayShort = (d: string) => utc(d).toLocaleDateString(locale(), { timeZone: "UTC", day: "2-digit", month: "short" });
export const monthName = (m: string, form: "long" | "short" = "long") =>
  utc(m + "-01").toLocaleDateString(locale(), form === "long" ? { timeZone: "UTC", month: "long", year: "numeric" } : { timeZone: "UTC", month: "short" });
export const dateTime = (iso: string) => new Date(iso).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" });
export const daysBetween = (a: string, b: string) => Math.round((utc(b).getTime() - utc(a).getTime()) / 86_400_000);
export function today(): string {
  const n = new Date();
  return `${n.getFullYear()}-${String(n.getMonth() + 1).padStart(2, "0")}-${String(n.getDate()).padStart(2, "0")}`;
}

/** Adds months and clamps to the end of the month, like the server does. */
export function addMonths(d: string, n: number): string {
  const [y, m, dd] = d.split("-").map(Number);
  const last = new Date(Date.UTC(y, m - 1 + n + 1, 0));
  last.setUTCDate(Math.min(dd, last.getUTCDate()));
  return last.toISOString().slice(0, 10);
}

/** Next due date on or after from, or null. */
export function nextDue(c: { first_due: string | null; end_date: string | null; interval: number }, from: string): string | null {
  if (!c.first_due) return null;
  let d = c.first_due;
  for (let k = 1; d < from; k++) {
    if (c.interval === 0) return null;
    d = addMonths(c.first_due, k * c.interval);
  }
  return c.end_date && d > c.end_date ? null : d;
}

/** All due dates from one day to another, both included. */
export function dueDates(c: Parameters<typeof nextDue>[0], from: string, to: string): string[] {
  const out: string[] = [];
  for (let k = 0; c.first_due; k++) {
    const d = addMonths(c.first_due, k * c.interval);
    if (d > to || (c.end_date && d > c.end_date)) break;
    if (d >= from) out.push(d);
    if (c.interval === 0) break;
  }
  return out;
}

/** 250 → "2,5 %": shares and growth rates are hundredths of a percent. */
export const percent = (v: number) => new Intl.NumberFormat(locale(), { style: "percent", maximumFractionDigits: 2 }).format(v / 10_000);

/** A bare number typed as a limit becomes an amount: "50000" → "50.000 €". Everything else stays as typed. */
export function limitText(s: string): string {
  const c = parseMoney(s);
  return c === null || c < 0 ? s : money(c, c % 100 === 0);
}

/** Yearly amount of a regular payment; single payments count once. */
export const perYear = (c: { amount_cents: number; interval: number }) => (c.interval === 0 ? c.amount_cents : Math.round((c.amount_cents * 12) / c.interval));

export const isWeb = (url: string) => /^https?:\/\//i.test(url);
/** What a linked document is called if it has no title. Knows the addresses of Paperless-ngx. */
export function linkTitle(l: { title: string; url: string }): string {
  if (l.title) return l.title;
  const id = /\/documents\/(\d+)(?:\/|$)/.exec(l.url)?.[1];
  return id ? t("ln.paperless", { id }) : l.url.replace(/^https?:\/\//i, "").split("/")[0];
}

export const fileSize = (n: number) => (n < 1e6 ? `${Math.max(1, Math.round(n / 1e3))} KB` : `${(n / 1e6).toLocaleString(locale(), { maximumFractionDigits: 1 })} MB`);

const FIELDS: Record<string, string> = {
  name: "name", provider: "c.provider", number: "c.number", amount_cents: "amount", first_due: "c.firstDue", end_date: "c.end", "contact.email": "c.email", portal: "c.portal", links: "ln.title", exceptions: "ex.title",
  coverages: "c.coverages", details: "c.coverages", items: "plan.items", iban: "IBAN", balance_cents: "acc.balance", balance_date: "acc.asOf", start: "plan.start", end: "plan.end", notice_months: "c.notice", renewal_months: "c.renewal", date: "date", title: "hh.what", paid_by: "hh.paidBy", weights: "hh.split",
};
export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.code === "invalid_value" && e.field) return t("err.field", { field: tx(FIELDS[e.field] ?? e.field) });
    return tx("err." + e.code, t("error"));
  }
  if (e instanceof TypeError) return t("err.network");
  return e instanceof Error ? e.message : t("error");
}

export const cx = (...c: (string | false | null | undefined)[]) => c.filter(Boolean).join(" ");

export type Theme = "light" | "dark" | "system";
export function getTheme(): Theme {
  const v = localStorage.getItem("cs.theme");
  return v === "light" || v === "dark" ? v : "system";
}
export function applyTheme(v: Theme = getTheme()) {
  if (v === "system") localStorage.removeItem("cs.theme");
  else localStorage.setItem("cs.theme", v);
  document.documentElement.classList.toggle("dark", v === "dark" || (v === "system" && matchMedia("(prefers-color-scheme: dark)").matches));
}
