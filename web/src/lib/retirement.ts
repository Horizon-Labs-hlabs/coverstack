// State subsidies for pension plans and what an investment may be worth in the end. All amounts in cents.
// Riester: sections 84 to 86 and 10a EStG. From 2027: Altersvorsorgereformgesetz, BGBl. 2026 I Nr. 156.
import type { Contract, Details } from "./api";
import { perYear } from "./format";

/** First year of the pension savings account and of the new subsidy. */
export const REFORM = 2027;

export interface Subsidy { basic: number; children: number; /** own payment per year that earns all of it */ full: number }

/** Allowances for one year in which `own` is paid in; null if there are none or the income is missing. */
export function subsidy(d: Details, own: number, year: number): Subsidy | null {
  const kids = Number(d.children ?? 0);
  if (d.pension_type === "depot" || (d.pension_type === "riester" && d.new_rules && year >= REFORM)) {
    if (year < REFORM) return null;
    const ok = own >= 120_00;
    return {
      basic: ok ? Math.round(Math.min(own, 360_00) * 0.5 + Math.max(0, Math.min(own, 1800_00) - 360_00) * 0.25) : 0,
      children: ok ? kids * Math.min(own, 300_00) : 0,
      full: 1800_00,
    };
  }
  if (d.pension_type !== "riester" || !d.income) return null;
  const older = Math.min(kids, Number(d.older_children ?? 0));
  const basic = 175_00, children = older * 185_00 + (kids - older) * 300_00;
  // 4 % of last year's income including the allowances, at least 60 €. Paying less cuts them in proportion.
  const full = Math.max(60_00, Math.round(Math.min(Number(d.income) * 0.04, 2100_00)) - basic - children);
  const part = Math.min(1, own / full);
  return { basic: Math.round(basic * part), children: Math.round(children * part), full };
}

export interface GrowthRow { year: number; paid: number; extra: number; value: number }

/**
 * Value at the end of each year until the payout starts or the goal is due: from today on, with the
 * return the user expects. Payments earn half a year of it on average; allowances
 * and the employer's share count without any in the year they belong to.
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
    const own = base * rise ** Math.max(0, year - Math.floor(from / 12)), share = months / 12;
    const s = subsidy(d.children_until && year > n("children_until") ? { ...d, children: 0 } : d, own, year);
    const more = ((s ? s.basic + s.children : 0) + (c.category !== "retirement" || d.pension_type === "company" ? n("employer_share") * 12 : 0)) * share;
    value = value * (1 + rate) ** ((end - Math.max(year * 12, now)) / 12) + own * share * (1 + (rate * share) / 2) + more;
    paid += own * share;
    extra += more;
    return { year, paid: Math.round(paid), extra: Math.round(extra), value: Math.round(value) };
  });
}
