import { expect, test } from "vitest";
import type { Contract } from "./api";
import { people } from "./contacts";
import { de } from "./de";
import { limitText } from "./format";
import { cleanContract, cleanDetails, DETAILS, detailsOf, fullDisability, isPension, policies, projection, rider, savings, withoutSavings } from "./insurance";
import { newContract, newPart } from "./records";

const make = (category: string, details: Contract["details"], more: Partial<Contract> = {}): Contract => ({ ...newContract("insurance"), category, details, ...more });

test("disability: premium, pension and payout grow as agreed", () => {
  const c = make("disability", { pension: 100000, until_year: 2029, premium_growth: 1000, pension_growth: 500, claim_growth: 200 }, { amount_cents: 5000, interval: 1 });
  const p = projection(c, 2027)!;
  expect(p.rows).toEqual([
    { year: 2027, premium: 5000, pension: 100000, total: 1200000 + 1224000 },
    { year: 2028, premium: 5500, pension: 105000, total: 1260000 },
  ]);
  expect(p.paid).toBe(60000 + 66000);
  expect(projection(make("disability", { pension: 100000, until_year: 2028, deferral_months: 6 }), 2027)!.rows[0].total).toBe(600000);
  // insured for two years, paid for four
  expect(projection(make("disability", { pension: 100000, until_year: 2029, pays_until_year: 2031 }), 2027)!.rows.map((r) => r.total)).toEqual([4800000, 3600000]);
  expect(projection(make("disability", { pension: 100000, until_year: 2027 }), 2027)).toBeNull();
  expect(projection(make("liability", { sum: 1 }), 2027)).toBeNull();
  expect(projection(make("disability", null), 2027)).toBeNull();
});

test("only values that fit the category are kept", () => {
  expect(cleanDetails(make("liability", { sum: 5, pension: 7 }))).toEqual({ sum: 5 });
  expect(cleanDetails(make("car", { car_cover: "partial", deductible_partial: 15000, deductible_full: 30000, mileage: 0 }))).toEqual({ car_cover: "partial", deductible_partial: 15000 });
  expect(cleanContract({ ...make("other", { sum: 1 }), kind: "expense" }).details).toEqual({});
  expect(cleanContract({ ...make("other", { sum: 1, goal: 5 }), kind: "saving" }).details).toEqual({ goal: 5 });
  expect(cleanDetails(make("pet", { sum: 5, share: 8000 }))).toEqual({ sum: 5, share: 8000 }); // entered before there was a type
  expect(cleanDetails(make("pet", { pet_type: "surgery", sum: 5, share: 8000 }))).toEqual({ pet_type: "surgery", share: 8000 });
  expect(detailsOf("health", { health_type: "public" }).map((x) => x.key)).toEqual(["health_type", "extra_rate", "employer_share", "sick_pay", "sick_pay_from"]);
});

test("combined contract: parts count, the rest of the form does not", () => {
  const c = cleanContract(make("combi", { sum: 5 }, { insured: "x", amount_cents: 1, parts: [{ ...newPart("household"), amount_cents: 7000, details: { area: 80, pension: 1 } }, { ...newPart("liability"), amount_cents: 5000 }] }));
  expect([c.amount_cents, c.insured, c.details]).toEqual([12000, "", {}]);
  expect(policies(c).map((p) => [p.category, p.provider, p.amount_cents, p.details])).toEqual([["household", "", 7000, { area: 80 }], ["liability", "", 5000, {}]]);
  expect(cleanContract(make("liability", {}, { parts: [newPart("household")] })).parts).toEqual([]);
  expect(policies(make("liability", {}))).toHaveLength(1);
});

test("one person in many contracts is one contact", () => {
  const at = (id: string, name: string, more = {}) => ({ ...make("other", {}), id, contact: { name, role: "", phone: "", email: "", ...more } });
  const list = people([at("1", "Maria Makler", { phone: "1" }), at("2", " maria makler", { email: "m@example.com" }), at("3", "Jo"), at("4", "")]);
  expect(list.map((p) => [p.contact.name, p.contact.phone, p.contact.email, p.contracts.map((c) => c.id)])).toEqual([["Jo", "", "", ["3"]], ["Maria Makler", "1", "m@example.com", ["1", "2"]]]);
});

test("every value has a label", () => {
  for (const list of Object.values(DETAILS)) for (const { key, type } of list) {
    expect(de).toHaveProperty(["d." + key]);
    if (typeof type === "object") for (const v of type) expect(de).toHaveProperty([`o.${key}.${v}`]);
  }
});

test("accident sum and typed limits", () => {
  expect(fullDisability({ base_sum: 10000000, progression: 22500 })).toBe(22500000);
  expect(limitText("50000").replace(/\s/g, " ")).toBe("50.000 €");
  for (const s of ["", "50 Mio. €", "90 %", "unbegrenzt"]) expect(limitText(s)).toBe(s);
});

test("pension plan with disability cover in one contract", () => {
  const c = cleanContract(make("combi", {}, { id: "c", name: "Rürup mit BU", interval: 1, parts: [
    { ...newPart("retirement"), amount_cents: 20000, insured: "x", details: { pension_type: "ruerup", tax_rate: 4200, sum: 1 } },
    { ...newPart("disability"), amount_cents: 8000, details: { pension: 200000 } },
  ] }));
  expect(c.amount_cents).toBe(28000);
  expect(c.parts![0]).toMatchObject({ insured: "", details: { pension_type: "ruerup", tax_rate: 4200 } });
  expect(policies(c).map((p) => p.kind)).toEqual(["saving", "insurance"]);
  expect(policies(c).map(isPension)).toEqual([true, false]);
  expect(withoutSavings(c).amount_cents).toBe(8000);
  expect(rider(c)).toBe(96000);
  const etf = { ...newContract("saving"), name: "ETF" };
  expect(savings([c, etf, make("disability", {}), newContract("expense")]).map((x) => [x.policy.name, x.policy.amount_cents, x.contract.name])).toEqual([["Rürup mit BU", 20000, "Rürup mit BU"], ["ETF", 0, "ETF"]]);
  // a plain contract stays as it is
  expect(withoutSavings({ ...etf, amount_cents: 5 }).amount_cents).toBe(5);
  expect(rider(make("disability", {}, { amount_cents: 5 }))).toBe(0);
});
