import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { ExportButton } from "@/components/ExportButton";
import { OptionSelect } from "@/components/OptionSelect";
import { formatDate, formatRupiah } from "@/lib/format";
import { useDebouncedValue } from "@/lib/useDebouncedValue";
import { POStatusBadge, PO_STATUS_LABEL } from "./POStatusBadge";
import { usePOList } from "./queries";

export function POListPage() {
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const q = params.get("q") ?? "";

  const setParam = (key: string, value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value === "") next.delete(key);
        else next.set(key, value);
        return next;
      },
      { replace: true },
    );

  const [qInput, setQInput] = useState(q);
  const debouncedQ = useDebouncedValue(qInput, 300);
  useEffect(() => {
    if (debouncedQ.trim() !== q) setParam("q", debouncedQ.trim());
    // eslint-disable-next-line react-hooks/exhaustive-deps -- hanya bereaksi pada nilai yang sudah di-debounce
  }, [debouncedQ]);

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
            onClick={() => {
              setQInput("");
              setParams(new URLSearchParams(), { replace: true });
            }}
          >
            <X className="size-3.5" /> Reset filter
          </Button>
        )}
      </div>

      {list.isPending ? (
        <ListSkeleton />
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
