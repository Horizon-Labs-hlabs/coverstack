import { useState, type ReactNode } from "react";
import { Plus, Trash2 } from "lucide-react";
import type { Benefits, Contract, Coverage, Details } from "../lib/api";
import { limitText, money, percent, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { detailKey, detailsOf, fullDisability, isPension, policies, projection, type Detail } from "../lib/insurance";
import { Button, Card, Check, Field, KV, MoneyInput } from "./ui";

const label = (key: string) => tx("d." + key);
const LIMITS = { year: 2200, number: 1_000_000 };

/** Inputs for the values that fit the category. */
export function DetailFields({ category, value, onChange }: { category: string; value: Details; onChange: (d: Details) => void }) {
  const input = ({ key, type }: Detail): ReactNode => {
    const v = value[key], put = (x: number | string) => onChange({ ...value, [key]: x });
    if (typeof type === "object") return <select className="input" value={v ?? ""} onChange={(e) => put(e.target.value)}><option value="">–</option>{type.map((o) => <option key={o} value={o}>{tx(`o.${key}.${o}`)}</option>)}</select>;
    if (type === "amount" || type === "percent") return <MoneyInput value={Number(v ?? 0)} unit={type === "percent" ? "%" : "€"} onChange={put} />;
    if (type === "text" || type === "long") return <input className="input" maxLength={type === "text" ? 20 : 120} value={v ?? ""} onChange={(e) => put(e.target.value)} />;
    if (type === "yes") return null;
    return <input type="number" step={1} min={type === "year" ? 1900 : 0} max={LIMITS[type]} className="input" value={v || ""} onChange={(e) => put(Number(e.target.value))} />;
  };
  return detailsOf(category, value).map((d) => d.type === "yes"
    ? <div key={category + d.key} className="self-end pb-2.5"><Check checked={!!value[d.key]} onChange={(on) => onChange({ ...value, [d.key]: on ? 1 : 0 })}>{label(d.key)}</Check></div>
    : <Field key={category + d.key} label={label(d.key)} hint={tx("dh." + d.key, "")}>{input(d)}</Field>);
}

/** Everything about the cover of one insurance. */
export function BenefitFields({ value: c, onChange: set }: { value: Benefits; onChange: (p: Partial<Benefits>) => void }) {
  const [general] = useState(c.deductible_cents > 0); // a car has its own deductibles; an older general one stays editable
  const cov = (i: number, p: Partial<Coverage>) => set({ coverages: c.coverages.map((x, k) => (k === i ? { ...x, ...p } : x)) });
  const add = (title: string) => set({ coverages: [...c.coverages, { title, limit: "", included: true }] });
  const ideas = tx("sug." + c.category, "").split("|").filter((x) => x && !c.coverages.some((v) => v.title === x));
  return <>
    <Field label={t("c.insured")}><input className="input" maxLength={300} value={c.insured} onChange={(e) => set({ insured: e.target.value })} /></Field>
    {(c.category !== "car" || general) && <Field label={t("c.deductible")}><MoneyInput value={c.deductible_cents} onChange={(v) => set({ deductible_cents: v })} /></Field>}
    <DetailFields category={c.category} value={c.details ?? {}} onChange={(details) => set({ details })} />
    <div className="flex flex-col gap-2 sm:col-span-2">
      {c.coverages.map((x, i) => (
        <div key={i} className="grid grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-2 rounded-lg bg-soft p-2 sm:grid-cols-[minmax(0,3fr)_minmax(0,2fr)_auto_auto]">
          <input className="input col-span-3 sm:col-span-1" required maxLength={200} placeholder={t("c.coverage")} aria-label={t("c.coverage")} value={x.title} onChange={(e) => cov(i, { title: e.target.value })} />
          <input className="input" maxLength={120} placeholder={t("c.limit")} aria-label={t("c.limit")} value={x.limit} onChange={(e) => cov(i, { limit: e.target.value })} onBlur={() => { const limit = limitText(x.limit); if (limit !== x.limit) cov(i, { limit }); }} />
          <Check checked={x.included} onChange={(v) => cov(i, { included: v })}>{t("c.included")}</Check>
          <Button size="sm" variant="ghost" aria-label={t("remove")} icon={<Trash2 size={15} />} onClick={() => set({ coverages: c.coverages.filter((_, k) => k !== i) })} />
        </div>
      ))}
      <div className="flex flex-wrap items-center gap-1.5">
        <Button size="sm" icon={<Plus size={14} />} onClick={() => add("")}>{t("c.ownCoverage")}</Button>
        {ideas.map((x) => <button key={x} type="button" onClick={() => add(x)} className="inline-flex items-center gap-1 rounded-full border border-line px-2.5 py-1 text-[12px] text-fg-soft hover:border-brand hover:text-brand"><Plus size={12} />{x}</button>)}
      </div>
    </div>
  </>;
}

const show = ({ key, type }: Detail, v: number | string) =>
  typeof type === "object" ? tx(`o.${key}.${v}`) : type === "amount" ? money(Number(v)) : type === "percent" ? percent(Number(v)) : type === "yes" ? t("yes") : type === "number" ? Number(v).toLocaleString() : v;

export function DetailList({ c }: { c: Contract }) {
  const d = c.details ?? {}, full = fullDisability(d);
  return <>
    {detailsOf(detailKey(c), d).filter(({ key }) => d[key]).map((x) => <KV key={x.key} label={label(x.key)}>{show(x, d[x.key])}</KV>)}
    {c.category === "accident" && full > 0 && <KV label={t("d.full")}><b>{money(full)}</b></KV>}
  </>;
}

/** What a policy or a part is called by its kind; a pension plan by its type. */
export const policyName = (c: Contract) => (isPension(c) && c.details?.pension_type ? tx("o.pension_type." + c.details.pension_type) : tx("cat." + c.category));

/** The most important amount of a policy, for the list. */
export function headline(c: Contract): string {
  if (c.category === "combi") return policies(c).map(policyName).join(" + ");
  const d = c.details ?? {};
  const x = detailsOf(c.category, d).find(({ key, type }) => type === "amount" && d[key]);
  return x ? `${label(x.key)}: ${money(Number(d[x.key]), Number(d[x.key]) % 100 === 0)}` : "";
}

export function Projection({ c }: { c: Contract }) {
  const p = projection(c, Number(today().slice(0, 4)));
  if (!p) return null;
  const last = p.rows.length - 1;
  const rows = [...new Set([0, 5, 10, 20, 30].filter((i) => i < last).concat(last))].map((i) => p.rows[i]);
  return (
    <Card title={t("pr.title")} pad={false}>
      <div className="overflow-x-auto"><table className="data [&_td]:!px-2 [&_td:first-child]:!pl-4 [&_td:last-child]:!pr-4 [&_th]:!whitespace-normal [&_th]:!px-2 [&_th]:!align-bottom [&_th]:!tracking-normal [&_th:first-child]:!pl-4 [&_th:last-child]:!pr-4">
        <thead><tr><th>{t("pr.year")}</th><th className="!text-right">{t("pr.premium")}</th><th className="!text-right">{t("pr.pension")}</th><th className="!text-right">{t("pr.total")}</th></tr></thead>
        <tbody>{rows.map((r) => <tr key={r.year}><td className="num">{r.year}</td><td className="num text-right">{r.premium ? money(r.premium) : "–"}</td><td className="num text-right">{money(r.pension, true)}</td><td className="num text-right font-semibold">{money(r.total, true)}</td></tr>)}</tbody>
      </table></div>
      <div className="border-t border-line px-4 py-3 text-[12.5px] text-fg-soft">{p.paid > 0 && <p className="m-0">{t("pr.paid", { amount: money(p.paid, true), year: p.rows[last].year })}</p>}<p className="m-0 mt-1">{t("pr.hint")}</p></div>
    </Card>
  );
}
