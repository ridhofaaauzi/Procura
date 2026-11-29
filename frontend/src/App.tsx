import { lazy, Suspense, type ComponentType, type ReactNode } from "react";
import { Navigate, Outlet, Route, Routes, useLocation } from "react-router-dom";
import { Layout } from "@/components/Layout";
import { ErrorState, ListSkeleton } from "@/components/common";
import { ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { ACCESS, canAny, type Permission } from "@/lib/permissions";

// Setiap halaman menjadi chunk sendiri (code splitting); muatan awal hanya layout dan halaman yang dibuka.
function page<K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) {
  return lazy(() => load().then((m) => ({ default: m[name] })));
}

const LoginPage = page(() => import("@/features/auth/AuthPages"), "LoginPage");
const RegisterPage = page(() => import("@/features/auth/AuthPages"), "RegisterPage");
const PRListPage = page(() => import("@/features/pr/PRListPage"), "PRListPage");
const PRFormPage = page(() => import("@/features/pr/PRFormPage"), "PRFormPage");
const PRDetailPage = page(() => import("@/features/pr/PRDetailPage"), "PRDetailPage");
const InboxPage = page(() => import("@/features/approval/InboxPage"), "InboxPage");
const NotificationsPage = page(() => import("@/features/notification/NotificationsPage"), "NotificationsPage");

function PageFallback() {
  return (
    <div className="p-4 md:p-8">
      <ListSkeleton />
    </div>
  );
}

function RequireAuth() {
  const { status } = useAuth();
  const loc = useLocation();
  if (status === "loading") return <PageFallback />;
  if (status === "anonymous") return <Navigate to="/login" replace state={{ from: loc.pathname + loc.search }} />;
  return <Outlet />;
}

// Pembatas tampilan saja; otorisasi sebenarnya tetap ditegakkan backend.
function RequirePermission({ any, children }: { any: readonly Permission[]; children: ReactNode }) {
  const { can } = useAuth();
  if (!canAny(can, any)) return <ErrorState error={new ApiError(403, "forbidden", "Anda tidak memiliki akses ke halaman ini.")} />;
  return <>{children}</>;
}

const guarded = (any: readonly Permission[], el: ReactNode) => <RequirePermission any={any}>{el}</RequirePermission>;

export function App() {
  return (
    <Suspense fallback={<PageFallback />}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<Layout />}>
            <Route index element={<Navigate to="/purchase-requests" replace />} />
            <Route path="/purchase-requests" element={guarded(ACCESS.prList, <PRListPage />)} />
            <Route path="/purchase-requests/new" element={guarded(ACCESS.prCreate, <PRFormPage />)} />
            <Route path="/purchase-requests/:id/edit" element={guarded(ACCESS.prCreate, <PRFormPage />)} />
            <Route path="/purchase-requests/:id" element={<PRDetailPage />} />
            <Route path="/approvals" element={guarded(ACCESS.approve, <InboxPage />)} />
            <Route path="/notifications" element={<NotificationsPage />} />
            <Route path="*" element={<ErrorState error={new ApiError(404, "not_found", "Halaman tidak ditemukan.")} />} />
          </Route>
        </Route>
      </Routes>
    </Suspense>
  );
}
