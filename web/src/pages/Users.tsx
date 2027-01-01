import { useState } from "react";
import { Navigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2, UserPlus } from "lucide-react";
import { del, get, patch, post } from "../lib/api";
import { useAuth } from "../lib/auth";
import { dateTime } from "../lib/format";
import { t } from "../lib/i18n";
import { Badge, Button, Card, CopyButton, ErrorBox, Modal, PageHeader, toast, useConfirm } from "../components/ui";

interface User { id: string; username: string; role: "admin" | "user"; disabled: boolean; totp_enabled: boolean; oidc_linked: boolean; last_login_at: string | null }
interface Invite { id: string; role: string; created_by: string; expires_at: string }

export function UsersPage() {
  const me = useAuth().me!;
  const isAdmin = me.role === "admin";
  const qc = useQueryClient();
  const users = useQuery({ queryKey: ["users"], queryFn: () => get<User[]>("/users"), enabled: isAdmin });
  const invites = useQuery({ queryKey: ["invites"], queryFn: () => get<Invite[]>("/invites"), enabled: isAdmin });
  const [link, setLink] = useState("");
  const confirm = useConfirm();
  const opts = { onSettled: () => { void qc.invalidateQueries({ queryKey: ["users"] }); void qc.invalidateQueries({ queryKey: ["invites"] }); }, onError: toast.err };
  const invite = useMutation({ mutationFn: () => post<{ token: string }>("/invites", { role: "user" }), ...opts, onSuccess: (r) => setLink(`${location.origin}/register#${r.token}`) });
  const change = useMutation({ mutationFn: (u: User) => patch("/users/" + u.id, { role: u.role, disabled: u.disabled }), ...opts });
  const remove = useMutation({ mutationFn: (path: string) => del(path), ...opts });
  if (!isAdmin) return <Navigate to="/" replace />;
  return (
    <>
      <PageHeader kicker={t("nav.admin")} title={t("usr.title")} sub={t("usr.sub")} actions={<Button variant="primary" loading={invite.isPending} icon={<UserPlus size={15} />} onClick={() => invite.mutate()}>{t("usr.invite")}</Button>} />
      <ErrorBox error={users.error} />
      <Card pad={false} className="mb-5">
        <div className="scroll-thin overflow-x-auto">
          <table className="data stack wrap">
            <thead><tr><th>{t("login.username")}</th><th>{t("usr.role")}</th><th>{t("usr.totp")}</th><th>{t("usr.lastLogin")}</th><th /></tr></thead>
            <tbody>{users.data?.map((u) => (
              <tr key={u.id}>
                <td className="font-medium">{u.username} {u.id === me.id && <Badge>{t("usr.you")}</Badge>} {u.disabled && <Badge tone="crit">{t("usr.disabled")}</Badge>}</td>
                <td>{t(`usr.${u.role}`)}</td><td>{u.oidc_linked ? <Badge tone="brand">SSO</Badge> : u.totp_enabled ? <Badge tone="brand">{t("yes")}</Badge> : <Badge tone="warn">{t("no")}</Badge>}</td><td className="num">{u.last_login_at ? dateTime(u.last_login_at) : t("usr.never")}</td>
                <td className="whitespace-nowrap text-right max-sm:-ml-2.5 max-sm:!whitespace-normal max-sm:text-left">{u.id !== me.id && <>
                  <Button size="sm" variant="ghost" onClick={() => change.mutate({ ...u, role: u.role === "admin" ? "user" : "admin" })}>{t(u.role === "admin" ? "usr.makeUser" : "usr.makeAdmin")}</Button>
                  <Button size="sm" variant="ghost" onClick={() => change.mutate({ ...u, disabled: !u.disabled })}>{t(u.disabled ? "usr.enable" : "usr.disable")}</Button>
                  <Button size="sm" variant="ghost" aria-label={`${t("delete")}: ${u.username}`} icon={<Trash2 size={14} />} onClick={async () => { if (await confirm.ask(t("usr.delete", { name: u.username }))) remove.mutate("/users/" + u.id); }} />
                </>}</td>
              </tr>))}</tbody>
          </table>
        </div>
      </Card>
      {!!invites.data?.length && (
        <Card title={t("usr.invites")} pad={false}>{invites.data.map((i) => (
          <div key={i.id} className="flex items-center justify-between gap-3 border-b border-line px-4 py-2.5 last:border-0"><span>{i.created_by} <span className="text-fg-soft">· {t("usr.expires", { date: dateTime(i.expires_at) })}</span></span><Button size="sm" variant="ghost" aria-label={t("delete")} icon={<Trash2 size={14} />} onClick={() => remove.mutate("/invites/" + i.id)} /></div>))}</Card>
      )}
      <Modal open={!!link} onClose={() => setLink("")} title={t("usr.invite")} footer={<><CopyButton text={link} /><Button variant="primary" onClick={() => setLink("")}>{t("close")}</Button></>}>
        <p className="mt-0">{t("usr.inviteText")}</p><code className="block break-all rounded-lg bg-soft p-3 text-[13px]">{link}</code>
      </Modal>
      {confirm.node}
    </>
  );
}
