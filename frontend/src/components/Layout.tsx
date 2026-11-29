import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Bell, ClipboardCheck, FileText, LogOut } from "lucide-react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/utils";

export function Layout() {
  const { me, can, logout, activeRole } = useAuth();
  const navigate = useNavigate();
  const org = me?.memberships.find((m) => m.organization_id === me.active_organization_id);

  const unread = useQuery({
    queryKey: ["notifications", "unread-count"],
    queryFn: () => api<{ unread: number }>("/notifications/unread-count"),
    refetchInterval: 30_000,
  });

  const nav = [
    { to: "/purchase-requests", label: "Purchase Request", icon: FileText, show: can("pr.read") || can("pr.read_all") || can("pr.create") },
    { to: "/approvals", label: "Approval Inbox", icon: ClipboardCheck, show: can("pr.approve") },
    { to: "/notifications", label: "Notifikasi", icon: Bell, show: true },
  ].filter((n) => n.show);

  return (
    <div className="flex min-h-screen bg-muted/30">
      <aside className="hidden w-60 shrink-0 flex-col border-r bg-background md:flex">
        <div className="border-b p-4">
          <div className="text-lg font-semibold">Procura</div>
          <div className="truncate text-xs text-muted-foreground" title={org?.organization_name}>
            {org?.organization_name}
          </div>
        </div>
        <nav className="flex-1 space-y-1 p-2" aria-label="Navigasi utama">
          {nav.map(({ to, label, icon: Icon }) => (
            <NavLink
              key={to}
              to={to}
              className={({ isActive }) =>
                cn(
                  "flex items-center gap-2 rounded-md px-3 py-2 text-sm hover:bg-muted",
                  isActive && "bg-muted font-medium",
                )
              }
            >
              <Icon className="size-4" />
              <span className="flex-1">{label}</span>
              {to === "/notifications" && (unread.data?.unread ?? 0) > 0 && (
                <span className="rounded-full bg-primary px-2 text-xs text-primary-foreground" aria-label={`${unread.data?.unread} belum dibaca`}>
                  {unread.data?.unread}
                </span>
              )}
            </NavLink>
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
              await logout();
              navigate("/login", { replace: true });
            }}
          >
            <LogOut className="size-4" /> Keluar
          </Button>
        </div>
      </aside>
      <main className="min-w-0 flex-1 p-4 md:p-8">
        <Outlet />
      </main>
    </div>
  );
}
