import { useEffect, useRef, useState, type ReactNode } from "react";
import { NavLink, Outlet, useLocation } from "react-router";
import { CalendarRange, Contact, Languages, LayoutDashboard, HousePlus, Landmark, LogOut, Menu, Moon, Palmtree, ChartPie, ReceiptText, Share2, ShieldCheck, Sun, SunMoon, UserRound, Users } from "lucide-react";
import { post } from "../lib/api";
import { useAuth } from "../lib/auth";
import { applyTheme, cx, getTheme, type Theme } from "../lib/format";
import { forget } from "../lib/next";
import { getLang, setLang, t } from "../lib/i18n";
import { useSpaces } from "../lib/records";
import { Lockup } from "./Logo";

function Item({ to, icon, count, children }: { to: string; icon: ReactNode; count?: number; children: ReactNode }) {
  return (
    <NavLink to={to} end={to === "/"} className={({ isActive }) => cx("flex items-center gap-3 rounded-lg px-3 py-2 text-[13.5px] transition-colors max-lg:py-2.5 max-lg:text-[15px]",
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

/** The four most used pages within reach of the thumb; everything else is in the menu. */
function TabBar({ onMenu }: { onMenu: () => void }) {
  const open = useSpaces().data?.some((s) => !s.accepted);
  const cls = "flex min-w-0 flex-1 flex-col items-center justify-center gap-1 text-[10.5px] font-medium";
  const tab = (to: string, icon: ReactNode, label: string) => (
    <NavLink to={to} end={to === "/"} className={({ isActive }) => cx(cls, isActive ? "text-brand-lite" : "text-mist-soft")}>{icon}<span className="max-w-full truncate">{label}</span></NavLink>
  );
  return (
    <nav aria-label={t("nav.quick")} className="no-print shrink-0 border-t border-dark-line bg-dark-1 pb-[env(safe-area-inset-bottom)] lg:hidden">
      <div className="mx-auto flex h-[58px] max-w-[560px] items-stretch px-1">
        {tab("/", <LayoutDashboard size={21} />, t("nav.dashboard"))}
        {tab("/contracts", <ReceiptText size={21} />, t("tab.contracts"))}
        {tab("/accounts", <Landmark size={21} />, t("tab.accounts"))}
        {tab("/insurance", <ShieldCheck size={21} />, t("nav.protect"))}
        <button type="button" onClick={onMenu} className={cx(cls, "text-mist-soft")}><span className="relative"><Menu size={21} />{open && <span className="absolute -right-1 -top-0.5 h-2 w-2 rounded-full bg-brand-lite" />}</span>{t("nav.menu")}</button>
      </div>
    </nav>
  );
}

/** Signs out an unattended browser, so that no balance stays on the screen. */
function useIdleLogout(seconds: number) {
  useEffect(() => {
    if (!seconds) return; // stays signed in on this device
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
  const page = useRef<HTMLElement>(null);
  useEffect(() => { setOpen(false); page.current?.scrollTo(0, 0); }, [loc.pathname]);
  useEffect(forget, []);
  useEffect(() => {
    if (!open) return;
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") setOpen(false); };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, [open]);
  const ThemeIcon = { dark: Moon, light: Sun, system: SunMoon }[theme];
  const cycle = () => {
    const n = ({ system: "dark", dark: "light", light: "system" } as const)[theme];
    applyTheme(n); setTheme(n);
  };
  const small = "grid min-h-10 min-w-10 place-items-center rounded-md p-2 text-mist-soft hover:bg-white/5 hover:text-mist";

  const sidebar = (
    <aside className="flex h-full w-[248px] shrink-0 flex-col bg-dark-1 text-mist max-lg:w-[min(300px,82vw)] max-lg:pb-[env(safe-area-inset-bottom)] max-lg:pt-[env(safe-area-inset-top)]">
      <div className="px-5 pb-1 pt-6"><Lockup height={36} className="text-white" /><div className="mt-2 font-head text-[9.5px] font-semibold uppercase tracking-[0.14em] text-mist-soft">{t("tagline")}</div></div>
      <nav className="scroll-thin flex-1 overflow-y-auto px-3 pb-4">
        {!me.must_enroll && <>
          <Group label={t("nav.overview")}>
            <Item to="/" icon={<LayoutDashboard size={17} />}>{t("nav.dashboard")}</Item>
            <Item to="/forecast" icon={<CalendarRange size={17} />}>{t("nav.forecast")}</Item>
            <Item to="/review" icon={<ChartPie size={17} />}>{t("nav.review")}</Item>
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
          <button type="button" title="Sprache / Language" onClick={() => setLang(getLang() === "de" ? "en" : "de")} className={cx(small, "!flex items-center gap-1 text-[11px] font-bold")}><Languages size={16} /> {getLang().toUpperCase()}</button>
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
        <div className="no-print shrink-0 bg-dark-1 px-4 pb-2.5 pt-[calc(0.625rem+env(safe-area-inset-top))] lg:hidden">
          <NavLink to="/" className="inline-block"><Lockup height={24} className="text-white" /></NavLink>
        </div>
        <main ref={page} className="scroll-thin min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto max-w-[1240px] px-4 py-5 sm:px-5 lg:px-9 lg:py-8"><Outlet /></div>
          <footer className="px-9 pb-6 pt-2 text-center text-[11.5px] text-fg-soft">{t("footer")} · Coverstack {me.version}</footer>
        </main>
        {!me.must_enroll && <TabBar onMenu={() => setOpen(true)} />}
      </div>
    </div>
  );
}
