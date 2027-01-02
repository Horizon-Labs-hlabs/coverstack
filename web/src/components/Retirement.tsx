import type { Contract } from "../lib/api";
import { money, perYear, today } from "../lib/format";
import { t } from "../lib/i18n";
import { isPension } from "../lib/insurance";
import { basisTax, growth, paidIn, REFORM, subsidy } from "../lib/retirement";
import { DetailList } from "./InsuranceDetails";
import { Card, Empty, KV } from "./ui";

const Note = ({ children }: { children: string }) => <p className="m-0 border-t border-line px-4 py-3 text-[12.5px] text-fg-soft">{children}</p>;

/** An investment: its values, what the state adds and what it may be worth in the end. */
export function Retirement({ c, share = 0, rider = 0 }: { c: Contract; /** of the payment for a combined contract */ share?: number; /** disability cover in the same contract, per year */ rider?: number }) {
  const pension = isPension(c), n = (k: string) => Number(c.details?.[k] ?? 0);
  const least = Math.round((n("target_sum") * n("min_share")) / 10_000), missing = least - n("balance"); // building society
  return <>
    <Card title={t(pension ? "rt.title" : "iv.title")} pad={false}>{Object.keys(c.details ?? {}).length ? <dl className="m-0 px-4 py-2">{share > 0 && <KV label={t("cb.share")}>{money(share)} {t(`interval.${c.interval}` as "interval.1")}</KV>}<DetailList c={c} />{least > 0 && <KV label={t("iv.least")}>{money(least)}{missing > 0 ? ` (${t("iv.missing", { amount: money(missing) })})` : ` (${t("rt.reached")})`}</KV>}</dl> : <Empty>{t(pension ? "rt.empty" : "iv.empty")}</Empty>}</Card>
    <Support c={c} rider={rider} />
    <Growth c={c} />
  </>;
}

function Support({ c, rider }: { c: Contract; rider: number }) {
  const d = c.details ?? {}, own = c.interval ? perYear(c) : 0, now = today();
  const tax = basisTax(d, own, rider);
  if (d.pension_type === "ruerup") return d.tax_rate && own ? (
    <Card title={t("rt.support")} pad={false}><dl className="m-0 px-4 py-2"><KV label={t("rt.own")}>{money(own)}</KV>{rider > 0 && <KV label={t("rt.rider")}>{money(rider)}</KV>}<KV label={t("rt.tax")}><b>{t("rt.upTo", { amount: money(tax.saved) })}</b></KV></dl><Note>{t("rt.taxHint")}</Note>{rider > 0 && <Note>{t(tax.counts ? "rt.riderHint" : "rt.riderNot")}</Note>}</Card>
  ) : null;
  if (d.pension_type === "company") return <Card title={t("rt.support")} pad={false}><p className="m-0 px-4 py-3">{t("rt.companyText")}</p><Note>{t("rt.companyHint")}</Note></Card>;
  if (d.pension_type !== "riester" && d.pension_type !== "depot") return null;
  const reformed = d.pension_type === "depot" || !!d.new_rules;
  const year = Math.max(Number(now.slice(0, 4)), Number(c.first_due?.slice(0, 4) ?? 0), reformed ? REFORM : 0);
  const inYear = paidIn(c, year), via = !!d.via_partner;
  const months = c.first_due?.startsWith(String(year)) ? 13 - Number(c.first_due.slice(5, 7)) : 12; // left to pay in
  const s = own ? subsidy(d, inYear, year) : null;
  if (!s && own && via) return <Card title={t("rt.support")} pad={false}><Empty>{t("rt.needPartner")}</Empty></Card>;
  if (!s) return d.pension_type === "riester" && own ? <Card title={t("rt.support")} pad={false}><Empty>{t("rt.needIncome")}</Empty></Card> : null;
  return (
    <Card title={t("rt.supportIn", { year })} pad={false}>
      <dl className="m-0 px-4 py-2">
        <KV label={t("rt.own")}>{money(inYear)}</KV>
        <KV label={t("rt.basic")}>{money(s.basic)}</KV>
        {Number(d.children ?? 0) > 0 && <KV label={t("rt.children")}>{money(s.children)}</KV>}
        <KV label={t("rt.sum")}><b>{money(s.basic + s.children)}</b></KV>
        {!via && <KV label={t("rt.full")}>{inYear >= s.full ? t("rt.reached") : t("c.perMonth", { amount: money(Math.ceil(s.full / months)) })}</KV>}
      </dl>
      <Note>{t(reformed ? (via ? "rt.partnerHint" : "rt.newHint") : via ? "rt.riesterPartnerHint" : "rt.riesterHint")}</Note>
    </Card>
  );
}

function Growth({ c }: { c: Contract }) {
  const all = growth(c, today());
  if (!all) return null;
  const goal = Number(c.details?.goal ?? 0), hit = all.find((r) => r.value >= goal);
  const end = all[all.length - 1], last = all.length - 1;
  const rows = [...new Set([0, 5, 10, 20, 30].filter((i) => i < last).concat(last))].map((i) => all[i]);
  return (
    <Card title={t("rt.growth")} pad={false}>
      <div className="overflow-x-auto"><table className="data [&_td]:!px-2 [&_td:first-child]:!pl-4 [&_td:last-child]:!pr-4 [&_th]:!whitespace-normal [&_th]:!px-2 [&_th]:!align-bottom [&_th]:!tracking-normal [&_th:first-child]:!pl-4 [&_th:last-child]:!pr-4">
        <thead><tr><th>{t("rt.yearEnd")}</th><th className="!text-right">{t("rt.paid")}</th>{end.extra > 0 && <th className="!text-right">{t("rt.extra")}</th>}<th className="!text-right">{t("rt.value")}</th></tr></thead>
        <tbody>{rows.map((r) => <tr key={r.year}><td className="num">{r.year}</td><td className="num text-right">{money(r.paid, true)}</td>{end.extra > 0 && <td className="num text-right">{money(r.extra, true)}</td>}<td className="num text-right font-semibold">{money(r.value, true)}</td></tr>)}</tbody>
      </table></div>
      <div className="border-t border-line px-4 py-3 text-[12.5px] text-fg-soft">
        {c.details?.pension_type === "depot" && <p className="m-0 mb-1">{t("rt.plan", { amount: money(Math.round(end.value / 240), true) })}</p>}
        {goal > 0 && <p className="m-0 mb-1 text-fg">{hit ? t("iv.goalHit", { amount: money(goal, true), year: hit.year }) : t("iv.goalMiss", { amount: money(goal - end.value, true), year: end.year })}</p>}
        <p className="m-0">{t(c.details?.return || c.details?.interest ? "rt.growthHint" : "rt.noReturn")}</p>
      </div>
    </Card>
  );
}
