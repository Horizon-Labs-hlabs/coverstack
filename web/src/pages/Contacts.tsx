import { useState } from "react";
import { Link } from "react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Contact as Icon, Mail, Pencil, Phone, Plus, Siren } from "lucide-react";
import { post, type Contact, type Contract } from "../lib/api";
import { isEmpty, people, type Person } from "../lib/contacts";
import { t, tx } from "../lib/i18n";
import { today } from "../lib/format";
import { isEnded, noContact, refresh, useRecords } from "../lib/records";
import { ContactInputs } from "../components/ContactFields";
import { Button, Card, Check, Empty, ErrorBox, Modal, PageHeader, Spinner, toast } from "../components/ui";

const link = "inline-flex items-center gap-2 break-all text-brand-deep dark:text-brand-lite";
const tel = (v: string) => "tel:" + v.replace(/[^\d+]/g, "");
const distinct = (v: string[]) => [...new Set(v.filter(Boolean))];

const To = ({ c }: { c: Contract }) => (
  <Link to={c.kind === "insurance" ? "/insurance/" + c.id : "/contracts?tab=" + c.kind} className="block text-[12.5px] text-fg-soft hover:text-fg">
    {distinct([tx("cat." + c.category), c.name, c.provider, c.number]).join(" · ")}
  </Link>
);

export function ContactsPage() {
  const q = useRecords("contracts");
  const [form, setForm] = useState<Person | null>(null);
  if (q.isLoading) return <Spinner />;
  const now = today();
  const all = (q.data ?? []).filter((c) => c.kind !== "income" && !isEnded(c, now));
  const list = people((q.data ?? []).filter((c) => !isEnded(c, now)));
  // a hotline belongs to the insurer, not to the person
  const lines = new Map<string, Contract[]>();
  for (const c of all) if (c.claims_phone) {
    const key = c.claims_phone.replace(/[^\d+]/g, "") + c.provider.toLowerCase();
    lines.set(key, [...(lines.get(key) ?? []), c]);
  }
  const hotlines = [...lines.values()];
  return (
    <>
      <PageHeader kicker={t("nav.protect")} title={t("ppl.title")} sub={t("ppl.sub")}
        actions={<Button variant="primary" icon={<Plus size={15} />} disabled={!all.length} title={all.length ? undefined : t("ppl.noContracts")} onClick={() => setForm({ key: "", contact: noContact, contracts: [] })}>{t("ppl.new")}</Button>} />
      <ErrorBox error={q.error} />
      {list.length === 0 && hotlines.length === 0 && !q.error && <Card><Empty icon={<Icon size={32} />}>{t("ppl.empty")}</Empty></Card>}
      <div className="grid items-start gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {list.map((p) => (
          <section key={p.key} className="card flex min-w-0 flex-col gap-1.5 p-4">
            <div className="flex items-start justify-between gap-2">
              <h2 className="m-0 min-w-0 break-words text-[15px] font-bold">{p.contact.name || p.contact.role || p.contracts[0].provider || p.contracts[0].name}</h2>
              <Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${p.contact.name}`} icon={<Pencil size={14} />} onClick={() => setForm(p)} />
            </div>
            {p.contact.name && p.contact.role && <div className="text-[13px] text-fg-soft">{distinct(p.contracts.map((c) => c.contact.role)).join(" · ")}</div>}
            {distinct(p.contracts.map((c) => c.contact.phone)).map((v) => <a key={v} className={link} href={tel(v)}><Phone size={14} className="shrink-0" />{v}</a>)}
            {distinct(p.contracts.map((c) => c.contact.email)).map((v) => <a key={v} className={link} href={"mailto:" + encodeURIComponent(v)}><Mail size={14} className="shrink-0" />{v}</a>)}
            <div className="mt-1 flex flex-col gap-1 border-t border-line pt-2">{p.contracts.map((c) => <To key={c.id} c={c} />)}</div>
          </section>
        ))}
      </div>
      {hotlines.length > 0 && <>
        <h2 className="kicker mb-3 mt-7 text-fg-soft">{t("ppl.hotlines")}</h2>
        <div className="grid items-start gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {hotlines.map((h) => (
            <section key={h[0].id} className="card flex min-w-0 flex-col gap-1.5 p-4">
              <h3 className="m-0 text-[15px] font-bold">{h[0].provider || h[0].name}</h3>
              <a className={link} href={tel(h[0].claims_phone)}><Siren size={14} className="shrink-0" />{h[0].claims_phone}</a>
              <div className="mt-1 flex flex-col gap-1 border-t border-line pt-2">{h.map((c) => <To key={c.id} c={c} />)}</div>
            </section>
          ))}
        </div>
      </>}
      {form && <ContactForm person={form} contracts={q.data ?? []} shown={all} onClose={() => setForm(null)} />}
    </>
  );
}

/** One contact for any number of contracts. Ended contracts follow silently. */
function ContactForm({ person, contracts, shown, onClose }: { person: Person; contracts: Contract[]; shown: Contract[]; onClose: () => void }) {
  const qc = useQueryClient();
  const [contact, setContact] = useState<Contact>(person.contact);
  const before = people(contracts).find((p) => p.key === person.key)?.contracts.map((c) => c.id) ?? [];
  const [ids, setIds] = useState(() => new Set(before));
  const save = useMutation({
    mutationFn: () => post("/contacts", { contact, set: [...ids], clear: before.filter((id) => !ids.has(id)) }),
    onSuccess: () => { toast.ok(t("saved")); onClose(); },
    onSettled: () => refresh(qc, "contracts"),
  });
  const rows = [...shown, ...contracts.filter((c) => c.kind === "income" && before.includes(c.id))].sort((a, b) => Number(b.kind === "insurance") - Number(a.kind === "insurance"));
  return (
    <Modal open onClose={onClose} title={t(person.key ? "ppl.editTitle" : "ppl.addTitle")} onSubmit={() => save.mutate()}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" disabled={!ids.size && !before.length} title={ids.size ? undefined : t("ppl.none")} loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <ContactInputs required value={contact} onChange={setContact} />
        <fieldset className="m-0 min-w-0 border-0 p-0 sm:col-span-2">
          <legend className="kicker mb-1 text-fg-soft">{t("ppl.assign")}</legend>
          <p className="m-0 mb-3 text-[12px] text-fg-soft">{t("ppl.assignHint")}</p>
          <div className="flex flex-col gap-2.5">{rows.map((c) => (
            <Check key={c.id} checked={ids.has(c.id)} onChange={(on) => setIds((x) => { const n = new Set(x); if (on) n.add(c.id); else n.delete(c.id); return n; })}
              hint={[tx("cat." + c.category), c.provider, !isEmpty(c.contact) && !before.includes(c.id) && t("ppl.instead", { name: c.contact.name || c.contact.phone || c.contact.email })].filter(Boolean).join(" · ")}>{c.name}</Check>
          ))}</div>
        </fieldset>
      </div>
    </Modal>
  );
}
