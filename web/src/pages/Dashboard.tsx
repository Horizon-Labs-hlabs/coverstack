import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, BellRing, Plus } from "lucide-react";
import { get, type Kind, type Overview } from "../lib/api";
import { useAuth } from "../lib/auth";
import { day, daysBetween, money } from "../lib/format";
import { t } from "../lib/i18n";
import { newContract } from "../lib/records";
import { BookingList } from "../components/BookingList";
import { SpendingChart, spent } from "../components/Charts";
import { ContractForm } from "../components/ContractForm";
import { Badge, Button, Card, Empty, ErrorBox, PageHeader, Spinner, Stat } from "../components/ui";

export function DashboardPage() {
  const me = useAuth().me!;
  const nav = useNavigate();
  const q = useQuery({ queryKey: ["overview"], queryFn: () => get<Overview>("/overview") });
  const [add, setAdd] = useState<Kind | null>(null);
  if (q.isLoading) return <Spinner />;
  if (!q.data) return <ErrorBox error={q.error} />;
  const o = q.data;
  const sum = (f: (m: Overview["months"][number]) => number) => o.months.reduce((a, m) => a + f(m), 0);
  const left = Math.round(sum((m) => m.net) / 12);
  const empty = !o.counts.income && !o.counts.insurance && !o.counts.expense && !o.counts.saving && !o.plans && !o.shared;
  return (
    <>
      <PageHeader kicker={t("nav.overview")} title={t("dash.hello", { name: me.username })} />
      {(empty || !o.counts.income) && (
        <Card className="mb-5">
          <h2 className="m-0 text-[17px] font-bold">{t("dash.start")}</h2>
          <p className="mb-4 mt-1 max-w-[65ch] text-fg-soft">{t("dash.startText")}</p>
          <div className="flex flex-wrap gap-2">
            <Button variant="primary" icon={<Plus size={15} />} onClick={() => setAdd("income")}>{t("dash.addIncome")}</Button>
            <Button icon={<Plus size={15} />} onClick={() => setAdd("insurance")}>{t("dash.addInsurance")}</Button>
            <Button icon={<Plus size={15} />} onClick={() => setAdd("expense")}>{t("dash.addExpense")}</Button>
          </div>
        </Card>
      )}
      {!empty && (
        <>
          <div className="mb-5 grid gap-3 max-sm:grid-cols-2 max-sm:gap-2.5 max-sm:[&>*:last-child:nth-child(odd)]:col-span-2 sm:grid-cols-2 xl:grid-cols-4">
            <Stat label={t("dash.left")} value={money(left, true)} sub={t("dash.leftSub")} tone={left < 0 ? "crit" : undefined} />
            <Stat label={t("dash.out")} value={money(Math.round(sum(spent) / 12), true)} sub={t("dash.outSub")} />
            <Stat label={t("dash.insurance")} value={money(sum((m) => m.insurance), true)} sub={t("dash.insuranceSub", { n: o.counts.insurance ?? 0 })} />
            <Stat label={t("dash.assets")} value={money(o.assets - o.debts, true)} sub={o.debts ? t("dash.assetsSub", { debts: money(o.debts, true) }) : t("dash.assetsSub0", { n: o.accounts })} />
          </div>
          <Card title={t("dash.chart")} className="mb-5" actions={<Link to="/forecast" className="inline-flex items-center gap-1 text-[12.5px] font-semibold text-brand-deep dark:text-brand-lite">{t("nav.forecast")} <ArrowRight size={14} /></Link>}>
            <SpendingChart months={o.months} onSelect={(m) => nav("/forecast?open=" + m)} />
          </Card>
        </>
      )}
      <div className="grid gap-5 lg:grid-cols-2">
        <Card title={t("dash.upcoming")} pad={false}>{o.upcoming.length ? <BookingList items={o.upcoming} /> : <Empty>{t("dash.noUpcoming")}</Empty>}</Card>
        <Card title={t("dash.deadlines")} pad={false}>
          {o.deadlines.length === 0 ? <Empty>{t("dash.noDeadlines")}</Empty> : o.deadlines.map((d) => {
            const n = daysBetween(o.today, d.cancel_by);
            return (
              <Link key={d.ref_id} to={d.space_id ? "/household/" + d.space_id : d.kind === "insurance" ? "/insurance/" + d.ref_id : "/contracts?tab=" + d.kind} className="flex items-center gap-3 border-b border-line px-4 py-2.5 last:border-0 hover:bg-brand/5">
                <BellRing size={16} className="shrink-0 text-fg-soft" />
                <span className="min-w-0 flex-1"><span className="block truncate font-medium">{d.name}</span><span className="block text-[12px] text-fg-soft">{t("dash.cancelBy", { date: day(d.cancel_by) })}</span></span>
                <Badge tone={n <= 14 ? "crit" : n <= 45 ? "warn" : "neutral"}>{n === 0 ? t("dash.today") : t("dash.inDays", { n })}</Badge>
              </Link>
            );
          })}
        </Card>
      </div>
      {add && <ContractForm initial={newContract(add)} onClose={() => setAdd(null)} />}
    </>
  );
}
