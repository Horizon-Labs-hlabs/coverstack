// What is worth knowing about each kind of insurance, and about a pension plan. Mirrors internal/planner/details.go.
import type { Benefits, Contract, Details } from "./api";
import { perYear } from "./format";

/** "text" is short, "long" a line of its own. "amount", "percent" and the rest are numbers; a list is a choice. */
type Type = "amount" | "percent" | "year" | "number" | "yes" | "text" | "long" | readonly string[];
export interface Detail { key: string; type: Type; when?: readonly [key: string, ...values: string[]] }

const lifelong = ["pension_type", "riester", "ruerup", "company", "private"] as const;
const vet = ["pet_type", "", "surgery", "full"] as const;
const some = ["health_type", "private", "supplement"] as const;
export const DETAILS: Record<string, readonly Detail[]> = {
  liability: [{ key: "sum", type: "amount" }, { key: "persons", type: ["single", "couple", "family"] }],
  household: [{ key: "sum", type: "amount" }, { key: "area", type: "number" }, { key: "bike_sum", type: "amount" }, { key: "no_underinsurance", type: "yes" }, { key: "elemental", type: "yes" }, { key: "gross_negligence", type: "yes" }],
  building: [
    { key: "value_basis", type: ["value1914", "area", "sum"] }, { key: "value_1914", type: "number", when: ["value_basis", "value1914"] }, { key: "sum", type: "amount" }, { key: "area", type: "number" }, { key: "build_year", type: "year" },
    { key: "no_underinsurance", type: "yes" }, { key: "elemental", type: "yes" }, { key: "gross_negligence", type: "yes" },
  ],
  car: [
    { key: "car_cover", type: ["liability", "partial", "full"] }, { key: "sum", type: "amount" },
    { key: "deductible_partial", type: "amount", when: ["car_cover", "partial", "full"] }, { key: "deductible_full", type: "amount", when: ["car_cover", "full"] },
    { key: "sf_liability", type: "text" }, { key: "sf_full", type: "text", when: ["car_cover", "full"] }, { key: "mileage", type: "number" },
    { key: "drivers", type: ["self", "partner", "family", "any"] }, { key: "plate", type: "text" },
  ],
  disability: [
    { key: "disability_type", type: ["occupation", "service", "incapacity", "ability"] }, { key: "pension", type: "amount" }, { key: "until_year", type: "year" }, { key: "pays_until_year", type: "year" },
    { key: "premium_growth", type: "percent" }, { key: "pension_growth", type: "percent" }, { key: "claim_growth", type: "percent" }, { key: "degree", type: "percent" },
    { key: "deferral_months", type: "number" }, { key: "gross_premium", type: "amount" },
  ],
  life: [
    { key: "life_type", type: ["term", "endowment", "annuity"] }, { key: "until_year", type: "year" }, { key: "death_sum", type: "amount" },
    { key: "payout_guaranteed", type: "amount", when: ["life_type", "endowment", "annuity"] }, { key: "payout_expected", type: "amount", when: ["life_type", "endowment", "annuity"] },
    { key: "pension", type: "amount", when: ["life_type", "annuity"] }, { key: "annuity_factor", type: "amount", when: ["life_type", "annuity"] },
    { key: "surrender", type: "amount", when: ["life_type", "endowment", "annuity"] }, { key: "sum_course", type: ["level", "falling"], when: ["life_type", "term"] }, { key: "gross_premium", type: "amount", when: ["life_type", "term"] },
    { key: "premium_growth", type: "percent" }, { key: "contract_year", type: "year" }, { key: "beneficiary", type: "long" },
  ],
  health: [
    { key: "health_type", type: ["public", "private", "supplement"] }, { key: "extra_rate", type: "percent", when: ["health_type", "public"] },
    { key: "employer_share", type: "amount", when: ["health_type", "public", "private"] },
    { key: "outpatient", type: "percent", when: some }, { key: "inpatient", type: "percent", when: some }, { key: "dental", type: "percent", when: some },
    { key: "room", type: ["single", "double", "multi"], when: some }, { key: "sick_pay", type: "amount" }, { key: "sick_pay_from", type: "number" }, { key: "hospital_day", type: "amount", when: some },
    { key: "refund", type: "amount", when: ["health_type", "private"] }, { key: "relief", type: "amount", when: ["health_type", "private"] },
  ],
  care: [
    { key: "care_type", type: ["daily", "cost", "pension"] }, ...(["care_5", "care_4", "care_3", "care_2", "care_1"] as const).map((key) => ({ key, type: "amount", when: ["care_type", "", "daily", "pension"] }) as const),
    { key: "waiting_months", type: "number" }, { key: "premium_growth", type: "percent" }, { key: "subsidized", type: "yes" },
  ],
  dental: [{ key: "prosthesis", type: "percent" }, { key: "treatment", type: "percent" }, { key: "prophylaxis", type: "amount" }, { key: "start_limit", type: "amount" }, { key: "waiting_months", type: "number" }],
  legal: [{ key: "sum", type: "amount" }, { key: "waiting_months", type: "number" }],
  accident: [{ key: "base_sum", type: "amount" }, { key: "progression", type: "percent" }, { key: "death_sum", type: "amount" }, { key: "pension", type: "amount" }, { key: "hospital_day", type: "amount" }],
  travel: [{ key: "sum", type: "amount" }, { key: "trip_days", type: "number" }, { key: "region", type: ["world", "world_no_us", "europe"] }],
  pet: [
    { key: "pet_type", type: ["liability", "surgery", "full"] }, { key: "sum", type: "amount", when: ["pet_type", "", "liability"] }, { key: "year_limit", type: "amount", when: vet }, { key: "share", type: "percent", when: vet },
    { key: "fee_rate", type: ["1", "2", "3", "4"], when: vet },
  ],
  other: [{ key: "sum", type: "amount" }],
  retirement: [
    { key: "pension_type", type: ["depot", "riester", "ruerup", "company", "private"] }, { key: "company_type", type: ["direct", "fund", "pension_fund", "support", "promise"], when: ["pension_type", "company"] },
    { key: "guarantee", type: ["none", "80", "100"], when: ["pension_type", "depot"] }, { key: "start_year", type: "year" }, { key: "balance", type: "amount" },
    { key: "return", type: "percent" }, { key: "premium_growth", type: "percent" },
    { key: "income", type: "amount", when: ["pension_type", "riester"] }, { key: "children", type: "number", when: ["pension_type", "riester", "depot"] },
    { key: "children_until", type: "year", when: ["pension_type", "riester", "depot"] },
    { key: "older_children", type: "number", when: ["pension_type", "riester"] }, { key: "new_rules", type: "yes", when: ["pension_type", "riester"] },
    { key: "via_partner", type: "yes", when: ["pension_type", "riester", "depot"] }, { key: "partner_payment", type: "amount", when: ["via_partner", "1"] },
    { key: "tax_rate", type: "percent", when: ["pension_type", "ruerup"] }, { key: "employer_share", type: "amount", when: ["pension_type", "company"] },
    { key: "payout_guaranteed", type: "amount", when: ["pension_type", "depot", "riester", "company", "private"] },
    { key: "pension_guaranteed", type: "amount", when: lifelong }, { key: "pension_expected", type: "amount", when: lifelong },
    { key: "annuity_factor", type: "amount", when: lifelong }, { key: "cost", type: "percent" }, { key: "contract_year", type: "year" }, { key: "beneficiary", type: "long" },
  ],
  etf: [
    { key: "isin", type: "text" }, { key: "income_use", type: ["acc", "dist"] }, { key: "balance", type: "amount" }, { key: "return", type: "percent" }, { key: "cost", type: "percent" },
    { key: "employer_share", type: "amount" }, { key: "goal", type: "amount" }, { key: "goal_year", type: "year" },
  ],
  savings: [{ key: "balance", type: "amount" }, { key: "interest", type: "percent" }, { key: "goal", type: "amount" }, { key: "goal_year", type: "year" }],
  building_society: [
    { key: "target_sum", type: "amount" }, { key: "balance", type: "amount" }, { key: "interest", type: "percent" }, { key: "min_share", type: "percent" }, { key: "loan_interest", type: "percent" },
    { key: "allotment_year", type: "year" }, { key: "employer_share", type: "amount" },
  ],
  other_saving: [{ key: "isin", type: "text" }, { key: "balance", type: "amount" }, { key: "return", type: "percent" }, { key: "goal", type: "amount" }, { key: "goal_year", type: "year" }],
};

/** The fields that fit the category and the choices made so far. */
export function detailsOf(category: string, d: Details): readonly Detail[] {
  const all = DETAILS[category] ?? [];
  // a field also goes when the one it depends on goes
  const fits = ({ when }: Detail): boolean => !when || (when.slice(1).includes(String(d[when[0]] ?? "")) && all.every((x) => x.key !== when[0] || fits(x)));
  return all.filter(fits);
}

/** "Other" exists as an insurance and as an investment. */
export const detailKey = (c: { kind?: string; category: string }) => (c.kind === "saving" && c.category === "other" ? "other_saving" : c.category);

/** Drops what does not belong to the category any more, and empty values. */
export function cleanDetails(c: Benefits & { kind?: string }): Details {
  const d = c.details ?? {};
  return Object.fromEntries(detailsOf(detailKey(c), d).filter(({ key }) => d[key]).map(({ key }) => [key, d[key]]));
}

/** What goes to the server: only values that fit, and parts only for a combined contract. */
export function cleanContract(c: Contract): Contract {
  if (c.kind !== "insurance") return { ...c, details: c.kind === "saving" ? cleanDetails(c) : {}, parts: [] };
  if (c.category !== COMBI) return { ...c, details: cleanDetails(c), parts: [] };
  const parts = (c.parts ?? []).map((p) => ({ ...p, details: cleanDetails(p), ...(p.category === "retirement" && { deductible_cents: 0, insured: "", coverages: [] }) }));
  return { ...c, amount_cents: partsTotal(c) || c.amount_cents, deductible_cents: 0, insured: "", coverages: [], details: {}, parts };
}

/** A savings contract for old age, or such a part of a combined contract. */
export const isPension = (c: Contract) => c.kind === "saving" && c.category === "retirement";

export const COMBI = "combi";
/** Premium of a combined contract, 0 if it is not known per part. */
export const partsTotal = (c: Contract) => (c.category === COMBI ? (c.parts ?? []).reduce((a, p) => a + p.amount_cents, 0) : 0);

/** The single insurances of a contract: its parts, or the contract itself. A pension plan among them counts as saving. */
export const policies = <C extends Contract>(c: C): C[] => (c.category === COMBI ? (c.parts ?? []).map((p) => ({ ...c, ...p, kind: p.category === "retirement" ? "saving" as const : c.kind, parts: [] })) : [c]);

/** What is saved or invested: savings contracts, and the pension plans inside combined ones. */
export const savings = <C extends Contract>(contracts: C[]): { policy: C; contract: C }[] => contracts.flatMap((contract) =>
  contract.kind === "saving" ? [{ policy: contract, contract }] : policies(contract).filter(isPension).map((p) => ({ policy: { ...p, name: p.name || contract.name }, contract })));

/** A combined contract without the part of the payment that is saved. */
export const withoutSavings = <C extends Contract>(c: C): C => ({ ...c, amount_cents: c.amount_cents - (c.category === COMBI ? policies(c).filter(isPension).reduce((a, p) => a + p.amount_cents, 0) : 0) });

/** What a combined contract costs per year for the disability cover that comes with the pension plan. */
export const rider = (c: Contract) => (c.category === COMBI ? policies(c).filter((p) => p.category === "disability").reduce((a, p) => a + perYear(p), 0) : 0);

export interface ProjectionRow { year: number; premium: number; pension: number; total: number }

/**
 * How a disability insurance develops if every increase is accepted: premium
 * and pension per month in a year, and everything paid out until the end if the
 * claim starts in that year. The pension may run longer than the insurance. Counts full years, from this year to the last one.
 */
export function projection(c: Contract, thisYear: number): { rows: ProjectionRow[]; paid: number } | null {
  const d = c.details ?? {}, n = (k: string) => Number(d[k] ?? 0);
  const years = n("until_year") - thisYear;
  if (c.category !== "disability" || !n("pension") || years < 1 || years > 100 || c.interval === 0) return null;
  const grow = (k: string, y: number) => (1 + n(k) / 10_000) ** y;
  const pays = (n("pays_until_year") || n("until_year")) - thisYear;
  let paid = 0;
  const rows = Array.from({ length: years }, (_, y) => {
    const pension = n("pension") * grow("pension_growth", y);
    let total = 0;
    for (let k = 0; k < pays - y; k++) total += 12 * pension * grow("claim_growth", k);
    total = Math.max(0, total - n("deferral_months") * pension); // nothing is paid while waiting
    const premium = perYear(c) * grow("premium_growth", y);
    paid += premium;
    return { year: thisYear + y, premium: Math.round(premium / 12), pension: Math.round(pension), total: Math.round(total) };
  });
  return { rows, paid: Math.round(paid) };
}

/** Accident insurance: the sum for full disability, base sum times progression. */
export const fullDisability = (d: Details) => (d.base_sum && d.progression ? Math.round((Number(d.base_sum) * Number(d.progression)) / 10_000) : 0);
