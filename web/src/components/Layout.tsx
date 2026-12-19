import { useEffect, useState, type ReactNode } from "react";
import { NavLink, Outlet, useLocation } from "react-router";
import { CalendarRange, Contact, Languages, LayoutDashboard, HousePlus, Landmark, LogOut, Menu, Moon, Palmtree, Presentation, ReceiptText, Share2, ShieldCheck, Sun, SunMoon, UserRound, Users } from "lucide-react";
import { post } from "../lib/api";
import { useAuth } from "../lib/auth";
import { applyTheme, cx, getTheme, type Theme } from "../lib/format";
import { getLang, setLang, t } from "../lib/i18n";
import { useSpaces } from "../lib/records";
import { Lockup } from "./Logo";

function Item({ to, icon, count, children }: { to: string; icon: ReactNode; count?: number; children: ReactNode }) {
  return (
    <NavLink to={to} end={to === "/"} className={({ isActive }) => cx("flex items-center gap-3 rounded-lg px-3 py-2 text-[13.5px] transition-colors",
      isActive ? "bg-brand/18 text-white [&>svg]:text-brand-lite" : "text-mist-soft hover:bg-white/5 hover:text-mist")}>
      {icon}{children}{!!count && <span className="ml-auto rounded-full bg-brand px-1.5 text-[11px] font-bold text-white" title={t("hh.invited")}>{count}</span>}
    </NavLink>
  );
}

const Group = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="mt-5"><div className="kicker mb-1.5 px-3 text-[10px] text-mist-soft">{label}</div><div className="flex flex-col gap-0.5">{children}</div></div>
);

/** Open invitations are counted here, so that they get noticed. */
function Together() {
  const open = useSpaces().data?.filter((s) => !s.accepted).length;
  return (
    <Group label={t("nav.together")}>
      <Item to="/household" count={open} icon={<HousePlus size={17} />}>{t("nav.household")}</Item>
      <Item to="/sharing" icon={<Share2 size={17} />}>{t("nav.sharing")}</Item>
    </Group>
  );
}

const logout = async () => {
  await post("/auth/logout").catch(() => {});
  location.replace("/login"); // full load: nothing decrypted stays in memory
};

/** Signs out an unattended browser, so that no balance stays on the screen. */
function useIdleLogout(seconds: number) {
  useEffect(() => {
    let last = Date.now();
    const touch = () => { last = Date.now(); };
    const events = ["pointerdown", "keydown", "scroll", "pointermove"] as const;
    events.forEach((e) => window.addEventListener(e, touch, { passive: true, capture: true }));
    const timer = setInterval(() => { if (Date.now() - last > seconds * 1000) void logout(); }, 15_000);
    return () => { clearInterval(timer); events.forEach((e) => window.removeEventListener(e, touch, { capture: true })); };
  }, [seconds]);
}

export function Layout() {
  const me = useAuth().me!;
  const loc = useLocation();
  const [open, setOpen] = useState(false);
  const [theme, setTheme] = useState<Theme>(getTheme());
  useIdleLogout(me.idle_seconds);
  useEffect(() => setOpen(false), [loc.pathname]);
  const ThemeIcon = { dark: Moon, light: Sun, system: SunMoon }[theme];
  const cycle = () => {
    const n = ({ system: "dark", dark: "light", light: "system" } as const)[theme];
    applyTheme(n); setTheme(n);
  };
  const small = "rounded-md p-2 text-mist-soft hover:bg-white/5 hover:text-mist";

  const sidebar = (
    <aside className="flex h-full w-[248px] shrink-0 flex-col bg-dark-1 text-mist">
      <div className="px-5 pb-1 pt-6"><Lockup height={36} className="text-white" /><div className="mt-2 font-head text-[9.5px] font-semibold uppercase tracking-[0.14em] text-mist-soft">{t("tagline")}</div></div>
      <nav className="scroll-thin flex-1 overflow-y-auto px-3 pb-4">
        {!me.must_enroll && <>
          <Group label={t("nav.overview")}>
            <Item to="/" icon={<LayoutDashboard size={17} />}>{t("nav.dashboard")}</Item>
            <Item to="/forecast" icon={<CalendarRange size={17} />}>{t("nav.forecast")}</Item>
            <Item to="/review" icon={<Presentation size={17} />}>{t("nav.review")}</Item>
          </Group>
          <Group label={t("nav.protect")}>
            <Item to="/insurance" icon={<ShieldCheck size={17} />}>{t("nav.insurance")}</Item>
            <Item to="/contacts" icon={<Contact size={17} />}>{t("nav.contacts")}</Item>
          </Group>
          <Group label={t("nav.money")}>
            <Item to="/contracts" icon={<ReceiptText size={17} />}>{t("nav.contracts")}</Item>
            <Item to="/plans" icon={<Palmtree size={17} />}>{t("nav.plans")}</Item>
            <Item to="/accounts" icon={<Landmark size={17} />}>{t("nav.accounts")}</Item>
          </Group>
          <Together />
          {me.role === "admin" && <Group label={t("nav.admin")}><Item to="/users" icon={<Users size={17} />}>{t("nav.users")}</Item></Group>}
        </>}
      </nav>
      <div className="border-t border-dark-line px-3 py-3">
        <NavLink to="/profile" className="flex items-center gap-3 rounded-lg px-2 py-2 hover:bg-white/5">
          <span className="grid h-8 w-8 place-items-center rounded-full bg-brand/25 text-brand-lite"><UserRound size={16} /></span>
          <span className="min-w-0 leading-tight"><span className="block truncate text-[13px] font-semibold text-white">{me.username}</span><span className="block text-[11px] text-mist-soft">{t("nav.profile")}</span></span>
        </NavLink>
        <div className="mt-1 flex items-center gap-1">
          <button type="button" title={t(`theme.${theme}`)} aria-label={t(`theme.${theme}`)} onClick={cycle} className={small}><ThemeIcon size={16} /></button>
          <button type="button" title="Sprache / Language" onClick={() => setLang(getLang() === "de" ? "en" : "de")} className={cx(small, "flex items-center gap-1 text-[11px] font-bold")}><Languages size={16} /> {getLang().toUpperCase()}</button>
          <span className="flex-1" />
          <button type="button" title={t("nav.logout")} aria-label={t("nav.logout")} onClick={() => void logout()} className={small}><LogOut size={16} /></button>
        </div>
      </div>
    </aside>
  );

  return (
    <div className="flex h-full">
      <div className="hidden lg:block">{sidebar}</div>
      {open && <div className="fixed inset-0 z-40 flex lg:hidden">{sidebar}<button type="button" className="flex-1 bg-dark-2/60" onClick={() => setOpen(false)} aria-label={t("close")} /></div>}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="no-print flex items-center gap-3 border-b border-line px-4 py-2.5 lg:hidden">
          <button type="button" onClick={() => setOpen(true)} className="p-1" aria-label={t("nav.menu")}><Menu size={20} /></button>
          <Lockup height={24} className="text-navy dark:text-white" />
        </div>
        <main className="scroll-thin min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto max-w-[1240px] px-4 py-6 sm:px-5 lg:px-9 lg:py-8"><Outlet /></div>
          <footer className="px-9 pb-6 pt-2 text-center text-[11.5px] text-fg-soft">{t("footer")} · Coverstack {me.version}</footer>
        </main>
      </div>
    </div>
  );
}
