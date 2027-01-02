// State subsidies for pension plans and what an investment may be worth in the end. All amounts in cents.
// Riester: sections 84 to 86 and 10a EStG. From 2027: Altersvorsorgereformgesetz, BGBl. 2026 I Nr. 156.
import type { Contract, Details } from "./api";
import { dueDates, perYear } from "./format";

/** First year of the pension savings account and of the new subsidy. */
export const REFORM = 2027;

export interface Subsidy { basic: number; children: number; /** own payment per year that earns all of it */ full: number }

/** What is really paid in during a calendar year: less than perYear if the contract starts or ends in it. */
export const paidIn = (c: Contract, year: number) =>
  !c.interval ? 0 : c.first_due ? c.amount_cents * dueDates(c, `${year}-01-01`, `${year}-12-31`).length : perYear(c);

/**
 * Allowances for one year in which `own` is paid in; null if there are none or a value is missing.
 * Limits are per calendar year and are not reduced if the contract starts later in it.
 * Whoever qualifies only through the partner (section 79 sentence 2) has to pay the minimum, the rest follows from the partner's payments.
 */
export function subsidy(d: Details, own: number, year: number): Subsidy | null {
  const kids = Number(d.children ?? 0);
  if (d.pension_type === "depot" || (d.pension_type === "riester" && d.new_rules && year >= REFORM)) {
    if (year < REFORM) return null;
    const ok = own >= 120_00, via = !!d.via_partner;
    if (via && !d.partner_payment) return null;
    const counts = via ? Number(d.partner_payment) : own; // sections 84 sentence 4 and 85 (1) sentence 2
    const basic = Math.round(Math.min(counts, 360_00) * 0.5 + Math.max(0, Math.min(counts, 1800_00) - 360_00) * 0.25);
    return {
      basic: !ok ? 0 : via ? Math.min(basic, 175_00) : basic,
      children: ok ? kids * Math.min(counts, 300_00) : 0,
      full: via ? 120_00 : 1800_00,
    };
  }
  if (d.pension_type !== "riester" || (!d.income && !d.via_partner)) return null;
  const older = Math.min(kids, Number(d.older_children ?? 0));
  const basic = 175_00, children = older * 185_00 + (kids - older) * 300_00;
  if (d.via_partner) return own >= 60_00 ? { basic, children, full: 60_00 } : { basic: 0, children: 0, full: 60_00 }; // the partner pays the minimum
  // 4 % of last year's income including the allowances, at least 60 €. Paying less cuts them in proportion.
  const full = Math.max(60_00, Math.round(Math.min(Number(d.income) * 0.04, 2100_00)) - basic - children);
  const part = Math.min(1, own / full);
  return { basic: Math.round(basic * part), children: Math.round(children * part), full };
}

/**
 * What a Rürup contract brings back in tax per year. Disability cover in the same contract counts as well
 * if more than half of the payments go into the pension (section 10 (1) no. 2 b EStG).
 */
export function basisTax(d: Details, own: number, rider: number): { counts: boolean; saved: number } {
  const counts = rider > 0 && own > rider;
  return { counts, saved: Math.round(((own + (counts ? rider : 0)) * Number(d.tax_rate ?? 0)) / 10_000) };
}

export interface GrowthRow { year: number; paid: number; extra: number; value: number }

/**
 * Value at the end of each year until the payout starts or the goal is due: from today on, with the
 * return the user expects. Payments earn half a year of it on average; allowances
 * and the employer's share count without any in the year they belong to. Allowances follow from
 * everything paid in that calendar year, also before today: they arrive after its end.
 */
export function growth(c: Contract, today: string): GrowthRow[] | null {
  const d = c.details ?? {}, n = (k: string) => Number(d[k] ?? 0);
  const month = (date: string) => Number(date.slice(0, 4)) * 12 + Number(date.slice(5, 7)) - 1;
  const thisYear = Number(today.slice(0, 4)), years = (n("start_year") || n("goal_year") || n("allotment_year")) - thisYear;
  const base = c.interval ? perYear(c) : 0;
  if (years < 1 || years > 100 || (!base && !n("balance"))) return null;
  const now = month(today) + 1, from = Math.max(now, c.first_due ? month(c.first_due) : 0), to = c.end_date ? month(c.end_date) + 1 : Infinity;
  const rate = (n("return") || n("interest")) / 10_000, rise = 1 + n("premium_growth") / 10_000;
  let paid = 0, extra = 0, value = n("balance");
  return Array.from({ length: years }, (_, i) => {
    const year = thisYear + i, end = (year + 1) * 12;
    const months = Math.max(0, Math.min(end, to) - Math.max(year * 12, from));
    const raised = rise ** Math.max(0, year - Math.floor(from / 12)), own = base * raised, share = months / 12;
    const s = subsidy(d.children_until && year > n("children_until") ? { ...d, children: 0 } : d, Math.round(paidIn(c, year) * raised), year);
    const more = (s ? s.basic + s.children : 0) + (c.category !== "retirement" || d.pension_type === "company" ? n("employer_share") * 12 * share : 0);
    value = value * (1 + rate) ** ((end - Math.max(year * 12, now)) / 12) + own * share * (1 + (rate * share) / 2) + more;
    paid += own * share;
    extra += more;
    return { year, paid: Math.round(paid), extra: Math.round(extra), value: Math.round(value) };
  });
}
