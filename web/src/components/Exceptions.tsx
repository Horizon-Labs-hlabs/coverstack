import { useState } from "react";
import { Trash2 } from "lucide-react";
import type { Contract, Exception } from "../lib/api";
import { addMonths, dueDates, money, monthName, nextDue, today } from "../lib/format";
import { t } from "../lib/i18n";
import { useSave } from "../lib/records";
import { Button, ErrorBox, Field, Modal, MoneyInput, toast } from "./ui";

export const exceptionText = (e: Exception) => `${monthName(e.month)}: ${e.amount_cents ? money(e.amount_cents) : t("ex.skipped")}`;

/** Leaves out the payment of one or more months, or gives them another amount. */
export function ExceptionForm({ contract, onClose }: { contract: Contract; onClose: () => void }) {
  const now = today();
  // Some way back, to correct a month that already went differently.
  const months = dueDates(contract, addMonths(now, -12), addMonths(now, 36)).map((d) => d.slice(0, 7));
  const next = nextDue(contract, now)?.slice(0, 7) ?? months[months.length - 1] ?? "";
  const [list, setList] = useState(contract.exceptions ?? []);
  const [from, setFrom] = useState(next);
  const [to, setTo] = useState(next);
  const [mode, setMode] = useState<"" | "skip" | "other">(contract.exceptions?.length ? "" : "skip");
  const [cents, setCents] = useState(0);
  const [note, setNote] = useState("");
  const save = useSave("contracts", () => { toast.ok(t("saved")); onClose(); });
  const submit = () => {
    const picked = mode ? months.filter((m) => m >= from && m <= to) : [];
    const added = picked.map((month) => ({ month, amount_cents: mode === "other" ? cents : 0, note }));
    save.mutate({ value: { ...contract, exceptions: [...list.filter((e) => !picked.includes(e.month)), ...added].sort((a, b) => (a.month < b.month ? -1 : 1)) } });
  };
  const options = (all: string[]) => all.map((m) => <option key={m} value={m}>{monthName(m)}</option>);
  return (
    <Modal open onClose={onClose} title={`${t("ex.title")}: ${contract.name}`} onSubmit={submit}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <ErrorBox error={save.error} />
      <p className="m-0 mb-3.5 text-[13px] text-fg-soft">{t("ex.hint", { amount: money(contract.amount_cents) })}</p>
      {list.length > 0 && <ul className="m-0 mb-4 list-none border-y border-line p-0">{list.map((e) => (
        <li key={e.month} className="flex items-center gap-3 border-b border-line py-1.5 last:border-0"><span className="min-w-0 flex-1"><span className="num block font-medium">{exceptionText(e)}</span>{e.note && <span className="block break-words text-[12.5px] text-fg-soft">{e.note}</span>}</span>
          <Button size="sm" variant="ghost" aria-label={`${t("remove")}: ${monthName(e.month)}`} icon={<Trash2 size={14} />} onClick={() => setList(list.filter((x) => x !== e))} /></li>
      ))}</ul>}
      {!mode ? <Button size="sm" onClick={() => setMode("skip")}>{t("ex.add")}</Button> : (
        <div className="grid gap-3.5 sm:grid-cols-2">
          <Field label={t("ex.from")}><select className="input" value={from} onChange={(e) => { setFrom(e.target.value); setTo(e.target.value); }}>{options(months)}</select></Field>
          <Field label={t("ex.to")}><select className="input" value={to} onChange={(e) => setTo(e.target.value)}>{options(months.filter((m) => m >= from))}</select></Field>
          <Field label={t("ex.what")}><select className="input" value={mode} onChange={(e) => setMode(e.target.value as "skip")}><option value="skip">{t("ex.skip")}</option><option value="other">{t("ex.other")}</option></select></Field>
          {mode === "other" && <Field label={t("ex.amount")}><MoneyInput required value={cents} onChange={setCents} /></Field>}
          <Field label={`${t("ex.note")} (${t("optional")})`} className="sm:col-span-2"><input className="input" maxLength={200} placeholder={t("ex.noteExample")} value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        </div>
      )}
    </Modal>
  );
}
