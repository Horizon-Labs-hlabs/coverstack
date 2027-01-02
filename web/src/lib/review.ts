// Puts assets and insurance in order for the dashboard.
import type { Account, Contract } from "./api";
import { COMBI, isPension, policies } from "./insurance";

/** What is protected, and the categories that belong to it. */
export const COVER = {
  liability: ["liability"], income: ["disability", "life", "accident"], health: ["health", "care", "dental", "travel"],
  home: ["household", "building"], mobility: ["car"], more: ["legal", "pet", "other"],
} as const;
/** Not having one of these says little, so they are not listed as missing. */
const RARE = ["pet", "other"];

export interface Cover<C extends Contract> { area: keyof typeof COVER; items: { policy: C; contract: C }[]; missing: string[] }

/** Single insurances by area; those inside a combined contract count on their own. */
export function cover<C extends Contract>(contracts: C[]): Cover<C>[] {
  const all = contracts.filter((c) => c.kind === "insurance").flatMap((contract) => policies(contract).filter((p) => !isPension(p)).map((p) => ({ policy: { ...contract, ...p }, contract })));
  return (Object.keys(COVER) as (keyof typeof COVER)[]).map((area) => {
    const kinds: readonly string[] = COVER[area];
    return {
      area,
      items: all.filter((x) => kinds.includes(x.policy.category)).sort((a, b) => kinds.indexOf(a.policy.category) - kinds.indexOf(b.policy.category)),
      missing: kinds.filter((k) => !RARE.includes(k) && !all.some((x) => x.policy.category === k)),
    };
  });
}

export const isPart = (contract: Contract) => contract.category === COMBI;

export interface Wealth { assets: number; debts: number; groups: { type: string; total: number; accounts: Account[] }[]; loans: Account[] }

/** Assets by type, the largest first. Everything below zero is a debt. */
export function wealth(accounts: Account[]): Wealth {
  const groups = new Map<string, Account[]>();
  const sum = (list: Account[]) => list.reduce((a, x) => a + x.balance_cents, 0);
  const down = (a: Account, b: Account) => Math.abs(b.balance_cents) - Math.abs(a.balance_cents);
  for (const a of accounts) if (a.balance_cents > 0) groups.set(a.type, [...(groups.get(a.type) ?? []), a]);
  const loans = accounts.filter((a) => a.balance_cents < 0).sort(down);
  const list = [...groups].map(([type, l]) => ({ type, total: sum(l), accounts: l.sort(down) })).sort((a, b) => b.total - a.total);
  return { assets: list.reduce((a, g) => a + g.total, 0), debts: -sum(loans), groups: list, loans };
}
