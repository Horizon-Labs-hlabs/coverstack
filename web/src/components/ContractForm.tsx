import { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { CATEGORIES, INTERVALS, type Contract, type Coverage } from "../lib/api";
import { useSave } from "../lib/records";
import { t, tx } from "../lib/i18n";
import { useBelongs } from "./Belongs";
import { Button, Check, DateInput, ErrorBox, Field, Modal, MoneyInput, toast } from "./ui";

const Section = ({ title }: { title: string }) => <h3 className="kicker mb-0 mt-3 text-fg-soft sm:col-span-2">{title}</h3>;

export function ContractForm({ initial, onClose }: { initial: Contract; onClose: () => void }) {
  const [c, setC] = useState(initial);
  const set = (p: Partial<Contract>) => setC((x) => ({ ...x, ...p }));
  const belongs = useBelongs(c.id, c.paid_by);
  const save = useSave("contracts", () => { toast.ok(t("saved")); onClose(); });
  const ins = c.kind === "insurance", income = c.kind === "income";
  const num = (v: string, max: number) => Math.min(max, Math.max(0, Math.trunc(Number(v) || 0)));
  const cov = (i: number, p: Partial<Coverage>) => set({ coverages: c.coverages.map((x, k) => (k === i ? { ...x, ...p } : x)) });
  const contact = (p: Partial<Contract["contact"]>) => set({ contact: { ...c.contact, ...p } });
  return (
    <Modal open wide onClose={onClose} title={t(c.id ? "form.edit" : "form.add", { what: t(`add.${c.kind}`) })} onSubmit={() => save.mutate({ value: { ...c, paid_by: belongs.paid_by }, target: belongs.target })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("name")}><input className="input" autoFocus required maxLength={120} value={c.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <Field label={t("category")}><select className="input" value={c.category} onChange={(e) => set({ category: e.target.value })}>{CATEGORIES[c.kind].map((k) => <option key={k} value={k}>{tx("cat." + k)}</option>)}</select></Field>
        <Field label={t(ins ? "c.insurer" : income ? "c.employer" : "c.provider")}><input className="input" maxLength={120} value={c.provider} onChange={(e) => set({ provider: e.target.value })} /></Field>
        {!income && <Field label={t(ins ? "c.policy" : "c.number")}><input className="input" maxLength={80} value={c.number} onChange={(e) => set({ number: e.target.value })} /></Field>}

        {belongs.fields}

        <Section title={t("c.payment")} />
        <Field label={t("amount")}><MoneyInput required value={c.amount_cents} onChange={(v) => set({ amount_cents: v })} /></Field>
        <Field label={t("c.interval")}><select className="input" value={c.interval} onChange={(e) => set({ interval: Number(e.target.value) })}>{INTERVALS.map((i) => <option key={i} value={i}>{t(`interval.${i}`)}</option>)}</select></Field>
        <Field label={t("c.firstDue")} hint={t("c.firstDueHint")}><DateInput required value={c.first_due} onChange={(v) => set({ first_due: v })} /></Field>
        <Field label={`${t("c.end")} (${t("optional")})`} hint={t("c.endHint")}><DateInput value={c.end_date} onChange={(v) => set({ end_date: v })} /></Field>

        {!income && <>
          <Section title={t("c.term")} />
          <Field label={`${t("c.termEnd")} (${t("optional")})`}><DateInput value={c.term_end} onChange={(v) => set({ term_end: v })} /></Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("c.notice")}><input type="number" min={0} max={24} className="input" value={c.notice_months} onChange={(e) => set({ notice_months: num(e.target.value, 24) })} /></Field>
            <Field label={t("c.renewal")} hint={t("c.renewalHint")}><input type="number" min={0} max={60} className="input" value={c.renewal_months} onChange={(e) => set({ renewal_months: num(e.target.value, 60) })} /></Field>
          </div>
        </>}

        {ins && <>
          <Section title={t("c.coverages")} />
          <Field label={t("c.insured")}><input className="input" maxLength={300} value={c.insured} onChange={(e) => set({ insured: e.target.value })} /></Field>
          <Field label={t("c.deductible")}><MoneyInput value={c.deductible_cents} onChange={(v) => set({ deductible_cents: v })} /></Field>
          <div className="flex flex-col gap-2 sm:col-span-2">
            {c.coverages.map((x, i) => (
              <div key={i} className="flex flex-wrap items-center gap-2 rounded-lg bg-soft p-2 sm:flex-nowrap">
                <input className="input min-w-0 basis-full sm:basis-auto sm:flex-[2]" required maxLength={200} placeholder={t("c.coverage")} aria-label={t("c.coverage")} value={x.title} onChange={(e) => cov(i, { title: e.target.value })} />
                <input className="input min-w-0 flex-1" maxLength={120} placeholder={t("c.limit")} aria-label={t("c.limit")} value={x.limit} onChange={(e) => cov(i, { limit: e.target.value })} />
                <Check checked={x.included} onChange={(v) => cov(i, { included: v })}>{t("c.included")}</Check>
                <Button size="sm" variant="ghost" aria-label={t("remove")} icon={<Trash2 size={15} />} onClick={() => set({ coverages: c.coverages.filter((_, k) => k !== i) })} />
              </div>
            ))}
            <Button size="sm" className="self-start" icon={<Plus size={14} />} onClick={() => set({ coverages: [...c.coverages, { title: "", limit: "", included: true }] })}>{t("c.coverage")}</Button>
          </div>
        </>}

        {!income && <>
          <Section title={t("c.contact")} />
          <Field label={t("c.contactName")}><input className="input" maxLength={120} value={c.contact.name} onChange={(e) => contact({ name: e.target.value })} /></Field>
          <Field label={t("c.contactRole")}><input className="input" maxLength={120} value={c.contact.role} onChange={(e) => contact({ role: e.target.value })} /></Field>
          <Field label={t("c.phone")}><input className="input" type="tel" maxLength={40} value={c.contact.phone} onChange={(e) => contact({ phone: e.target.value })} /></Field>
          <Field label={t("c.email")}><input className="input" type="email" maxLength={200} value={c.contact.email} onChange={(e) => contact({ email: e.target.value })} /></Field>
          {ins && <Field label={t("c.claims")}><input className="input" type="tel" maxLength={40} value={c.claims_phone} onChange={(e) => set({ claims_phone: e.target.value })} /></Field>}
          <Field label={t("c.portal")}><input className="input" type="url" pattern="https?://.+" maxLength={500} value={c.portal} onChange={(e) => set({ portal: e.target.value })} /></Field>
        </>}
        <Field label={t("notes")} className="sm:col-span-2"><textarea className="input" rows={3} maxLength={5000} value={c.notes} onChange={(e) => set({ notes: e.target.value })} /></Field>
      </div>
    </Modal>
  );
}
