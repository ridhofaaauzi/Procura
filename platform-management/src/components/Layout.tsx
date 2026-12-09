import { Suspense, useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { Building2, CreditCard, LayoutDashboard, LogOut, Menu, ScrollText, ShieldCheck, X } from "lucide-react";
import { BrandLogo } from "@/components/BrandLogo";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { PageLoader } from "@/components/Feedback";
import { OfflineBanner } from "@/components/OfflineBanner";
import { useAdminAuth } from "@/providers/auth";

const NAV_GROUPS = [
  {
    label: "",
    items: [{ to: "/", label: "Ringkasan", icon: LayoutDashboard, end: true }],
  },
  {
    label: "Operasional Platform",
    items: [
      { to: "/organizations", label: "Organisasi & Paket", icon: Building2, end: false },
      { to: "/billing", label: "Tagihan & Webhook", icon: CreditCard, end: false },
      { to: "/audit-logs", label: "Audit Log Operator", icon: ScrollText, end: false },
      { to: "/security", label: "Keamanan & MFA", icon: ShieldCheck, end: false },
    ],
  },
];

function initials(name: string | undefined): string {
  if (!name) return "OP";
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

function SidebarNav({ onNavigate }: { onNavigate?: () => void }) {
  const { admin, logout } = useAdminAuth();
  const navigate = useNavigate();

  return (
    <div className="flex h-full flex-col border-r border-border bg-background text-foreground">
      <div className="border-b border-border px-4 py-4">
        <BrandLogo subtitle="Platform Management" />
        <div className="mt-2.5 flex items-center gap-1.5 rounded-md bg-primary/8 px-2.5 py-1.5 text-xs font-medium text-primary">
          <ShieldCheck className="size-3.5 shrink-0" aria-hidden="true" />
          <span className="truncate">Superadmin Console</span>
        </div>
      </div>

      <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-4" aria-label="Navigasi Platform Management">
        {NAV_GROUPS.map((group) => (
          <div key={group.label || "main"} className="space-y-0.5">
            {group.label && (
              <div className="px-2.5 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground/80">
                {group.label}
              </div>
            )}
            {group.items.map(({ to, label, icon: Icon, end }) => (
              <NavLink
                key={to}
                to={to}
                end={end}
                onClick={onNavigate}
                className={({ isActive }) =>
                  [
                    "flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors",
                    isActive
                      ? "bg-primary/10 font-semibold text-primary"
                      : "text-muted-foreground hover:bg-muted hover:text-foreground",
                  ].join(" ")
                }
              >
                <Icon className="size-4 shrink-0" />
                <span>{label}</span>
              </NavLink>
            ))}
          </div>
        ))}
      </nav>

      <div className="border-t border-border p-3.5">
        <div className="flex items-center gap-2.5">
          <div className="flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
            {initials(admin?.full_name)}
          </div>
          <div className="min-w-0 flex-1 text-xs">
            <div className="truncate font-semibold text-foreground">{admin?.full_name ?? "Operator"}</div>
            <div className="truncate text-muted-foreground">{admin?.email}</div>
          </div>
        </div>
        <button
          type="button"
          onClick={() => {
            onNavigate?.();
            logout();
            navigate("/login", { replace: true });
          }}
          className="mt-3 flex w-full items-center justify-center gap-2 rounded-lg border border-border bg-background px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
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
    <div className="flex min-h-screen bg-muted/35 text-foreground">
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
            className="flex-1 bg-black/40 backdrop-blur-[1px]"
            onClick={() => setMobileOpen(false)}
          />
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex items-center justify-between border-b border-border bg-background/90 px-4 py-2.5 backdrop-blur-md md:hidden">
          <BrandLogo size="sm" subtitle="Platform" />
          <button
            type="button"
            aria-label={mobileOpen ? "Tutup menu navigasi" : "Buka menu navigasi"}
            onClick={() => setMobileOpen((v) => !v)}
            className="rounded-lg p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            {mobileOpen ? <X className="size-5" /> : <Menu className="size-5" />}
          </button>
        </header>

        <main className="mx-auto w-full max-w-7xl min-w-0 flex-1 p-4 md:p-6 lg:p-8">
          <OfflineBanner />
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
