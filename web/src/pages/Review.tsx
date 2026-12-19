import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router";
import { useQueries, useQuery } from "@tanstack/react-query";
import { ArrowRight, ChevronDown, ChevronRight, HousePlus, Maximize, Minimize } from "lucide-react";
import { netWorth } from "../lib/accounts";
import { get, type Contract, type Overview } from "../lib/api";
import { cx, day, money, perYear, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { isPension } from "../lib/insurance";
import { households, isEnded, useRecords, useSpaces } from "../lib/records";
import { growth } from "../lib/retirement";
import { cover, isPart, wealth, type Wealth } from "../lib/review";
import { HistoryChart } from "../components/Charts";
import { DocAnchor } from "../components/DocLinks";
import { headline } from "../components/InsuranceDetails";
import { Retirement } from "../components/Retirement";
import { Button, Card, Empty, ErrorBox, KV, Modal, PageHeader, Spinner, Stat } from "../components/ui";
import { cancelBy, Policy } from "./Insurance";

const PARTS = ["wealth", "saving", "cover", "budget"] as const;
/** A contract and where its page is: the own one or that of a household. */
type Placed = Contract & { place: string; link: string };
type Open = { policy: Placed; contract: Placed };

const monthly = (c: Contract) => (c.interval ? Math.round(perYear(c) / 12) : 0);
const sum = (list: Contract[], f: (c: Contract) => number) => list.reduce((a, c) => a + f(c), 0);
const link = (c: Contract, base: string) => `${base || (c.kind === "saving" ? "/contracts" : "/insurance")}/${c.id}`;

/** Everything at a glance, made to be shown to somebody: read only, details on a click. */
export function ReviewPage() {
  const root = useRef<HTMLDivElement>(null);
  const [full, setFull] = useState(false);
  const [open, setOpen] = useState<Open | null>(null);
  const [off, setOff] = useState<readonly string[]>(["budget"]); // the income stays private until it is wanted
  const own = useRecords("contracts"), accounts = useRecords("accounts"), spaces = useSpaces();
  const shared = useQueries({ queries: households(spaces.data).map((s) => ({ queryKey: ["contracts", s.id], queryFn: () => get<Contract[]>(`/spaces/${s.id}/contracts`) })) });
  const overview = useQuery({ queryKey: ["overview"], queryFn: () => get<Overview>("/overview") });
  useEffect(() => {
    const left = () => { if (!document.fullscreenElement) setFull(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape" && !document.querySelector("dialog[open]")) setFull(false); };
    document.addEventListener("fullscreenchange", left);
    document.addEventListener("keydown", esc);
    return () => { document.removeEventListener("fullscreenchange", left); document.removeEventListener("keydown", esc); };
  }, []);
  /** Covers the menu in any case; the browser may refuse real full screen, and phones do not have it. */
  const toggle = () => {
    setFull(!full);
    if (full) { if (document.fullscreenElement) void document.exitFullscreen(); } else root.current?.requestFullscreen?.().catch(() => {});
  };
  if (own.isLoading || accounts.isLoading || spaces.isLoading || shared.some((q) => q.isLoading)) return <Spinner />;
  const now = today();
  const contracts: Placed[] = [
    ...(own.data ?? []).map((c) => ({ ...c, place: "", link: link(c, "") })),
    ...households(spaces.data).flatMap((s, i) => (shared[i]?.data ?? []).map((c) => ({ ...c, place: s.name, link: link(c, "/household/" + s.id) }))),
  ].filter((c) => !isEnded(c, now));
  const insurance = contracts.filter((c) => c.kind === "insurance"), saving = contracts.filter((c) => c.kind === "saving").sort((a, b) => Number(isPension(b)) - Number(isPension(a)) || perYear(b) - perYear(a));
  const w = wealth(accounts.data ?? []), worth = netWorth(accounts.data ?? []), plans = sum(saving.filter(isPension), (c) => Number(c.details?.balance ?? 0));
  const show = (p: (typeof PARTS)[number]) => !off.includes(p);
  const joint = contracts.some((c) => c.place && (c.kind === "insurance" || c.kind === "saving"));
  return (
    <div ref={root} className={full ? "scroll-thin bg-app fixed inset-0 z-30 overflow-y-auto px-4 py-6 sm:px-8 sm:py-8 lg:px-12" : ""}>
      <PageHeader kicker={t("nav.review")} title={t("rv.title")} sub={t("rv.asOf", { date: day(now) })}
        actions={<Button variant="primary" icon={full ? <Minimize size={15} /> : <Maximize size={15} />} onClick={toggle}>{t(full ? "rv.exit" : "rv.full")}</Button>} />
      <ErrorBox error={own.error ?? accounts.error ?? spaces.error ?? shared.find((q) => q.error)?.error} />
      <div className="mb-5 flex flex-wrap gap-2" role="group" aria-label={t("rv.show")}>
        {PARTS.map((p) => <button key={p} type="button" aria-pressed={show(p)} onClick={() => setOff(show(p) ? [...off, p] : off.filter((x) => x !== p))}
          className={cx("rounded-full border px-3.5 py-1.5 text-[13px] font-medium transition-colors", show(p) ? "border-brand bg-brand/12 text-brand-deep dark:text-brand-lite" : "border-line text-fg-soft hover:text-fg")}>{t(`rv.${p}`)}</button>)}
      </div>
      <div className="mb-5 grid gap-3 sm:grid-cols-3">
        {show("wealth") && <Stat label={t("acc.net")} value={money(w.assets - w.debts, true)} sub={plans ? t("rv.withoutPlans", { amount: money(plans, true) }) : w.debts ? t("dash.assetsSub", { debts: money(w.debts, true) }) : t("dash.assetsSub0", { n: accounts.data?.length ?? 0 })} />}
        {show("saving") && <Stat label={t("rv.savingRate")} value={money(sum(saving, monthly), true)} sub={t("rv.perMonth", { n: saving.length })} />}
        {show("cover") && <Stat label={t("kind.insurance")} value={money(sum(insurance, monthly), true)} sub={t("rv.perMonth", { n: insurance.length })} />}
      </div>
      <div className="flex flex-col gap-5">
        {show("wealth") && <WealthCard w={w} />}
        {show("wealth") && worth.length > 1 && <Card title={t("st.worth")}><HistoryChart points={worth} label={t("acc.net")} /></Card>}
        {show("saving") && <SavingCard list={saving} open={(c) => setOpen({ policy: c, contract: c })} />}
        {show("cover") && <Cover list={insurance} open={setOpen} />}
        {show("budget") && (overview.data ? <Budget o={overview.data} /> : <ErrorBox error={overview.error} />)}
        {joint && <p className="m-0 text-[12.5px] text-fg-soft">{t("rv.joint")}</p>}
      </div>
      <Details open={open} onClose={() => setOpen(null)} />
    </div>
  );
}

/** One line with a bar behind the share; length compares the lines of a card. */
function Bar({ label, value, max, share, color, icon }: { label: ReactNode; value: number; max: number; share?: string; color: string; icon?: ReactNode }) {
  return (
    <span className="grid w-full grid-cols-[1fr_auto] items-center gap-x-4 gap-y-1.5 text-left sm:grid-cols-[190px_1fr_150px]">
      <span className="col-start-1 row-start-1 inline-flex min-w-0 items-center gap-1.5 font-medium">{icon}<span className="min-w-0 truncate">{label}</span></span>
      <span className="col-span-2 col-start-1 row-start-2 block h-3 sm:col-span-1 sm:col-start-2 sm:row-start-1"><span className="block h-full rounded-r" style={{ width: `${max ? Math.max((100 * value) / max, 0.5) : 0}%`, background: color }} /></span>
      <span className="num col-start-2 row-start-1 text-right font-semibold sm:col-start-3">{money(value, true)}{share && <span className="ml-2 inline-block w-10 font-normal text-fg-soft">{share}</span>}</span>
    </span>
  );
}

function WealthCard({ w }: { w: Wealth }) {
  const [open, setOpen] = useState("");
  const max = Math.max(w.debts, ...w.groups.map((g) => g.total));
  const rows = [...w.groups.map((g) => ({ ...g, label: tx("acct." + g.type), color: "var(--c-insurance)" })), ...(w.debts ? [{ type: "debts", total: w.debts, accounts: w.loans, label: t("rv.debts"), color: "var(--fg-soft)" }] : [])];
  return (
    <Card title={t("rv.wealth")} pad={false}>
      {rows.length === 0 ? <Empty>{t("rv.noAccounts")}</Empty> : rows.map((g) => (
        <div key={g.type} className="border-b border-line last:border-0">
          <button type="button" aria-expanded={open === g.type} onClick={() => setOpen(open === g.type ? "" : g.type)} className="block w-full px-4 py-3 hover:bg-brand/5">
            <Bar label={g.label} value={g.total} max={max} color={g.color} share={g.type === "debts" ? " " : Math.round((100 * g.total) / w.assets) + " %"} icon={open === g.type ? <ChevronDown size={15} className="shrink-0 text-fg-soft" /> : <ChevronRight size={15} className="shrink-0 text-fg-soft" />} />
          </button>
          {open === g.type && <ul className="m-0 list-none bg-soft px-4 py-1.5">{g.accounts.map((a) => (
            <li key={a.id} className="flex items-baseline justify-between gap-4 py-1.5 pl-5"><span className="min-w-0">{a.name}<span className="block text-[12px] text-fg-soft">{[a.bank, t("rv.asOf", { date: day(a.balance_date) })].filter(Boolean).join(" · ")}</span></span><span className="num font-medium">{money(Math.abs(a.balance_cents))}</span></li>
          ))}</ul>}
        </div>
      ))}
    </Card>
  );
}

const Place = ({ c }: { c: Placed }) => (c.place ? <span className="inline-flex items-center gap-1 text-[12px] text-fg-soft"><HousePlus size={12} />{c.place}</span> : null);
const tile = "card flex w-full flex-col gap-2 p-4 text-left transition-colors hover:border-brand";

function SavingCard({ list, open }: { list: Placed[]; open: (c: Placed) => void }) {
  const now = today();
  return (
    <section>
      <h2 className="kicker mb-2.5 mt-1 text-fg-soft">{t("rv.saving")}</h2>
      {list.length === 0 ? <Card><Empty>{t("con.empty")}</Empty></Card> : <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">{list.map((c) => {
        const end = isPension(c) ? growth(c, now)?.at(-1) : undefined, balance = isPension(c) ? Number(c.details?.balance ?? 0) : 0;
        return (
          <button key={c.id} type="button" className={tile} onClick={() => open(c)}>
            <span className="text-[12.5px] font-semibold text-brand-deep dark:text-brand-lite">{isPension(c) && c.details?.pension_type ? tx("o.pension_type." + c.details.pension_type) : tx("cat." + c.category)}</span>
            <span className="font-head text-[15px] font-bold leading-tight">{c.name}</span>
            <span className="text-[12.5px] text-fg-soft">{c.provider}</span><Place c={c} />
            <span className="mt-auto flex items-end justify-between gap-3 pt-1">
              <span><span className="num block text-[17px] font-semibold">{money(c.amount_cents)}</span><span className="block text-[12px] text-fg-soft">{t(`interval.${c.interval}` as "interval.1")}</span></span>
              {(balance > 0 || end) && <span className="text-right text-[12px] text-fg-soft">{balance > 0 && <span className="block">{t("rv.today")} <b className="num text-fg">{money(balance, true)}</b></span>}{end && <span className="block">{t("rv.later", { year: end.year + 1 })} <b className="num text-fg">{money(end.value, true)}</b></span>}</span>}
            </span>
          </button>
        );
      })}</div>}
      {list.some((c) => isPension(c) && growth(c, now)) && <p className="m-0 mt-2 text-[12.5px] text-fg-soft">{t("rv.laterHint")}</p>}
    </section>
  );
}

function Cover({ list, open }: { list: Placed[]; open: (o: Open) => void }) {
  return (
    <section>
      <h2 className="kicker mb-2.5 mt-1 text-fg-soft">{t("rv.cover")}</h2>
      <div className="grid items-start gap-4 lg:grid-cols-2">{cover(list).filter((g) => g.items.length || g.missing.length).map((g) => (
        <Card key={g.area} title={t(`rv.area.${g.area}`)} pad={false}>
          {g.items.map(({ policy: p, contract: c }, i) => (
            <button key={i} type="button" onClick={() => open({ policy: p, contract: c })} className="flex w-full items-center gap-3 border-b border-line px-4 py-3 text-left last:border-0 hover:bg-brand/5">
              <span className="min-w-0 flex-1">
                <span className="block font-semibold">{tx("cat." + p.category)}</span>
                <span className="block truncate text-[12.5px] text-fg-soft">{[c.provider, isPart(c) ? p.name || c.name : c.name].filter(Boolean).join(" · ")}</span>
                {headline(p) && <span className="block text-[12.5px]">{headline(p)}</span>}<Place c={c} />
              </span>
              <span className="shrink-0 text-right">{p.amount_cents > 0 ? <><span className="num block font-semibold">{money(p.amount_cents)}</span><span className="block text-[12px] text-fg-soft">{t(`interval.${c.interval}` as "interval.1")}</span></> : isPart(c) && <span className="text-[12px] text-fg-soft">{t("cat.combi")}</span>}</span>
              <ChevronRight size={16} className="shrink-0 text-fg-soft" />
            </button>
          ))}
          {g.missing.length > 0 && <p className="m-0 px-4 py-2.5 text-[12.5px] text-fg-soft">{t("rv.missing", { list: g.missing.map((k) => tx("cat." + k)).join(", ") })}</p>}
        </Card>
      ))}</div>
    </section>
  );
}

function Budget({ o }: { o: Overview }) {
  const avg = (f: (m: Overview["months"][number]) => number) => Math.round(o.months.reduce((a, m) => a + f(m), 0) / Math.max(o.months.length, 1));
  const out = (["expense", "insurance", "saving", "plan"] as const).map((k) => ({ k, v: avg((m) => m[k]) })).filter((x) => x.v > 0);
  const income = avg((m) => m.income), left = avg((m) => m.net), max = Math.max(income, left, ...out.map((x) => x.v));
  return (
    <Card title={t("rv.budget")} pad={false}>
      <div className="flex flex-col gap-3 px-4 py-3.5">
        <Bar label={t("kind.income")} value={income} max={max} color="var(--fg-soft)" />
        {out.map(({ k, v }) => <Bar key={k} label={t(`kind.${k}`)} value={v} max={max} color={`var(--c-${k})`} />)}
      </div>
      <div className="flex justify-between gap-4 border-t border-line px-4 py-3 font-semibold"><span>{t("dash.left")}</span><span className={cx("num", left < 0 && "text-[#c2412a] dark:text-crit")}>{money(left, true)}</span></div>
      <p className="m-0 border-t border-line px-4 py-3 text-[12.5px] text-fg-soft">{t("rv.budgetHint")}</p>
    </Card>
  );
}

function Details({ open, onClose }: { open: Open | null; onClose: () => void }) {
  if (!open) return null;
  const { policy: p, contract: c } = open, combi = isPart(c);
  return (
    <Modal open wide onClose={onClose} title={combi ? [tx("cat." + p.category), c.name].join(" · ") : c.name}
      footer={<><Link to={c.link} className="inline-flex items-center gap-1 px-2 text-[12.5px] font-semibold text-brand-deep dark:text-brand-lite">{t("rv.contract")} <ArrowRight size={14} /></Link><Button onClick={onClose}>{t("close")}</Button></>}>
      <div className="flex flex-col gap-4">
        <dl className="m-0">
          <KV label={t(c.kind === "insurance" ? "c.insurer" : "c.provider")}>{c.provider}</KV>
          <KV label={t("amount")}><b className="num">{money(c.amount_cents)}</b> {t(`interval.${c.interval}` as "interval.1")}{combi && ` (${t("cat.combi")})`}</KV>
          {c.term_end && <KV label={t("c.cancelBy")}>{day(cancelBy(c, today()))}</KV>}
          {c.contact.name && <KV label={t("c.contact")}>{c.contact.name}</KV>}
          {!!c.links?.length && <KV label={t("c.documents")}><span className="flex flex-col items-start gap-1">{c.links.map((l, i) => <DocAnchor key={i} link={l} />)}</span></KV>}
        </dl>
        {c.kind === "insurance" ? <Policy c={p} title={t("c.coverages")} share={combi ? p.amount_cents : 0} /> : isPension(c) && <Retirement c={c} />}
      </div>
    </Modal>
  );
}
