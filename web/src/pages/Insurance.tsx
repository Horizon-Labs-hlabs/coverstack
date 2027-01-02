import { useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Check as Tick, Download, ExternalLink, FileText, Mail, Pencil, Phone, Plus, ShieldCheck, Trash2, Upload, X } from "lucide-react";
import { del, get, upload, type Contract, type Doc, type DocLink } from "../lib/api";
import { addMonths, day, fileSize, money, nextDue, perYear, today } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { isEnded, newContract, useDelete, usePlace, useRecords } from "../lib/records";
import { DetailList, headline, policyName, Projection } from "../components/InsuranceDetails";
import { COMBI, isPension, policies, rider, withoutSavings } from "../lib/insurance";
import { Retirement } from "../components/Retirement";
import { DocAnchor } from "../components/DocLinks";
import { ContractForm } from "../components/ContractForm";
import { Badge, Button, Card, Empty, ErrorBox, KV, PageHeader, Spinner, toast, useConfirm } from "../components/ui";

export function InsurancePage() {
  const { id: space } = usePlace();
  const q = useRecords("contracts");
  const [add, setAdd] = useState(false);
  const [search, setSearch] = useState("");
  const now = today();
  if (q.isLoading) return <Spinner />;
  const all = (q.data ?? []).filter((c) => c.kind === "insurance");
  const s = search.trim().toLowerCase();
  const shown = all.filter((c) => !s || [c.name, c.provider, c.number, tx("cat." + c.category), c.contact.name, ...policies(c).flatMap((p) => [p.name, p.insured, policyName(p), ...p.coverages.map((x) => x.title)])].some((v) => v.toLowerCase().includes(s)))
    .sort((a, b) => Number(isEnded(a, now)) - Number(isEnded(b, now)));
  const year = all.filter((c) => !isEnded(c, now) && c.interval > 0).reduce((a, c) => a + perYear(withoutSavings(c)), 0);
  return (
    <>
      {!space && <PageHeader kicker={t("nav.protect")} title={t("ins.title")} sub={all.length > 0 && t("c.perYear", { amount: money(year) })}
        actions={<>{all.length > 3 && <input type="search" className="input !w-[200px]" placeholder={t("ins.search")} aria-label={t("ins.search")} value={search} onChange={(e) => setSearch(e.target.value)} />}
          <Button variant="primary" icon={<Plus size={15} />} onClick={() => setAdd(true)}>{t("add.insurance")}</Button></>} />}
      <ErrorBox error={q.error} />
      {all.length === 0 && !q.error && <Card><Empty icon={<ShieldCheck size={34} />}>{t(space ? "con.empty" : "ins.empty")}</Empty></Card>}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {shown.map((c) => {
          const due = nextDue(c, now);
          return (
            <Link key={c.id} to={c.id} className="card flex flex-col gap-3 p-4 transition-colors hover:border-brand">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0"><div className="truncate font-head text-[15px] font-bold">{c.name}</div><div className="truncate text-[13px] text-fg-soft">{c.provider || "–"}</div>{headline(c) && <div className="mt-1 truncate text-[12.5px]">{headline(c)}</div>}</div>
                {isEnded(c, now) ? <Badge>{t("c.ended")}</Badge> : <Badge tone="brand">{tx("cat." + c.category)}</Badge>}
              </div>
              <div className="mt-auto flex items-end justify-between gap-2">
                <div><div className="num text-[17px] font-semibold">{money(c.amount_cents)}</div><div className="text-[12px] text-fg-soft">{t(`interval.${c.interval}` as "interval.1")}</div></div>
                {due && <div className="text-right text-[12px] text-fg-soft">{t("c.next")}<div className="num text-fg">{day(due)}</div></div>}
              </div>
            </Link>
          );
        })}
      </div>
      {add && <ContractForm initial={newContract("insurance")} onClose={() => setAdd(false)} />}
    </>
  );
}

export function cancelBy(c: Contract, now: string): string | null {
  if (!c.term_end || c.end_date) return null;
  for (let k = 0; k < 1000; k++) {
    const d = addMonths(addMonths(c.term_end, k * c.renewal_months), -c.notice_months);
    if (d >= now) return d;
    if (!c.renewal_months) return null;
  }
  return null;
}

/** An insurance or an investment. */
export function InsuranceDetailPage() {
  const { base, writable, id: space } = usePlace();
  const { id } = useParams();
  const nav = useNavigate();
  const q = useRecords("contracts");
  const [edit, setEdit] = useState(false);
  const confirm = useConfirm();
  const c = q.data?.find((x) => x.id === id);
  const saving = c?.kind === "saving", list = base || (saving ? "/contracts?tab=saving" : "/insurance");
  const remove = useDelete("contracts", () => { toast.ok(t("deleted")); nav(list); });
  if (q.isLoading) return <Spinner />;
  if (!c) return <Empty>{q.error ? <ErrorBox error={q.error} /> : t("ins.notFound")}</Empty>;
  const now = today(), due = nextDue(c, now), cancel = cancelBy(c, now);
  const tel = (v: string) => v && <a className="inline-flex items-center gap-1.5 text-brand-deep dark:text-brand-lite" href={"tel:" + v.replace(/[^\d+]/g, "")}><Phone size={13} />{v}</a>;
  return (
    <>
      <Link to={list} className="mb-3 inline-flex items-center gap-1 text-[12.5px] text-fg-soft hover:text-fg"><ArrowLeft size={14} /> {t(space ? "back" : saving ? "kind.saving" : "nav.insurance")}</Link>
      <PageHeader kicker={tx("cat." + c.category)} title={c.name} sub={c.provider}
        actions={writable && <><Button icon={<Pencil size={14} />} onClick={() => setEdit(true)}>{t("edit")}</Button>
          <Button variant="danger" aria-label={t("delete")} icon={<Trash2 size={14} />} loading={remove.isPending} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: c.name }))) remove.mutate(c.id); }} /></>} />
      <ErrorBox error={remove.error} />
      <div className="grid items-start gap-5 lg:grid-cols-[3fr_2fr]">
        <div className="flex min-w-0 flex-col gap-5">
          {saving ? <Retirement c={c} /> : policies(c).map((p, i) => isPension(p) ? <Retirement key={i} c={p} share={p.amount_cents} rider={rider(c)} /> : <Policy key={i} c={p} title={c.category === COMBI ? [tx("cat." + p.category), p.name !== tx("cat." + p.category) && p.name].filter(Boolean).join(" · ") : t("c.coverages")} share={c.category === COMBI ? p.amount_cents : 0} />)}
          <Documents contract={c.id} links={c.links ?? []} />
          {c.notes && <Card title={t("notes")}><p className="m-0 whitespace-pre-wrap">{c.notes}</p></Card>}
        </div>
        <div className="flex min-w-0 flex-col gap-5">
          <Card title={t("c.payment")}><dl className="m-0">
            <KV label={t("amount")}><b className="num">{money(c.amount_cents)}</b> {t(`interval.${c.interval}` as "interval.1")}</KV>
            {c.interval > 0 && c.interval !== 12 && <KV label={t("total")}>{t("c.perYear", { amount: money(perYear(c)) })}</KV>}
            <KV label={t("c.next")}>{day(due)}</KV>
          </dl></Card>
          <Card title={t("c.contact")}><dl className="m-0">
            <KV label={t("c.contactName")}>{c.contact.name}{c.contact.role && <span className="block text-[12.5px] text-fg-soft">{c.contact.role}</span>}</KV>
            <KV label={t("c.phone")}>{tel(c.contact.phone)}</KV>
            <KV label={t("c.email")}>{c.contact.email && <a className="inline-flex items-center gap-1.5 break-all text-brand-deep dark:text-brand-lite" href={"mailto:" + encodeURIComponent(c.contact.email)}><Mail size={13} className="shrink-0" />{c.contact.email}</a>}</KV>
            {!saving && <KV label={t("c.claims")}>{tel(c.claims_phone)}</KV>}
            {/^https?:\/\//.test(c.portal) && <KV label="Portal"><a className="inline-flex items-center gap-1.5 text-brand-deep dark:text-brand-lite" href={c.portal} target="_blank" rel="noopener noreferrer">{t("c.openPortal")} <ExternalLink size={13} /></a></KV>}
          </dl></Card>
          <Card title={t("c.term")}><dl className="m-0">
            <KV label={t("c.policy")}>{c.number}</KV>
            <KV label={t("c.termEnd")}>{day(c.term_end)}</KV>
            {c.term_end && <KV label={t("c.notice")}>{c.notice_months}</KV>}
            <KV label={t("c.cancelBy")}>{day(cancel)}</KV>
            {c.end_date && <KV label={t("c.end")}><Badge tone="warn">{day(c.end_date)}</Badge></KV>}
          </dl></Card>
        </div>
      </div>
      {edit && <ContractForm initial={c} onClose={() => setEdit(false)} />}
      {confirm.node}
    </>
  );
}

/** One insurance: the contract itself or a part of it. */
export function Policy({ c, title, share }: { c: Contract; title: string; share: number }) {
  return (
    <>
      <Card title={title} pad={false}>
        <dl className="m-0 px-4 py-2">{share > 0 && <KV label={t("cb.share")}>{money(share)} {t(`interval.${c.interval}` as "interval.1")}</KV>}<DetailList c={c} />{(c.category !== "car" || c.deductible_cents > 0) && <KV label={t("c.deductible")}>{c.deductible_cents ? money(c.deductible_cents) : t("none")}</KV>}<KV label={t("c.insured")}>{c.insured}</KV></dl>
        {c.coverages.length === 0 ? !Object.keys(c.details ?? {}).length && <div className="border-t border-line"><Empty>{t("c.noCoverages")}</Empty></div> : (
          <ul className="m-0 list-none border-t border-line p-0">{c.coverages.map((x, i) => (
            <li key={i} className="flex items-center gap-3 border-b border-line px-4 py-2.5 last:border-0">
              {x.included ? <Tick size={16} className="shrink-0 text-brand" aria-label={t("c.included")} /> : <X size={16} className="shrink-0 text-fg-soft" aria-label={t("c.notIncluded")} />}
              <span className={"min-w-0 flex-1 " + (x.included ? "" : "text-fg-soft")}>{x.title}</span><span className="text-right text-fg-soft">{x.included ? x.limit : t("c.notIncluded")}</span>
            </li>))}</ul>
        )}
      </Card>
      <Projection c={c} />
    </>
  );
}

function Documents({ contract, links }: { contract: string; links: DocLink[] }) {
  const qc = useQueryClient();
  const { writable } = usePlace();
  const file = useRef<HTMLInputElement>(null);
  const key = ["documents", contract];
  const q = useQuery({ queryKey: key, queryFn: () => get<Doc[]>(`/contracts/${contract}/documents`) });
  const confirm = useConfirm();
  const refresh = () => qc.invalidateQueries({ queryKey: key });
  const up = useMutation({ mutationFn: async (files: File[]) => { for (const f of files) await upload<Doc>(`/contracts/${contract}/documents`, f); }, onSettled: refresh });
  const rm = useMutation({ mutationFn: (id: string) => del("/documents/" + id), onSettled: refresh, onError: toast.err });
  return (
    <Card title={t("c.documents")} pad={false} actions={writable && <Button size="sm" loading={up.isPending} icon={<Upload size={14} />} onClick={() => file.current?.click()}>{t("c.upload")}</Button>}>
      <input ref={file} type="file" hidden multiple accept=".pdf,.png,.jpg,.jpeg" onChange={(e) => { const files = [...(e.target.files ?? [])]; e.target.value = ""; if (files.length) up.mutate(files); }} />
      {up.error && <div className="p-3"><ErrorBox error={up.error} /></div>}
      {links.length > 0 && <ul className={"m-0 list-none p-0" + (q.data?.length ? " border-b border-line" : "")}>{links.map((l, i) => <li key={i} className="border-b border-line px-4 py-2.5 last:border-0"><DocAnchor link={l} /></li>)}</ul>}
      {!q.data?.length ? (q.error || !links.length) && <Empty icon={<FileText size={26} />}>{q.error ? <ErrorBox error={q.error} /> : t(writable ? "c.noDocs" : "con.empty")}</Empty> : <div>{q.data.map((d) => (
        <div key={d.id} className="flex items-center gap-3 border-b border-line px-4 py-2.5 last:border-0">
          <FileText size={16} className="shrink-0 text-fg-soft" />
          <span className="min-w-0 flex-1"><span className="block truncate">{d.name}</span><span className="block text-[12px] text-fg-soft">{fileSize(d.size)} · {day(d.created_at)}</span></span>
          <a href={"/api/documents/" + d.id} download className="rounded-md p-2 text-fg-soft hover:bg-brand/10 hover:text-fg" title={t("c.download")} aria-label={`${t("c.download")}: ${d.name}`}><Download size={15} /></a>
          {writable && <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${d.name}`} icon={<Trash2 size={15} />} onClick={async () => { if (await confirm.ask(t("confirm.delete", { name: d.name }))) rm.mutate(d.id); }} />}
        </div>
      ))}</div>}
      {confirm.node}
    </Card>
  );
}
