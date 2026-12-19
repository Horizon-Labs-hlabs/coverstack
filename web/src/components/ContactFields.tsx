import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { get, type Contact, type Contract } from "../lib/api";
import { people, same } from "../lib/contacts";
import { t } from "../lib/i18n";
import { noContact, usePlace, useRecords } from "../lib/records";
import { Field } from "./ui";

export function ContactInputs({ value, onChange, required }: { value: Contact; onChange: (c: Contact) => void; required?: boolean }) {
  const set = (p: Partial<Contact>) => onChange({ ...value, ...p });
  return <>
    <Field label={t("c.contactName")}><input className="input" required={required} maxLength={120} value={value.name} onChange={(e) => set({ name: e.target.value })} /></Field>
    <Field label={t("c.contactRole")}><input className="input" maxLength={120} value={value.role} onChange={(e) => set({ role: e.target.value })} /></Field>
    <Field label={t("c.phone")}><input className="input" type="tel" maxLength={40} value={value.phone} onChange={(e) => set({ phone: e.target.value })} /></Field>
    <Field label={t("c.email")}><input className="input" type="email" maxLength={200} value={value.email} onChange={(e) => set({ email: e.target.value })} /></Field>
  </>;
}

/**
 * The contact of a contract: somebody who is already known, or a new one. A
 * person other contracts share is not edited here, so the copies stay equal.
 */
export function ContactFields({ contract, value, onChange }: { contract: string; value: Contact; onChange: (c: Contact) => void }) {
  const place = usePlace();
  const here = useRecords("contracts").data ?? [];
  const own = useQuery({ queryKey: ["contracts", ""], queryFn: () => get<Contract[]>("/contracts"), enabled: !!place.id }).data ?? [];
  const known = people([...here, ...(place.id ? own : [])].filter((c) => c.id !== contract)).filter((p) => p.contact.name);
  const [manual, setManual] = useState(false);
  const chosen = manual ? undefined : known.find((p) => same(p.contact, value));
  return <>
    {known.length > 0 && <Field className="sm:col-span-2" label={t("ppl.pick")} hint={chosen && (chosen.contracts.length === 1 ? t("ppl.usedInOne") : t("ppl.usedIn", { n: chosen.contracts.length }))}>
      <select className="input" value={chosen?.key ?? ""} onChange={(e) => {
        const p = known.find((x) => x.key === e.target.value);
        setManual(!p);
        onChange(p ? p.contact : noContact);
      }}>
        <option value="">{t("ppl.manual")}</option>
        {known.map((p) => <option key={p.key} value={p.key}>{[p.contact.name, p.contact.role].filter(Boolean).join(" · ")}</option>)}
      </select>
    </Field>}
    {chosen ? <p className="m-0 break-words text-[13.5px] sm:col-span-2">{[value.phone, value.email].filter(Boolean).join(" · ")}</p> : <ContactInputs value={value} onChange={(c) => { setManual(true); onChange(c); }} />}
  </>;
}
