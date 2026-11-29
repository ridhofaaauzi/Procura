import { Link } from "react-router-dom";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { api } from "@/lib/api";
import { formatDateTime, formatRupiah } from "@/lib/format";
import type { InboxItem, Page } from "@/lib/types";

export function InboxPage() {
  const inbox = useInfiniteQuery({
    queryKey: ["approvals", "inbox", "list"],
    initialPageParam: "",
    queryFn: ({ pageParam }) => api<Page<InboxItem>>("/approvals/inbox", { query: { limit: 20, cursor: pageParam } }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const rows = inbox.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader title="Approval Inbox" description="Purchase Request yang menunggu keputusan Anda." />
      {inbox.isPending ? (
        <ListSkeleton />
      ) : inbox.isError ? (
        <ErrorState error={inbox.error} onRetry={() => inbox.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="Tidak ada tugas approval" hint="Tugas baru akan muncul di sini dan di notifikasi." />
      ) : (
        <>
          <div className="rounded-lg border bg-background">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Nomor</TableHead>
                  <TableHead>Judul</TableHead>
                  <TableHead>Pemohon</TableHead>
                  <TableHead>Departemen</TableHead>
                  <TableHead>Tahap</TableHead>
                  <TableHead className="text-right">Total</TableHead>
                  <TableHead>Diajukan</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((t) => (
                  <TableRow key={t.task_id}>
                    <TableCell className="font-mono text-xs">{t.number ?? "-"}</TableCell>
                    <TableCell>
                      <Link to={`/purchase-requests/${t.purchase_request_id}`} className="font-medium hover:underline">
                        {t.title}
                      </Link>
                    </TableCell>
                    <TableCell>{t.requester_name}</TableCell>
                    <TableCell>{t.department_name}</TableCell>
                    <TableCell>
                      {t.stage_no}. {t.stage_name}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{formatRupiah(t.total_amount)}</TableCell>
                    <TableCell>{formatDateTime(t.submitted_at)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          {inbox.hasNextPage && (
            <div className="mt-4 text-center">
              <Button variant="outline" onClick={() => inbox.fetchNextPage()} disabled={inbox.isFetchingNextPage}>
                {inbox.isFetchingNextPage ? "Memuat..." : "Muat lebih banyak"}
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
