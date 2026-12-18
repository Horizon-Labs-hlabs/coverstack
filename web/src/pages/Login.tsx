import { useState, type ReactNode } from "react";
import { Navigate, useLocation, useNavigate } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { ApiError, get, post } from "../lib/api";
import { useAuth } from "../lib/auth";
import { t } from "../lib/i18n";
import { Button, ErrorBox, Field } from "../components/ui";
import { Lockup } from "../components/Logo";
import { RecoveryKey } from "../components/RecoveryKey";

type Step = "login" | "totp" | "recover" | "key";

export function LoginPage() {
  const { me, loading, refresh } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  // The invitation token sits in the fragment: browsers never send it, so it appears in no log.
  const invited = loc.pathname === "/register";
  const cfg = useQuery({ queryKey: ["authcfg"], queryFn: () => get<{ setup_required: boolean }>("/auth/config"), enabled: !invited });
  const register = invited || !!cfg.data?.setup_required;
  const [step, setStep] = useState<Step>("login");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const [key, setKey] = useState("");
  const [f, setF] = useState({ token: invited ? loc.hash.slice(1) : "", username: "", password: "", repeat: "", code: "", recovery: "" });
  const bind = (k: keyof typeof f) => ({ className: "input", value: f[k], onChange: (e: { target: { value: string } }) => setF((x) => ({ ...x, [k]: e.target.value })) });

  if (loading || cfg.isLoading) return null;
  if (me && !me.mfa_pending && step !== "key") return <Navigate to="/" replace />;

  const go = (s: Step) => { setErr(null); setF((x) => ({ ...x, password: "", repeat: "", code: "" })); setStep(s); };
  const enter = async () => { await refresh(); nav("/", { replace: true }); };
  const submit = async () => {
    setErr(null);
    if ((register || step === "recover") && step !== "totp" && f.password !== f.repeat) return setErr(t("password.mismatch"));
    setBusy(true);
    try {
      if (step === "totp") {
        await post("/auth/totp", { code: f.code });
        await enter();
      } else if (step === "recover") {
        const r = await post<{ mfa_required: boolean }>("/auth/recover", { username: f.username, recovery_key: f.recovery, password: f.password });
        if (r.mfa_required) go("totp"); else await enter();
      } else if (register) {
        const r = await post<{ recovery_key: string }>("/auth/register", { token: f.token.trim(), username: f.username, password: f.password });
        history.replaceState(null, "", "/login");
        setKey(r.recovery_key);
        setStep("key");
      } else {
        const r = await post<{ mfa_required: boolean }>("/auth/login", { username: f.username, password: f.password });
        if (r.mfa_required) go("totp"); else await enter();
      }
    } catch (e) {
      if (e instanceof ApiError && (e.code === "login_locked" || (step === "totp" && e.code === "unauthenticated"))) go("login");
      setF((x) => ({ ...x, code: "" }));
      setErr(e);
    } finally {
      setBusy(false);
    }
  };

  const newPassword = (
    <>
      <Field label={t(step === "recover" ? "recover.new" : "login.password")} hint={t("password.hint")}><input type="password" autoComplete="new-password" required minLength={12} {...bind("password")} /></Field>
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
  } else if (register) {
    [title, sub, button] = [t(invited ? "register.title" : "setup.title"), t(invited ? "register.sub" : "setup.sub"), t("setup.create")];
    body = <>{!invited && <Field label={t("setup.token")}><input autoComplete="off" spellCheck={false} required {...bind("token")} className="input font-mono" /></Field>}{username}{newPassword}</>;
  } else {
    [title, sub, button] = [t("login.title"), t("login.sub"), t("login.title")];
    body = <>{username}<Field label={t("login.password")}><input type="password" autoComplete="current-password" required {...bind("password")} /></Field></>;
  }

  return (
    <div className="scroll-thin flex h-full flex-col items-center overflow-y-auto bg-[radial-gradient(135%_105%_at_50%_-12%,#12463f_0%,#0a221e_46%,#05100e_100%)] px-4 py-10">
      <div className="my-auto w-full max-w-[420px]">
        <div className="mb-7 flex justify-center"><Lockup height={52} className="text-white" /></div>
        <div className="card p-6 shadow-2xl">
          <h1 className="m-0 text-[21px] font-extrabold">{step === "key" ? t("rk.title") : title}</h1>
          {step === "key" ? <div className="mt-2"><RecoveryKey value={key} onDone={() => void enter()} /></div> : (
            <form className="mt-1 flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); void submit(); }}>
              <p className="m-0 text-fg-soft">{sub}</p>
              <ErrorBox error={err} />
              {body}
              <Button type="submit" variant="primary" loading={busy} className="py-2.5">{button}</Button>
              {step === "login" && !register && <button type="button" className="text-[12.5px] text-fg-soft hover:text-fg" onClick={() => go("recover")}>{t("login.forgot")}</button>}
              {(step === "totp" || step === "recover") && <button type="button" className="text-[12.5px] text-fg-soft hover:text-fg" onClick={() => go("login")}>{t("login.back")}</button>}
            </form>
          )}
        </div>
        <p className="mt-6 text-center text-[11.5px] text-mist-soft">{t("footer")}</p>
      </div>
    </div>
  );
}
