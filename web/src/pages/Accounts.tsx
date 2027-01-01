import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { Landmark, ListChecks, Pencil, Plus, Trash2 } from "lucide-react";
import { isOld } from "../lib/accounts";
import { ACCOUNT_TYPES, get, type Account, type Overview } from "../lib/api";
import { cx, day, money, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { useDelete, usePlace, useRecords, useSave } from "../lib/records";
import { WealthChart } from "../components/WealthChart";
import { AllStatements, StatementForm } from "../components/Statements";
import { Badge, Button, Card, Check, DateInput, Empty, ErrorBox, Field, Modal, MoneyInput, PageHeader, Spinner, toast, useConfirm } from "../components/ui";

export function AccountsPage() {
  const { id: space, writable } = usePlace();
  const q = useRecords("accounts");
  const [form, setForm] = useState<Account | null>(null);
  const [statement, setStatement] = useState<Account | null>(null);
  const [all, setAll] = useState(false);
  const [sp, setSp] = useSearchParams();
  const asked = sp.has("update") && !!q.data; // from the monthly reminder
  useEffect(() => { if (asked) { setAll(true); setSp({}, { replace: true }); } }, [asked, setSp]);
  const estimate = useQuery({ queryKey: ["overview"], queryFn: () => get<Overview>("/overview"), enabled: !space }).data?.estimate;
  const confirm = useConfirm();
  const remove = useDelete("accounts", () => toast.ok(t("deleted")));
  if (q.isLoading) return <Spinner />;
  const rows = [...(q.data ?? [])].sort((a, b) => ACCOUNT_TYPES.indexOf(a.type as "other") - ACCOUNT_TYPES.indexOf(b.type as "other"));
  const now = today();
  return (
    <>
      {!space && <PageHeader kicker={t("nav.money")} title={t("acc.title")}
        actions={<>{rows.length > 1 && <Button icon={<ListChecks size={15} />} onClick={() => setAll(true)}>{t("st.all")}</Button>}<Button variant="primary" icon={<Plus size={15} />} onClick={() => setForm({ id: "", type: "checking", name: "", bank: "", iban: "", balance_cents: 0, balance_date: today(), liquid: true, notes: "" })}>{t("acc.new")}</Button></>} />}
      <ErrorBox error={q.error ?? remove.error} />
      <Card pad={false}>
        {rows.length === 0 ? <Empty icon={<Landmark size={32} />}>{t(space ? "con.empty" : "acc.empty")}</Empty> : (
          <div className="scroll-thin overflow-x-auto">
            <table className="data stack">
              <thead><tr><th>{t("name")}</th><th>{t("acc.asOf")}</th><th className="!text-right">{t("acc.balance")}</th><th><span className="sr-only">{t("edit")}</span></th></tr></thead>
              <tbody>
                {rows.map((a) => (
                  <tr key={a.id}>
                    <td><span className="font-medium">{a.name}</span> {a.liquid && <Badge tone="brand">{t("acc.inForecast")}</Badge>}<span className="block text-[12.5px] text-fg-soft">{[tx("acct." + a.type), a.bank].filter(Boolean).join(" · ")}</span>{a.iban && <span className="num block text-[12.5px] text-fg-soft">{a.iban.replace(/(.{4})(?=.)/g, "$1 ")}</span>}</td>
                    <td className="num">{day(a.balance_date)}{isOld(a, now) && <span className="mt-0.5 block"><Badge tone="warn">{t("st.old")}</Badge></span>}</td>
                    <td className={cx("num text-right font-medium", a.balance_cents < 0 && "text-[#c2412a] dark:text-crit")}>{money(a.balance_cents)}{estimate?.account_id === a.id && <span className="block text-[12px] font-normal text-fg-soft">{t("st.estimate", { amount: money(estimate.balance_cents, true) })}</span>}</td>
                    <td className="whitespace-nowrap text-right">
                      {writable && <><Button size="sm" aria-label={`${t("st.new")}: ${a.name}`} onClick={() => setStatement(a)}>{t("st.new")}</Button> <Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${a.name}`} icon={<Pencil size={14} />} onClick={() => setForm(a)} />
                      <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${a.name}`} icon={<Trash2 size={14} />} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: a.name }))) remove.mutate(a.id); }} /></>}
                    </td>
                  </tr>
                ))}
                <tr className="total font-semibold"><td colSpan={2}>{t("acc.net")}</td><td className="num text-right">{money(rows.reduce((s, a) => s + a.balance_cents, 0))}</td><td /></tr>
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <WealthChart accounts={rows} className="mt-5" />
      {rows.length > 0 && <p className="m-0 mt-3 text-[12.5px] text-fg-soft">{t("st.worthHint")}</p>}
      {statement && <StatementForm account={statement} estimate={estimate?.account_id === statement.id ? estimate.balance_cents : undefined} onClose={() => setStatement(null)} />}
      {all && rows.length > 0 && <AllStatements accounts={rows} onClose={() => setAll(false)} />}
      {form && <AccountForm initial={form} onClose={() => setForm(null)} />}
      {confirm.node}
    </>
  );
}

function AccountForm({ initial, onClose }: { initial: Account; onClose: () => void }) {
  const [a, setA] = useState(initial);
  const set = (x: Partial<Account>) => setA((v) => ({ ...v, ...x }));
  const save = useSave("accounts", () => { toast.ok(t("saved")); onClose(); });
  return (
    <Modal open onClose={onClose} title={a.id ? t("acc.edit") : t("acc.title")} onSubmit={() => save.mutate({ value: a })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("name")}><input className="input" autoFocus required maxLength={120} value={a.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <Field label={t("acc.type")}><select className="input" value={a.type} onChange={(e) => set({ type: e.target.value, ...(!a.id && { liquid: e.target.value === "checking" }) })}>{ACCOUNT_TYPES.map((k) => <option key={k} value={k}>{t(`acct.${k}`)}</option>)}</select></Field>
        <Field label={t("acc.bank")}><input className="input" maxLength={120} value={a.bank} onChange={(e) => set({ bank: e.target.value })} /></Field>
        <Field label={`IBAN (${t("optional")})`}><input className="input" maxLength={42} autoComplete="off" spellCheck={false} value={a.iban} onChange={(e) => set({ iban: e.target.value })} /></Field>
        {!a.id && <><Field label={t("acc.balance")} hint={t("acc.balanceHint")}><MoneyInput value={a.balance_cents} onChange={(v) => set({ balance_cents: v })} /></Field>
        <Field label={t("acc.asOf")}><DateInput required value={a.balance_date} onChange={(v) => set({ balance_date: v })} /></Field></>}
        <div className="sm:col-span-2"><Check checked={a.liquid} onChange={(v) => set({ liquid: v })} hint={t("acc.liquidHint")}>{t("acc.liquid")}</Check></div>
        <Field label={t("notes")} className="sm:col-span-2"><textarea className="input" rows={2} maxLength={5000} value={a.notes} onChange={(e) => set({ notes: e.target.value })} /></Field>
      </div>
    </Modal>
  );
}
