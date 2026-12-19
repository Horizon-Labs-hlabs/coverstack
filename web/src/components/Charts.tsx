import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Month } from "../lib/api";
import { cx, day, money, monthName } from "../lib/format";
import { t } from "../lib/i18n";

export const SERIES = ["expense", "insurance", "saving", "plan"] as const;
export const spent = (m: Month) => m.expense + m.insurance + m.saving + m.plan;

function useWidth() {
  const ref = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  useEffect(() => {
    const ro = new ResizeObserver(([e]) => setW(Math.round(e.contentRect.width)));
    if (ref.current) ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, w] as const;
}

/** Round axis steps (1, 2, 2.5 or 5 × 10^n) that cover min…max with about four lines. */
export function ticks(min: number, max: number): number[] {
  const raw = Math.max(max - min, 100) / 4;
  const p = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((f) => f * p).find((s) => s >= raw)!;
  const out = [];
  for (let v = Math.floor(min / step) * step; v < max + step; v += step) out.push(v);
  return out;
}

const Key = ({ color, line, children }: { color: string; line?: boolean; children: ReactNode }) => (
  <span className="inline-flex items-center gap-1.5"><span className={line ? "h-[3px] w-4 rounded" : "h-2.5 w-2.5 rounded-[3px]"} style={{ background: color }} />{children}</span>
);

function Tip({ x, w, children }: { x: number; w: number; children: ReactNode }) {
  return <div className="card pointer-events-none absolute top-2 z-10 w-[236px] px-3 py-2 text-[12.5px] shadow-lg" style={{ left: Math.min(Math.max(x + 16, 0), Math.max(w - 240, 0)), ...(x + 252 > w && { left: Math.max(x - 252, 0) }) }}>{children}</div>;
}
const Row = ({ label, value, strong }: { label: ReactNode; value: number; strong?: boolean }) => (
  <div className={cx("flex justify-between gap-3 py-px", strong && "mt-1 border-t border-line pt-1 font-semibold")}><span className={strong ? "" : "text-fg-soft"}>{label}</span><span className="num">{money(value)}</span></div>
);

/** Stacked columns of the planned outgoings; a short line marks the income of each month. */
export function SpendingChart({ months, onSelect, height = 260 }: { months: Month[]; onSelect?: (m: string) => void; height?: number }) {
  const [ref, w] = useWidth();
  const [hover, setHover] = useState<number | null>(null);
  const L = 62, B = 24, T = 10;
  const ys = ticks(0, Math.max(...months.map((m) => Math.max(spent(m), m.income))));
  const top = ys[ys.length - 1];
  const y = (v: number) => T + (height - T - B) * (1 - v / top);
  const band = (w - L) / months.length;
  const bar = Math.min(24, band * 0.6), over = Math.min(5, band * 0.12); // the income mark reaches a little beyond its column
  const h = hover === null ? null : months[hover];
  return (
    <div>
      <div className="mb-3 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px] text-fg-soft">
        {SERIES.map((s) => <Key key={s} color={`var(--c-${s})`}>{t(`kind.${s}`)}</Key>)}
        <Key color="var(--fg)" line>{t("kind.income")}</Key>
      </div>
      <div ref={ref} className="relative" style={{ height }} onMouseLeave={() => setHover(null)}>
        {w > 0 && (
          <svg width={w} height={height} role="group" aria-label={t("dash.chart")} className="block">
            {ys.map((v) => (
              <g key={v}><line x1={L} x2={w} y1={y(v)} y2={y(v)} stroke="var(--line)" /><text x={L - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="var(--fg-soft)" className="num">{money(v, true)}</text></g>
            ))}
            {months.map((m, i) => {
              const x = L + band * i + (band - bar) / 2;
              const parts = SERIES.filter((s) => m[s] > 0);
              let acc = 0;
              return (
                <g key={m.month}>
                  {parts.map((s, k) => {
                    const y0 = y(acc), y1 = y((acc += m[s])), last = k === parts.length - 1;
                    const hgt = Math.max(y0 - y1 - (last ? 0 : 2), 1), r = last ? Math.min(4, hgt) : 0; // 2px gap between segments
                    const yt = y0 - hgt;
                    return <path key={s} fill={`var(--c-${s})`} d={`M${x} ${y0}V${yt + r}q0 ${-r} ${r} ${-r}H${x + bar - r}q${r} 0 ${r} ${r}V${y0}Z`} />;
                  })}
                  {m.income > 0 && <line x1={x - over} x2={x + bar + over} y1={y(m.income)} y2={y(m.income)} stroke="var(--surface)" strokeWidth="6" />}
                  {m.income > 0 && <line x1={x - over} x2={x + bar + over} y1={y(m.income)} y2={y(m.income)} stroke="var(--fg)" strokeWidth="2.5" strokeLinecap="round" />}
                  {(band > 34 || i % 3 === 0) && <text x={x + bar / 2} y={height - 6} textAnchor="middle" fontSize="11" fill="var(--fg-soft)">{monthName(m.month, "short")}</text>}
                  <rect className={cx("hit", onSelect && "cursor-pointer")} x={L + band * i} y={T} width={band} height={height - T} rx="6" tabIndex={0} role={onSelect ? "button" : "img"}
                    aria-label={`${monthName(m.month)}: ${t("fc.out")} ${money(spent(m))}, ${t("kind.income")} ${money(m.income)}`}
                    onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)} onBlur={() => setHover(null)} onClick={() => onSelect?.(m.month)}
                    onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onSelect?.(m.month); } }} />
                </g>
              );
            })}
          </svg>
        )}
        {h && hover !== null && (
          <Tip x={L + band * (hover + 0.5)} w={w}>
            <div className="mb-1 font-semibold">{monthName(h.month)}</div>
            {SERIES.filter((s) => h[s] > 0).map((s) => <Row key={s} label={<Key color={`var(--c-${s})`}>{t(`kind.${s}`)}</Key>} value={h[s]} />)}
            <Row strong label={t("fc.out")} value={spent(h)} />
            <Row label={t("kind.income")} value={h.income} />
            <Row label={t("fc.net")} value={h.net} />
          </Tip>
        )}
      </div>
    </div>
  );
}

/** Expected balance at the end of each month: one line, so the title names it. */
export function BalanceChart({ months, height = 200 }: { months: Month[]; height?: number }) {
  const [ref, w] = useWidth();
  const [hover, setHover] = useState<number | null>(null);
  const data = months.flatMap((m) => (m.balance === null ? [] : [{ month: m.month, v: m.balance }]));
  if (data.length < 2) return null;
  const L = 70, R = 14, B = 24, T = 14;
  const ys = ticks(Math.min(0, ...data.map((d) => d.v)), Math.max(0, ...data.map((d) => d.v)));
  const lo = ys[0], hi = ys[ys.length - 1];
  const y = (v: number) => T + (height - T - B) * (1 - (v - lo) / (hi - lo));
  const step = (w - L - R) / (data.length - 1);
  const x = (i: number) => L + step * i;
  const path = data.map((d, i) => `${i ? "L" : "M"}${x(i)} ${y(d.v)}`).join("");
  const dot = hover ?? data.length - 1;
  return (
    <div ref={ref} className="relative" style={{ height }} onMouseLeave={() => setHover(null)}
      onMouseMove={(e) => setHover(Math.min(data.length - 1, Math.max(0, Math.round((e.clientX - e.currentTarget.getBoundingClientRect().left - L) / step))))}>
      {w > 0 && (
        <svg width={w} height={height} role="img" aria-label={`${t("fc.balanceTitle")}: ${data.map((d) => `${monthName(d.month)} ${money(d.v, true)}`).join(", ")}`} className="block">
          {ys.map((v) => <g key={v}><line x1={L} x2={w} y1={y(v)} y2={y(v)} stroke={v === 0 ? "var(--fg-soft)" : "var(--line)"} /><text x={L - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="var(--fg-soft)" className="num">{money(v, true)}</text></g>)}
          <path d={`${path}L${x(data.length - 1)} ${y(0)}L${x(0)} ${y(0)}Z`} fill="var(--c-expense)" fillOpacity=".1" />
          <path d={path} fill="none" stroke="var(--c-expense)" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
          {hover !== null && <line x1={x(hover)} x2={x(hover)} y1={T} y2={height - B} stroke="var(--fg-soft)" />}
          <circle cx={x(dot)} cy={y(data[dot].v)} r="5" fill="var(--c-expense)" stroke="var(--surface)" strokeWidth="2" />
          {data.map((d, i) => (step > 34 || i % 3 === 0) && <text key={d.month} x={x(i)} y={height - 6} textAnchor={i === data.length - 1 ? "end" : "middle"} fontSize="11" fill="var(--fg-soft)">{monthName(d.month, "short")}</text>)}
        </svg>
      )}
      {hover !== null && <Tip x={x(hover)} w={w}><div className="font-semibold">{monthName(data[hover].month)}</div><Row label={t("fc.balance")} value={data[hover].v} /></Tip>}
    </div>
  );
}

/** An amount on single days, with their real distance in time. */
export function HistoryChart({ points, label, height = 200 }: { points: { date: string; v: number }[]; label: string; height?: number }) {
  const [ref, w] = useWidth();
  const [hover, setHover] = useState<number | null>(null);
  if (points.length < 2) return null;
  const L = 74, R = 14, B = 24, T = 14, last = points.length - 1;
  const ys = ticks(Math.min(0, ...points.map((p) => p.v)), Math.max(0, ...points.map((p) => p.v)));
  const lo = ys[0], hi = ys[ys.length - 1];
  const y = (v: number) => T + (height - T - B) * (1 - (v - lo) / (hi - lo));
  const at = (d: string) => Date.parse(d), from = at(points[0].date), span = at(points[last].date) - from;
  const xs = points.map((p) => L + ((w - L - R) * (at(p.date) - from)) / span);
  const path = points.map((p, i) => `${i ? "L" : "M"}${xs[i]} ${y(p.v)}`).join("");
  const dot = Math.min(hover ?? last, last);
  return (
    <div ref={ref} className="relative" style={{ height }} onPointerLeave={() => setHover(null)}
      onPointerMove={(e) => { const px = e.clientX - e.currentTarget.getBoundingClientRect().left; setHover(xs.reduce((best, x, i) => (Math.abs(x - px) < Math.abs(xs[best] - px) ? i : best), 0)); }}>
      {w > 0 && (
        <svg width={w} height={height} role="img" aria-label={`${label}: ${points.map((p) => `${day(p.date)} ${money(p.v, true)}`).join(", ")}`} className="block">
          {ys.map((v) => <g key={v}><line x1={L} x2={w} y1={y(v)} y2={y(v)} stroke={v === 0 ? "var(--fg-soft)" : "var(--line)"} /><text x={L - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="var(--fg-soft)" className="num">{money(v, true)}</text></g>)}
          <path d={`${path}L${xs[last]} ${y(0)}L${xs[0]} ${y(0)}Z`} fill="var(--c-insurance)" fillOpacity=".1" />
          <path d={path} fill="none" stroke="var(--c-insurance)" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
          {hover !== null && <line x1={xs[dot]} x2={xs[dot]} y1={T} y2={height - B} stroke="var(--fg-soft)" />}
          <circle cx={xs[dot]} cy={y(points[dot].v)} r="5" fill="var(--c-insurance)" stroke="var(--surface)" strokeWidth="2" />
          <text x={L} y={height - 6} fontSize="11" fill="var(--fg-soft)">{day(points[0].date)}</text>
          <text x={w - R} y={height - 6} textAnchor="end" fontSize="11" fill="var(--fg-soft)">{day(points[last].date)}</text>
        </svg>
      )}
      {hover !== null && <Tip x={xs[dot]} w={w}><div className="font-semibold">{day(points[dot].date)}</div><Row label={label} value={points[dot].v} /></Tip>}
    </div>
  );
}
