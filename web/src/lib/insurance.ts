// What is worth knowing about each kind of insurance, and about a pension plan. Mirrors internal/planner/details.go.
import type { Benefits, Contract, Details } from "./api";
import { perYear } from "./format";

/** "amount", "percent" and the rest are numbers; a list is a choice. */
type Type = "amount" | "percent" | "year" | "number" | "yes" | "text" | readonly string[];
export interface Detail { key: string; type: Type; when?: readonly [key: string, ...values: string[]] }

const lifelong = ["pension_type", "riester", "ruerup", "company", "private"] as const;
const some = ["health_type", "private", "supplement"] as const;
export const DETAILS: Record<string, readonly Detail[]> = {
  liability: [{ key: "sum", type: "amount" }, { key: "persons", type: ["single", "couple", "family"] }],
  household: [{ key: "sum", type: "amount" }, { key: "area", type: "number" }, { key: "no_underinsurance", type: "yes" }],
  building: [{ key: "sum", type: "amount" }, { key: "area", type: "number" }, { key: "no_underinsurance", type: "yes" }],
  car: [
    { key: "car_cover", type: ["liability", "partial", "full"] }, { key: "sum", type: "amount" },
    { key: "deductible_partial", type: "amount", when: ["car_cover", "partial", "full"] }, { key: "deductible_full", type: "amount", when: ["car_cover", "full"] },
    { key: "sf_liability", type: "text" }, { key: "sf_full", type: "text", when: ["car_cover", "full"] }, { key: "mileage", type: "number" },
  ],
  disability: [
    { key: "pension", type: "amount" }, { key: "until_year", type: "year" },
    { key: "premium_growth", type: "percent" }, { key: "pension_growth", type: "percent" }, { key: "claim_growth", type: "percent" }, { key: "degree", type: "percent" },
  ],
  life: [
    { key: "life_type", type: ["term", "endowment", "annuity"] }, { key: "until_year", type: "year" }, { key: "death_sum", type: "amount" },
    { key: "payout_guaranteed", type: "amount", when: ["life_type", "endowment", "annuity"] }, { key: "payout_expected", type: "amount", when: ["life_type", "endowment", "annuity"] },
    { key: "pension", type: "amount", when: ["life_type", "annuity"] }, { key: "premium_growth", type: "percent" },
  ],
  health: [
    { key: "health_type", type: ["public", "private", "supplement"] }, { key: "extra_rate", type: "percent", when: ["health_type", "public"] },
    { key: "employer_share", type: "amount", when: ["health_type", "public", "private"] },
    { key: "outpatient", type: "percent", when: some }, { key: "inpatient", type: "percent", when: some }, { key: "dental", type: "percent", when: some },
    { key: "room", type: ["single", "double", "multi"], when: some }, { key: "sick_pay", type: "amount" }, { key: "sick_pay_from", type: "number" }, { key: "hospital_day", type: "amount", when: some },
    { key: "refund", type: "amount", when: ["health_type", "private"] }, { key: "relief", type: "amount", when: ["health_type", "private"] },
  ],
  dental: [{ key: "prosthesis", type: "percent" }, { key: "treatment", type: "percent" }, { key: "prophylaxis", type: "amount" }, { key: "start_limit", type: "amount" }],
  legal: [{ key: "sum", type: "amount" }, { key: "waiting_months", type: "number" }],
  accident: [{ key: "base_sum", type: "amount" }, { key: "progression", type: "percent" }, { key: "death_sum", type: "amount" }, { key: "pension", type: "amount" }, { key: "hospital_day", type: "amount" }],
  travel: [{ key: "sum", type: "amount" }, { key: "trip_days", type: "number" }],
  pet: [{ key: "sum", type: "amount" }, { key: "year_limit", type: "amount" }, { key: "share", type: "percent" }],
  other: [{ key: "sum", type: "amount" }],
  retirement: [
    { key: "pension_type", type: ["depot", "riester", "ruerup", "company", "private"] }, { key: "start_year", type: "year" }, { key: "balance", type: "amount" },
    { key: "return", type: "percent" }, { key: "premium_growth", type: "percent" },
    { key: "income", type: "amount", when: ["pension_type", "riester"] }, { key: "children", type: "number", when: ["pension_type", "riester", "depot"] },
    { key: "children_until", type: "year", when: ["pension_type", "riester", "depot"] },
    { key: "children_before_2008", type: "number", when: ["pension_type", "riester"] }, { key: "new_rules", type: "yes", when: ["pension_type", "riester"] },
    { key: "tax_rate", type: "percent", when: ["pension_type", "ruerup"] }, { key: "employer_share", type: "amount", when: ["pension_type", "company"] },
    { key: "payout_guaranteed", type: "amount", when: ["pension_type", "depot", "riester", "company", "private"] },
    { key: "pension_guaranteed", type: "amount", when: lifelong }, { key: "pension_expected", type: "amount", when: lifelong },
  ],
};

/** The fields that fit the category and the choices made so far. */
export const detailsOf = (category: string, d: Details) => (DETAILS[category] ?? []).filter(({ when }) => !when || when.slice(1).includes(String(d[when[0]])));

/** Drops what does not belong to the category any more, and empty values. */
export function cleanDetails(c: Benefits): Details {
  const d = c.details ?? {};
  return Object.fromEntries(detailsOf(c.category, d).filter(({ key }) => d[key]).map(({ key }) => [key, d[key]]));
}

/** What goes to the server: only values that fit, and parts only for a combined contract. */
export function cleanContract(c: Contract): Contract {
  if (c.kind !== "insurance") return { ...c, details: isPension(c) ? cleanDetails(c) : {}, parts: [] };
  if (c.category !== COMBI) return { ...c, details: cleanDetails(c), parts: [] };
  const parts = (c.parts ?? []).map((p) => ({ ...p, details: cleanDetails(p) }));
  return { ...c, amount_cents: partsTotal(c) || c.amount_cents, deductible_cents: 0, insured: "", coverages: [], details: {}, parts };
}

/** A savings contract for old age, with a page of its own. */
export const isPension = (c: Contract) => c.kind === "saving" && c.category === "retirement";

export const COMBI = "combi";
/** Premium of a combined contract, 0 if it is not known per part. */
export const partsTotal = (c: Contract) => (c.category === COMBI ? (c.parts ?? []).reduce((a, p) => a + p.amount_cents, 0) : 0);

/** The single insurances of a contract: its parts, or the contract itself. */
export const policies = (c: Contract): Contract[] => (c.category === COMBI ? (c.parts ?? []).map((p) => ({ ...c, ...p, parts: [] })) : [c]);

export interface ProjectionRow { year: number; premium: number; pension: number; total: number }

/**
 * How a disability insurance develops if every increase is accepted: premium
 * and pension per month in a year, and everything paid out until the end if the
 * claim starts in that year. Counts full years, from this year to the last one.
 */
export function projection(c: Contract, thisYear: number): { rows: ProjectionRow[]; paid: number } | null {
  const d = c.details ?? {}, n = (k: string) => Number(d[k] ?? 0);
  const years = n("until_year") - thisYear;
  if (c.category !== "disability" || !n("pension") || years < 1 || years > 100 || c.interval === 0) return null;
  const grow = (k: string, y: number) => (1 + n(k) / 10_000) ** y;
  let paid = 0;
  const rows = Array.from({ length: years }, (_, y) => {
    const pension = n("pension") * grow("pension_growth", y);
    let total = 0;
    for (let k = 0; k < years - y; k++) total += 12 * pension * grow("claim_growth", k);
    const premium = perYear(c) * grow("premium_growth", y);
    paid += premium;
    return { year: thisYear + y, premium: Math.round(premium / 12), pension: Math.round(pension), total: Math.round(total) };
  });
  return { rows, paid: Math.round(paid) };
}

/** Accident insurance: the sum for full disability, base sum times progression. */
export const fullDisability = (d: Details) => (d.base_sum && d.progression ? Math.round((Number(d.base_sum) * Number(d.progression)) / 10_000) : 0);
