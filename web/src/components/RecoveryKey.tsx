import { useState } from "react";
import { t } from "../lib/i18n";
import { Button, Check, CopyButton } from "./ui";

/** Shows a recovery key once; continuing needs a confirmation. */
export function RecoveryKey({ value, onDone }: { value: string; onDone: () => void }) {
  const [ok, setOk] = useState(false);
  return (
    <div className="flex flex-col gap-4">
      <p className="m-0 text-fg-soft">{t("rk.text")}</p>
      <div className="rounded-xl border border-line bg-soft px-4 py-4 text-center font-mono text-[17px] leading-relaxed tracking-wide">{value.slice(0, 19)}<br />{value.slice(20)}</div>
      <div className="flex items-center justify-between gap-3"><span className="text-[12.5px] text-fg-soft">{t("rk.store")}</span><CopyButton text={value} /></div>
      <Check checked={ok} onChange={setOk}>{t("rk.ok")}</Check>
      <Button variant="primary" disabled={!ok} onClick={onDone}>{t("next")}</Button>
    </div>
  );
}
