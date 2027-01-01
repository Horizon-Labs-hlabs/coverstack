import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, get, post } from "../lib/api";
import { useAuth } from "../lib/auth";
import { dateTime } from "../lib/format";
import { t, tx } from "../lib/i18n";
import { Reminder } from "../components/Reminder";
import { RecoveryKey } from "../components/RecoveryKey";
import { Badge, Button, Card, CopyButton, ErrorBox, Field, Modal, PageHeader, toast } from "../components/ui";

interface Session { ip: string; user_agent: string; created_at: string; last_seen_at: string; current: boolean; remember: boolean; expires_at: string }
interface Event { at: string; ip: string; action: string; detail: string }
interface Setup { secret: string; uri: string; qr: string[] }

export function ProfilePage() {
  const me = useAuth().me!;
  const [sp, setSp] = useSearchParams();
  useEffect(() => { // back from linking the identity provider
    if (sp.has("oidc")) toast.ok(t("sso.linked"));
    else if (sp.has("error")) toast.err(new Error(tx("err." + sp.get("error"), t("err.oidc"))));
    else return;
    setSp({}, { replace: true });
  }, [sp, setSp]);
  return (
    <>
      <PageHeader kicker={me.username} title={t("me.title")} />
      {me.must_enroll && <div role="status" className="mb-5 rounded-lg border border-brand/40 bg-brand/10 px-4 py-3 font-medium">{t("me.enroll")}</div>}
      {me.must_enroll ? <div className="max-w-[560px]"><Totp /></div> : (
        <div className="grid items-start gap-5 lg:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-5"><Reminder /><Totp />{(me.oidc_name || me.oidc_linked) && <Sso />}<Password /><Recovery /><Export /><Delete /></div>
          <div className="flex min-w-0 flex-col gap-5"><Sessions /><Activity /></div>
        </div>
      )}
    </>
  );
}

/** Draws the code locally as SVG: the secret never leaves this browser and server. */
function QR({ rows }: { rows: string[] }) {
  const d = rows.map((r, y) => [...r].map((c, x) => (c === "1" ? `M${x} ${y}h1v1h-1z` : "")).join("")).join("");
  return <svg viewBox={`-4 -4 ${rows.length + 8} ${rows.length + 8}`} className="h-[200px] w-[200px] rounded-lg bg-white" shapeRendering="crispEdges" role="img" aria-label="QR-Code"><path d={d} fill="#000" /></svg>;
}

function Totp() {
  const { me, refresh } = useAuth();
  const [setup, setSetup] = useState<Setup | null>(null);
  const [code, setCode] = useState("");
  const [off, setOff] = useState(false);
  const [password, setPassword] = useState("");
  const close = async () => { setSetup(null); setOff(false); setCode(""); setPassword(""); await refresh(); };
  const start = useMutation({ mutationFn: () => post<Setup>("/me/totp/setup"), onSuccess: setSetup });
  const enable = useMutation({ mutationFn: () => post("/me/totp/enable", { code }), onSuccess: close, onError: () => setCode("") });
  const disable = useMutation({ mutationFn: () => post("/me/totp/disable", { password, code }), onSuccess: close });
  const codeField = <Field label={t("login.code")}><input className="input font-mono tracking-[0.2em]" inputMode="numeric" autoComplete="one-time-code" required pattern="[0-9 ]{6,7}" maxLength={7} value={code} onChange={(e) => setCode(e.target.value)} /></Field>;
  return (
    <Card title={t("me.totp")}>
      {me?.totp_enabled ? (
        <div className="flex items-center justify-between gap-3"><span><Badge tone="brand">✓</Badge> {t("me.totpOn")}</span><Button size="sm" className="shrink-0" onClick={() => setOff(true)}>{t("me.totpDisable")}</Button></div>
      ) : !setup ? (
        <div className="flex items-center justify-between gap-3"><span className="text-fg-soft">{t(me?.oidc_session ? "me.totpSso" : "me.totpOff")}</span><Button variant={me?.oidc_session ? "secondary" : "primary"} loading={start.isPending} onClick={() => start.mutate()}>{t("me.totpStart")}</Button></div>
      ) : (
        <form className="flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); enable.mutate(); }}>
          <p className="m-0 text-fg-soft">{t("me.totpScan")}</p>
          <div className="flex flex-wrap items-center gap-4"><QR rows={setup.qr} /><div className="flex min-w-0 flex-1 flex-col items-start gap-2"><code className="break-words text-[14px]">{setup.secret.replace(/(.{4})(?=.)/g, "$1 ")}</code><CopyButton text={setup.secret} /></div></div>
          <ErrorBox error={enable.error} />{codeField}
          <Button type="submit" variant="primary" loading={enable.isPending}>{t("me.totpConfirm")}</Button>
        </form>
      )}
      <ErrorBox error={start.error} />
      <Modal open={off} onClose={() => setOff(false)} title={t("me.totpDisable")} onSubmit={() => disable.mutate()} footer={<><Button onClick={() => setOff(false)}>{t("cancel")}</Button><Button type="submit" variant="danger" loading={disable.isPending}>{t("remove")}</Button></>}>
        <div className="flex flex-col gap-4"><p className="m-0 text-fg-soft">{t("me.totpDisableText")}</p><ErrorBox error={disable.error} />
          <Field label={t("me.current")}><input className="input" type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} /></Field>{codeField}</div>
      </Modal>
    </Card>
  );
}

function Password() {
  const empty = { current: "", next: "", repeat: "" };
  const [f, setF] = useState(empty);
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: async () => {
      if (f.next !== f.repeat) throw new Error(t("password.mismatch"));
      await post("/me/password", { current: f.current, new: f.next });
    },
    onSuccess: () => { setF(empty); toast.ok(t("me.changed")); void qc.invalidateQueries({ queryKey: ["sessions"] }); },
  });
  const inp = (k: keyof typeof f, ac: string) => <input className="input" type="password" autoComplete={ac} required value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} />;
  return (
    <Card title={t("me.password")}>
      <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); m.mutate(); }}>
        <ErrorBox error={m.error} />
        <Field label={t("me.current")}>{inp("current", "current-password")}</Field>
        <Field label={t("me.new")} hint={t("password.hint")}>{inp("next", "new-password")}</Field>
        <Field label={t("password.repeat")}>{inp("repeat", "new-password")}</Field>
        <Button type="submit" variant="primary" className="self-start" loading={m.isPending}>{t("save")}</Button>
      </form>
    </Card>
  );
}

/** An action that needs the password once more. */
function Confirmed({ title, text, button, danger, run }: { title: string; text: string; button: string; danger?: boolean; run: (password: string) => Promise<unknown> }) {
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const m = useMutation({ mutationFn: () => run(password), onSuccess: () => { setOpen(false); setPassword(""); } });
  const close = () => { setOpen(false); setPassword(""); m.reset(); };
  return (
    <Card title={title}>
      <div className="flex flex-col items-start gap-3"><p className="m-0 text-fg-soft">{text}</p><Button variant={danger ? "danger" : "secondary"} onClick={() => setOpen(true)}>{button}</Button></div>
      <Modal open={open} onClose={close} title={title} onSubmit={() => m.mutate()} footer={<><Button onClick={close}>{t("cancel")}</Button><Button type="submit" variant={danger ? "danger" : "primary"} loading={m.isPending}>{button}</Button></>}>
        <div className="flex flex-col gap-4"><p className="m-0">{text}</p><ErrorBox error={m.error} />
          <Field label={t("me.confirmPassword")}><input className="input" type="password" autoComplete="current-password" autoFocus required value={password} onChange={(e) => setPassword(e.target.value)} /></Field></div>
      </Modal>
    </Card>
  );
}

function Sso() {
  const { me, refresh } = useAuth();
  const name = me!.oidc_name || "SSO";
  return me!.oidc_linked
    ? <Confirmed title={t("sso.title", { name })} text={t("sso.unlinkText")} button={t("sso.unlink")} run={async (password) => { await post("/me/oidc/unlink", { password }); await refresh(); }} />
    : <Confirmed title={t("sso.title", { name })} text={t("sso.linkText", { name })} button={t("sso.link")} run={async (password) => location.assign((await post<{ url: string }>("/me/oidc/link", { password })).url)} />;
}

function Recovery() {
  const [key, setKey] = useState("");
  return (
    <>
      <Confirmed title={t("me.recovery")} text={t("me.recoveryText")} button={t("me.recoveryNew")} run={async (password) => setKey((await post<{ recovery_key: string }>("/me/recovery-key", { password })).recovery_key)} />
      <Modal open={!!key} onClose={() => setKey("")} title={t("rk.title")}><RecoveryKey value={key} onDone={() => setKey("")} /></Modal>
    </>
  );
}

const Export = () => (
  <Confirmed title={t("me.export")} text={t("me.exportText")} button={t("me.export")} run={async (password) => {
    const url = URL.createObjectURL(new Blob([JSON.stringify(await api("/export", { body: { password } }), null, 2)], { type: "application/json" }));
    const a = document.createElement("a");
    a.href = url; a.download = "coverstack-export.json"; a.click();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  }} />
);

const Delete = () => <Confirmed danger title={t("me.delete")} text={t("me.deleteText")} button={t("me.delete")} run={async (password) => { await post("/me/delete", { password }); location.assign("/login"); }} />;

function device(ua: string): string {
  const b = /Edg\//.test(ua) ? "Edge" : /Firefox\//.test(ua) ? "Firefox" : /Chrome\//.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : "Browser";
  const o = /iPhone|iPad/.test(ua) ? "iOS" : /Android/.test(ua) ? "Android" : /Mac OS/.test(ua) ? "macOS" : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : "";
  return o ? `${b} · ${o}` : b;
}

function Sessions() {
  const q = useQuery({ queryKey: ["sessions"], queryFn: () => get<Session[]>("/me/sessions") });
  const m = useMutation({ mutationFn: () => post("/me/sessions/revoke"), onSuccess: () => q.refetch(), onError: toast.err });
  return (
    <Card title={t("me.sessions")} pad={false} actions={(q.data?.length ?? 0) > 1 && <Button size="sm" loading={m.isPending} onClick={() => m.mutate()}>{t("me.revoke")}</Button>}>
      {q.data?.map((s, i) => <div key={i} className="flex items-center justify-between gap-3 border-b border-line px-4 py-2.5 last:border-0"><span>{device(s.user_agent)}<span className="block text-[12px] text-fg-soft">{s.ip} · {t("me.lastSeen", { date: dateTime(s.last_seen_at) })}{s.remember && ` · ${t("me.until", { date: dateTime(s.expires_at) })}`}</span></span>{s.current && <Badge tone="brand">{t("me.thisDevice")}</Badge>}</div>)}
    </Card>
  );
}

function Activity() {
  const q = useQuery({ queryKey: ["activity"], queryFn: () => get<Event[]>("/me/activity"), staleTime: 0 });
  return (
    <Card title={t("me.activity")} pad={false}>
      <div className="scroll-thin max-h-[520px] overflow-y-auto">
        {q.data?.map((e, i) => <div key={i} className="flex items-center justify-between gap-3 border-b border-line px-4 py-2 last:border-0"><span>{tx("act." + e.action, e.action)}{/^(user|share)\./.test(e.action) && e.detail && <span className="text-fg-soft"> · {e.detail}</span>}{e.action.endsWith("_failed") && <> <Badge tone="warn">!</Badge></>}</span><span className="text-right text-[12px] text-fg-soft">{dateTime(e.at)}<span className="block">{e.ip}</span></span></div>)}
      </div>
    </Card>
  );
}
