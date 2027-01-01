import { expect, test } from "vitest";
import { change, changes, isOld, netWorth, statements, withoutStatement, withStatement } from "./accounts";
import type { Account } from "./api";

const acc = (type: string, balance_cents: number, balance_date: string, history?: Account["history"]): Account => ({ id: type, type, name: "", bank: "", iban: "", balance_cents, balance_date, liquid: false, notes: "", history });

test("statements: add, correct, enter later, remove", () => {
  let a = acc("depot", 100, "2026-10-01");
  a = withStatement(a, { date: "2026-12-01", balance_cents: 300 });
  a = withStatement(a, { date: "2026-11-01", balance_cents: 200 });
  expect([a.balance_cents, a.balance_date, statements(a).map((s) => s.balance_cents)]).toEqual([300, "2026-12-01", [100, 200, 300]]);
  a = withStatement(a, { date: "2026-12-01", balance_cents: 0 });
  expect([a.balance_cents, a.history!.length]).toEqual([0, 3]);
  a = withoutStatement(a, "2026-12-01");
  expect([a.balance_cents, a.balance_date]).toEqual([200, "2026-11-01"]);
  const one = acc("depot", 5, "2026-10-01");
  expect(withoutStatement(one, "2026-10-01")).toBe(one);
});

test("net worth carries every account forward", () => {
  const a = withStatement(acc("checking", 100, "2026-10-01"), { date: "2026-12-01", balance_cents: 50 });
  expect(netWorth([a, acc("loan", -30, "2026-11-01")])).toEqual([{ date: "2026-10-01", v: 100 }, { date: "2026-11-01", v: 70 }, { date: "2026-12-01", v: 20 }]);
  expect(netWorth([])).toEqual([]);
});

test("a checking account gets old sooner than a house", () => {
  expect(isOld(acc("checking", 1, "2026-11-01"), "2026-12-19")).toBe(true);
  expect(isOld(acc("property", 1, "2026-01-01"), "2026-12-19")).toBe(false);
});

test("growth and decline leave out accounts that were not there before", () => {
  const a = acc("depot", 150, "2026-12-10", [{ date: "2026-09-15", balance_cents: 100 }, { date: "2026-10-20", balance_cents: 180 }, { date: "2026-12-10", balance_cents: 150 }]);
  const b = acc("savings", 520, "2026-12-20", [{ date: "2026-11-05", balance_cents: 500 }, { date: "2026-12-20", balance_cents: 520 }]);
  expect(change([a, b], "2026-09-30", "2026-12-31")).toEqual({ start: 100, end: 670, diff: 70, added: 500 });
  expect(changes([a, b], "2026-09-30", "2026-12-31").map((c) => [c.from, c.to, c.diff, c.added])).toEqual([
    ["2026-09-01", "2026-09-30", 0, 0], ["2026-10-01", "2026-10-31", 80, 0], ["2026-11-01", "2026-11-30", 0, 500], ["2026-12-01", "2026-12-31", -10, 0]]);
  expect(changes([a], "2024-01-15", "2026-12-31").map((c) => c.from).slice(0, 2)).toEqual(["2024-01-01", "2024-04-01"]);
  expect(changes([a], "2024-01-15", "2026-12-31").reduce((s, c) => s + c.diff, 0)).toBe(50);
});
