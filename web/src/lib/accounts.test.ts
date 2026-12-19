import { expect, test } from "vitest";
import { isOld, netWorth, statements, withoutStatement, withStatement } from "./accounts";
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
