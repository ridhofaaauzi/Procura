import { Suspense, useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { Building2, CreditCard, LayoutDashboard, LogOut, Menu, ScrollText, ShieldAlert, X } from "lucide-react";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { PageLoader } from "@/components/Feedback";
import { useAdminAuth } from "@/providers/auth";

const NAV = [
  { to: "/", label: "Ringkasan", icon: LayoutDashboard, end: true },
  { to: "/organizations", label: "Organisasi & Paket", icon: Building2 },
  { to: "/billing", label: "Tagihan & Webhook", icon: CreditCard },
  { to: "/audit-logs", label: "Audit Log Operator", icon: ScrollText },
];

function SidebarNav({ onNavigate }: { onNavigate?: () => void }) {
  const { admin, logout } = useAdminAuth();
  const navigate = useNavigate();

  return (
    <div className="flex h-full flex-col bg-slate-950 text-slate-100">
      <div className="border-b border-slate-800 px-5 py-4">
        <div className="flex items-center gap-2.5">
          <div className="flex size-8 items-center justify-center rounded-lg bg-indigo-500 text-white">
            <ShieldAlert className="size-4" />
          </div>
          <div>
            <div className="text-sm font-bold tracking-tight">Procura Platform</div>
            <div className="text-[11px] font-medium text-indigo-300">Superadmin Console</div>
          </div>
        </div>
      </div>

      <nav className="flex-1 space-y-1 px-3 py-4" aria-label="Navigasi Platform Management">
        {NAV.map(({ to, label, icon: Icon, end }) => (
          <NavLink
            key={to}
            to={to}
            end={end}
            onClick={onNavigate}
            className={({ isActive }) =>
              [
                "flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                isActive ? "bg-indigo-600 text-white" : "text-slate-300 hover:bg-slate-800/80 hover:text-white",
              ].join(" ")
            }
          >
            <Icon className="size-4 shrink-0" />
            <span>{label}</span>
          </NavLink>
        ))}
      </nav>

      <div className="border-t border-slate-800 p-4 text-xs">
        <div className="truncate font-medium text-white">{admin?.full_name}</div>
        <div className="truncate text-slate-400">{admin?.email}</div>
        <button
          type="button"
          onClick={() => {
            onNavigate?.();
            logout();
            navigate("/login", { replace: true });
          }}
          className="mt-3 flex w-full items-center justify-center gap-2 rounded-lg border border-slate-700 px-3 py-1.5 text-xs font-medium text-slate-200 transition-colors hover:bg-slate-800"
        >
          <LogOut className="size-3.5" /> Keluar
        </button>
      </div>
    </div>
  );
}

export function Layout() {
  const [mobileOpen, setMobileOpen] = useState(false);

  return (
    <div className="flex min-h-screen bg-slate-50 text-slate-900">
      <aside className="sticky top-0 hidden h-screen w-64 shrink-0 md:block">
        <SidebarNav />
      </aside>

      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex md:hidden">
          <div className="w-64 shrink-0 shadow-xl">
            <SidebarNav onNavigate={() => setMobileOpen(false)} />
          </div>
          <button
            type="button"
            aria-label="Tutup menu"
            className="flex-1 bg-black/50"
            onClick={() => setMobileOpen(false)}
          />
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex items-center justify-between border-b border-slate-800 bg-slate-950 px-4 py-2.5 text-white md:hidden">
          <div className="flex items-center gap-2">
            <ShieldAlert className="size-4 text-indigo-400" />
            <span className="text-sm font-bold">Procura Platform</span>
          </div>
          <button
            type="button"
            aria-label={mobileOpen ? "Tutup menu navigasi" : "Buka menu navigasi"}
            onClick={() => setMobileOpen((v) => !v)}
            className="rounded-lg p-1.5 text-slate-300 hover:bg-slate-800"
          >
            {mobileOpen ? <X className="size-5" /> : <Menu className="size-5" />}
          </button>
        </header>

        <main className="mx-auto w-full max-w-7xl min-w-0 flex-1 p-4 md:p-6 lg:p-8">
          <ErrorBoundary>
            <Suspense fallback={<PageLoader />}>
              <Outlet />
            </Suspense>
          </ErrorBoundary>
        </main>
      </div>
    </div>
  );
}
