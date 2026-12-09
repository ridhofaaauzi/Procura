import { lazy, type ComponentType } from "react";
import { Link, Navigate, Outlet, Route, Routes } from "react-router-dom";
import { Layout } from "@/components/Layout";
import { LoginPage } from "@/features/auth/LoginPage";
import { useAdminAuth } from "@/providers/auth";

function lazyPage<K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) {
  return lazy(() => load().then((m) => ({ default: m[name] })));
}

const OverviewPage = lazyPage(() => import("@/features/overview/OverviewPage"), "OverviewPage");
const OrganizationsPage = lazyPage(() => import("@/features/organizations/OrganizationsPage"), "OrganizationsPage");
const BillingPage = lazyPage(() => import("@/features/billing/BillingPage"), "BillingPage");
const AuditLogsPage = lazyPage(() => import("@/features/audit/AuditLogsPage"), "AuditLogsPage");
const SecurityPage = lazyPage(() => import("@/features/auth/SecurityPage"), "SecurityPage");

function RequireAdmin() {
  const { status } = useAdminAuth();
  if (status === "loading") {
    return <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">Memuat sesi...</div>;
  }
  if (status === "anonymous") return <Navigate to="/login" replace />;
  return <Outlet />;
}

function NotFoundPage() {
  return (
    <div className="mx-auto my-16 max-w-md rounded-xl border border-slate-200 bg-white p-8 text-center shadow-xs">
      <h1 className="text-xl font-bold">404 — Halaman tidak ditemukan</h1>
      <p className="mt-1 text-sm text-slate-500">Rute yang Anda buka tidak tersedia di Procura Platform Management.</p>
      <Link
        to="/"
        className="mt-4 inline-block rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:opacity-95"
      >
        Kembali ke Ringkasan
      </Link>
    </div>
  );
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
          <Route path="/security" element={<SecurityPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Route>
    </Routes>
  );
}
