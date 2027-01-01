// Balances of an account over time. The server keeps the latest statement as the balance.
import type { Account, Statement } from "./api";
import { addMonths, daysBetween } from "./format";

/** All statements, oldest first. Accounts saved before there was a history have just one. */
export const statements = (a: Account): Statement[] => (a.history?.length ? a.history : a.balance_date ? [{ date: a.balance_date, balance_cents: a.balance_cents }] : []);

const withHistory = (a: Account, history: Statement[]): Account => {
  const last = history[history.length - 1];
  return { ...a, history, balance_cents: last.balance_cents, balance_date: last.date };
};

/** Enters a statement; another one of the same day is replaced. */
export const withStatement = (a: Account, s: Statement) =>
  withHistory(a, [...statements(a).filter((x) => x.date !== s.date), s].sort((x, y) => (x.date < y.date ? -1 : 1)));

/** Removes a statement. The last one stays, an account always has a balance. */
export function withoutStatement(a: Account, date: string): Account {
  const rest = statements(a).filter((x) => x.date !== date);
  return rest.length ? withHistory(a, rest) : a;
}

/** Days after which a balance is worth a look; a house changes less than a checking account. */
const FRESH: Record<string, number> = { checking: 31, savings: 92, depot: 92 };
export const isOld = (a: Account, today: string) => !!a.balance_date && daysBetween(a.balance_date, today) > (FRESH[a.type] ?? 366);

/** Net worth on every day with a statement. An account counts from its first one. */
export function netWorth(accounts: Account[]): { date: string; v: number }[] {
  const lists = accounts.map(statements);
  const days = [...new Set(lists.flatMap((l) => l.map((s) => s.date)))].sort();
  return days.map((date) => ({ date, v: lists.reduce((sum, l) => sum + (l.findLast((s) => s.date <= date)?.balance_cents ?? 0), 0) }));
}

/** What an account was worth on a day: its last statement until then. */
export const valueAt = (a: Account, date: string) => statements(a).findLast((s) => s.date <= date)?.balance_cents;

export interface Change { start: number; end: number; /** growth or decline */ diff: number; /** first balances of accounts that were not there before */ added: number }

/** From one day to another. An account entered in between counts as growth only from its first statement on. */
export function change(accounts: Account[], from: string, to: string): Change {
  const c = { start: 0, end: 0, diff: 0, added: 0 };
  for (const a of accounts) {
    const end = valueAt(a, to);
    if (end === undefined) continue;
    const before = valueAt(a, from), start = before ?? statements(a)[0].balance_cents;
    c.start += before ?? 0;
    c.added += before === undefined ? start : 0;
    c.end += end;
    c.diff += end - start;
  }
  return c;
}

const dayBefore = (d: string) => new Date(Date.parse(d) - 86_400_000).toISOString().slice(0, 10);

/** Change per month within [from, to]; per quarter from 2 years on, per year from 6. */
export function changes(accounts: Account[], from: string, to: string): (Change & { from: string; to: string; months: number })[] {
  const index = (d: string) => Number(d.slice(0, 4)) * 12 + Number(d.slice(5, 7)) - 1;
  const span = index(to) - index(from) + 1, months = span <= 25 ? 1 : span <= 72 ? 3 : 12;
  const first = Math.floor(index(from) / months) * months;
  const out = [];
  for (let m = first; m <= index(to); m += months) {
    const start = `${Math.floor(m / 12)}-${String((m % 12) + 1).padStart(2, "0")}-01`, end = dayBefore(addMonths(start, months));
    out.push({ from: start, to: end, months, ...change(accounts, start < from ? from : dayBefore(start), end < to ? end : to) });
  }
  return out;
}
