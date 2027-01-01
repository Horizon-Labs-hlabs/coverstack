import { useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ArrowRight, ChevronLeft, ChevronRight, HousePlus, Pencil, Plus, Trash2, UserRoundPlus } from "lucide-react";
import { BUDGET_TYPES, del, get, patch, post, type Budget, type Kind, type SharedMonth, type Space, type Spending } from "../lib/api";
import { useAuth } from "../lib/auth";
import { addMonths, cx, dayShort, money, monthName, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { newContract, PlaceCtx, refresh, useDelete, usePlace, useRecords, useSave, useSpaces } from "../lib/records";
import { PaidBy } from "../components/Belongs";
import { BookingList } from "../components/BookingList";
import { ContractForm } from "../components/ContractForm";
import { Badge, Button, Card, DateInput, Empty, ErrorBox, Field, Modal, MoneyInput, PageHeader, Spinner, Stat, Tabs, toast, useConfirm } from "../components/ui";
import { ContractTable } from "./Contracts";
import { InsuranceDetailPage } from "./Insurance";
import { PlansPage } from "./Plans";
import { ShareDialog, useRemoveMember } from "./Sharing";

export function HouseholdsPage() {
  const me = useAuth().me!;
  const qc = useQueryClient();
  const nav = useNavigate();
  const q = useSpaces();
  const [name, setName] = useState<string | null>(null);
  const create = useMutation({ mutationFn: () => post<{ id: string }>("/spaces", { name }), onSuccess: async (r) => { await qc.invalidateQueries({ queryKey: ["spaces"] }); nav("/household/" + r.id + "?tab=members"); } });
  const accept = useMutation({ mutationFn: (id: string) => post(`/spaces/${id}/accept`), onSuccess: (_, id) => { refresh(qc, "spaces"); nav("/household/" + id); }, onError: toast.err });
  const decline = useRemoveMember();
  if (q.isLoading) return <Spinner />;
  const all = (q.data ?? []).filter((s) => s.area === "shared");
  return (
    <>
      <PageHeader kicker={t("nav.together")} title={t("hh.title")} sub={t("hh.sub")} actions={<Button variant="primary" icon={<Plus size={15} />} onClick={() => setName("")}>{t("hh.new")}</Button>} />
      <ErrorBox error={q.error} />
      {all.filter((s) => !s.accepted).map((s) => (
        <div key={s.id} role="status" className="mb-4 flex flex-wrap items-center gap-3 rounded-lg border border-brand/40 bg-brand/10 px-4 py-3">
          <span className="min-w-[200px] flex-1"><b>{t("hh.invite", { owner: s.owner, name: s.name })}</b><span className="block text-[13px] text-fg-soft">{t("hh.inviteText")}</span></span>
          <Button loading={decline.isPending} onClick={() => decline.mutate({ space: s.id, user: me.id })}>{t("hh.decline")}</Button>
          <Button variant="primary" loading={accept.isPending} onClick={() => accept.mutate(s.id)}>{t("hh.accept")}</Button>
        </div>
      ))}
      {all.length === 0 && !q.error && <Card><Empty icon={<HousePlus size={34} />}>{t("hh.empty")}</Empty></Card>}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {all.filter((s) => s.accepted).map((s) => (
          <Link key={s.id} to={s.id} className="card flex flex-col gap-2 p-4 transition-colors hover:border-brand">
            <span className="font-head text-[16px] font-bold">{s.name}</span>
            <span className="text-[13px] text-fg-soft">{s.members.filter((m) => m.accepted).map((m) => m.username).join(", ")}</span>
          </Link>
        ))}
      </div>
      <Modal open={name !== null} onClose={() => setName(null)} title={t("hh.new")} onSubmit={() => create.mutate()} footer={<><Button onClick={() => setName(null)}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={create.isPending}>{t("save")}</Button></>}>
        <div className="flex flex-col gap-4"><ErrorBox error={create.error} /><Field label={t("name")} hint={t("hh.nameHint")}><input className="input" required maxLength={80} value={name ?? ""} onChange={(e) => setName(e.target.value)} /></Field></div>
      </Modal>
    </>
  );
}

const TABS = ["month", "costs", "plans", "members"] as const;
const KINDS: readonly Kind[] = ["expense", "insurance", "saving", "income"];

export function HouseholdPage() {
  const { space, id } = useParams();
  const [sp, setSp] = useSearchParams();
  const tab = TABS.find((x) => x === sp.get("tab")) ?? "month";
  const q = useSpaces();
  const [add, setAdd] = useState<Kind | null>(null);
  if (q.isLoading) return <Spinner />;
  const s = q.data?.find((x) => x.id === space && x.area === "shared" && x.accepted);
  if (!s) return <Card><Empty>{q.error ? <ErrorBox error={q.error} /> : t("hh.gone")}</Empty></Card>;
  const name = (u: string) => s.members.find((m) => m.user_id === u)?.username ?? t("hh.former");
  return (
    <PlaceCtx.Provider value={{ id: s.id, base: "/household/" + s.id, writable: true }}>
      {id ? <InsuranceDetailPage /> : <>
        <Link to="/household" className="mb-3 inline-flex items-center gap-1 text-[12.5px] text-fg-soft hover:text-fg"><ArrowLeft size={14} /> {t("nav.household")}</Link>
        <PageHeader kicker={t("hh.title")} title={s.name} sub={s.members.filter((m) => m.accepted).map((m) => m.username).join(", ")} />
        <Tabs value={tab} onChange={(v) => setSp({ tab: v }, { replace: true })} tabs={TABS.map((x) => ({ id: x, label: t(`hh.tab.${x}`) }))} />
        {tab === "month" && <MonthTab space={s} name={name} />}
        {tab === "costs" && <>
          <div className="mb-4 flex flex-wrap justify-end gap-2">{(["income", "insurance", "expense"] as const).map((k) => <Button key={k} variant={k === "expense" ? "primary" : "secondary"} icon={<Plus size={15} />} onClick={() => setAdd(k)}>{t(`add.${k}`)}</Button>)}</div>
          <ContractTable kinds={KINDS} payer={(u) => (u ? name(u) : "")} />
        </>}
        {tab === "plans" && <PlansPage />}
        {tab === "members" && <Members key={s.members.map((m) => m.user_id + m.accepted).join()} space={s} />}
        {add && <ContractForm initial={newContract(add)} onClose={() => setAdd(null)} />}
      </>}
    </PlaceCtx.Provider>
  );
}

function MonthTab({ space, name }: { space: Space; name: (id: string) => string }) {
  const me = useAuth().me!;
  const [month, setMonth] = useState(today().slice(0, 7));
  const q = useQuery({ queryKey: ["month", space.id, month], queryFn: () => get<SharedMonth>(`/spaces/${space.id}/month?month=${month}`), placeholderData: (p) => p });
  const budgets = useRecords("budgets"), spendings = useRecords("spendings");
  const [budget, setBudget] = useState<Budget | null>(null);
  const [spend, setSpend] = useState<Spending | null>(null);
  const confirm = useConfirm();
  const rmBudget = useDelete("budgets", () => toast.ok(t("deleted"))), rmSpend = useDelete("spendings", () => toast.ok(t("deleted")));
  if (q.isLoading || budgets.isLoading || spendings.isLoading) return <Spinner />;
  const error = q.error ?? budgets.error ?? spendings.error;
  if (!q.data) return <ErrorBox error={error} />;
  const m = q.data, mine = m.members.find((x) => x.user_id === me.id);
  const step = (n: number) => setMonth(addMonths(month + "-01", n).slice(0, 7));
  const spent = (spendings.data ?? []).filter((x) => x.date?.startsWith(month)).sort((a, b) => (b.date ?? "").localeCompare(a.date ?? ""));
  const newSpending = (budget_id: string) => setSpend({ id: "", budget_id, title: "", amount_cents: 0, date: today().startsWith(month) ? today() : month + "-01", paid_by: me.id });
  const open = (mine?.paid ?? 0) - (mine?.owes ?? 0);
  return (
    <>
      <ErrorBox error={error ?? rmBudget.error ?? rmSpend.error} />
      <div className="mb-4 flex items-center gap-1">
        <Button size="sm" variant="ghost" aria-label={t("hh.prev")} icon={<ChevronLeft size={17} />} onClick={() => step(-1)} />
        <h2 className="m-0 min-w-[160px] text-center text-[16px] font-bold" aria-live="polite">{monthName(month)}</h2>
        <Button size="sm" variant="ghost" aria-label={t("hh.next")} icon={<ChevronRight size={17} />} onClick={() => step(1)} />
      </div>
      <div className="mb-5 grid gap-3 max-sm:grid-cols-2 max-sm:gap-2.5 max-sm:[&>*:last-child:nth-child(odd)]:col-span-2 sm:grid-cols-3">
        <Stat label={t("hh.cost")} value={money(m.cost)} sub={t("hh.costSub")} />
        <Stat label={t("hh.part")} value={money(mine?.part ?? 0)} sub={t("hh.partSub")} />
        <Stat label={t("hh.balance")} value={(open > 0 ? "+" : "") + money(open)} sub={t(open > 0 ? "hh.balanceGet" : open < 0 ? "hh.balanceGive" : "hh.balanceEven")} />
      </div>
      <div className="grid items-start gap-5 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-5">
          <Card title={t("hh.budgets")} pad={false} actions={<Button size="sm" icon={<Plus size={14} />} onClick={() => setBudget({ id: "", name: "", category: "groceries", amount_cents: 0, start: month + "-01", end: null, notes: "" })}>{t("hh.budget")}</Button>}>
            {m.budgets.length === 0 ? <Empty>{t("hh.noBudgets")}</Empty> : m.budgets.map((x) => {
              const b = budgets.data?.find((y) => y.id === x.id);
              return b && <BudgetRow key={x.id} budget={b} spent={x.spent_cents} onSpend={() => newSpending(b.id)} onEdit={() => setBudget(b)}
                onDelete={async () => { if (await confirm.ask(t("confirm.delete", { name: b.name }))) rmBudget.mutate(b.id); }} />;
            })}
          </Card>
          <Card title={t("hh.spendings")} pad={false} actions={<Button size="sm" icon={<Plus size={14} />} onClick={() => newSpending("")}>{t("hh.spending")}</Button>}>
            {spent.length === 0 ? <Empty>{t("hh.noSpendings")}</Empty> : spent.map((x) => (
              <div key={x.id} className="flex items-center gap-3 border-b border-line px-4 py-2 last:border-0">
                <span className="num w-[58px] shrink-0 text-[12.5px] text-fg-soft">{dayShort(x.date!)}</span>
                <span className="min-w-0 flex-1"><span className="block break-words font-medium">{x.title}</span><span className="block truncate text-[12px] text-fg-soft">{[budgets.data?.find((b) => b.id === x.budget_id)?.name, x.paid_by && t("hh.paidByName", { name: name(x.paid_by) })].filter(Boolean).join(" · ")}</span></span>
                <span className="num">{money(x.amount_cents)}</span>
                <span className="flex shrink-0"><Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${x.title}`} icon={<Pencil size={14} />} onClick={() => setSpend(x)} />
                  <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${x.title}`} icon={<Trash2 size={14} />} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: x.title }))) rmSpend.mutate(x.id); }} /></span>
              </div>
            ))}
          </Card>
        </div>
        <div className="flex min-w-0 flex-col gap-5">
          <Card title={t("hh.settle")}>
            {m.transfers.length === 0 ? <p className="m-0 text-fg-soft">{t("hh.even")}</p> : <ul className="m-0 flex list-none flex-col gap-2 p-0">{m.transfers.map((x, i) => (
              <li key={i} className="flex items-center gap-2"><span className="font-medium">{name(x.from)}</span><ArrowRight size={15} className="text-fg-soft" aria-label={t("hh.pays")} /><span className="font-medium">{name(x.to)}</span><b className="num ml-auto">{money(x.amount_cents)}</b></li>))}</ul>}
            <div className="scroll-thin -mx-4 -mb-4 mt-4 overflow-x-auto border-t border-line">
              <table className="data"><thead><tr><th>{t("hh.member")}</th><th className="!text-right">{t("hh.paid")}</th><th className="!text-right">{t("hh.owes")}</th></tr></thead>
                <tbody>{m.members.map((x) => <tr key={x.user_id}><td>{name(x.user_id)}</td><td className="num text-right">{money(x.paid)}</td><td className="num text-right">{money(x.owes)}</td></tr>)}</tbody></table>
            </div>
          </Card>
          <Card title={t("hh.bookings")} pad={false}>{m.bookings.length ? <BookingList items={m.bookings} to="?tab=costs" /> : <Empty>{t("fc.empty")}</Empty>}</Card>
        </div>
      </div>
      {budget && <BudgetForm initial={budget} onClose={() => setBudget(null)} />}
      {spend && <SpendingForm initial={spend} space={space} budgets={budgets.data ?? []} onClose={() => setSpend(null)} />}
      {confirm.node}
    </>
  );
}

function BudgetRow({ budget: b, spent, onSpend, onEdit, onDelete }: { budget: Budget; spent: number; onSpend: () => void; onEdit: () => void; onDelete: () => void }) {
  const left = b.amount_cents - spent, share = Math.min(100, (spent / b.amount_cents) * 100);
  return (
    <div className="border-b border-line px-4 py-3 last:border-0">
      <div className="flex items-center gap-2">
        <span className="min-w-0 flex-1 break-words font-medium">{b.name} <span className="font-normal text-fg-soft">· {tx("bud." + b.category)}</span></span>
        <Button size="sm" variant="ghost" aria-label={`${t("hh.spending")}: ${b.name}`} title={t("hh.spending")} icon={<Plus size={15} />} onClick={onSpend} />
        <Button size="sm" variant="ghost" aria-label={`${t("edit")}: ${b.name}`} icon={<Pencil size={14} />} onClick={onEdit} />
        <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${b.name}`} icon={<Trash2 size={14} />} onClick={onDelete} />
      </div>
      <svg className="my-1.5 block h-2 w-full" role="meter" aria-label={b.name} aria-valuemin={0} aria-valuemax={b.amount_cents / 100} aria-valuenow={spent / 100} aria-valuetext={t("hh.of", { spent: money(spent), amount: money(b.amount_cents) })}>
        <rect width="100%" height="8" rx="4" fill="var(--line)" />{spent > 0 && <rect width={`${Math.max(share, 1.5)}%`} height="8" rx="4" fill={left < 0 ? "var(--color-crit)" : "var(--c-expense)"} />}
      </svg>
      <div className="flex justify-between gap-3 text-[12.5px]"><span className="text-fg-soft">{t("hh.of", { spent: money(spent), amount: money(b.amount_cents) })}</span><span className={cx("num", left < 0 && "font-semibold text-[#c2412a] dark:text-crit")}>{left < 0 ? t("hh.over", { amount: money(-left) }) : t("hh.left", { amount: money(left) })}</span></div>
    </div>
  );
}

function BudgetForm({ initial, onClose }: { initial: Budget; onClose: () => void }) {
  const [b, setB] = useState(initial);
  const set = (x: Partial<Budget>) => setB((v) => ({ ...v, ...x }));
  const save = useSave("budgets", () => { toast.ok(t("saved")); onClose(); });
  return (
    <Modal open onClose={onClose} title={t(b.id ? "form.edit" : "form.add", { what: t("hh.budget") })} onSubmit={() => save.mutate({ value: b })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("name")}><input className="input" required maxLength={120} value={b.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <Field label={t("category")}><select className="input" value={b.category} onChange={(e) => set({ category: e.target.value })}>{BUDGET_TYPES.map((k) => <option key={k} value={k}>{tx("bud." + k)}</option>)}</select></Field>
        <Field label={t("hh.perMonth")} className="sm:col-span-2" hint={t("hh.budgetHint")}><MoneyInput required value={b.amount_cents} onChange={(v) => set({ amount_cents: v })} /></Field>
        <Field label={t("hh.from")}><DateInput required value={b.start} onChange={(v) => set({ start: v })} /></Field>
        <Field label={`${t("hh.until")} (${t("optional")})`}><DateInput value={b.end} onChange={(v) => set({ end: v })} /></Field>
      </div>
    </Modal>
  );
}

function SpendingForm({ initial, space, budgets, onClose }: { initial: Spending; space: Space; budgets: Budget[]; onClose: () => void }) {
  const [x, setX] = useState(initial);
  const set = (p: Partial<Spending>) => setX((v) => ({ ...v, ...p }));
  const save = useSave("spendings", () => { toast.ok(t("saved")); onClose(); });
  const payer = space.members.some((m) => m.accepted && m.user_id === x.paid_by) ? x.paid_by : "";
  return (
    <Modal open onClose={onClose} title={t(x.id ? "form.edit" : "form.add", { what: t("hh.spending") })} onSubmit={() => save.mutate({ value: { ...x, paid_by: payer } })}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" loading={save.isPending}>{t("save")}</Button></>}>
      <div className="grid gap-3.5 sm:grid-cols-2">
        <div className="sm:col-span-2"><ErrorBox error={save.error} /></div>
        <Field label={t("hh.what")}><input className="input" required maxLength={200} value={x.title} onChange={(e) => set({ title: e.target.value })} /></Field>
        <Field label={t("amount")}><MoneyInput required value={x.amount_cents} onChange={(v) => set({ amount_cents: v })} /></Field>
        <Field label={t("date")}><DateInput required value={x.date} onChange={(v) => set({ date: v })} /></Field>
        <Field label={t("hh.budget")}><select className="input" value={budgets.some((b) => b.id === x.budget_id) ? x.budget_id : ""} onChange={(e) => set({ budget_id: e.target.value })}><option value="">{t("hh.noBudget")}</option>{budgets.map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}</select></Field>
        <div className="sm:col-span-2"><PaidBy members={space.members} value={payer} onChange={(v) => set({ paid_by: v })} /></div>
      </div>
    </Modal>
  );
}

function Members({ space: s }: { space: Space }) {
  const me = useAuth().me!;
  const place = usePlace();
  const qc = useQueryClient();
  const nav = useNavigate();
  const confirm = useConfirm();
  const [invite, setInvite] = useState(false);
  const [name, setName] = useState(s.name);
  const joined = s.members.filter((m) => m.accepted);
  const total = joined.reduce((a, m) => a + m.weight, 0) || 1;
  const percent = (w: number) => Math.round((w * 1000) / total) / 10;
  // Percentages rounded to whole numbers would not add up for thirds, so equal parts stay equal weights.
  const [parts, setParts] = useState<Record<string, number>>(() => Object.fromEntries(joined.map((m) => [m.user_id, m.weight])));
  const sum = Object.values(parts).reduce((a, b) => a + b, 0);
  const save = useMutation({ mutationFn: () => patch(`/spaces/${place.id}`, { name, weights: parts }), onSuccess: () => toast.ok(t("saved")), onSettled: () => refresh(qc, "spaces") });
  const remove = useRemoveMember();
  const leave = useRemoveMember(() => nav("/household"));
  const destroy = useMutation({ mutationFn: () => del(`/spaces/${place.id}`), onSuccess: () => { refresh(qc, "spaces"); nav("/household"); }, onError: toast.err });
  return (
    <div className="grid items-start gap-5 lg:grid-cols-[3fr_2fr]">
      <Card title={t("hh.tab.members")} pad={false} actions={s.own && <Button size="sm" icon={<UserRoundPlus size={14} />} onClick={() => setInvite(true)}>{t("hh.add")}</Button>}>
        {s.members.map((m) => (
          <div key={m.user_id} className="flex items-center gap-3 border-b border-line px-4 py-2.5 last:border-0">
            <span className="min-w-0 flex-1 truncate font-medium">{m.username} {m.user_id === s.owner_id && <Badge>{t("hh.owner")}</Badge>} {!m.accepted && <Badge tone="warn">{t("hh.pending")}</Badge>}</span>
            {m.accepted && <span className="num text-fg-soft">{percent(m.weight).toLocaleString()} %</span>}
            {s.own && m.user_id !== me.id && <Button size="sm" variant="ghost" aria-label={`${t("remove")}: ${m.username}`} icon={<Trash2 size={14} />}
              onClick={async () => { if (await confirm.ask(t("hh.removeAsk", { name: m.username }), t("remove"))) remove.mutate({ space: s.id, user: m.user_id }); }} />}
          </div>
        ))}
      </Card>
      <div className="flex min-w-0 flex-col gap-5">
        {s.own ? (
          <Card title={t("hh.settings")}>
            <form className="flex flex-col gap-3.5" onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
              <ErrorBox error={save.error} />
              <Field label={t("name")}><input className="input" required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} /></Field>
              {joined.length > 1 && <>
                <div><div className="text-[12.5px] font-semibold">{t("hh.split")}</div><p className="m-0 text-[12.5px] text-fg-soft">{t("hh.splitHint")}</p></div>
                {joined.map((m) => (
                  <label key={m.user_id} className="flex items-center gap-3"><span className="min-w-0 flex-1 truncate">{m.username}</span>
                    <input type="number" className="input num !w-[84px] text-right" min={0} max={1000} required value={parts[m.user_id] ?? 0} onChange={(e) => setParts((x) => ({ ...x, [m.user_id]: Math.min(1000, Math.max(0, Math.trunc(Number(e.target.value) || 0))) }))} />
                    <span className="num w-[58px] text-right text-fg-soft">{sum ? (Math.round(((parts[m.user_id] ?? 0) * 1000) / sum) / 10).toLocaleString() : 0} %</span></label>
                ))}
              </>}
              <Button type="submit" variant="primary" className="self-start" disabled={!sum} loading={save.isPending}>{t("save")}</Button>
            </form>
          </Card>
        ) : null}
        <Card title={t(s.own ? "hh.delete" : "hh.leave")}>
          <div className="flex flex-col items-start gap-3"><p className="m-0 text-fg-soft">{t(s.own ? "hh.deleteText" : "hh.leaveText")}</p>
            <Button variant="danger" loading={destroy.isPending || leave.isPending} onClick={async () => {
              if (s.own) { if (await confirm.ask(t("confirm.delete", { name: s.name }))) destroy.mutate(); }
              else if (await confirm.ask(t("hh.leaveText"), t("hh.leave"))) leave.mutate({ space: s.id, user: me.id });
            }}>{t(s.own ? "hh.delete" : "hh.leave")}</Button></div>
        </Card>
      </div>
      {invite && <ShareDialog spaces={[s.id]} title={t("hh.add")} text={t("hh.addText")} onClose={() => setInvite(false)} />}
      {confirm.node}
    </div>
  );
}
