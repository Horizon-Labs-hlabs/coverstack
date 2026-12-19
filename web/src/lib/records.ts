import { createContext, useContext } from "react";
import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { del, get, post, put, type Account, type Budget, type Contact, type Contract, type Kind, type Part, type Plan, type Space, type Spending } from "./api";

type Types = { contracts: Contract; plans: Plan; accounts: Account; budgets: Budget; spendings: Spending };

/**
 * Where the lists and forms below it read and write: the own areas (id "") or
 * the space of somebody else. The server checks every access on its own; this
 * only decides what is shown.
 */
export interface Place { id: string; base: string; writable: boolean }
export const PlaceCtx = createContext<Place>({ id: "", base: "", writable: true });
export const usePlace = () => useContext(PlaceCtx);

export const useSpaces = () => useQuery({ queryKey: ["spaces"], queryFn: () => get<Space[]>("/spaces") });
export const households = (all?: Space[]) => (all ?? []).filter((s) => s.area === "shared" && s.accepted);

const at = (space: string, path: string) => (space ? `/spaces/${space}/${path}` : "/" + path);

export function useRecords<K extends keyof Types>(path: K) {
  const { id } = usePlace();
  return useQuery({ queryKey: [path, id], queryFn: () => get<Types[K][]>(at(id, path)) });
}

/** Saves a record. With another target than the current place it moves there. */
export function useSave<K extends keyof Types>(path: K, done: (v: Types[K]) => void) {
  const qc = useQueryClient();
  const place = usePlace();
  return useMutation({
    mutationFn: async ({ value, target = place.id }: { value: Types[K]; target?: string }) => {
      const { id, ...body } = value;
      if (!id) return post<Types[K]>(at(target, path), body);
      const saved = await put<Types[K]>(`/${path}/${id}`, body);
      if (target !== place.id) await post(`/${path}/${id}/move`, { space: target });
      return saved;
    },
    onSuccess: done,
    onSettled: () => refresh(qc, path),
  });
}
export function useDelete(path: keyof Types, done: () => void) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (id: string) => del(`/${path}/${id}`), onSuccess: () => { done(); refresh(qc, path); } });
}
/** Every change also affects the forecast, the overview and the month of a household. */
export function refresh(qc: QueryClient, ...paths: string[]) {
  for (const k of [...paths, "overview", "forecast", "month"]) void qc.invalidateQueries({ queryKey: [k] });
}

export const noContact: Contact = { name: "", role: "", phone: "", email: "" };
export const newPart = (category: string): Part => ({ category, name: "", amount_cents: 0, deductible_cents: 0, insured: "", coverages: [], details: {} });
export const newContract = (kind: Kind): Contract => ({
  id: "", kind, category: { insurance: "liability", expense: "housing", income: "salary", saving: "etf" }[kind], name: "", provider: "", number: "",
  amount_cents: 0, interval: kind === "insurance" ? 12 : 1, first_due: null, end_date: null, term_end: null, notice_months: kind === "insurance" ? 3 : 1, renewal_months: kind === "insurance" ? 12 : 1,
  deductible_cents: 0, insured: "", coverages: [], details: {}, parts: [], contact: noContact, claims_phone: "", portal: "", links: [], notes: "", paid_by: "",
});
export const isEnded = (c: Contract, today: string) => !!c.end_date && c.end_date < today;
