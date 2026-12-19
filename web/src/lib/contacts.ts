import type { Contact, Contract } from "./api";

/** A person and every contract they look after. */
export interface Person { key: string; contact: Contact; contracts: Contract[] }

const FIELDS = ["name", "role", "phone", "email"] as const;
export const isEmpty = (c: Contact) => FIELDS.every((f) => !c[f]);
export const same = (a: Contact, b: Contact) => FIELDS.every((f) => a[f] === b[f]);

/**
 * Contacts are stored in the contracts. The same name means the same person,
 * whatever the insurer; gaps are filled from the other contracts.
 */
export function people(contracts: Contract[]): Person[] {
  const found = new Map<string, Person>();
  for (const c of contracts) {
    if (isEmpty(c.contact)) continue;
    const key = c.contact.name.trim().toLowerCase() || [c.contact.role, c.contact.phone, c.contact.email].join("\n");
    const p = found.get(key);
    if (!p) found.set(key, { key, contact: { ...c.contact, name: c.contact.name.trim() }, contracts: [c] });
    else {
      p.contracts.push(c);
      for (const f of FIELDS) p.contact[f] ||= c.contact[f];
    }
  }
  return [...found.values()].sort((a, b) => a.contact.name.localeCompare(b.contact.name));
}
