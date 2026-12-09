import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, Building2, ClipboardCheck, Clock, Search, User } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/common";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { useInbox, useInboxCount } from "./queries";

export function InboxPage() {
  const inbox = useInbox();
  const totalCount = useInboxCount().data;
  const [query, setQuery] = useState("");
  const rows = useMemo(() => inbox.data?.pages.flatMap((p) => p.items) ?? [], [inbox.data]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter(
      (t) =>
        (t.number ?? "").toLowerCase().includes(q) ||
        t.title.toLowerCase().includes(q) ||
        t.requester_name.toLowerCase().includes(q) ||
        t.department_name.toLowerCase().includes(q) ||
        t.stage_name.toLowerCase().includes(q),
    );
  }, [rows, query]);

  const loadedTotalAmount = useMemo(
    () => filtered.reduce((acc, item) => acc + Number(item.total_amount || 0), 0),
    [filtered],
  );

  const badgeCount = totalCount ?? rows.length;

  return (
    <div className="space-y-5">
      <PageHeader
        title="Approval Inbox"
        description="Purchase Request yang menunggu keputusan persetujuan Anda."
        actions={
          badgeCount > 0 ? (
            <Badge className="gap-1.5 bg-amber-500 px-3 py-1 text-xs font-semibold text-white hover:bg-amber-500">
              <ClipboardCheck className="size-3.5" aria-hidden="true" />
              {badgeCount} menunggu keputusan
            </Badge>
          ) : null
        }
      />

      {rows.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-3.5 shadow-2xs">
          <div className="relative w-full max-w-sm">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              className="pl-9"
              placeholder="Cari nomor PR, judul, pemohon, departemen..."
              aria-label="Cari tugas approval"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <div className="flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
            <span>
              Menampilkan <strong className="text-foreground">{filtered.length}</strong>
              {totalCount !== undefined && totalCount > rows.length ? ` dari ${totalCount}` : ""} tugas
            </span>
            <span>
              Estimasi nilai:{" "}
              <strong className="font-mono text-foreground">{formatRupiah(String(loadedTotalAmount))}</strong>
            </span>
          </div>
        </div>
      )}

      {inbox.isPending ? (
        <TableSkeleton rows={5} cols={5} />
      ) : inbox.isError ? (
        <ErrorState error={inbox.error} onRetry={() => inbox.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="Tidak ada tugas approval" hint="Tugas baru akan muncul di sini dan di notifikasi." />
      ) : filtered.length === 0 ? (
        <EmptyState title="Tidak ada tugas yang cocok" hint="Coba ubah kata kunci pencarian Anda." />
      ) : (
        <>
          <div className="space-y-3">
            {filtered.map((t) => (
              <Card
                key={t.task_id}
                className="transition-all hover:border-primary/40 hover:shadow-sm"
              >
                <CardContent className="flex flex-col gap-4 p-4 sm:flex-row sm:items-center sm:justify-between">
                  <div className="min-w-0 flex-1 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="rounded bg-muted px-2 py-0.5 font-mono text-xs font-semibold text-foreground">
                        {t.number ?? "PR"}
                      </span>
                      <Badge
                        variant="outline"
                        className="border-amber-300 bg-amber-50 text-xs font-medium text-amber-800 dark:border-amber-800 dark:bg-amber-950/50 dark:text-amber-300"
                      >
                        Tahap {t.stage_no}: {t.stage_name}
                      </Badge>
                    </div>

                    <Link
                      to={`/purchase-requests/${t.purchase_request_id}`}
                      className="block truncate text-base font-semibold text-foreground hover:text-primary hover:underline"
                    >
                      {t.title}
                    </Link>

                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                      <span className="inline-flex items-center gap-1.5">
                        <User className="size-3.5" aria-hidden="true" />
                        {t.requester_name}
                      </span>
                      <span className="inline-flex items-center gap-1.5">
                        <Building2 className="size-3.5" aria-hidden="true" />
                        {t.department_name}
                      </span>
                      <span className="inline-flex items-center gap-1.5">
                        <Clock className="size-3.5" aria-hidden="true" />
                        Diajukan {formatDateTime(t.submitted_at)}
                      </span>
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center justify-between gap-4 border-t pt-3 sm:flex-col sm:items-end sm:border-t-0 sm:pt-0">
                    <div className="text-left sm:text-right">
                      <div className="text-[11px] uppercase tracking-wide text-muted-foreground">Total Estimasi</div>
                      <div className="font-mono text-base font-bold tabular-nums text-foreground">
                        {formatRupiah(t.total_amount)}
                      </div>
                    </div>
                    <Button asChild size="sm">
                      <Link to={`/purchase-requests/${t.purchase_request_id}`}>
                        Tinjau <ArrowRight className="size-3.5" aria-hidden="true" />
                      </Link>
                    </Button>
                  </div>
                </CardContent>
              </Card>
            ))}
          </div>

          {inbox.hasNextPage && (
            <div className="pt-2 text-center">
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
