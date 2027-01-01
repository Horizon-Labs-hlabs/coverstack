import { useEffect, useState, type ReactNode } from "react";
import { Navigate, useLocation, useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { ApiError, get, post } from "../lib/api";
import { useAuth } from "../lib/auth";
import { t, tx } from "../lib/i18n";
import { nextPath } from "../lib/next";
import { Button, Check, ErrorBox, Field } from "../components/ui";
import { Lockup } from "../components/Logo";
import { RecoveryKey } from "../components/RecoveryKey";

type Step = "login" | "totp" | "recover" | "key" | "sso";
interface Ticket { known: boolean; username: string }

export function LoginPage() {
  const { me, loading, refresh } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  // The invitation token sits in the fragment: browsers never send it, so it appears in no log.
  const invited = loc.pathname === "/register";
  const cfg = useQuery({ queryKey: ["authcfg"], queryFn: () => get<{ setup_required: boolean; oidc: string; remember_days: number }>("/auth/config") });
  // Coming back from the identity provider: "?oidc=1", or "?error=…" if it did not work out.
  const query = new URLSearchParams(loc.search);
  const back = query.has("oidc");
  const ticket = useQuery({ queryKey: ["ticket"], queryFn: () => get<Ticket>("/auth/oidc/ticket"), enabled: back, staleTime: 0, gcTime: 0 });
  const [step, setStep] = useState<Step>(back ? "sso" : "login");
  const create = step === "sso" && ticket.data?.known === false;
  const register = step !== "sso" && (invited || !!cfg.data?.setup_required);
  const [next] = useState(nextPath);
  // On a phone staying signed in is the default, on a shared computer it should be a choice.
  const [stay, setStay] = useState(() => (localStorage.getItem("cs.stay") ?? (matchMedia("(pointer: coarse)").matches ? "1" : "0")) === "1");
  const days = cfg.data?.remember_days ?? 0, remember = stay && days > 0;
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(() => (query.has("error") ? tx("err." + query.get("error"), t("err.oidc")) : null));
  const [key, setKey] = useState("");
  const [f, setF] = useState({ token: invited ? loc.hash.slice(1) : "", username: "", password: "", repeat: "", code: "", recovery: "" });
  const bind = (k: keyof typeof f) => ({ className: "input", value: f[k], onChange: (e: { target: { value: string } }) => setF((x) => ({ ...x, [k]: e.target.value })) });

  const suggested = ticket.data?.username;
  useEffect(() => { if (suggested) setF((x) => ({ ...x, username: suggested })); }, [suggested]);
  useEffect(() => { if (ticket.error) { setErr(ticket.error); setStep("login"); } }, [ticket.error]);

  if (loading || cfg.isLoading || ticket.isLoading) return null;
  if (me && !me.mfa_pending && step !== "key") return <Navigate to={next} replace />;

  const go = (s: Step) => { setErr(null); setF((x) => ({ ...x, password: "", repeat: "", code: "" })); setStep(s); };
  const enter = async () => { await refresh(); nav(next, { replace: true }); };
  const submit = async () => {
    setErr(null);
    if ((register || create || step === "recover") && step !== "totp" && f.password !== f.repeat) return setErr(t("password.mismatch"));
    setBusy(true);
    if (days) localStorage.setItem("cs.stay", stay ? "1" : "0");
    try {
      if (step === "totp") {
        await post("/auth/totp", { code: f.code });
        await enter();
      } else if (step === "recover") {
        const r = await post<{ mfa_required?: boolean; oidc_required?: boolean }>("/auth/recover", { username: f.username, recovery_key: f.recovery, password: f.password, remember });
        if (r.oidc_required) location.assign("/api/auth/oidc/start"); else if (r.mfa_required) go("totp"); else await enter();
      } else if (step === "sso" && !create) {
        await post("/auth/oidc/unlock", { password: f.password, remember });
        await enter();
      } else if (register || create) {
        const r = await post<{ recovery_key: string }>("/auth/register", { token: f.token.trim(), username: f.username, password: f.password, oidc: create, remember });
        history.replaceState(null, "", "/login");
        setKey(r.recovery_key);
        setStep("key");
      } else {
        const r = await post<{ mfa_required: boolean }>("/auth/login", { username: f.username, password: f.password, remember });
        if (r.mfa_required) go("totp"); else await enter();
      }
    } catch (e) {
      if (e instanceof ApiError && (e.code === "login_locked" || e.code === "oidc_expired" || (step === "totp" && e.code === "unauthenticated"))) go("login");
      setF((x) => ({ ...x, code: "" }));
      setErr(e);
    } finally {
      setBusy(false);
    }
  };

  const newPassword = (
    <>
      <Field label={t(step === "recover" ? "recover.new" : create ? "sso.vaultPassword" : "login.password")} hint={t("password.hint")}><input type="password" autoComplete="new-password" required minLength={12} {...bind("password")} /></Field>
      <Field label={t("password.repeat")}><input type="password" autoComplete="new-password" required {...bind("repeat")} /></Field>
    </>
  );
  const username = <Field label={t("login.username")}><input autoComplete="username" autoCapitalize="none" spellCheck={false} required {...bind("username")} /></Field>;
  let title: string, sub: string, button: string, body: ReactNode;
  if (step === "totp") {
    [title, sub, button] = [t("login.codeTitle"), t("login.code"), t("login.title")];
    body = <input inputMode="numeric" autoComplete="one-time-code" autoFocus required pattern="[0-9 ]{6,7}" maxLength={7} aria-label={t("login.code")} {...bind("code")} className="input text-center font-mono text-[20px] tracking-[0.3em]" />;
  } else if (step === "recover") {
    [title, sub, button] = [t("recover.title"), t("recover.sub"), t("recover.do")];
    body = <>{username}<Field label={t("recover.key")}><input autoComplete="off" spellCheck={false} required {...bind("recovery")} className="input font-mono" /></Field>{newPassword}</>;
  } else if (step === "sso") {
    [title, sub, button] = create ? [t("sso.create"), t("sso.createSub"), t("setup.create")] : [t("sso.unlock"), t("sso.unlockSub", { name: f.username }), t("sso.open")];
    body = create ? <>{username}{newPassword}</> : <Field label={t("sso.vaultPassword")}><input type="password" autoComplete="current-password" autoFocus required {...bind("password")} /></Field>;
  } else if (register) {
    [title, sub, button] = [t(invited ? "register.title" : "setup.title"), t(invited ? "register.sub" : "setup.sub"), t("setup.create")];
    body = <>{!invited && <Field label={t("setup.token")}><input autoComplete="off" spellCheck={false} required {...bind("token")} className="input font-mono" /></Field>}{username}{newPassword}</>;
  } else {
    [title, sub, button] = [t("login.title"), t("login.sub"), t("login.title")];
    body = <>{username}<Field label={t("login.password")}><input type="password" autoComplete="current-password" required {...bind("password")} /></Field></>;
  }

  return (
    <div className="scroll-thin flex h-full flex-col items-center overflow-y-auto bg-[radial-gradient(135%_105%_at_50%_-12%,#12463f_0%,#0a221e_46%,#05100e_100%)] px-4 pb-[calc(2.5rem+env(safe-area-inset-bottom))] pt-[calc(2.5rem+env(safe-area-inset-top))]">
      <div className="my-auto w-full max-w-[420px]">
        <div className="mb-7 flex justify-center"><Lockup height={52} className="text-white" /></div>
        <div className="card p-6 shadow-2xl max-sm:p-5">
          <h1 className="m-0 text-[21px] font-extrabold">{step === "key" ? t("rk.title") : title}</h1>
          {step === "key" ? <div className="mt-2"><RecoveryKey value={key} onDone={() => void enter()} /></div> : (
            <form className="mt-1 flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); void submit(); }}>
              <p className="m-0 text-fg-soft">{sub}</p>
              <ErrorBox error={err} />
              {body}
              {step !== "totp" && days > 0 && <Check checked={stay} onChange={setStay} hint={t("login.stayHint")}>{t("login.stay", { days })}</Check>}
              <Button type="submit" variant="primary" loading={busy} className="py-2.5">{button}</Button>
              {step === "login" && !invited && cfg.data?.oidc && <a href="/api/auth/oidc/start" className="inline-flex items-center justify-center rounded-[9px] border border-line px-3.5 py-2.5 font-head text-[12.5px] font-bold tracking-wide hover:border-brand hover:text-brand">{t("sso.with", { name: cfg.data.oidc })}</a>}
              {((step === "login" && !register) || (step === "sso" && !create)) && <button type="button" className="text-[12.5px] text-fg-soft hover:text-fg max-lg:min-h-10" onClick={() => go("recover")}>{t("login.forgot")}</button>}
              {(step === "totp" || step === "recover" || step === "sso") && <button type="button" className="text-[12.5px] text-fg-soft hover:text-fg max-lg:min-h-10" onClick={() => go("login")}>{t("login.back")}</button>}
            </form>
          )}
        </div>
        <p className="mt-6 text-center text-[11.5px] text-mist-soft">{t("footer")}</p>
      </div>
    </div>
  );
}
