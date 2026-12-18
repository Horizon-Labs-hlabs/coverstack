import { Fragment, useState } from "react";
import { useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronRight } from "lucide-react";
import { get, type Month } from "../lib/api";
import { cx, money, monthName } from "../lib/format";
import { t } from "../lib/i18n";
import { BookingList } from "../components/BookingList";
import { BalanceChart, SpendingChart, spent } from "../components/Charts";
import { Card, Empty, ErrorBox, PageHeader, Spinner } from "../components/ui";

export function ForecastPage() {
  const [sp] = useSearchParams();
  const [n, setN] = useState(12);
  const [open, setOpen] = useState<string | null>(sp.get("open"));
  const q = useQuery({ queryKey: ["forecast", n], queryFn: () => get<Month[]>("/forecast?months=" + n), placeholderData: (p) => p });
  if (q.isLoading) return <Spinner />;
  if (!q.data) return <ErrorBox error={q.error} />;
  const months = q.data;
  const negative = months.find((m) => m.balance !== null && m.balance < 0);
  const hasBalance = months.some((m) => m.balance !== null);
  const total = (f: (m: Month) => number) => money(months.reduce((a, m) => a + f(m), 0));
  const tone = (v: number) => (v < 0 ? "text-[#c2412a] dark:text-crit" : "");
  return (
    <>
      <PageHeader kicker={t("nav.overview")} title={t("fc.title")} sub={t("fc.sub")}
        actions={<select className="input !w-auto" aria-label={t("fc.month")} value={n} onChange={(e) => setN(Number(e.target.value))}>{[6, 12, 24, 36].map((x) => <option key={x} value={x}>{t("fc.months", { n: x })}</option>)}</select>} />
      {negative && <div role="status" className="mb-5 rounded-lg border border-warn/50 bg-warn/10 px-4 py-2.5">{t("fc.negative", { month: monthName(negative.month) })}</div>}
      <Card title={t("dash.chart")} className="mb-5"><SpendingChart months={months} onSelect={(m) => { setOpen(m); requestAnimationFrame(() => document.getElementById(m)?.scrollIntoView({ block: "center" })); }} /></Card>
      <Card title={t("fc.balanceTitle")} className="mb-5">{hasBalance ? <BalanceChart months={months} /> : <p className="m-0 text-fg-soft">{t("fc.balanceHint")}</p>}</Card>
      <Card title={t("fc.table")} pad={false}>
        <div className="scroll-thin overflow-x-auto">
          <table className="data">
            <thead><tr><th>{t("fc.month")}</th>{([t("kind.income"), t("kind.expense"), t("kind.insurance"), t("kind.saving"), t("kind.plan"), t("fc.net")]).map((h) => <th key={h} className="!text-right">{h}</th>)}{hasBalance && <th className="!text-right">{t("fc.balance")}</th>}</tr></thead>
            <tbody>
              {months.map((m) => {
                const is = open === m.month;
                return (
                  <Fragment key={m.month}>
                    <tr id={m.month}>
                      <td><button type="button" aria-expanded={is} onClick={() => setOpen(is ? null : m.month)} className="flex items-center gap-1.5 whitespace-nowrap font-medium">{is ? <ChevronDown size={15} /> : <ChevronRight size={15} />}{monthName(m.month)}</button></td>
                      {[m.income, m.expense, m.insurance, m.saving, m.plan].map((v, i) => <td key={i} className={cx("num text-right", !v && "text-fg-soft")}>{v ? money(v) : "–"}</td>)}
                      <td className={cx("num text-right font-semibold", tone(m.net))}>{money(m.net)}</td>
                      {hasBalance && <td className={cx("num text-right", tone(m.balance ?? 0))}>{m.balance === null ? "–" : money(m.balance)}</td>}
                    </tr>
                    {is && <tr className="!bg-transparent"><td colSpan={hasBalance ? 8 : 7} className="bg-soft !p-0">{m.bookings.length ? <BookingList items={m.bookings} /> : <Empty>{t("fc.empty")}</Empty>}</td></tr>}
                  </Fragment>
                );
              })}
              <tr className="font-semibold"><td>{t("sum")}</td>{([(m) => m.income, (m) => m.expense, (m) => m.insurance, (m) => m.saving, (m) => m.plan, (m) => m.income - spent(m)] as ((m: Month) => number)[]).map((f, i) => <td key={i} className="num text-right">{total(f)}</td>)}{hasBalance && <td />}</tr>
            </tbody>
          </table>
        </div>
      </Card>
    </>
  );
}
