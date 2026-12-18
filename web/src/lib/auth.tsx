import { createContext, useContext, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, get, type Me } from "./api";

type Ctx = { me: Me | null; loading: boolean; refresh: () => Promise<void> };
const AuthCtx = createContext<Ctx>({ me: null, loading: true, refresh: async () => {} });

export function AuthProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["me"],
    queryFn: () => get<Me>("/auth/me").catch((e: unknown) => {
      if (e instanceof ApiError && e.status === 401) return null;
      throw e;
    }),
    staleTime: 60_000,
  });
  return <AuthCtx.Provider value={{ me: q.data ?? null, loading: q.isLoading, refresh: () => qc.refetchQueries({ queryKey: ["me"] }) }}>{children}</AuthCtx.Provider>;
}
export const useAuth = () => useContext(AuthCtx);
