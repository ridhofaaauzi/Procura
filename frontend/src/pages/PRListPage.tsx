import { useState } from "react";
import { Link } from "react-router-dom";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, ListSkeleton, PageHeader, StatusBadge } from "@/components/common";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDate, formatRupiah, PR_STATUS_LABEL } from "@/lib/format";
import type { Page, PR } from "@/lib/types";

export function PRListPage() {
  const { can } = useAuth();
  const [status, setStatus] = useState("");
  const [q, setQ] = useState("");
  const [mine, setMine] = useState(!can("pr.read_all"));

  const list = useInfiniteQuery({
    queryKey: ["pr", "list", { status, q, mine }],
    initialPageParam: "",
    queryFn: ({ pageParam }) =>
      api<Page<PR>>("/purchase-requests", { query: { status, q, mine: mine || undefined, limit: 20, cursor: pageParam } }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader
        title="Purchase Request"
        description="Pengajuan kebutuhan pengadaan beserta status approval-nya."
        actions={
          can("pr.create") && (
            <Button asChild>
              <Link to="/purchase-requests/new">
                <Plus className="size-4" /> Buat PR
              </Link>
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <Input className="w-64" placeholder="Cari judul atau nomor..." aria-label="Cari" value={q} onChange={(e) => setQ(e.target.value)} />
        <select
          aria-label="Filter status"
          className="h-9 rounded-md border bg-background px-3 text-sm"
          value={status}
          onChange={(e) => setStatus(e.target.value)}
        >
          <option value="">Semua status</option>
          {Object.entries(PR_STATUS_LABEL).map(([v, l]) => (
            <option key={v} value={v}>
              {l}
            </option>
          ))}
        </select>
        {can("pr.read_all") && (
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} /> Hanya PR saya
          </label>
        )}
      </div>

      {list.isPending ? (
        <ListSkeleton />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          title="Belum ada Purchase Request"
          hint={q || status ? "Ubah filter pencarian Anda." : "Buat PR pertama untuk memulai."}
        />
      ) : (
        <>
          <div className="rounded-lg border bg-background">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Nomor</TableHead>
                  <TableHead>Judul</TableHead>
                  <TableHead>Departemen</TableHead>
                  <TableHead>Pemohon</TableHead>
                  <TableHead className="text-right">Total</TableHead>
                  <TableHead>Dibutuhkan</TableHead>
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((pr) => (
                  <TableRow key={pr.id}>
                    <TableCell className="whitespace-nowrap font-mono text-xs">{pr.number ?? "(draft)"}</TableCell>
                    <TableCell>
                      <Link to={`/purchase-requests/${pr.id}`} className="font-medium hover:underline">
                        {pr.title}
                      </Link>
                    </TableCell>
                    <TableCell>{pr.department_name}</TableCell>
                    <TableCell>{pr.requester_name}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatRupiah(pr.total_amount)}</TableCell>
                    <TableCell>{formatDate(pr.needed_by)}</TableCell>
                    <TableCell>
                      <StatusBadge status={pr.status} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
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
