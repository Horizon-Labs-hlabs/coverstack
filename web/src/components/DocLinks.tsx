import { ExternalLink, Plus, Trash2 } from "lucide-react";
import type { DocLink } from "../lib/api";
import { isWeb, linkTitle } from "../lib/format";
import { t } from "../lib/i18n";
import { Button } from "./ui";

/** Opens the document in its own system, in a new tab. The other side learns nothing about Coverstack. */
export const DocAnchor = ({ link, className }: { link: DocLink; className?: string }) => isWeb(link.url)
  ? <a href={link.url} target="_blank" rel="noopener noreferrer" className={"inline-flex min-w-0 items-center gap-1.5 break-words text-brand-deep dark:text-brand-lite " + (className ?? "")}><ExternalLink size={13} className="shrink-0" />{linkTitle(link)}</a>
  : null;

export function LinkFields({ value, onChange }: { value: DocLink[]; onChange: (v: DocLink[]) => void }) {
  const set = (i: number, p: Partial<DocLink>) => onChange(value.map((x, k) => (k === i ? { ...x, ...p } : x)));
  return (
    <div className="flex flex-col gap-2 sm:col-span-2">
      <p className="m-0 text-[12px] text-fg-soft">{t("ln.hint")}</p>
      {value.map((l, i) => (
        <div key={i} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 rounded-lg bg-soft p-2 sm:grid-cols-[minmax(0,3fr)_minmax(0,2fr)_auto]">
          <input className="input col-span-2 sm:col-span-1" type="url" required pattern="[Hh][Tt][Tt][Pp][Ss]?://.+" maxLength={1000} placeholder="https://paperless.example.com/documents/123/" aria-label={t("ln.url")} value={l.url}
            onChange={(e) => set(i, { url: e.target.value })} onBlur={() => { const url = l.url.trim(); if (url && !url.includes("://")) set(i, { url: "https://" + url }); }} />
          <input className="input" maxLength={120} placeholder={isWeb(l.url) ? linkTitle({ title: "", url: l.url }) : t("ln.name")} aria-label={t("ln.name")} value={l.title} onChange={(e) => set(i, { title: e.target.value })} />
          <Button size="sm" variant="ghost" aria-label={`${t("remove")}: ${linkTitle(l)}`} icon={<Trash2 size={15} />} onClick={() => onChange(value.filter((_, k) => k !== i))} />
        </div>
      ))}
      <Button size="sm" className="self-start" icon={<Plus size={14} />} disabled={value.length >= 50} onClick={() => onChange([...value, { title: "", url: "" }])}>{t("ln.add")}</Button>
    </div>
  );
}
