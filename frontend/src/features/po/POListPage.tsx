import { Link } from "react-router-dom";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, PageHeader, TableSkeleton } from "@/components/common";
import { ExportButton } from "@/components/ExportButton";
import { OptionSelect } from "@/components/OptionSelect";
import { formatDate, formatRupiah } from "@/lib/format";
import { useListParams } from "@/hooks/useListParams";
import { POStatusBadge, PO_STATUS_LABEL } from "./POStatusBadge";
import { usePOList } from "./queries";

export function POListPage() {
  const { status, q, qInput, setQInput, setParam, reset } = useListParams();

  const list = usePOList({ status, q });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader
        title="Purchase Order"
        description="PO dibuat dari Purchase Request yang sudah disetujui (buka PR, lalu Buat PO)."
        actions={<ExportButton path="/purchase-orders/export.csv" query={{ status, q }} fallbackName="purchase-orders.csv" />}
      />
      <div className="mb-4 flex flex-wrap items-center gap-2.5 rounded-xl border bg-card p-3 shadow-xs">
        <Input className="w-full sm:w-64" placeholder="Cari nomor PO atau vendor..." aria-label="Cari" value={qInput} onChange={(e) => setQInput(e.target.value)} />
        <OptionSelect
          ariaLabel="Filter status"
          className="w-40"
          value={status}
          onChange={(v) => setParam("status", v)}
          noneLabel="Semua status"
          options={Object.entries(PO_STATUS_LABEL).map(([value, label]) => ({ value, label }))}
        />
        {(status || q || qInput) && (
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
        <EmptyState title="Belum ada Purchase Order" hint={q || status ? "Ubah filter pencarian Anda." : "PO muncul setelah dibuat dari PR yang disetujui."} />
      ) : (
        <>
          <div className="rounded-xl border bg-card shadow-xs">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Nomor</TableHead>
                  <TableHead>PR</TableHead>
                  <TableHead>Vendor</TableHead>
                  <TableHead className="text-right">Total</TableHead>
                  <TableHead>Pengiriman</TableHead>
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((po) => (
                  <TableRow key={po.id}>
                    <TableCell className="whitespace-nowrap font-mono text-xs">
                      <Link to={`/purchase-orders/${po.id}`} className="font-medium hover:underline">
                        {po.number ?? "(draft)"}
                      </Link>
                    </TableCell>
                    <TableCell>
                      <Link to={`/purchase-requests/${po.purchase_request_id}`} className="hover:underline">
                        {po.pr_number ?? "—"}
                      </Link>
                    </TableCell>
                    <TableCell>{po.vendor_name}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatRupiah(po.total_amount)}</TableCell>
                    <TableCell>{formatDate(po.expected_delivery)}</TableCell>
                    <TableCell>
                      <POStatusBadge status={po.status} />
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
