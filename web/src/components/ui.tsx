import { useEffect, useRef, useState, type ButtonHTMLAttributes, type FormEvent, type ReactNode } from "react";
import { Loader2, X } from "lucide-react";
import { cx, errorText, moneyInput, parseMoney } from "../lib/format";
import { t } from "../lib/i18n";

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" | "ghost" | "danger"; size?: "sm" | "md"; loading?: boolean; icon?: ReactNode };
export function Button({ variant = "secondary", size = "md", loading, icon, className, children, disabled, type = "button", ...rest }: BtnProps) {
  const v = {
    primary: "bg-brand text-white hover:bg-brand-deep shadow-sm",
    secondary: "border border-line bg-surface hover:border-brand hover:text-brand",
    ghost: "hover:bg-brand/10 text-fg-soft hover:text-fg",
    danger: "border border-crit/50 text-[#c2412a] dark:text-crit hover:bg-crit hover:text-white dark:hover:text-white",
  }[variant];
  return (
    <button type={type} disabled={disabled || loading} {...rest}
      className={cx("inline-flex items-center justify-center gap-2 whitespace-nowrap max-lg:min-h-10 rounded-[9px] font-head font-bold tracking-wide transition-colors disabled:cursor-not-allowed disabled:opacity-50",
        !children && "max-lg:min-w-10", size === "sm" ? "px-2.5 py-1.5 text-[11.5px]" : "px-3.5 py-2 text-[12.5px]", v, className)}>
      {loading ? <Loader2 size={14} className="animate-spin" /> : icon}{children}
    </button>
  );
}

export function Badge({ children, tone = "neutral" }: { children: ReactNode; tone?: "neutral" | "brand" | "warn" | "crit" }) {
  const tones = {
    neutral: "bg-soft text-fg-soft border border-line", brand: "bg-brand/12 text-brand-deep dark:text-brand-lite",
    warn: "bg-warn/15 text-[#8a5f00] dark:text-warn", crit: "bg-crit/14 text-[#b83a24] dark:text-crit",
  };
  return <span className={cx("inline-flex items-center gap-1 whitespace-nowrap rounded-md px-1.5 py-0.5 text-[11.5px] font-medium", tones[tone])}>{children}</span>;
}

export function PageHeader({ kicker, title, sub, actions }: { kicker?: string; title: ReactNode; sub?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end max-sm:mb-5 justify-between gap-4">
      <div className="min-w-0">
        {kicker && <div className="kicker mb-1.5 text-brand-deep dark:text-brand-lite">{kicker}</div>}
        <h1 className="m-0 text-[26px] font-extrabold leading-tight">{title}</h1>
        {sub && <p className="m-0 mt-1 max-w-[65ch] text-fg-soft">{sub}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2 max-sm:w-full max-sm:[&>*]:flex-auto">{actions}</div>}
    </div>
  );
}

export function Card({ title, actions, children, className, pad = true }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string; pad?: boolean }) {
  return (
    <section className={cx("card min-w-0", className)}>
      {(title || actions) && (
        <header className="flex min-h-[47px] items-center justify-between gap-3 border-b border-line px-4 py-2">
          <h2 className="kicker m-0 text-fg-soft">{title}</h2>{actions}
        </header>
      )}
      <div className={pad ? "p-4" : ""}>{children}</div>
    </section>
  );
}

export function Stat({ label, value, sub, tone }: { label: string; value: string; sub: string; tone?: "crit" }) {
  return (
    <div className="card min-w-0 px-4 py-3.5 max-sm:px-3.5 max-sm:py-3">
      <div className="text-[12.5px] font-semibold text-fg-soft">{label}</div>
      <div className={cx("mt-1 font-head text-[25px] font-extrabold leading-tight tracking-tight max-sm:text-[20px]", tone === "crit" && "text-[#c2412a] dark:text-crit")}>{value}</div>
      <div className="mt-0.5 text-[12px] text-fg-soft">{sub}</div>
    </div>
  );
}

export function Empty({ children, icon, action }: { children: ReactNode; icon?: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 px-6 py-12 text-center text-fg-soft">
      {icon && <div className="text-brand/70">{icon}</div>}
      <div className="max-w-md">{children}</div>{action}
    </div>
  );
}

export const Spinner = () => <div className="flex items-center justify-center gap-2 py-12 text-fg-soft"><Loader2 size={18} className="animate-spin text-brand" /> {t("loading")}</div>;

export function ErrorBox({ error }: { error: unknown }) {
  const ref = useRef<HTMLDivElement>(null);
  const msg = !error ? "" : typeof error === "string" ? error : errorText(error);
  useEffect(() => { if (msg) ref.current?.scrollIntoView({ block: "nearest" }); }, [msg]);
  return msg ? <div ref={ref} role="alert" className="rounded-lg border border-crit/40 bg-crit/8 px-3 py-2 text-[13px] text-[#b83a24] dark:text-crit">{msg}</div> : null;
}

export function KV({ label, children }: { label: ReactNode; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[minmax(110px,36%)_1fr] gap-2 py-1.5 text-[13.5px]">
      <dt className="min-w-0 break-words hyphens-auto text-fg-soft">{label}</dt><dd className="m-0 min-w-0 break-words">{children || "–"}</dd>
    </div>
  );
}

// ---------------------------------------------------------------- Form fields

export function Field({ label, hint, children, className }: { label: ReactNode; hint?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <label className={cx("block", className)}>
      <span className="mb-1 block text-[12px] font-semibold text-fg-soft">{label}</span>{children}
      {hint && <span className="mt-1 block text-[11.5px] text-fg-soft">{hint}</span>}
    </label>
  );
}

/** Text field for an amount or, with another unit, for a number with two decimals. Reports NaN while the text is not a valid amount, which blocks saving. */
export function MoneyInput({ value, onChange, onEmpty, label, required, zero, unit = "€" }: { /** show 0 instead of an empty field */ zero?: boolean; value: number; onChange: (cents: number) => void; /** where nothing is not the same as 0 */ onEmpty?: () => void; label?: string; required?: boolean; unit?: string }) {
  const [text, setText] = useState(value || zero ? moneyInput(value) : "");
  const ref = useRef<HTMLInputElement>(null);
  return (
    <span className="relative block">
      <input ref={ref} className="input num !pr-8 text-right" inputMode="decimal" autoComplete="off" aria-label={label} placeholder="0,00" required={required} value={text}
        onChange={(e) => {
          setText(e.target.value);
          const c = e.target.value.trim() === "" ? 0 : parseMoney(e.target.value);
          e.target.setCustomValidity(c === null ? t("err.money") : "");
          if (onEmpty && e.target.value.trim() === "") onEmpty(); else onChange(c ?? NaN);
        }}
        onBlur={() => { const c = parseMoney(text); if (c !== null) setText(moneyInput(c)); }} />
      <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-fg-soft">{unit}</span>
    </span>
  );
}

export const DateInput = ({ value, onChange, required, label }: { value: string | null; onChange: (v: string | null) => void; required?: boolean; label?: string }) => (
  <input type="date" className="input" min="1900-01-01" max="2200-12-31" value={value ?? ""} required={required} aria-label={label} onChange={(e) => onChange(e.target.value || null)} />
);

export function Check({ checked, onChange, children, hint, disabled }: { disabled?: boolean; checked: boolean; onChange: (v: boolean) => void; children: ReactNode; hint?: ReactNode }) {
  return (
    <label className="flex cursor-pointer items-start gap-2.5 text-[13.5px] max-lg:py-1.5">
      <input type="checkbox" className="mt-[3px] h-4 w-4 shrink-0 accent-brand max-lg:h-5 max-lg:w-5 max-lg:mt-0" disabled={disabled} checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>{children}{hint && <span className="block text-[11.5px] text-fg-soft">{hint}</span>}</span>
    </label>
  );
}

export function Tabs<T extends string>({ tabs, value, onChange }: { tabs: { id: T; label: string; count?: number }[]; value: T; onChange: (v: T) => void }) {
  return (
    <div role="tablist" className="mb-5 flex gap-1 overflow-x-auto [scrollbar-width:none] overflow-y-hidden border-b border-line">
      {tabs.map((tb) => (
        <button key={tb.id} role="tab" type="button" aria-selected={value === tb.id} onClick={() => onChange(tb.id)}
          className={cx("-mb-px flex items-center gap-2 whitespace-nowrap border-b-2 px-3 py-2.5 font-head text-[12.5px] font-bold tracking-wide transition-colors", value === tb.id ? "border-brand text-fg" : "border-transparent text-fg-soft hover:text-fg")}>
          {tb.label}{!!tb.count && <span className="rounded-full bg-soft px-1.5 text-[11px]">{tb.count}</span>}
        </button>
      ))}
    </div>
  );
}

// ---------------------------------------------------------------- Modal (native <dialog>: focus trap and Esc for free)

export function Modal({ open, onClose, title, children, footer, wide, onSubmit }: {
  open: boolean; onClose: () => void; title: ReactNode; children: ReactNode; footer?: ReactNode; wide?: boolean; onSubmit?: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    if (open && d && !d.open) {
      d.showModal();
      // Not the close button. On a phone the keyboard would cover half of the form.
      if (!matchMedia("(pointer: coarse)").matches) d.querySelector<HTMLElement>("input, select")?.focus();
    }
    if (!open && d?.open) d.close();
  }, [open]);
  const body = (
    <>
      <header className="flex items-center justify-between border-b border-line px-5 py-2">
        <h2 className="m-0 text-[16px] font-bold">{title}</h2>
        <button type="button" className="-mr-2 grid h-10 w-10 place-items-center rounded-md text-fg-soft hover:bg-brand/10 hover:text-fg" onClick={onClose} aria-label={t("close")}><X size={18} /></button>
      </header>
      <div className="scroll-thin min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 py-4">{children}</div>
      {footer && <footer className="flex justify-end gap-2 border-t border-line px-5 py-3 max-sm:[&>*]:flex-1">{footer}</footer>}
    </>
  );
  const cls = "card sheet flex max-h-[calc(100dvh-2rem)] flex-col shadow-2xl";
  return (
    <dialog ref={ref} className={cx("modal", wide && "sm:!max-w-[min(860px,calc(100vw-32px))]")} onClose={onClose}>
      {open && (onSubmit ? <form className={cls} onSubmit={(e: FormEvent) => { e.preventDefault(); onSubmit(); }}>{body}</form> : <div className={cls}>{body}</div>)}
    </dialog>
  );
}

export function useConfirm() {
  const [state, setState] = useState<{ msg: string; button?: string; resolve: (v: boolean) => void } | null>(null);
  const close = (v: boolean) => { state?.resolve(v); setState(null); };
  return {
    ask: (msg: string, button?: string) => new Promise<boolean>((resolve) => setState({ msg, button, resolve })),
    node: (
      <Modal open={!!state} onClose={() => close(false)} title={t("confirm")}
        footer={<><Button onClick={() => close(false)}>{t("cancel")}</Button><Button variant="danger" onClick={() => close(true)}>{state?.button ?? t("delete")}</Button></>}>
        <p className="m-0">{state?.msg}</p>
      </Modal>
    ),
  };
}

export function CopyButton({ text }: { text: string }) {
  const [done, setDone] = useState(false);
  return <Button size="sm" onClick={() => void navigator.clipboard.writeText(text).then(() => { setDone(true); setTimeout(() => setDone(false), 1500); })}>{done ? t("copied") : t("copy")}</Button>;
}

// ---------------------------------------------------------------- Toast

type Msg = { id: number; text: string; err: boolean };
let push: (text: string, err: boolean) => void = () => {};
export const toast = { ok: (s: string) => push(s, false), err: (e: unknown) => push(errorText(e), true) };
let nextId = 0;
export function Toaster() {
  const [items, setItems] = useState<Msg[]>([]);
  useEffect(() => {
    push = (text, err) => {
      const id = nextId++;
      setItems((x) => [...x, { id, text, err }]);
      setTimeout(() => setItems((x) => x.filter((i) => i.id !== id)), 4000);
    };
  }, []);
  return (
    <div className="pointer-events-none fixed bottom-5 right-5 z-50 flex flex-col gap-2 max-lg:inset-x-4 max-lg:bottom-[calc(76px+env(safe-area-inset-bottom))]" aria-live="polite">
      {items.map((i) => <div key={i.id} className={cx("rounded-xl px-4 py-2.5 text-[13.5px] font-medium shadow-lg", i.err ? "bg-[#c2412a] text-white" : "bg-dark-1 text-mist")}>{i.text}</div>)}
    </div>
  );
}
