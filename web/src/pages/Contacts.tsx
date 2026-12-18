import { Link } from "react-router";
import { Contact as Icon, Mail, Phone, Siren } from "lucide-react";
import { t, tx } from "../lib/i18n";
import { today } from "../lib/format";
import { isEnded, useRecords } from "../lib/records";
import { Card, Empty, ErrorBox, PageHeader, Spinner } from "../components/ui";

export function ContactsPage() {
  const q = useRecords("contracts");
  if (q.isLoading) return <Spinner />;
  const now = today();
  const list = (q.data ?? []).filter((c) => !isEnded(c, now) && (c.contact.name || c.contact.phone || c.contact.email || c.claims_phone));
  const link = "inline-flex items-center gap-2 break-all text-brand-deep dark:text-brand-lite";
  const tel = (v: string) => "tel:" + v.replace(/[^\d+]/g, "");
  return (
    <>
      <PageHeader kicker={t("nav.protect")} title={t("ppl.title")} sub={t("ppl.sub")} />
      <ErrorBox error={q.error} />
      {list.length === 0 && !q.error && <Card><Empty icon={<Icon size={32} />}>{t("ppl.empty")}</Empty></Card>}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {list.map((c) => (
          <section key={c.id} className="card flex flex-col gap-1.5 p-4">
            <h2 className="m-0 text-[15px] font-bold">{c.contact.name || c.provider || c.name}</h2>
            <div className="text-[13px] text-fg-soft">{[c.contact.role, c.contact.name && c.provider].filter(Boolean).join(" · ")}</div>
            {c.contact.phone && <a className={link} href={tel(c.contact.phone)}><Phone size={14} className="shrink-0" />{c.contact.phone}</a>}
            {c.contact.email && <a className={link} href={"mailto:" + encodeURIComponent(c.contact.email)}><Mail size={14} className="shrink-0" />{c.contact.email}</a>}
            {c.claims_phone && <a className={link} href={tel(c.claims_phone)}><Siren size={14} className="shrink-0" />{t("c.claims")}: {c.claims_phone}</a>}
            <Link to={c.kind === "insurance" ? "/insurance/" + c.id : "/contracts?tab=" + c.kind} className="mt-auto border-t border-line pt-2 text-[12.5px] text-fg-soft hover:text-fg">{tx("cat." + c.category)} · {c.name}{c.number && ` · ${c.number}`}</Link>
          </section>
        ))}
      </div>
    </>
  );
}
