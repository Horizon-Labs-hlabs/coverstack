import { useState } from "react";
import { Palmtree, Pencil, Plus, Trash2 } from "lucide-react";
import { PLAN_TYPES, type Plan, type PlanItem } from "../lib/api";
import { day, money } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { useDelete, usePlace, useRecords, useSave } from "../lib/records";
import { useBelongs } from "../components/Belongs";
import { Badge, Button, Card, DateInput, Empty, ErrorBox, Field, Modal, MoneyInput, PageHeader, Spinner, toast, useConfirm } from "../components/ui";

const total = (p: Plan) => p.items.reduce((a, i) => a + i.amount_cents, 0);

/** The plans of the current place; the page header only on the own page. */
export function PlansPage() {
  const { id: space, writable } = usePlace();
  const q = useRecords("plans");
  const [form, setForm] = useState<Plan | null>(null);
  const confirm = useConfirm();
  const remove = useDelete("plans", () => toast.ok(t("deleted")));
  if (q.isLoading) return <Spinner />;
  const plans = [...(q.data ?? [])].sort((a, b) => (a.start ?? "").localeCompare(b.start ?? ""));
  const add = <Button variant="primary" icon={<Plus size={15} />} onClick={() => setForm({ id: "", category: "holiday", name: "", start: null, end: null, items: [{ title: "", amount_cents: 0, due: null }], notes: "", paid_by: "" })}>{t("plan.new")}</Button>;
  return (
    <>
      {!space && <PageHeader kicker={t("nav.money")} title={t("plan.title")} actions={add} />}
      {space && writable && <div className="mb-4 flex justify-end">{add}</div>}
      <ErrorBox error={q.error ?? remove.error} />
      {plans.length === 0 && !q.error && <Card><Empty icon={<Palmtree size={34} />}>{t(space && !writable ? "con.empty" : "plan.empty")}</Empty></Card>}
      <div className="grid items-start gap-4 lg:grid-cols-2">
        {plans.map((p) => (
          <section key={p.id} className="card min-w-0">
            <header className="flex items-start justify-between gap-2 border-b border-line p-4">
              <div className="min-w-0"><h2 className="m-0 truncate text-[16px] font-bold">{p.name}</h2><div className="text-[13px] text-fg-soft">{day(p.start)}{p.end && ` – ${day(p.end)}`}</div></div>
              <div className="flex shrink-0 items-center gap-1"><Badge tone="brand">{tx("cat." + p.category)}</Badge>
                {writable && <><Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${p.name}`} icon={<Pencil size={14} />} onClick={() => setForm(p)} />
                <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${p.name}`} icon={<Trash2 size={14} />} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: p.name }))) remove.mutate(p.id); }} /></>}</div>
            </header>
            {p.items.map((i, k) => <div key={k} className="flex justify-between gap-3 border-b border-line px-4 py-2"><span className="min-w-0 flex-1 truncate">{i.title}</span><span className="num text-fg-soft">{day(i.due)}</span><span className="num w-[92px] text-right">{money(i.amount_cents)}</span></div>)}
            <div className="flex justify-between px-4 py-2.5 font-semibold"><span>{t("total")}</span><span className="num">{money(total(p))}</span></div>
            {p.notes && <p className="m-0 whitespace-pre-wrap border-t border-line px-4 py-3 text-fg-soft">{p.notes}</p>}
          </section>
        ))}
      </div>
      {form && <PlanForm initial={form} onClose={() => setForm(null)} />}
      {confirm.node}
    </>
  );
}

let rowKey = 0;
function PlanForm({ initial, onClose }: { initial: Plan; onClose: () => void }) {
  const [p, setP] = useState(initial);
  const [items, setItems] = useState(() => initial.items.map((i) => ({ ...i, key: rowKey++ }))); // amount fields keep their text, so rows need stable keys
  const set = (x: Partial<Plan>) => setP((v) => ({ ...v, ...x }));
  const item = (key: number, x: Partial<PlanItem>) => setItems((v) => v.map((i) => (i.key === key ? { ...i, ...x } : i)));
  const belongs = useBelongs(p.id, p.paid_by);
  const save = useSave("plans", () => { toast.ok(t("saved")); onClose(); });
  return (
    <Modal open wide onClose={onClose} title={p.id ? t("plan.edit") : t("plan.title")} onSubmit={() => save.mutate({ target: belongs.target, value: { ...p, paid_by: belongs.paid_by, items: items.map(({ title, amount_cents, due }) => ({ title, amount_cents, due })) } })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("name")}><input className="input" autoFocus required maxLength={120} value={p.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <Field label={t("category")}><select className="input" value={p.category} onChange={(e) => set({ category: e.target.value })}>{PLAN_TYPES.map((k) => <option key={k} value={k}>{tx("cat." + k)}</option>)}</select></Field>
        <Field label={t("plan.start")}><DateInput required value={p.start} onChange={(v) => set({ start: v })} /></Field>
        <Field label={`${t("plan.end")} (${t("optional")})`}><DateInput value={p.end} onChange={(v) => set({ end: v })} /></Field>
        {belongs.fields}
        <div className="flex flex-col gap-2 sm:col-span-2">
          <h3 className="kicker m-0 text-fg-soft">{t("plan.items")}</h3>
          {items.map((i) => (
            <div key={i.key} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)_auto] items-center gap-2 rounded-lg bg-soft p-2 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_minmax(0,1fr)_auto]">
              <input className="input col-span-3 sm:col-span-1" required maxLength={200} placeholder={t("plan.item")} aria-label={t("plan.item")} value={i.title} onChange={(e) => item(i.key, { title: e.target.value })} />
              <span><MoneyInput required label={t("amount")} value={i.amount_cents} onChange={(v) => item(i.key, { amount_cents: v })} /></span>
              <span className="max-sm:[&_input]:!px-1.5" title={t("plan.due")}><DateInput required label={t("plan.due")} value={i.due} onChange={(v) => item(i.key, { due: v })} /></span>
              <Button size="sm" variant="ghost" aria-label={t("remove")} icon={<Trash2 size={15} />} onClick={() => setItems((v) => v.filter((x) => x.key !== i.key))} />
            </div>
          ))}
          <div className="flex items-center justify-between"><Button size="sm" icon={<Plus size={14} />} onClick={() => setItems((v) => [...v, { title: "", amount_cents: 0, due: v.at(-1)?.due ?? p.start, key: rowKey++ }])}>{t("plan.addItem")}</Button>
            <b className="num">{money(items.reduce((a, i) => a + (i.amount_cents || 0), 0))}</b></div>
        </div>
        <Field label={t("notes")} className="sm:col-span-2"><textarea className="input" rows={3} maxLength={5000} value={p.notes} onChange={(e) => set({ notes: e.target.value })} /></Field>
      </div>
    </Modal>
  );
}
