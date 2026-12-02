import { Link } from "react-router-dom";
import { Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, PageHeader, StatusBadge, TableSkeleton } from "@/components/common";
import { ExportButton } from "@/components/ExportButton";
import { useAuth } from "@/providers/auth";
import { formatDate, formatRupiah, PR_STATUS_LABEL } from "@/lib/format";
import { ACCESS, PERM, canAny } from "@/lib/permissions";
import { useListParams } from "@/hooks/useListParams";
import { usePRList } from "./queries";

const ALL = "all";

// Filter disimpan di URL (?status=&q=&mine=) sehingga dapat di-refresh, dibagikan, dan kembali dengan tombol back.
export function PRListPage() {
  const { can } = useAuth();
  const { params, status, q, qInput, setQInput, setParam, reset } = useListParams();
  // Pemegang pr.read_all awalnya melihat semua PR; selain itu hanya miliknya (backend tetap yang membatasi).
  const seeAll = can(PERM.PR_READ_ALL);
  const mine = params.has("mine") ? params.get("mine") === "1" : !seeAll;

  const list = usePRList({ status, q, mine });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader
        title="Purchase Request"
        description="Pengajuan kebutuhan pengadaan beserta status approval-nya."
        actions={
          <>
            <ExportButton
              path="/purchase-requests/export.csv"
              query={{ status, q, mine: mine || undefined }}
              fallbackName="purchase-requests.csv"
            />
            {canAny(can, ACCESS.prCreate) && (
              <Button asChild>
                <Link to="/purchase-requests/new">
                  <Plus className="size-4" /> Buat PR
                </Link>
              </Button>
            )}
          </>
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-2.5 rounded-xl border bg-card p-3 shadow-xs">
        <Input
          className="w-full sm:w-64"
          placeholder="Cari judul atau nomor..."
          aria-label="Cari"
          value={qInput}
          onChange={(e) => setQInput(e.target.value)}
        />
        <Select value={status || ALL} onValueChange={(v) => setParam("status", v === ALL ? null : v)}>
          <SelectTrigger aria-label="Filter status" className="w-44">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL}>Semua status</SelectItem>
            {Object.entries(PR_STATUS_LABEL).map(([v, l]) => (
              <SelectItem key={v} value={v}>
                {l}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {seeAll && (
          <label className="flex cursor-pointer items-center gap-2 text-sm">
            <input type="checkbox" className="size-4 accent-primary" checked={mine} onChange={(e) => setParam("mine", e.target.checked ? "1" : "0")} /> Hanya PR saya
          </label>
        )}
        {(status || q || qInput || (seeAll && mine)) && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="ml-auto text-muted-foreground"
            onClick={reset}
          >
            <X className="size-3.5" /> Reset filter
          </Button>
        )}
      </div>

      {list.isPending ? (
        <TableSkeleton rows={6} cols={6} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState
          title="Belum ada Purchase Request"
          hint={q || status ? "Ubah filter pencarian Anda." : "Buat PR pertama untuk memulai."}
        />
      ) : (
        <>
          <div className="rounded-xl border bg-card shadow-xs">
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
