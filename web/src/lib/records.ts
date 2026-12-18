import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { del, get, post, put, type Account, type Contract, type Kind, type Plan } from "./api";

type Types = { contracts: Contract; plans: Plan; accounts: Account };

export const useRecords = <K extends keyof Types>(path: K) => useQuery({ queryKey: [path], queryFn: () => get<Types[K][]>("/" + path) });

/** Every change also affects the forecast and the overview. */
export function useSave<K extends keyof Types>(path: K, done: (v: Types[K]) => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: Types[K]) => {
      const { id, ...body } = v;
      return id ? put<Types[K]>(`/${path}/${id}`, body) : post<Types[K]>("/" + path, body);
    },
    onSuccess: (v) => { refresh(qc, path); done(v); },
  });
}
export function useDelete(path: keyof Types, done: () => void) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (id: string) => del(`/${path}/${id}`), onSuccess: () => { done(); refresh(qc, path); } });
}
function refresh(qc: ReturnType<typeof useQueryClient>, path: string) {
  for (const k of [path, "overview", "forecast"]) void qc.invalidateQueries({ queryKey: [k] });
}

export const newContract = (kind: Kind): Contract => ({
  id: "", kind, category: { insurance: "liability", expense: "housing", income: "salary", saving: "etf" }[kind], name: "", provider: "", number: "",
  amount_cents: 0, interval: kind === "insurance" ? 12 : 1, first_due: null, end_date: null, term_end: null, notice_months: kind === "insurance" ? 3 : 1, renewal_months: kind === "insurance" ? 12 : 1,
  deductible_cents: 0, insured: "", coverages: [], contact: { name: "", role: "", phone: "", email: "" }, claims_phone: "", portal: "", notes: "",
});
export const isEnded = (c: Contract, today: string) => !!c.end_date && c.end_date < today;
