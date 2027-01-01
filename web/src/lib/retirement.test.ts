import { expect, test } from "vitest";
import type { Contract, Details } from "./api";
import { cleanContract, detailsOf } from "./insurance";
import { newContract } from "./records";
import { growth, subsidy } from "./retirement";

const plan = (details: Details, more: Partial<Contract> = {}): Contract => ({ ...newContract("saving"), category: "retirement", interval: 1, amount_cents: 10000, first_due: "2020-01-01", details, ...more });
const sum = (d: Details, own: number, year = 2027) => { const s = subsidy(d, own * 100, year); return s && [s.basic / 100, s.children / 100]; };

test("pension savings account: the allowance grows with the payments", () => {
  const d = { pension_type: "depot", children: 2 };
  expect(sum(d, 119)).toEqual([0, 0]);
  expect(sum(d, 120)).toEqual([60, 240]);
  expect(sum(d, 360)).toEqual([180, 600]);
  expect(sum(d, 1800)).toEqual([540, 600]);
  expect(sum(d, 5000)).toEqual([540, 600]);
  expect(sum(d, 1800, 2026)).toBeNull();
});

test("Riester: full allowance from 4 % of the income, less in proportion", () => {
  const d = { pension_type: "riester", income: 4000000, children: 2, older_children: 1 };
  expect(subsidy(d, 94000, 2027)).toEqual({ basic: 17500, children: 48500, full: 94000 });
  expect(sum(d, 470)).toEqual([87.5, 242.5]);
  expect(subsidy({ ...d, income: 10000000, children: 0 }, 0, 2027)!.full).toBe(192500);
  expect(subsidy({ ...d, income: 1000000 }, 6000, 2027)).toEqual({ basic: 17500, children: 48500, full: 6000 });
  expect(subsidy({ pension_type: "riester" }, 94000, 2027)).toBeNull();
  expect(sum({ ...d, new_rules: 1 }, 1800)).toEqual([540, 600]);
  expect(sum({ ...d, new_rules: 1 }, 940, 2026)).toEqual([175, 485]);
  expect(subsidy({ pension_type: "ruerup", income: 1 }, 94000, 2027)).toBeNull();
});

test("value until the payout starts", () => {
  expect(growth(plan({ pension_type: "private", start_year: 2029, balance: 100000 }), "2026-12-19")).toEqual([
    { year: 2026, paid: 0, extra: 0, value: 100000 }, { year: 2027, paid: 120000, extra: 0, value: 220000 }, { year: 2028, paid: 240000, extra: 0, value: 340000 },
  ]);
  // 1000 € grow by 10 %, 1200 € on average for half the year
  expect(growth(plan({ pension_type: "private", start_year: 2028, balance: 100000, return: 1000 }), "2026-12-19")!.at(-1)!.value).toBe(110000 + 126000);
  // starts in July, ends in June of the next year
  expect(growth(plan({ pension_type: "depot", start_year: 2030 }, { first_due: "2027-07-01", end_date: "2028-06-30" }), "2026-12-19")!.at(-1)).toEqual({ year: 2029, paid: 120000, extra: 39000, value: 159000 });
  // no child allowance after the last year with child benefit
  expect(growth(plan({ pension_type: "depot", start_year: 2029, children: 1, children_until: 2027 }), "2026-12-19")!.map((r) => r.extra)).toEqual([0, 69000, 108000]);
  expect(growth(plan({ pension_type: "company", start_year: 2028, employer_share: 2000 }), "2026-12-19")!.at(-1)!.extra).toBe(24000);
  expect(growth(plan({ goal_year: 2028, balance: 100000, interest: 1000, employer_share: 1000 }, { category: "etf" }), "2026-12-19")!.at(-1)).toEqual({ year: 2027, paid: 120000, extra: 12000, value: 110000 + 126000 + 12000 });
  expect(growth(plan({ pension_type: "depot" }), "2026-12-19")).toBeNull();
  expect(growth(plan({ pension_type: "depot", start_year: 2026 }), "2026-12-19")).toBeNull();
});

test("only a pension plan keeps its values", () => {
  expect(cleanContract(plan({ pension_type: "depot", income: 5, children: 1 })).details).toEqual({ pension_type: "depot", children: 1 });
  expect(cleanContract(plan({ pension_type: "depot" }, { category: "etf" })).details).toEqual({});
  expect(detailsOf("retirement", { pension_type: "ruerup" }).map((x) => x.key)).toContain("tax_rate");
});
