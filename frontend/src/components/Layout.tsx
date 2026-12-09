import { Suspense, useState } from "react";
import { Link, NavLink, Outlet, useNavigate } from "react-router-dom";
import { AlertTriangle, Building2, LogOut, Menu, Moon, ShieldCheck, Sun } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { BrandLogo } from "@/components/BrandLogo";
import { PageSkeleton, errorMessage } from "@/components/common";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { OfflineBanner } from "@/components/OfflineBanner";
import { OptionSelect } from "@/components/OptionSelect";
import { useAuth } from "@/providers/auth";
import { NAV_ITEMS, groupNav } from "@/lib/navigation";
import { PERM, canAny } from "@/lib/permissions";
import { useTheme } from "@/providers/theme";
import { cn } from "@/lib/utils";
import { useInboxCount } from "@/features/approval/queries";
import { useSubscription } from "@/features/billing/queries";
import { useUnreadCount } from "@/features/notification/queries";

const ROLE_LABEL: Record<string, string> = {
  owner: "Owner",
  admin: "Admin",
  dept_manager: "Manajer Departemen",
  finance: "Finance",
  procurement: "Procurement",
  requester: "Requester",
};

function initials(name: string | undefined): string {
  if (!name) return "?";
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

interface NavProps {
  onNavigate?: () => void;
}

function ThemeToggle() {
  const { theme, toggle } = useTheme();
  const isDark = theme === "dark";
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className="size-8 shrink-0 text-muted-foreground hover:text-foreground"
      aria-label={isDark ? "Ganti ke mode terang" : "Ganti ke mode gelap"}
      title={isDark ? "Mode terang" : "Mode gelap"}
      onClick={toggle}
    >
      {isDark ? <Sun className="size-4" /> : <Moon className="size-4" />}
    </Button>
  );
}

// Isi navigasi dipakai bersama oleh sidebar desktop dan menu geser (Sheet) di layar kecil.
function SidebarContent({ onNavigate }: NavProps) {
  const { me, can, logout, activeMembership, activeRole, switchOrganization } = useAuth();
  const [switchingOrg, setSwitchingOrg] = useState(false);
  const navigate = useNavigate();
  const org = activeMembership;
  const memberships = me?.memberships ?? [];

  const unreadCount = useUnreadCount().data ?? 0;
  const pendingApprovalCount = useInboxCount(can(PERM.PR_APPROVE)).data ?? 0;
  const groups = groupNav(NAV_ITEMS.filter((n) => canAny(can, n.access)));
  const roleLabel = activeRole ? (ROLE_LABEL[activeRole] ?? activeRole) : "";

  async function onSwitchOrg(orgId: string) {
    if (!orgId || orgId === org?.organization_id || switchingOrg) return;
    setSwitchingOrg(true);
    try {
      await switchOrganization(orgId);
      onNavigate?.();
      navigate("/dashboard", { replace: true });
      toast.success("Organisasi aktif diganti");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setSwitchingOrg(false);
    }
  }

  return (
    <div className="flex h-full flex-col">
      <div className="border-b px-4 py-4">
        <div className="flex items-center justify-between gap-2">
          <BrandLogo />
          <ThemeToggle />
        </div>
        {memberships.length > 1 && org ? (
          <div className="mt-2.5">
            <OptionSelect
              ariaLabel="Organisasi aktif"
              className="h-8 w-full text-xs"
              value={org.organization_id}
              onChange={(v) => void onSwitchOrg(v)}
              disabled={switchingOrg}
              options={memberships.map((m) => ({ value: m.organization_id, label: m.organization_name }))}
            />
          </div>
        ) : (
          org?.organization_name && (
            <div
              className="mt-2.5 flex items-center gap-1.5 rounded-md bg-muted/70 px-2.5 py-1.5 text-xs font-medium text-muted-foreground"
              title={org.organization_name}
            >
              <Building2 className="size-3.5 shrink-0" />
              <span className="truncate">{org.organization_name}</span>
            </div>
          )
        )}
      </div>
      <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-4" aria-label="Navigasi utama">
        {groups.map(([group, items]) => (
          <div key={group} className="space-y-0.5" role="group" aria-label={group || undefined}>
            {group && (
              <div className="px-2.5 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground/80">
                {group}
              </div>
            )}
            {items.map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                onClick={onNavigate}
                className={({ isActive }) =>
                  cn(
                    "group flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm transition-colors",
                    isActive
                      ? "bg-primary/10 font-medium text-primary"
                      : "text-muted-foreground hover:bg-muted/80 hover:text-foreground",
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <Icon className={cn("size-4 shrink-0 transition-colors", isActive ? "text-primary" : "text-muted-foreground group-hover:text-foreground")} />
                    <span className="flex-1 truncate">{label}</span>
                    {to === "/approvals" && pendingApprovalCount > 0 && (
                      <span
                        className="rounded-full bg-amber-500 px-2 py-0.5 text-[11px] font-semibold leading-none text-white"
                        aria-label={`${pendingApprovalCount} menunggu persetujuan`}
                      >
                        {pendingApprovalCount > 99 ? "99+" : pendingApprovalCount}
                      </span>
                    )}
                    {to === "/notifications" && unreadCount > 0 && (
                      <span
                        className="rounded-full bg-primary px-2 py-0.5 text-[11px] font-semibold leading-none text-primary-foreground"
                        aria-label={`${unreadCount} belum dibaca`}
                      >
                        {unreadCount > 99 ? "99+" : unreadCount}
                      </span>
                    )}
                  </>
                )}
              </NavLink>
            ))}
          </div>
        ))}
      </nav>
      <div className="space-y-3 border-t bg-muted/20 p-3.5 text-sm">
        <div className="flex items-center gap-2.5">
          <div className="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
            {initials(me?.full_name)}
          </div>
          <div className="min-w-0 flex-1">
            <div className="truncate font-medium leading-tight">{me?.full_name}</div>
            <div className="mt-0.5 truncate text-xs text-muted-foreground" title={`${me?.email ?? ""} · ${roleLabel}`}>
              {roleLabel || me?.email}
            </div>
          </div>
        </div>
        <div className="grid grid-cols-2 gap-2">
          <Button variant="outline" size="sm" className="justify-center bg-background" asChild onClick={onNavigate}>
            <Link to="/security">
              <ShieldCheck className="size-3.5" /> Keamanan
            </Link>
          </Button>
          <Button
            variant="outline"
            size="sm"
            className="justify-center bg-background"
            onClick={async () => {
              onNavigate?.();
              await logout();
              navigate("/login", { replace: true });
            }}
          >
            <LogOut className="size-3.5" /> Keluar
          </Button>
        </div>
      </div>
    </div>
  );
}

function PastDueBanner() {
  const { can } = useAuth();
  const canManageBilling = can(PERM.ORG_MANAGE);
  const { data: sub } = useSubscription(canManageBilling);

  if (!canManageBilling || sub?.status !== "past_due") return null;

  return (
    <div
      role="alert"
      className="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-300 bg-amber-50 px-4 py-2.5 text-sm text-amber-900 dark:border-amber-800 dark:bg-amber-950/60 dark:text-amber-200"
    >
      <div className="flex items-center gap-2">
        <AlertTriangle className="size-4 shrink-0" />
        <span>Pembayaran langganan tertunggak. Segera selesaikan agar fitur lanjutan tidak turun ke paket Starter.</span>
      </div>
      <Button asChild size="sm" variant="outline" className="h-7 border-amber-400 bg-transparent text-amber-950 hover:bg-amber-100 dark:border-amber-700 dark:text-amber-100 dark:hover:bg-amber-900/50">
        <Link to="/billing">Kelola Langganan</Link>
      </Button>
    </div>
  );
}

export function Layout() {
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div className="flex min-h-screen bg-slate-50/70 dark:bg-background print:block print:bg-white">
      <aside className="sticky top-0 hidden h-screen w-64 shrink-0 border-r bg-card md:block print:hidden">
        <SidebarContent />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Bilah atas hanya di layar kecil: tanpa ini pengguna tidak punya cara berpindah halaman. */}
        <header className="sticky top-0 z-20 flex items-center justify-between gap-2 border-b bg-card/95 px-3 py-2 backdrop-blur md:hidden print:hidden">
          <div className="flex items-center gap-2">
            <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
              <SheetTrigger asChild>
                <Button variant="ghost" size="icon" aria-label="Buka menu navigasi">
                  <Menu className="size-5" />
                </Button>
              </SheetTrigger>
              <SheetContent side="left" className="w-72 p-0">
                <SheetHeader className="sr-only">
                  <SheetTitle>Menu</SheetTitle>
                  <SheetDescription>Navigasi utama Procura</SheetDescription>
                </SheetHeader>
                <SidebarContent onNavigate={() => setMenuOpen(false)} />
              </SheetContent>
            </Sheet>
            <BrandLogo size="sm" />
          </div>
          <ThemeToggle />
        </header>
        <main className="mx-auto w-full max-w-7xl min-w-0 flex-1 p-4 md:p-8 print:max-w-none print:p-0">
          <OfflineBanner />
          <PastDueBanner />
          <ErrorBoundary>
            <Suspense fallback={<PageSkeleton />}>
              <Outlet />
            </Suspense>
          </ErrorBoundary>
        </main>
      </div>
    </div>
  );
}
