import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { Pencil, Plus, ReceiptText, Trash2 } from "lucide-react";
import type { Contract, Kind } from "../lib/api";
import { day, money, nextDue, perYear, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { isEnded, newContract, useDelete, usePlace, useRecords } from "../lib/records";
import { isPension, savings } from "../lib/insurance";
import { DocAnchor } from "../components/DocLinks";
import { ExceptionForm, exceptionText } from "../components/Exceptions";
import { ContractForm } from "../components/ContractForm";
import { Badge, Button, Card, Empty, ErrorBox, PageHeader, Spinner, Tabs, toast, useConfirm } from "../components/ui";

const TABS = ["income", "expense", "saving"] as const;

export function ContractsPage() {
  const q = useRecords("contracts");
  const [sp, setSp] = useSearchParams();
  const tab: Kind = TABS.find((x) => x === sp.get("tab")) ?? "expense";
  const [add, setAdd] = useState<Contract | null>(null);
  return (
    <>
      <PageHeader kicker={t("nav.money")} title={t("con.title")} actions={<>{tab === "income" && <Button icon={<Plus size={15} />} onClick={() => setAdd({ ...newContract("income"), category: "bonus", interval: 0 })}>{t("add.once")}</Button>}<Button variant="primary" icon={<Plus size={15} />} onClick={() => setAdd(newContract(tab))}>{t(`add.${tab}`)}</Button></>} />
      <Tabs value={tab} onChange={(v) => setSp({ tab: v }, { replace: true })} tabs={TABS.map((id) => ({ id, label: t(`kind.${id}`), count: id === "saving" ? q.data && savings(q.data).length : q.data?.filter((c) => c.kind === id).length }))} />
      <ContractTable kinds={[tab]} />
      {add && <ContractForm initial={add} onClose={() => setAdd(null)} />}
    </>
  );
}

/** A single payment in the past. An insurance paid once may well go on. */
const isDone = (c: Contract, now: string) => c.kind !== "insurance" && c.interval === 0 && !!c.first_due && c.first_due < now;

const sub = (c: Contract) => [tx("cat." + c.category), c.provider, isPension(c) && c.details?.pension_type && tx("o.pension_type." + c.details.pension_type)].filter(Boolean).join(" · ");

/** The contracts of the current place. Insurance and investments have a page of their own with details and documents. */
export function ContractTable({ kinds, payer }: { kinds: readonly Kind[]; payer?: (id: string) => string }) {
  const { base, writable } = usePlace();
  const q = useRecords("contracts");
  const [form, setForm] = useState<Contract | null>(null);
  const [except, setExcept] = useState<Contract | null>(null);
  const confirm = useConfirm();
  const remove = useDelete("contracts", () => toast.ok(t("deleted")));
  if (q.isLoading) return <Spinner />;
  const now = today();
  const over = (c: Contract) => isEnded(c, now) || isDone(c, now);
  // Without the insurances in the list, the pension plans inside combined ones would be missing.
  const plans = kinds.includes("saving") && !kinds.includes("insurance") ? savings((q.data ?? []).filter((c) => c.kind === "insurance")).map((x) => x.policy) : [];
  const inside = (c: Contract) => plans.includes(c);
  const rows = [...(q.data ?? []).filter((c) => kinds.includes(c.kind)), ...plans].sort((a, b) => Number(over(a)) - Number(over(b)) || perYear(b) - perYear(a));
  const year = rows.filter((c) => !isEnded(c, now) && c.interval > 0).reduce((a, c) => a + (c.kind === "income" && kinds.length > 1 ? -1 : 1) * perYear(c), 0);
  return (
    <>
      <ErrorBox error={q.error ?? remove.error} />
      <Card pad={false}>
        {rows.length === 0 ? <Empty icon={<ReceiptText size={32} />}>{t("con.empty")}</Empty> : (
          <div className="scroll-thin overflow-x-auto">
            <table className="data stack">
              <thead><tr><th>{t("name")}</th><th>{t("c.next")}</th><th className="!text-right">{t("amount")}</th><th><span className="sr-only">{t("edit")}</span></th></tr></thead>
              <tbody>{rows.map((c, i) => (
                <tr key={inside(c) ? c.id + i : c.id} className={over(c) ? "opacity-60" : ""}>
                  <td>{c.kind === "insurance" || c.kind === "saving" ? <Link to={`${base || (c.kind === "saving" && !inside(c) ? "/contracts" : "/insurance")}/${c.id}`} className="font-medium text-brand-deep dark:text-brand-lite">{c.name}</Link> : <span className="font-medium">{c.name}</span>}{inside(c) && <> <Badge>{t("cat.combi")}</Badge></>}{payer?.(c.paid_by) && <> <Badge>{t("hh.paidByName", { name: payer(c.paid_by) })}</Badge></>}<span className="block text-[12.5px] text-fg-soft">{sub(c)}</span>{!!c.links?.length && <span className="mt-0.5 flex flex-wrap gap-x-3 text-[12.5px]">{c.links.map((l, i) => <DocAnchor key={i} link={l} />)}</span>}</td>
                  <td className="num">{isEnded(c, now) ? <Badge>{t("c.ended")}</Badge> : isDone(c, now) ? <>{day(c.first_due)} <Badge>{t("ex.done")}</Badge></> : <>{day(nextDue(c, now))}{c.end_date && <span className="block text-[12px] text-fg-soft">{t("c.endsOn", { date: day(c.end_date) })}</span>}{c.exceptions?.filter((e) => e.month >= now.slice(0, 7)).slice(0, 3).map((e) => <span key={e.month} className="block text-[12px] text-[#8a5f00] dark:text-warn">{exceptionText(e)}</span>)}</>}</td>
                  <td className="num text-right font-medium">{c.kind === "income" && kinds.length > 1 && "+"}{money(c.amount_cents)}<span className="block text-[12px] font-normal text-fg-soft">{t(`interval.${c.interval}` as "interval.1")}</span></td>
                  <td className="whitespace-nowrap text-right">
                    {writable && !inside(c) && <>{c.interval > 0 && !isEnded(c, now) && <><Button size="sm" aria-label={`${t("ex.title")}: ${c.name}`} onClick={() => setExcept(c)}>{t("ex.title")}</Button> </>}<Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${c.name}`} icon={<Pencil size={14} />} onClick={() => setForm(c)} />
                    <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${c.name}`} icon={<Trash2 size={14} />} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: c.name }))) remove.mutate(c.id); }} /></>}
                  </td>
                </tr>))}</tbody>
            </table>
            <div className="flex flex-wrap justify-end gap-x-5 border-t border-line px-4 py-3 text-fg-soft"><span>{t("c.perMonth", { amount: money(Math.round(year / 12)) })}</span><b className="text-fg">{t("c.perYear", { amount: money(year) })}</b></div>
          </div>
        )}
      </Card>
      {form && <ContractForm initial={form} onClose={() => setForm(null)} />}
      {except && <ExceptionForm contract={except} onClose={() => setExcept(null)} />}
      {confirm.node}
    </>
  );
}
