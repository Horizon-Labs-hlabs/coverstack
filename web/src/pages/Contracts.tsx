import { useState } from "react";
import { useSearchParams } from "react-router";
import { Pencil, Plus, ReceiptText, Trash2 } from "lucide-react";
import type { Contract, Kind } from "../lib/api";
import { day, money, nextDue, perYear, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { isEnded, newContract, useDelete, useRecords } from "../lib/records";
import { ContractForm } from "../components/ContractForm";
import { Badge, Button, Card, Empty, ErrorBox, PageHeader, Spinner, Tabs, toast, useConfirm } from "../components/ui";

const TABS = ["income", "expense", "saving"] as const;

export function ContractsPage() {
  const q = useRecords("contracts");
  const [sp, setSp] = useSearchParams();
  const tab: Kind = TABS.find((x) => x === sp.get("tab")) ?? "expense";
  const [form, setForm] = useState<Contract | null>(null);
  const confirm = useConfirm();
  const remove = useDelete("contracts", () => toast.ok(t("deleted")));
  if (q.isLoading) return <Spinner />;
  const now = today();
  const all = q.data ?? [];
  const rows = all.filter((c) => c.kind === tab).sort((a, b) => Number(isEnded(a, now)) - Number(isEnded(b, now)) || perYear(b) - perYear(a));
  const year = rows.filter((c) => !isEnded(c, now) && c.interval > 0).reduce((a, c) => a + perYear(c), 0);
  return (
    <>
      <PageHeader kicker={t("nav.money")} title={t("con.title")} actions={<Button variant="primary" icon={<Plus size={15} />} onClick={() => setForm(newContract(tab))}>{t(`add.${tab}`)}</Button>} />
      <Tabs value={tab} onChange={(v) => setSp({ tab: v }, { replace: true })} tabs={TABS.map((id) => ({ id, label: t(`kind.${id}`), count: all.filter((c) => c.kind === id).length }))} />
      <ErrorBox error={q.error ?? remove.error} />
      <Card pad={false}>
        {rows.length === 0 ? <Empty icon={<ReceiptText size={32} />}>{t("con.empty")}</Empty> : (
          <div className="scroll-thin overflow-x-auto">
            <table className="data">
              <thead><tr><th>{t("name")}</th><th>{t("category")}</th><th>{t("c.interval")}</th><th>{t("c.next")}</th><th className="!text-right">{t("amount")}</th><th><span className="sr-only">{t("edit")}</span></th></tr></thead>
              <tbody>{rows.map((c) => (
                <tr key={c.id} className={isEnded(c, now) ? "opacity-60" : ""}>
                  <td><span className="font-medium">{c.name}</span>{c.provider && <span className="block text-[12.5px] text-fg-soft">{c.provider}</span>}</td>
                  <td>{tx("cat." + c.category)}</td>
                  <td className="whitespace-nowrap">{t(`interval.${c.interval}` as "interval.1")}</td>
                  <td className="num">{isEnded(c, now) ? <Badge>{t("c.ended")}</Badge> : <>{day(nextDue(c, now))}{c.end_date && <span className="block text-[12px] text-fg-soft">{t("c.endsOn", { date: day(c.end_date) })}</span>}</>}</td>
                  <td className="num text-right font-medium">{money(c.amount_cents)}</td>
                  <td className="whitespace-nowrap text-right">
                    <Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${c.name}`} icon={<Pencil size={14} />} onClick={() => setForm(c)} />
                    <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${c.name}`} icon={<Trash2 size={14} />} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: c.name }))) remove.mutate(c.id); }} />
                  </td>
                </tr>))}</tbody>
            </table>
            <div className="flex flex-wrap justify-end gap-x-5 border-t border-line px-4 py-3 text-fg-soft"><span>{t("c.perMonth", { amount: money(Math.round(year / 12)) })}</span><b className="text-fg">{t("c.perYear", { amount: money(year) })}</b></div>
          </div>
        )}
      </Card>
      {form && <ContractForm initial={form} onClose={() => setForm(null)} />}
      {confirm.node}
    </>
  );
}
