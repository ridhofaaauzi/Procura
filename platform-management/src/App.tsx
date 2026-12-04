import { Navigate, Outlet, Route, Routes } from "react-router-dom";
import { Layout } from "@/components/Layout";
import { AuditLogsPage } from "@/pages/AuditLogsPage";
import { BillingPage } from "@/pages/BillingPage";
import { LoginPage } from "@/pages/LoginPage";
import { OrganizationsPage } from "@/pages/OrganizationsPage";
import { OverviewPage } from "@/pages/OverviewPage";
import { useAdminAuth } from "@/providers/auth";

function RequireAdmin() {
  const { status } = useAdminAuth();
  if (status === "loading") {
    return <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">Memuat sesi...</div>;
  }
  if (status === "anonymous") return <Navigate to="/login" replace />;
  return <Outlet />;
}

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<RequireAdmin />}>
        <Route element={<Layout />}>
          <Route index element={<OverviewPage />} />
          <Route path="/organizations" element={<OrganizationsPage />} />
          <Route path="/billing" element={<BillingPage />} />
          <Route path="/audit-logs" element={<AuditLogsPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Route>
    </Routes>
  );
}
