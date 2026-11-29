import { Navigate, Outlet, Route, Routes, useLocation } from "react-router-dom";
import { Layout } from "@/components/Layout";
import { ErrorState, ListSkeleton } from "@/components/common";
import { useAuth } from "@/lib/auth";
import { LoginPage, RegisterPage } from "@/pages/AuthPages";
import { InboxPage } from "@/pages/InboxPage";
import { NotificationsPage } from "@/pages/NotificationsPage";
import { PRDetailPage } from "@/pages/PRDetailPage";
import { PRFormPage } from "@/pages/PRFormPage";
import { PRListPage } from "@/pages/PRListPage";

function RequireAuth() {
  const { status } = useAuth();
  const loc = useLocation();
  if (status === "loading") return <div className="p-8"><ListSkeleton /></div>;
  if (status === "anonymous") return <Navigate to="/login" replace state={{ from: loc.pathname + loc.search }} />;
  return <Outlet />;
}

// Pembatas tampilan saja; otorisasi sebenarnya tetap ditegakkan backend.
function RequirePermission({ any, children }: { any: string[]; children: React.ReactNode }) {
  const { can } = useAuth();
  if (!any.some(can)) return <ErrorState error={new Error("Anda tidak memiliki akses ke halaman ini.")} />;
  return <>{children}</>;
}

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/register" element={<RegisterPage />} />
      <Route element={<RequireAuth />}>
        <Route element={<Layout />}>
          <Route index element={<Navigate to="/purchase-requests" replace />} />
          <Route
            path="/purchase-requests"
            element={
              <RequirePermission any={["pr.read", "pr.read_all", "pr.create"]}>
                <PRListPage />
              </RequirePermission>
            }
          />
          <Route
            path="/purchase-requests/new"
            element={
              <RequirePermission any={["pr.create"]}>
                <PRFormPage />
              </RequirePermission>
            }
          />
          <Route
            path="/purchase-requests/:id/edit"
            element={
              <RequirePermission any={["pr.create"]}>
                <PRFormPage />
              </RequirePermission>
            }
          />
          <Route path="/purchase-requests/:id" element={<PRDetailPage />} />
          <Route
            path="/approvals"
            element={
              <RequirePermission any={["pr.approve"]}>
                <InboxPage />
              </RequirePermission>
            }
          />
          <Route path="/notifications" element={<NotificationsPage />} />
          <Route path="*" element={<ErrorState error={new Error("Halaman tidak ditemukan.")} />} />
        </Route>
      </Route>
    </Routes>
  );
}
