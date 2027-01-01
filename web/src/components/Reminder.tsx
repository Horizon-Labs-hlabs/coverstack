import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { BellRing } from "lucide-react";
import { get, post, put } from "../lib/api";
import { t } from "../lib/i18n";
import { deviceId, disablePush, enablePush, needsInstall, pushBlocked, pushSupported } from "../lib/push";
import { Badge, Button, Card, Check, ErrorBox, Field, toast } from "./ui";

interface State { available: boolean; key: string; day: number; devices: string[] }
const LAST = 31; // the server takes the last day in shorter months

/** Monthly reminder to enter the balances, and notifications on this device. */
export function Reminder() {
  const q = useQuery({ queryKey: ["reminder"], queryFn: async () => ({ ...(await get<State>("/me/reminder")), device: await deviceId() }), staleTime: 0 });
  const [day, setDay] = useState(1);
  const s = q.data;
  const here = !!s?.device && s.devices.includes(s.device);
  const done = { onSettled: () => q.refetch() };
  const save = useMutation({
    mutationFn: async (d: number) => {
      if (d && !here && pushSupported()) await enablePush(s!.key);
      await put("/me/reminder", { day: d, tz: Intl.DateTimeFormat().resolvedOptions().timeZone });
    }, ...done,
  });
  const device = useMutation({ mutationFn: (on: boolean) => (on ? enablePush(s!.key) : disablePush()), ...done });
  const test = useMutation({ mutationFn: () => post("/me/push/test"), onSuccess: () => toast.ok(t("push.sent")), ...done });
  if (!s) return q.error ? <Card title={t("push.title")}><ErrorBox error={q.error} /></Card> : null;
  if (!s.available) return null;
  const can = pushSupported() && !pushBlocked();
  const busy = save.isPending || device.isPending;
  return (
    <Card title={t("push.title")}>
      <div className="flex flex-col gap-4">
        <p className="m-0 text-fg-soft">{t("push.text")}</p>
        <ErrorBox error={save.error ?? device.error ?? test.error} />
        {needsInstall() ? <p className="m-0 rounded-lg border border-brand/40 bg-brand/10 px-3 py-2.5">{t("push.ios")}</p>
          : !can && <p className="m-0 rounded-lg border border-line bg-soft px-3 py-2.5">{t(pushSupported() ? "push.blocked" : "push.none")}</p>}
        {(can || s.devices.length > 0 || s.day > 0) && <Check checked={s.day > 0} disabled={busy} onChange={(on) => save.mutate(on ? day : 0)}>{t("push.monthly")}</Check>}
        {busy && <p role="status" className="m-0 text-[12.5px] text-fg-soft">{t("push.busy")}</p>}
        {s.day > 0 && (
          <Field label={t("push.day")} hint={t("push.dayHint")}>
            <select className="input" disabled={busy} value={s.day > 28 ? LAST : s.day} onChange={(e) => { setDay(Number(e.target.value)); save.mutate(Number(e.target.value)); }}>
              {Array.from({ length: 28 }, (_, i) => <option key={i} value={i + 1}>{t("push.nth", { day: i + 1 })}</option>)}
              <option value={LAST}>{t("push.last")}</option>
            </select>
          </Field>
        )}
        {(here || (can && (s.day > 0 || s.devices.length > 0))) && (
          <div className="flex flex-wrap items-center gap-2 border-t border-line pt-4">
            <span className="mr-auto flex items-center gap-2">{t("push.here")} <Badge tone={here ? "brand" : "neutral"}>{t(here ? "push.on" : "push.off")}</Badge></span>
            {here && <Button size="sm" icon={<BellRing size={14} />} loading={test.isPending} onClick={() => test.mutate()}>{t("push.test")}</Button>}
            <Button size="sm" variant={here ? "secondary" : "primary"} loading={device.isPending} disabled={busy} onClick={() => device.mutate(!here)}>{t(here ? "push.disable" : "push.enable")}</Button>
          </div>
        )}
        {s.day > 0 && !s.devices.length && <p role="status" className="m-0 text-[12.5px] text-[#8a5f00] dark:text-warn">{t("push.nobody")}</p>}
      </div>
    </Card>
  );
}
