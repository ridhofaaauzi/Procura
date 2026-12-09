import { lazy, Suspense, type ComponentType, type ReactNode } from "react";
import { Navigate, Outlet, Route, Routes, useLocation } from "react-router-dom";
import { Layout } from "@/components/Layout";
import { AppShellSkeleton, ErrorState } from "@/components/common";
import { LoginPage, RegisterPage } from "@/features/auth/AuthPages";
import { ApiError } from "@/lib/api";
import { useAuth } from "@/providers/auth";
import { ACCESS, canAny, type Permission } from "@/lib/permissions";
import { DEFAULT_LANDING } from "@/lib/redirect";

// Setiap halaman menjadi chunk sendiri (code splitting); muatan awal hanya layout dan halaman yang dibuka.
function page<K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) {
  return lazy(() => load().then((m) => ({ default: m[name] })));
}

const DashboardPage = page(() => import("@/features/dashboard/DashboardPage"), "DashboardPage");
const PRListPage = page(() => import("@/features/pr/PRListPage"), "PRListPage");
const PRFormPage = page(() => import("@/features/pr/PRFormPage"), "PRFormPage");
const PRDetailPage = page(() => import("@/features/pr/PRDetailPage"), "PRDetailPage");
const InboxPage = page(() => import("@/features/approval/InboxPage"), "InboxPage");
const NotificationsPage = page(() => import("@/features/notification/NotificationsPage"), "NotificationsPage");
const DepartmentsPage = page(() => import("@/features/department/DepartmentsPage"), "DepartmentsPage");
const DepartmentDetailPage = page(() => import("@/features/department/DepartmentDetailPage"), "DepartmentDetailPage");
const BudgetsPage = page(() => import("@/features/budget/BudgetsPage"), "BudgetsPage");
const BudgetDetailPage = page(() => import("@/features/budget/BudgetDetailPage"), "BudgetDetailPage");
const WorkflowsPage = page(() => import("@/features/workflow/WorkflowsPage"), "WorkflowsPage");
const MembersPage = page(() => import("@/features/member/MembersPage"), "MembersPage");
const RolesPage = page(() => import("@/features/member/RolesPage"), "RolesPage");
const BillingPage = page(() => import("@/features/billing/BillingPage"), "BillingPage");
const AuditLogsPage = page(() => import("@/features/audit/AuditLogsPage"), "AuditLogsPage");
const VendorsPage = page(() => import("@/features/vendor/VendorsPage"), "VendorsPage");
const POListPage = page(() => import("@/features/po/POListPage"), "POListPage");
const PODetailPage = page(() => import("@/features/po/PODetailPage"), "PODetailPage");
const GRNListPage = page(() => import("@/features/grn/GRNListPage"), "GRNListPage");
const AcceptInvitationPage = page(() => import("@/features/auth/AcceptInvitationPage"), "AcceptInvitationPage");
const ForgotPasswordPage = page(() => import("@/features/auth/PasswordResetPages"), "ForgotPasswordPage");
const ResetPasswordPage = page(() => import("@/features/auth/PasswordResetPages"), "ResetPasswordPage");
const SecurityPage = page(() => import("@/features/auth/SecurityPage"), "SecurityPage");

function RequireAuth() {
  const { status } = useAuth();
  const loc = useLocation();
  if (status === "loading") return <AppShellSkeleton />;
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
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/register" element={<RegisterPage />} />
      <Route
        path="/forgot-password"
        element={
          <Suspense fallback={null}>
            <ForgotPasswordPage />
          </Suspense>
        }
      />
      <Route
        path="/reset-password"
        element={
          <Suspense fallback={null}>
            <ResetPasswordPage />
          </Suspense>
        }
      />
      <Route
        path="/accept-invitation"
        element={
          <Suspense fallback={null}>
            <AcceptInvitationPage />
          </Suspense>
        }
      />
      <Route element={<RequireAuth />}>
        <Route element={<Layout />}>
          <Route index element={<Navigate to={DEFAULT_LANDING} replace />} />
          <Route path="/dashboard" element={<DashboardPage />} />
          <Route path="/purchase-requests" element={guarded(ACCESS.prList, <PRListPage />)} />
          <Route path="/purchase-requests/new" element={guarded(ACCESS.prCreate, <PRFormPage />)} />
          <Route path="/purchase-requests/:id/edit" element={guarded(ACCESS.prCreate, <PRFormPage />)} />
          <Route path="/purchase-requests/:id" element={<PRDetailPage />} />
          <Route path="/approvals" element={guarded(ACCESS.approve, <InboxPage />)} />
          <Route path="/notifications" element={<NotificationsPage />} />
          <Route path="/security" element={<SecurityPage />} />
          <Route path="/departments" element={guarded(ACCESS.departmentRead, <DepartmentsPage />)} />
          <Route path="/departments/:id" element={guarded(ACCESS.departmentRead, <DepartmentDetailPage />)} />
          <Route path="/budgets" element={guarded(ACCESS.budgetRead, <BudgetsPage />)} />
          <Route path="/budgets/:id" element={guarded(ACCESS.budgetRead, <BudgetDetailPage />)} />
          <Route path="/workflows" element={guarded(ACCESS.workflowManage, <WorkflowsPage />)} />
          <Route path="/members" element={guarded(ACCESS.memberRead, <MembersPage />)} />
          <Route path="/roles" element={guarded(ACCESS.roleManage, <RolesPage />)} />
          <Route path="/billing" element={guarded(ACCESS.orgManage, <BillingPage />)} />
          <Route path="/audit-logs" element={guarded(ACCESS.auditRead, <AuditLogsPage />)} />
          <Route path="/vendors" element={guarded(ACCESS.vendorRead, <VendorsPage />)} />
          <Route path="/purchase-orders" element={guarded(ACCESS.poRead, <POListPage />)} />
          <Route path="/purchase-orders/:id" element={guarded(ACCESS.poRead, <PODetailPage />)} />
          <Route path="/goods-receipts" element={guarded(ACCESS.poRead, <GRNListPage />)} />
          <Route path="*" element={<ErrorState error={new ApiError(404, "not_found", "Halaman tidak ditemukan.")} />} />
        </Route>
      </Route>
    </Routes>
  );
}
