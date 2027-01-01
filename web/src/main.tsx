import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, Navigate, Route, Routes, useLocation } from "react-router";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import "./styles.css";
import { ApiError, setUnauthorizedHandler } from "./lib/api";
import { AuthProvider, useAuth } from "./lib/auth";
import { applyTheme } from "./lib/format";
import { remember } from "./lib/next";
import { followNotifications } from "./lib/push";
import { useLang } from "./lib/i18n";
import { Layout } from "./components/Layout";
import { Spinner, Toaster } from "./components/ui";
import { LoginPage } from "./pages/Login";
import { DashboardPage } from "./pages/Dashboard";
import { ReviewPage } from "./pages/Review";
import { InsurancePage, InsuranceDetailPage } from "./pages/Insurance";
import { ContractsPage } from "./pages/Contracts";
import { ContactsPage } from "./pages/Contacts";
import { ForecastPage } from "./pages/Forecast";
import { PlansPage } from "./pages/Plans";
import { AccountsPage } from "./pages/Accounts";
import { ProfilePage } from "./pages/Profile";
import { HouseholdPage, HouseholdsPage } from "./pages/Household";
import { SharedAreaPage, SharingPage } from "./pages/Sharing";
import { UsersPage } from "./pages/Users";

applyTheme();
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => applyTheme());

const qc = new QueryClient({
  defaultOptions: { queries: { retry: (n, e) => !(e instanceof ApiError && e.status < 500) && n < 2, staleTime: 10_000 } },
});
// Session over: a full page load drops every decrypted value from memory.
setUnauthorizedHandler(() => {
  if (!location.pathname.startsWith("/login")) { remember(); location.assign("/login"); }
});

followNotifications();

// The back button may bring back a frozen page from before the sign-out: load it anew.
window.addEventListener("pageshow", (e) => { if (e.persisted) location.reload(); });

function Protected({ children }: { children: ReactNode }) {
  const { me, loading } = useAuth();
  const loc = useLocation();
  if (loading) return <Spinner />;
  if (!me || me.mfa_pending) { remember(); return <Navigate to="/login" replace />; }
  if (me.must_enroll && loc.pathname !== "/profile") return <Navigate to="/profile" replace />;
  return <>{children}</>;
}

function App() {
  const lang = useLang(); // new language: rebuild the tree
  return (
    <BrowserRouter key={lang}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<LoginPage />} />
        <Route element={<Protected><Layout /></Protected>}>
          <Route index element={<DashboardPage />} />
          <Route path="forecast" element={<ForecastPage />} />
          <Route path="review" element={<ReviewPage />} />
          <Route path="insurance" element={<InsurancePage />} />
          <Route path="insurance/:id" element={<InsuranceDetailPage />} />
          <Route path="contacts" element={<ContactsPage />} />
          <Route path="contracts" element={<ContractsPage />} />
          <Route path="contracts/:id" element={<InsuranceDetailPage />} />
          <Route path="plans" element={<PlansPage />} />
          <Route path="accounts" element={<AccountsPage />} />
          <Route path="household" element={<HouseholdsPage />} />
          <Route path="household/:space/:id?" element={<HouseholdPage />} />
          <Route path="sharing" element={<SharingPage />} />
          <Route path="sharing/:space/:id?" element={<SharedAreaPage />} />
          <Route path="profile" element={<ProfilePage />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={qc}>
      <AuthProvider><App /><Toaster /></AuthProvider>
    </QueryClientProvider>
  </StrictMode>,
);
