// Balances of an account over time. The server keeps the latest statement as the balance.
import type { Account, Statement } from "./api";
import { daysBetween } from "./format";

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
