import { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { CATEGORIES, INTERVALS, type Contract, type Part } from "../lib/api";
import { newPart, useSave } from "../lib/records";
import { money } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { cleanContract, COMBI, detailKey, partsTotal } from "../lib/insurance";
import { useBelongs } from "./Belongs";
import { ContactFields } from "./ContactFields";
import { LinkFields } from "./DocLinks";
import { BenefitFields, DetailFields } from "./InsuranceDetails";
import { Button, DateInput, ErrorBox, Field, Modal, MoneyInput, toast } from "./ui";

const Section = ({ title }: { title: string }) => <h3 className="kicker mb-0 mt-3 text-fg-soft sm:col-span-2">{title}</h3>;

export function ContractForm({ initial, onClose }: { initial: Contract; onClose: () => void }) {
  const [c, setC] = useState(initial);
  const set = (p: Partial<Contract>) => setC((x) => ({ ...x, ...p }));
  const belongs = useBelongs(c.id, c.paid_by);
  const save = useSave("contracts", () => { toast.ok(t("saved")); onClose(); });
  const ins = c.kind === "insurance", income = c.kind === "income";
  const num = (v: string, max: number) => Math.min(max, Math.max(0, Math.trunc(Number(v) || 0)));
  const combi = c.category === COMBI, parts = c.parts ?? [], sum = partsTotal(c);
  const split = combi && parts.some((p) => p.category === "retirement"); // only with the shares it is clear what is saved
  const part = (i: number, p: Partial<Part>) => set({ parts: parts.map((x, k) => (k === i ? { ...x, ...p } : x)) });
  // Turning it back into a single insurance must not drop anything that was entered.
  const locked = combi && parts.length > 1 && (initial.category === COMBI || parts.slice(1).some((p) => p.name || p.amount_cents || p.insured || p.deductible_cents || p.coverages.length || Object.keys(p.details ?? {}).length));
  /** To and from a combined contract the values entered so far come along. */
  const category = (to: string) => {
    if (to === COMBI) set({ category: to, parts: [{ ...newPart(c.category), deductible_cents: c.deductible_cents, insured: c.insured, coverages: c.coverages, details: c.details }, newPart(c.category === "liability" ? "household" : "liability")] });
    else if (combi && parts.length) set({ category: to, deductible_cents: parts[0].deductible_cents, insured: parts[0].insured, coverages: parts[0].coverages, details: parts[0].details });
    else set({ category: to });
  };
  return (
    <Modal open wide onClose={onClose} title={t(c.id ? "form.edit" : "form.add", { what: t(`add.${c.kind}`) })} onSubmit={() => save.mutate({ value: { ...cleanContract(c), paid_by: belongs.paid_by }, target: belongs.target })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("name")}><input className="input" autoFocus required maxLength={120} value={c.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <Field label={t("category")} hint={combi && t(locked ? "cb.locked" : "cb.hint")}><select className="input" disabled={locked} value={c.category} onChange={(e) => category(e.target.value)}>{CATEGORIES[c.kind].map((k) => <option key={k} value={k}>{tx("cat." + k)}</option>)}</select></Field>
        <Field label={t(ins ? "c.insurer" : income ? "c.employer" : "c.provider")}><input className="input" maxLength={120} value={c.provider} onChange={(e) => set({ provider: e.target.value })} /></Field>
        {!income && <Field label={t(ins ? "c.policy" : "c.number")}><input className="input" maxLength={80} value={c.number} onChange={(e) => set({ number: e.target.value })} /></Field>}

        {belongs.fields}

        <Section title={t("c.payment")} />
        {sum > 0 ? <Field label={t("amount")} hint={t("cb.sum")}><input className="input num text-right" readOnly value={money(sum)} /></Field> : <Field label={t("amount")}><MoneyInput required zero={!!c.id} value={c.amount_cents} onChange={(v) => set({ amount_cents: v })} /></Field>}
        <Field label={t("c.interval")}><select className="input" value={c.interval} onChange={(e) => set({ interval: Number(e.target.value) })}>{INTERVALS.map((i) => <option key={i} value={i}>{t(`interval.${i}`)}</option>)}</select></Field>
        <Field label={t(c.interval ? "c.firstDue" : "ex.due")} hint={c.interval ? t("c.firstDueHint") : undefined}><DateInput required value={c.first_due} onChange={(v) => set({ first_due: v })} /></Field>
        {(c.interval > 0 || ins || c.end_date) && <Field label={`${t("c.end")} (${t("optional")})`} hint={t("c.endHint")}><DateInput value={c.end_date} onChange={(v) => set({ end_date: v })} /></Field>}

        {!income && <>
          <Section title={t("c.term")} />
          <Field label={`${t("c.termEnd")} (${t("optional")})`}><DateInput value={c.term_end} onChange={(v) => set({ term_end: v })} /></Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("c.notice")}><input type="number" min={0} max={24} className="input" value={c.notice_months} onChange={(e) => set({ notice_months: num(e.target.value, 24) })} /></Field>
            <Field label={t("c.renewal")} hint={t("c.renewalHint")}><input type="number" min={0} max={60} className="input" value={c.renewal_months} onChange={(e) => set({ renewal_months: num(e.target.value, 60) })} /></Field>
          </div>
        </>}

        {c.kind === "saving" && <>
          <Section title={t(c.category === "retirement" ? "rt.title" : "iv.title")} />
          <DetailFields category={detailKey(c)} value={c.details ?? {}} onChange={(details) => set({ details })} />
        </>}

        {ins && combi && <>
          <Section title={t("cb.parts")} />
          {parts.map((p, i) => (
            <fieldset key={i} className="m-0 min-w-0 rounded-xl border border-line p-3.5 sm:col-span-2">
              <div className="mb-3 flex items-center justify-between gap-2"><b className="font-head text-[13.5px]">{i + 1}. {p.name || tx("cat." + p.category)}</b>
                {parts.length > 1 && <Button size="sm" variant="ghost" aria-label={`${t("remove")}: ${p.name || tx("cat." + p.category)}`} icon={<Trash2 size={15} />} onClick={() => set({ parts: parts.filter((_, k) => k !== i) })} />}</div>
              <div className="grid gap-3.5 sm:grid-cols-2">
                <Field label={t("category")}><select className="input" value={p.category} onChange={(e) => part(i, { category: e.target.value })}>{[...CATEGORIES.insurance.filter((k) => k !== COMBI), "retirement"].map((k) => <option key={k} value={k}>{tx("cat." + k)}</option>)}</select></Field>
                <Field label={`${t("name")} (${t("optional")})`}><input className="input" maxLength={120} value={p.name} onChange={(e) => part(i, { name: e.target.value })} /></Field>
                <Field label={split ? t("cb.share") : `${t("cb.share")} (${t("optional")})`} hint={split && t("cb.split")}><MoneyInput required={split} value={p.amount_cents} onChange={(v) => part(i, { amount_cents: v })} /></Field>
                {p.category === "retirement" ? <DetailFields category={p.category} value={p.details ?? {}} onChange={(details) => part(i, { details })} /> : <BenefitFields value={p} onChange={(x) => part(i, x)} />}
              </div>
            </fieldset>
          ))}
          <div className="sm:col-span-2"><Button size="sm" icon={<Plus size={14} />} disabled={parts.length >= 20} onClick={() => set({ parts: [...parts, newPart("other")] })}>{t("cb.add")}</Button></div>
        </>}
        {ins && !combi && <>
          <Section title={t("c.coverages")} />
          <BenefitFields value={c} onChange={set} />
        </>}

        {!income && <>
          <Section title={t("c.contact")} />
          <ContactFields contract={c.id} value={c.contact} onChange={(contact) => set({ contact })} />
          {ins && <Field label={t("c.claims")}><input className="input" type="tel" maxLength={40} value={c.claims_phone} onChange={(e) => set({ claims_phone: e.target.value })} /></Field>}
          <Field label={t("c.portal")}><input className="input" type="url" pattern="https?://.+" maxLength={500} value={c.portal} onChange={(e) => set({ portal: e.target.value })} /></Field>
        </>}
        <Section title={t("ln.title")} />
        <LinkFields value={c.links ?? []} onChange={(links) => set({ links })} />
        <Field label={t("notes")} className="sm:col-span-2"><textarea className="input" rows={3} maxLength={5000} value={c.notes} onChange={(e) => set({ notes: e.target.value })} /></Field>
      </div>
    </Modal>
  );
}
