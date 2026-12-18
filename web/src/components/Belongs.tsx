import { useState } from "react";
import { useAuth } from "../lib/auth";
import type { Member } from "../lib/api";
import { households, usePlace, useSpaces } from "../lib/records";
import { t } from "../lib/i18n";
import { Field } from "./ui";

/** Who pays in advance. Only members who have joined can be chosen. */
export function PaidBy({ members, value, onChange }: { members: Member[]; value: string; onChange: (v: string) => void }) {
  const joined = members.filter((m) => m.accepted);
  return (
    <Field label={t("hh.paidBy")} hint={t("hh.paidByHint")}>
      <select className="input" value={joined.some((m) => m.user_id === value) ? value : ""} onChange={(e) => onChange(e.target.value)}>
        <option value="">{t("hh.paidByAll")}</option>{joined.map((m) => <option key={m.user_id} value={m.user_id}>{m.username}</option>)}
      </select>
    </Field>
  );
}

/**
 * The two fields that make a contract or plan a shared one: where it belongs
 * and who pays. Without a household nothing is shown.
 */
export function useBelongs(id: string, paidBy: string) {
  const me = useAuth().me!;
  const place = usePlace();
  const all = households(useSpaces().data);
  const [target, setTarget] = useState(place.id);
  const [payer, setPayer] = useState(id || !place.id ? paidBy : me.id);
  const space = all.find((s) => s.id === target);
  const moving = !!id && target !== place.id; // the server then enters whoever moves it
  const known = space?.members.some((m) => m.accepted && m.user_id === payer);
  return {
    target,
    paid_by: space && known && !moving ? payer : "",
    fields: all.length > 0 && <>
      <Field label={t("hh.belongs")}>
        <select className="input" value={target} onChange={(e) => { setTarget(e.target.value); setPayer(e.target.value === place.id && id ? paidBy : e.target.value ? me.id : ""); }}>
          <option value="">{t("hh.mine")}</option>{all.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
        </select>
      </Field>
      {space && !moving ? <PaidBy members={space.members} value={payer} onChange={setPayer} /> : <span className="hidden sm:block" />}
    </>,
  };
}
