// Thin, typed fetch wrapper. Same-origin only; the session cookie is HttpOnly.

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string, public field?: string) {
    super(message);
  }
}

type Opts = { method?: string; body?: unknown; file?: File };

let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

export async function api<T = unknown>(path: string, opts: Opts = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  let body: BodyInit | undefined;
  if (opts.file) {
    body = opts.file;
    headers["Content-Type"] = "application/octet-stream";
    headers["X-Filename"] = encodeURIComponent(opts.file.name);
  } else if (opts.body !== undefined) {
    body = JSON.stringify(opts.body);
    headers["Content-Type"] = "application/json";
  }
  const res = await fetch("/api" + path, {
    method: opts.method ?? (body ? "POST" : "GET"),
    headers,
    body,
    credentials: "same-origin",
  });
  if (res.status === 204) return undefined as T;
  const ct = res.headers.get("Content-Type") ?? "";
  const data = ct.includes("application/json") ? await res.json() : await res.text();
  if (!res.ok) {
    const code = typeof data === "object" && data ? (data as { error?: string }).error ?? "error" : "error";
    const msg = typeof data === "object" && data ? (data as { message?: string }).message ?? res.statusText : res.statusText;
    if (res.status === 401 && code === "unauthenticated" && !path.startsWith("/auth/")) onUnauthorized();
    throw new ApiError(res.status, code, msg, typeof data === "object" && data ? (data as { field?: string }).field : undefined);
  }
  return data as T;
}

export const get = <T>(p: string) => api<T>(p);
export const post = <T>(p: string, body?: unknown) => api<T>(p, { method: "POST", body: body ?? {} });
export const put = <T>(p: string, body: unknown) => api<T>(p, { method: "PUT", body });
export const upload = <T>(p: string, file: File) => api<T>(p, { method: "POST", file });
export const patch = <T>(p: string, body: unknown) => api<T>(p, { method: "PATCH", body });
export const del = (p: string) => api<void>(p, { method: "DELETE" });

// ---------------------------------------------------------------- types (mirror internal/planner)

export interface Me {
  id: string; username: string; role: "admin" | "user"; totp_enabled: boolean; must_enroll: boolean;
  mfa_pending: boolean; version: string; /** 0: no limit on this device */ idle_seconds: number; oidc_linked: boolean; oidc_session: boolean; oidc_name: string;
}

export type Kind = "insurance" | "expense" | "income" | "saving";
export interface Coverage { title: string; limit: string; included: boolean }
/** Values of the insurance category: cents, hundredths of a percent, whole numbers or text. See insurance.ts. */
export type Details = Record<string, number | string>;
/** What a policy covers: on its own, or as one part of a combined contract. */
export interface Benefits { category: string; amount_cents: number; deductible_cents: number; insured: string; coverages: Coverage[]; details?: Details | null }
export interface Part extends Benefits { name: string }
/** A document elsewhere, for example in Paperless-ngx. */
export interface DocLink { title: string; url: string }
export interface Contact { name: string; role: string; phone: string; email: string }
export interface Exception { month: string; amount_cents: number; note: string }
export interface Contract {
  id: string; kind: Kind; category: string; name: string; provider: string; number: string;
  amount_cents: number; interval: number; first_due: string | null; end_date: string | null; exceptions?: Exception[] | null;
  term_end: string | null; notice_months: number; renewal_months: number;
  deductible_cents: number; insured: string; coverages: Coverage[]; details?: Details | null; parts?: Part[] | null; contact: Contact; claims_phone: string; portal: string; links?: DocLink[] | null; notes: string; paid_by: string;
}
export interface PlanItem { title: string; amount_cents: number; due: string | null }
export interface Plan { id: string; category: string; name: string; start: string | null; end: string | null; items: PlanItem[]; notes: string; paid_by: string }
export interface Statement { date: string; balance_cents: number }
export interface Account {
  id: string; type: string; name: string; bank: string; iban: string; balance_cents: number; balance_date: string | null; liquid: boolean; notes: string; history?: Statement[] | null;
}
export interface Booking { date: string; name: string; kind: Kind | "plan"; category: string; ref_id: string; amount_cents: number; /** part of the amount that goes into a pension plan */ saving_cents?: number; usual_cents?: number; note?: string; space_id: string; space: string }
export interface Month {
  month: string; income: number; insurance: number; expense: number; saving: number; plan: number; net: number; balance: number | null; /** the balance was entered, not worked out */ actual: boolean; bookings: Booking[];
}
export interface Deadline { ref_id: string; name: string; provider: string; kind: Kind; cancel_by: string; term_end: string; space_id: string }
export interface Overview {
  today: string; months: Month[]; upcoming: Booking[]; deadlines: Deadline[]; counts: Partial<Record<Kind, number>>;
  accounts: number; plans: number; shared: number; assets: number; debts: number; estimate: { account_id: string; balance_cents: number } | null;
}
export type Area = "insurance" | "costs" | "income" | "investments" | "plans";
export interface Member { user_id: string; username: string; accepted: boolean; weight: number }
export interface Space {
  id: string; area: Area | "shared"; name: string; owner_id: string; owner: string; own: boolean; accepted: boolean; members: Member[];
}
export interface Budget { id: string; name: string; category: string; amount_cents: number; start: string | null; end: string | null; notes: string }
export interface Spending { id: string; budget_id: string; title: string; amount_cents: number; date: string | null; paid_by: string }
export interface SharedMonth {
  month: string; cost: number; bookings: Booking[]; budgets: { id: string; amount_cents: number; spent_cents: number }[];
  members: { user_id: string; part: number; paid: number; owes: number }[]; transfers: { from: string; to: string; amount_cents: number }[];
}
export interface Doc { id: string; name: string; type: string; size: number; created_at: string }

export const CATEGORIES: Record<Kind, readonly string[]> = {
  insurance: ["combi", "liability", "household", "building", "car", "disability", "life", "health", "care", "dental", "legal", "accident", "travel", "pet", "other"],
  expense: ["housing", "energy", "telecom", "mobility", "living", "streaming", "membership", "loan", "childcare", "tax", "other"],
  income: ["salary", "bonus", "benefits", "pension", "rental", "other"],
  saving: ["etf", "savings", "retirement", "building_society", "other"],
};
export const INTERVALS = [1, 2, 3, 4, 6, 12, 24, 0] as const;
export const ACCOUNT_TYPES = ["checking", "savings", "depot", "pension", "property", "loan", "other"] as const;
export const AREAS: readonly Area[] = ["insurance", "costs", "income", "investments", "plans"];
export const BUDGET_TYPES = ["groceries", "household", "leisure", "children", "mobility", "health", "gifts", "other"] as const;
export const PLAN_TYPES = ["holiday", "purchase", "event", "other"] as const;
