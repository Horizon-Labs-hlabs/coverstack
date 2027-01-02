import { Link } from "react-router";
import type { Booking } from "../lib/api";
import { cx, dayShort, money } from "../lib/format";
import { t, tx } from "../lib/i18n";

const target = (b: Booking) => (b.space_id ? "/household/" + b.space_id : b.kind === "insurance" ? "/insurance/" + b.ref_id : b.kind === "plan" ? "/plans" : "/contracts?tab=" + b.kind);

export function BookingList({ items, to }: { items: Booking[]; to?: string }) {
  return (
    <ul className="m-0 list-none p-0">
      {items.map((b, i) => (
        <li key={i} className="flex items-center gap-3 border-b border-line px-4 py-2.5 last:border-0">
          <span className="num w-[58px] shrink-0 text-[12.5px] text-fg-soft">{dayShort(b.date)}</span>
          <span className="h-2.5 w-2.5 shrink-0 rounded-[3px]" title={t(`kind.${b.kind}`)} style={{ background: b.kind === "income" ? "var(--fg)" : `var(--c-${b.kind})` }} />
          <span className="min-w-0 flex-1"><Link to={to ?? target(b)} className="block truncate font-medium hover:text-brand-deep dark:hover:text-brand-lite">{b.name}</Link><span className="block text-[12px] text-fg-soft">{tx("cat." + b.category)}{!!b.saving_cents && ` · ${t("cb.saving", { amount: money(Math.abs(b.saving_cents)) })}`}{b.space && ` · ${t("hh.yourPart", { name: b.space })}`}{b.usual_cents !== undefined && ` · ${t("ex.instead", { amount: money(Math.abs(b.usual_cents)) })}`}{b.note && ` · ${b.note}`}</span></span>
          <span className={cx("num", b.amount_cents > 0 && "font-semibold text-brand-deep dark:text-brand-lite")}>{b.amount_cents > 0 && "+"}{b.usual_cents !== undefined && !b.amount_cents ? t("ex.skipped") : money(b.amount_cents)}</span>
        </li>
      ))}
    </ul>
  );
}
