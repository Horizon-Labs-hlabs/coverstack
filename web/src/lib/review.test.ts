import { expect, test } from "vitest";
import type { Account } from "./api";
import { CATEGORIES } from "./api";
import { newContract, newPart } from "./records";
import { COVER, cover, wealth } from "./review";

test("insurance by area, parts of a combined contract on their own", () => {
  const combi = { ...newContract("insurance"), category: "combi", name: "Familie", provider: "Muster", parts: [newPart("accident"), newPart("liability"), newPart("retirement")] };
  const bu = { ...newContract("insurance"), category: "disability", name: "BU" };
  const list = cover([combi, bu, { ...newContract("saving") }]);
  const area = (a: string) => list.find((x) => x.area === a)!;
  expect(area("income").items.map((x) => [x.policy.category, x.contract.name, x.policy.provider])).toEqual([["disability", "BU", ""], ["accident", "Familie", "Muster"]]);
  expect(area("income").missing).toEqual(["life"]);
  expect(area("liability").missing).toEqual([]);
  expect(area("more").missing).toEqual(["legal"]);
});

test("every insurance has an area", () => {
  expect(Object.values(COVER).flat().sort()).toEqual(CATEGORIES.insurance.filter((c) => c !== "combi").sort());
});

test("assets by type, debts apart", () => {
  const acc = (type: string, balance_cents: number): Account => ({ id: type + balance_cents, type, name: "", bank: "", iban: "", balance_cents, balance_date: null, liquid: false, notes: "" });
  const w = wealth([acc("checking", 100), acc("depot", 500), acc("depot", 700), acc("loan", -300), acc("checking", -50), acc("savings", 0)]);
  expect([w.assets, w.debts]).toEqual([1300, 350]);
  expect(w.groups.map((g) => [g.type, g.total, g.accounts.map((a) => a.balance_cents)])).toEqual([["depot", 1200, [700, 500]], ["checking", 100, [100]]]);
  expect(w.loans.map((a) => a.balance_cents)).toEqual([-300, -50]);
});
