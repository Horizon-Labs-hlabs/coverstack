import { useState } from "react";
import { change, changes, netWorth, valueAt } from "../lib/accounts";
import type { Account } from "../lib/api";
import { addMonths, cx, day, money, monthName, percent, today } from "../lib/format";
import { t } from "../lib/i18n";
import { ChangeChart, HistoryChart, Row, signed } from "./Charts";
import { Card } from "./ui";

const RANGES = [3, 12, 36, 0] as const; // months, 0: everything
const chip = (on: boolean) => cx("rounded-full border px-3 py-1 text-[12.5px] font-medium transition-colors max-lg:min-h-9", on ? "border-brand bg-brand/12 text-brand-deep dark:text-brand-lite" : "border-line text-fg-soft hover:text-fg");

/** How the net worth develops: for a period and for the accounts of your choice. */
export function WealthChart({ accounts, className }: { accounts: Account[]; className?: string }) {
  const [range, setRange] = useState<(typeof RANGES)[number]>(12);
  const [off, setOff] = useState<readonly string[]>([]);
  const all = netWorth(accounts);
  if (all.length < 2) return null;
  const now = today(), first = all[0].date, last = all[all.length - 1].date, to = last > now ? last : now;
  const begin = range ? addMonths(now, -range) : first, from = begin < first ? first : begin;
  const on = accounts.filter((a) => !off.includes(a.id));
  const worth = netWorth(on), sum = change(on, from, to);
  const at = (date: string) => on.reduce((a, x) => a + (valueAt(x, date) ?? 0), 0);
  // The edges of the period carry the last known value, so the line always fills it.
  const points = worth.length === 0 ? [] : [...(worth[0].date <= from ? [{ date: from, v: at(from) }] : []), ...worth.filter((p) => p.date > from && p.date < to), { date: to, v: at(to) }];
  const bars = changes(on, from, to), months = Math.max(1, (Date.parse(to) - Date.parse(from)) / 86_400_000 / 30.44);
  const name = (b: (typeof bars)[number]) => (b.months === 12 ? b.from.slice(0, 4) : b.months === 1 ? monthName(b.from.slice(0, 7)) : t("fc.period", { from: monthName(b.from.slice(0, 7), "short"), to: monthName(b.to.slice(0, 7)) }));
  const fact = (label: string, value: string, sub: string, bad = false) => <div className="min-w-0"><div className="text-[12px] text-fg-soft">{label}</div><div className={cx("num font-head text-[19px] font-extrabold max-sm:text-[16px]", bad && "text-[#c2412a] dark:text-crit")}>{value}</div><div className="text-[12px] text-fg-soft">{sub}</div></div>;
  return (
    <Card title={t("st.worth")} className={className}>
      <div className="mb-4 flex flex-wrap gap-2" role="group" aria-label={t("w.range")}>
        {RANGES.map((r) => <button key={r} type="button" aria-pressed={range === r} className={chip(range === r)} onClick={() => setRange(r)}>{t(`w.${r}`)}</button>)}
      </div>
      {on.length === 0 ? <p className="m-0 py-10 text-center text-fg-soft">{t("w.pick")}</p> : <>
        <div className="mb-4 grid grid-cols-3 gap-3">
          {fact(t("w.now"), money(sum.end, true), day(to))}
          {fact(t("w.change"), signed(sum.diff, true), [sum.start > 0 && (sum.diff > 0 ? "+" : "") + percent(Math.round((sum.diff / sum.start) * 1000) * 10), t("w.since", { date: day(from) })].filter(Boolean).join(" · "), sum.diff < 0)}
          {fact(t("w.average"), signed(Math.round(sum.diff / months), true), "", sum.diff < 0)}
        </div>
        <HistoryChart key={range} fit points={points} label={t("acc.net")} height={220}
          extra={(date) => on.length > 1 && <div className="mt-1 border-t border-line pt-1">{on.flatMap((a) => { const v = valueAt(a, date); return v === undefined ? [] : [{ a, v }]; }).sort((x, y) => Math.abs(y.v) - Math.abs(x.v)).slice(0, 6).map(({ a, v }) => <Row key={a.id} label={<span className="block max-w-[110px] truncate">{a.name}</span>} value={v} />)}</div>} />
        <h3 className="kicker mb-2 mt-5 text-fg-soft">{t("w.bars")}</h3>
        {bars.some((b) => b.diff) ? <ChangeChart label={t("w.bars")} items={bars.map((b) => ({ key: b.from, label: name(b), short: b.months === 12 ? b.from.slice(0, 4) : monthName(b.from.slice(0, 7), "short"), v: b.diff, note: b.added !== 0 && <Row label={t("w.addedRow")} value={b.added} /> }))} /> : <p className="m-0 text-fg-soft">{t("w.none")}</p>}
      </>}
      {accounts.length > 1 && <div className="mt-4 flex flex-wrap gap-2 border-t border-line pt-4" role="group" aria-label={t("w.accounts")}>
        {off.length > 0 && <button type="button" className={chip(false)} onClick={() => setOff([])}>{t("w.all")}</button>}
        {accounts.map((a) => { const shown = !off.includes(a.id); return <button key={a.id} type="button" aria-pressed={shown} className={cx(chip(shown), "max-w-full truncate")} onClick={() => setOff(shown ? [...off, a.id] : off.filter((x) => x !== a.id))}>{a.name}</button>; })}
      </div>}
      <p className="m-0 mt-3 text-[12.5px] text-fg-soft">{sum.added !== 0 && t("w.added", { amount: money(sum.added, true) }) + " "}{t("w.tip")}</p>
    </Card>
  );
}
