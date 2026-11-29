import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button } from "@/components/ui/button";
import { EmptyState, ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { formatDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import type { Notification } from "@/lib/types";
import { useMarkAllRead, useMarkRead, useNotifications } from "./queries";

export function NotificationsPage() {
  const navigate = useNavigate();
  const [unreadOnly, setUnreadOnly] = useState(false);
  const list = useNotifications(unreadOnly);
  const markRead = useMarkRead();
  const markAll = useMarkAllRead();
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  async function open(n: Notification) {
    if (!n.read_at) await markRead.mutateAsync(n.id).catch(() => undefined);
    if (n.entity_type === "purchase_request" && n.entity_id) navigate(`/purchase-requests/${n.entity_id}`);
  }

  return (
    <div>
      <PageHeader
        title="Notifikasi"
        actions={
          <>
            <Button variant="outline" onClick={() => setUnreadOnly(!unreadOnly)} aria-pressed={unreadOnly}>
              {unreadOnly ? "Tampilkan semua" : "Hanya belum dibaca"}
            </Button>
            <Button variant="outline" onClick={() => markAll.mutate()} disabled={markAll.isPending}>
              Tandai semua dibaca
            </Button>
          </>
        }
      />
      {list.isPending ? (
        <ListSkeleton />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title={unreadOnly ? "Tidak ada notifikasi baru" : "Belum ada notifikasi"} />
      ) : (
        <>
          <ul className="divide-y rounded-lg border bg-background">
            {rows.map((n) => (
              <li key={n.id}>
                <button
                  type="button"
                  onClick={() => open(n)}
                  className={cn("flex w-full flex-col gap-0.5 px-4 py-3 text-left hover:bg-muted/50", !n.read_at && "bg-primary/5")}
                >
                  <span className="flex items-center gap-2 text-sm font-medium">
                    {!n.read_at && <span className="size-2 rounded-full bg-primary" aria-label="Belum dibaca" />}
                    {n.title}
                  </span>
                  <span className="text-sm text-muted-foreground">{n.body}</span>
                  <span className="text-xs text-muted-foreground">{formatDateTime(n.created_at)}</span>
                </button>
              </li>
            ))}
          </ul>
          {list.hasNextPage && (
            <div className="mt-4 text-center">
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
