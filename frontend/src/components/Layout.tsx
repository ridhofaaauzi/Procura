import { useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { LogOut, Menu } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { useAuth } from "@/lib/auth";
import { NAV_ITEMS, groupNav } from "@/lib/navigation";
import { canAny } from "@/lib/permissions";
import { cn } from "@/lib/utils";
import { useUnreadCount } from "@/features/notification/queries";

interface NavProps {
  onNavigate?: () => void;
}

// Isi navigasi dipakai bersama oleh sidebar desktop dan menu geser (Sheet) di layar kecil.
function SidebarContent({ onNavigate }: NavProps) {
  const { me, can, logout, activeRole } = useAuth();
  const navigate = useNavigate();
  const org = me?.memberships.find((m) => m.organization_id === me.active_organization_id);

  const unreadCount = useUnreadCount().data ?? 0;
  const groups = groupNav(NAV_ITEMS.filter((n) => canAny(can, n.access)));

  return (
    <div className="flex h-full flex-col">
      <div className="border-b p-4">
        <div className="text-lg font-semibold">Procura</div>
        <div className="truncate text-xs text-muted-foreground" title={org?.organization_name}>
          {org?.organization_name}
        </div>
      </div>
      <nav className="flex-1 space-y-4 overflow-y-auto p-2" aria-label="Navigasi utama">
        {groups.map(([group, items]) => (
          <div key={group} className="space-y-1" role="group" aria-label={group || undefined}>
            {group && <div className="px-3 pt-1 text-xs font-medium uppercase tracking-wide text-muted-foreground">{group}</div>}
            {items.map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                onClick={onNavigate}
                className={({ isActive }) =>
                  cn("flex items-center gap-2 rounded-md px-3 py-2 text-sm hover:bg-muted", isActive && "bg-muted font-medium")
                }
              >
                <Icon className="size-4" />
                <span className="flex-1">{label}</span>
                {to === "/notifications" && unreadCount > 0 && (
                  <span className="rounded-full bg-primary px-2 text-xs text-primary-foreground" aria-label={`${unreadCount} belum dibaca`}>
                    {unreadCount}
                  </span>
                )}
              </NavLink>
            ))}
          </div>
        ))}
      </nav>
      <div className="space-y-2 border-t p-3 text-sm">
        <div className="truncate font-medium">{me?.full_name}</div>
        <div className="truncate text-xs text-muted-foreground">
          {me?.email} · {activeRole}
        </div>
        <Button
          variant="outline"
          size="sm"
          className="w-full"
          onClick={async () => {
            onNavigate?.();
            await logout();
            navigate("/login", { replace: true });
          }}
        >
          <LogOut className="size-4" /> Keluar
        </Button>
      </div>
    </div>
  );
}

export function Layout() {
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div className="flex min-h-screen bg-muted/30">
      <aside className="hidden w-60 shrink-0 border-r bg-background md:block">
        <SidebarContent />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        {/* Bilah atas hanya di layar kecil: tanpa ini pengguna tidak punya cara berpindah halaman. */}
        <header className="flex items-center gap-2 border-b bg-background p-2 md:hidden">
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
          <span className="font-semibold">Procura</span>
        </header>
        <main className="min-w-0 flex-1 p-4 md:p-8">
          <ErrorBoundary>
            <Outlet />
          </ErrorBoundary>
        </main>
      </div>
    </div>
  );
}
