import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ArrowUpRight, Bell, CheckCheck, CreditCard, FileText, Mail, PackageCheck, ShoppingCart } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState, ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { useEntitlements } from "@/features/billing/queries";
import { formatDateTime } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import { cn } from "@/lib/utils";
import type { Notification } from "@/lib/types";
import { useAuth } from "@/providers/auth";
import { useMarkAllRead, useMarkRead, useNotifications, useUnreadCount } from "./queries";

function notificationMeta(n: Notification) {
  if (n.type.startsWith("grn.") || n.entity_type === "goods_receipt") {
    return {
      icon: PackageCheck,
      label: "Penerimaan Barang",
      tone: "bg-emerald-100 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300",
    };
  }
  if (n.type.startsWith("po.") || n.entity_type === "purchase_order") {
    return {
      icon: ShoppingCart,
      label: "Purchase Order",
      tone: "bg-indigo-100 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300",
    };
  }
  if (n.type.startsWith("subscription.") || n.entity_type === "subscription" || n.entity_type === "subscription_invoice") {
    return {
      icon: CreditCard,
      label: "Langganan",
      tone: "bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300",
    };
  }
  if (n.type.startsWith("pr.") || n.entity_type === "purchase_request") {
    return {
      icon: FileText,
      label: "Purchase Request",
      tone: "bg-primary/10 text-primary",
    };
  }
  return {
    icon: Bell,
    label: "Sistem",
    tone: "bg-muted text-muted-foreground",
  };
}

function targetRoute(n: Notification): string | null {
  if (n.entity_type === "purchase_request" && n.entity_id) return `/purchase-requests/${n.entity_id}`;
  if (n.entity_type === "purchase_order" && n.entity_id) return `/purchase-orders/${n.entity_id}`;
  if (n.entity_type === "subscription" || n.entity_type === "subscription_invoice") return "/billing";
  return null;
}

export function NotificationsPage() {
  const navigate = useNavigate();
  const { can } = useAuth();
  const [unreadOnly, setUnreadOnly] = useState(false);
  const list = useNotifications(unreadOnly);
  const unreadCount = useUnreadCount().data ?? 0;
  const entitlements = useEntitlements();
  const markRead = useMarkRead();
  const markAll = useMarkAllRead();
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  const emailEnabled = entitlements.data?.features ? Boolean(entitlements.data.features.email_notifications) : true;

  async function open(n: Notification) {
    if (!n.read_at) await markRead.mutateAsync(n.id).catch(() => undefined);
    const dest = targetRoute(n);
    if (dest) navigate(dest);
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="Notifikasi"
        description="Pembaruan aktivitas pengadaan, persetujuan, PO, penerimaan barang, dan langganan."
        actions={
          <Button
            variant="outline"
            size="sm"
            onClick={() => markAll.mutate()}
            disabled={markAll.isPending || unreadCount === 0}
          >
            <CheckCheck className="size-4" aria-hidden="true" />
            Tandai semua dibaca
          </Button>
        }
      />

      {/* Segmented filter tabs */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-lg border bg-muted/50 p-1" role="tablist" aria-label="Filter notifikasi">
          <button
            type="button"
            role="tab"
            aria-selected={!unreadOnly}
            onClick={() => setUnreadOnly(false)}
            className={cn(
              "rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              !unreadOnly ? "bg-background text-foreground shadow-2xs" : "text-muted-foreground hover:text-foreground",
            )}
          >
            Semua
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={unreadOnly}
            onClick={() => setUnreadOnly(true)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              unreadOnly ? "bg-background text-foreground shadow-2xs" : "text-muted-foreground hover:text-foreground",
            )}
          >
            Belum dibaca
            {unreadCount > 0 && (
              <span className="rounded-full bg-primary px-1.5 py-0.5 text-[10px] font-semibold leading-none text-primary-foreground">
                {unreadCount > 99 ? "99+" : unreadCount}
              </span>
            )}
          </button>
        </div>
      </div>

      {!emailEnabled && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-4 py-2.5 text-xs text-muted-foreground"
        >
          <span className="flex items-center gap-2">
            <Mail className="size-3.5 shrink-0" />
            Notifikasi in-app aktif di semua paket. Notifikasi email SMTP otomatis tersedia mulai paket Growth.
          </span>
          {can(PERM.ORG_MANAGE) && (
            <Link to="/billing" className="font-medium text-primary underline underline-offset-4">
              Lihat paket
            </Link>
          )}
        </div>
      )}

      {list.isPending ? (
        <ListSkeleton />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          title={unreadOnly ? "Semua notifikasi sudah dibaca" : "Belum ada notifikasi"}
          hint={unreadOnly ? "Tidak ada pemberitahuan baru yang belum dibaca." : "Aktivitas PR, PO, dan GRN akan tampil di sini."}
        />
      ) : (
        <>
          <ul className="space-y-2.5">
            {rows.map((n) => {
              const meta = notificationMeta(n);
              const Icon = meta.icon;
              const hasLink = Boolean(targetRoute(n));
              const isUnread = !n.read_at;

              return (
                <li key={n.id}>
                  <button
                    type="button"
                    onClick={() => void open(n)}
                    className={cn(
                      "group flex w-full items-start gap-3.5 rounded-xl border p-4 text-left transition-all hover:border-primary/40 hover:shadow-xs",
                      isUnread ? "border-primary/25 bg-primary/[0.03]" : "bg-card",
                    )}
                  >
                    <span className={cn("mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-lg", meta.tone)}>
                      <Icon className="size-4" aria-hidden="true" />
                    </span>

                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge variant="secondary" className="text-[10px] font-medium">
                          {meta.label}
                        </Badge>
                        {isUnread && (
                          <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-primary">
                            <span className="size-1.5 rounded-full bg-primary" aria-hidden="true" />
                            Baru
                          </span>
                        )}
                        <span className="ml-auto text-[11px] text-muted-foreground">{formatDateTime(n.created_at)}</span>
                      </div>

                      <p className={cn("text-sm", isUnread ? "font-semibold text-foreground" : "font-medium text-foreground/90")}>
                        {n.title}
                      </p>
                      <p className="text-xs leading-relaxed text-muted-foreground">{n.body}</p>
                    </div>

                    {hasLink && (
                      <ArrowUpRight
                        className="mt-1 size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-primary"
                        aria-hidden="true"
                      />
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
          {list.hasNextPage && (
            <div className="pt-2 text-center">
              <Button variant="outline" onClick={() => list.fetchNextPage()} disabled={list.isFetchingNextPage}>
                {list.isFetchingNextPage ? "Memuat..." : "Muat lebih banyak"}
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
