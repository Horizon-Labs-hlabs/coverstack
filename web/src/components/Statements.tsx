import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { statements, withoutStatement, withStatement } from "../lib/accounts";
import { put, type Account } from "../lib/api";
import { day, money, today } from "../lib/format";
import { t } from "../lib/i18n";
import { refresh, useSave } from "../lib/records";
import { HistoryChart } from "./Charts";
import { Button, DateInput, ErrorBox, Field, Modal, MoneyInput, toast } from "./ui";

/** The next balance of one account, and all earlier ones. */
export function StatementForm({ account, estimate, onClose }: { account: Account; estimate?: number; onClose: () => void }) {
  const [a, setA] = useState(account);
  const [date, setDate] = useState<string | null>(today());
  const [cents, setCents] = useState<number | null>(null);
  const save = useSave("accounts", () => { toast.ok(t("saved")); onClose(); });
  const list = statements(a), changed = a !== account;
  return (
    <Modal open onClose={onClose} title={`${t("st.new")}: ${account.name}`} onSubmit={() => save.mutate({ value: cents !== null && date ? withStatement(a, { date, balance_cents: cents }) : a })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("acc.balance")} hint={estimate === undefined ? t("acc.balanceHint") : t("st.estimate", { amount: money(estimate, true) })}><MoneyInput value={0} required={!changed} onChange={setCents} onEmpty={() => setCents(null)} /></Field>
        <Field label={t("acc.asOf")}><DateInput required value={date} onChange={setDate} /></Field>
      </div>
      <h3 className="kicker mb-2 mt-5 text-fg-soft">{t("st.history")}</h3>
      <HistoryChart points={list.map((s) => ({ date: s.date, v: s.balance_cents }))} label={t("acc.balance")} height={170} />
      <ul className="m-0 mt-2 list-none p-0">{[...list].reverse().map((s) => (
        <li key={s.date} className="flex items-center gap-3 border-b border-line py-1.5 last:border-0"><span className="num flex-1 text-fg-soft">{day(s.date)}</span><span className="num font-medium">{money(s.balance_cents)}</span>
          <Button size="sm" variant="ghost" disabled={list.length < 2} aria-label={`${t("remove")}: ${day(s.date)}`} icon={<Trash2 size={14} />} onClick={() => setA(withoutStatement(a, s.date))} /></li>
      ))}</ul>
    </Modal>
  );
}

/** All balances in one go. What stays empty is not touched. */
export function AllStatements({ accounts, onClose }: { accounts: Account[]; onClose: () => void }) {
  const qc = useQueryClient();
  const [date, setDate] = useState<string | null>(today());
  const [cents, setCents] = useState<Record<string, number>>({});
  const save = useMutation({
    mutationFn: async () => {
      for (const a of accounts) if (a.id in cents && date) {
        const { id, ...body } = withStatement(a, { date, balance_cents: cents[a.id] });
        await put(`/accounts/${id}`, body);
      }
    },
    onSuccess: () => { toast.ok(t("saved")); onClose(); },
    onSettled: () => refresh(qc, "accounts"),
  });
  return (
    <Modal open onClose={onClose} title={t("st.all")} onSubmit={() => save.mutate()}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" disabled={!Object.keys(cents).length} loading={save.isPending}>{t("save")}</Button></>}>
      <ErrorBox error={save.error} />
      <p className="m-0 mb-3 text-[13px] text-fg-soft">{t("st.allHint")}</p>
      <ul className="m-0 list-none p-0">{accounts.map((a) => (
        <li key={a.id} className="grid grid-cols-[minmax(0,1fr)_150px] items-center gap-3 border-t border-line py-2.5">
          <span className="min-w-0"><span className="block truncate font-medium">{a.name}</span><span className="block text-[12px] text-fg-soft">{t("st.last", { amount: money(a.balance_cents), date: day(a.balance_date) })}</span></span>
          <MoneyInput label={`${t("acc.balance")}: ${a.name}`} value={0} onChange={(v) => setCents((x) => ({ ...x, [a.id]: v }))} onEmpty={() => setCents(({ [a.id]: _, ...rest }) => rest)} />
        </li>
      ))}</ul>
      <Field label={t("acc.asOf")} className="mt-2 border-t border-line pt-3"><DateInput required value={date} onChange={setDate} /></Field>
    </Modal>
  );
}
