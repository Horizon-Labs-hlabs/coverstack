import { useState } from "react";
import { Link, useParams } from "react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Eye, LogOut, UserRoundPlus, X } from "lucide-react";
import { AREAS, del, post, type Area, type Space } from "../lib/api";
import { useAuth } from "../lib/auth";
import { t } from "../lib/i18n";
import { PlaceCtx, useSpaces } from "../lib/records";
import { Badge, Button, Card, Check, Empty, ErrorBox, Field, Modal, PageHeader, Spinner, toast, useConfirm } from "../components/ui";
import { AccountsPage } from "./Accounts";
import { ContractTable } from "./Contracts";
import { InsuranceDetailPage, InsurancePage } from "./Insurance";
import { PlansPage } from "./Plans";

/** Name and password of the person who gets access; used for areas and households alike. */
export function ShareDialog({ spaces, title, text, areas, onClose }: { spaces: string[]; title: string; text: string; areas?: Space[]; onClose: () => void }) {
  const qc = useQueryClient();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [chosen, setChosen] = useState(spaces);
  const m = useMutation({
    mutationFn: () => post("/shares", { username: username.trim(), spaces: chosen, password }),
    onSuccess: () => { toast.ok(t("saved")); onClose(); },
    onSettled: () => qc.invalidateQueries({ queryKey: ["spaces"] }),
  });
  return (
    <Modal open onClose={onClose} title={title} onSubmit={() => m.mutate()}
      footer={<><Button onClick={onClose}>{t("cancel")}</Button><Button type="submit" variant="primary" disabled={!chosen.length} loading={m.isPending}>{t("sh.give")}</Button></>}>
      <div className="flex flex-col gap-4">
        <p className="m-0 text-fg-soft">{text}</p><ErrorBox error={m.error} />
        <Field label={t("login.username")} hint={t("sh.userHint")}><input className="input" autoComplete="off" autoCapitalize="none" spellCheck={false} required maxLength={64} value={username} onChange={(e) => setUsername(e.target.value)} /></Field>
        {areas && <fieldset className="m-0 flex flex-col gap-2 border-0 p-0"><legend className="mb-2 p-0 text-[12.5px] font-semibold">{t("sh.areas")}</legend>
          {areas.map((s) => <Check key={s.id} checked={chosen.includes(s.id)} hint={t(`areaHint.${s.area as Area}`)} onChange={(v) => setChosen((x) => (v ? [...x, s.id] : x.filter((i) => i !== s.id)))}>{t(`area.${s.area as Area}`)}</Check>)}
        </fieldset>}
        <Field label={t("me.confirmPassword")}><input className="input" type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} /></Field>
      </div>
    </Modal>
  );
}

/** Withdraws access or leaves; the space gets a new key either way. */
export function useRemoveMember(done?: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ space, user }: { space: string; user: string }) => del(`/spaces/${space}/members/${user}`),
    onSuccess: () => { toast.ok(t("sh.removed")); done?.(); for (const k of ["spaces", "overview", "forecast", "month"]) void qc.invalidateQueries({ queryKey: [k] }); },
    onError: toast.err,
  });
}

const byArea = (a: Space, b: Space) => AREAS.indexOf(a.area as Area) - AREAS.indexOf(b.area as Area);

export function SharingPage() {
  const me = useAuth().me!;
  const q = useSpaces();
  const [open, setOpen] = useState(false);
  const confirm = useConfirm();
  const remove = useRemoveMember();
  if (q.isLoading) return <Spinner />;
  const areas = (q.data ?? []).filter((s) => s.area !== "shared").sort(byArea);
  const own = areas.filter((s) => s.own), others = areas.filter((s) => !s.own);
  const owners = [...new Map(others.map((s) => [s.owner_id, s.owner]))];
  return (
    <>
      <PageHeader kicker={t("nav.together")} title={t("sh.title")} sub={t("sh.sub")} actions={<Button variant="primary" icon={<UserRoundPlus size={15} />} onClick={() => setOpen(true)}>{t("sh.give")}</Button>} />
      <ErrorBox error={q.error} />
      <div className="grid items-start gap-5 lg:grid-cols-2">
        <Card title={t("sh.mine")} pad={false}>
          {own.map((s) => {
            const readers = s.members.filter((m) => m.user_id !== me.id);
            return (
              <div key={s.id} className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-line px-4 py-3 last:border-0">
                <span className="min-w-[150px] flex-1 font-medium">{t(`area.${s.area as Area}`)}</span>
                {readers.length === 0 ? <span className="text-[13px] text-fg-soft">{t("sh.onlyYou")}</span> : readers.map((m) => (
                  <Badge key={m.user_id} tone="brand"><Eye size={12} /> {m.username}
                    <button type="button" className="rounded p-0.5 hover:bg-brand/20 max-lg:-my-1 max-lg:-mr-1.5 max-lg:p-2" aria-label={`${t("sh.revoke")}: ${m.username}, ${t(`area.${s.area as Area}`)}`}
                      onClick={async () => { if (await confirm.ask(t("sh.revokeAsk", { name: m.username, area: t(`area.${s.area as Area}`) }), t("sh.revoke"))) remove.mutate({ space: s.id, user: m.user_id }); }}><X size={12} /></button></Badge>
                ))}
              </div>
            );
          })}
        </Card>
        <Card title={t("sh.others")} pad={false}>
          {owners.length === 0 ? <Empty icon={<Eye size={28} />}>{t("sh.noOthers")}</Empty> : owners.map(([id, name]) => (
            <div key={id} className="border-b border-line px-4 py-3 last:border-0">
              <div className="mb-2 font-medium">{name}</div>
              <div className="flex flex-wrap gap-2">{others.filter((s) => s.owner_id === id).map((s) => (
                <Link key={s.id} to={s.id} className="inline-flex items-center gap-1.5 rounded-lg border border-line px-3 py-1.5 text-[13px] hover:border-brand hover:text-brand"><Eye size={14} />{t(`area.${s.area as Area}`)}</Link>
              ))}</div>
            </div>
          ))}
        </Card>
      </div>
      {open && <ShareDialog spaces={[]} areas={own} title={t("sh.give")} text={t("sh.giveText")} onClose={() => setOpen(false)} />}
      {confirm.node}
    </>
  );
}

/** Somebody else's area, read only. */
export function SharedAreaPage() {
  const me = useAuth().me!;
  const { space, id } = useParams();
  const q = useSpaces();
  const confirm = useConfirm();
  const leave = useRemoveMember();
  if (q.isLoading) return <Spinner />;
  const s = q.data?.find((x) => x.id === space && x.area !== "shared" && !x.own);
  if (!s) return <Card><Empty>{q.error ? <ErrorBox error={q.error} /> : t("sh.gone")}</Empty></Card>;
  const area = s.area as Area;
  return (
    <PlaceCtx.Provider value={{ id: s.id, base: "/sharing/" + s.id, writable: false }}>
      {id ? <InsuranceDetailPage /> : <>
        <Link to="/sharing" className="mb-3 inline-flex items-center gap-1 text-[12.5px] text-fg-soft hover:text-fg"><ArrowLeft size={14} /> {t("nav.sharing")}</Link>
        <PageHeader kicker={t("sh.from", { name: s.owner })} title={t(`area.${area}`)} sub={t("sh.readOnly")}
          actions={<Button icon={<LogOut size={14} />} onClick={async () => { if (await confirm.ask(t("sh.leaveAsk", { name: s.owner }), t("sh.leave"))) leave.mutate({ space: s.id, user: me.id }); }}>{t("sh.leave")}</Button>} />
        {area === "insurance" && <InsurancePage />}
        {area === "costs" && <ContractTable kinds={["expense"]} />}
        {area === "income" && <ContractTable kinds={["income"]} />}
        {area === "investments" && <div className="flex flex-col gap-5"><AccountsPage /><ContractTable kinds={["saving"]} /></div>}
        {area === "plans" && <PlansPage />}
      </>}
      {confirm.node}
    </PlaceCtx.Provider>
  );
}
