import { useState } from "react";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { ExportButton } from "@/components/ExportButton";
import { OptionSelect } from "@/components/OptionSelect";
import { ReasonDialog } from "@/components/ReasonDialog";
import { formatDate, formatDateTime } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useAuth } from "@/providers/auth";
import { useGRNDetail, useGRNList, useVoidGRN } from "./queries";

const STATUS_OPTIONS = [
  { value: "", label: "Semua status" },
  { value: "recorded", label: "Tercatat" },
  { value: "voided", label: "Dibatalkan" },
];

const CONDITION_LABEL: Record<string, string> = {
  good: "Baik",
  partial: "Parsial",
  damaged: "Rusak",
};

export function GRNListPage() {
  const { can } = useAuth();
  const canManage = can(PERM.PO_MANAGE);
  const [status, setStatus] = useState("");
  const [q, setQ] = useState("");
  const debouncedQ = useDebouncedValue(q, 300);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [voidTarget, setVoidTarget] = useState<{ id: string; number: string } | null>(null);

  const list = useGRNList({ status, q: debouncedQ });
  const detail = useGRNDetail(selectedId);
  const voidGRN = useVoidGRN();
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader
        title="Penerimaan Barang (GRN)"
        description="Daftar pencatatan penerimaan barang fisik terhadap Purchase Order yang sudah diterbitkan."
        actions={
          <ExportButton
            path="/goods-receipts/export.csv"
            query={{ status, q: debouncedQ }}
            fallbackName="goods-receipts.csv"
          />
        }
      />

      <div className="mb-4 flex flex-wrap gap-3">
        <Input
          className="max-w-xs"
          placeholder="Cari nomor GRN, PO, surat jalan, vendor..."
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <OptionSelect
          ariaLabel="Filter status GRN"
          className="w-44"
          value={status}
          onChange={setStatus}
          options={STATUS_OPTIONS}
        />
      </div>

      {list.isPending ? (
        <ListSkeleton />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          title="Belum ada penerimaan barang"
          hint="Buka Purchase Order berstatus Terbit untuk mencatat penerimaan barang."
        />
      ) : (
        <div className="space-y-4">
          <div className="rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Nomor GRN</TableHead>
                  <TableHead>Nomor PO</TableHead>
                  <TableHead>Vendor</TableHead>
                  <TableHead>Tgl Terima</TableHead>
                  <TableHead>Surat Jalan</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Total Qty</TableHead>
                  <TableHead className="text-right">Detail</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((g) => (
                  <TableRow key={g.id}>
                    <TableCell className="font-mono text-xs font-medium">{g.number}</TableCell>
                    <TableCell>
                      <Link to={`/purchase-orders/${g.purchase_order_id}`} className="font-mono text-xs underline">
                        {g.po_number ?? "PO"}
                      </Link>
                    </TableCell>
                    <TableCell>{g.vendor_name}</TableCell>
                    <TableCell>{formatDate(g.received_date)}</TableCell>
                    <TableCell>{g.delivery_note_number || "—"}</TableCell>
                    <TableCell>
                      <Badge variant={g.status === "recorded" ? "default" : "destructive"}>
                        {g.status === "recorded" ? "Tercatat" : "Dibatalkan"}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{Number(g.total_quantity)}</TableCell>
                    <TableCell className="text-right">
                      <Button size="sm" variant="ghost" onClick={() => setSelectedId(g.id)}>
                        Lihat
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          {list.hasNextPage && (
            <div className="flex justify-center">
              <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                {list.isFetchingNextPage ? "Memuat..." : "Muat lebih banyak"}
              </Button>
            </div>
          )}
        </div>
      )}

      <Dialog open={Boolean(selectedId)} onOpenChange={(o) => !o && setSelectedId(null)}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{detail.data?.number ?? "Detail Penerimaan Barang"}</DialogTitle>
            <DialogDescription>
              {detail.data
                ? `${detail.data.vendor_name} · PO ${detail.data.po_number ?? "-"} · Diterima ${formatDate(detail.data.received_date)}`
                : "Memuat detail penerimaan..."}
            </DialogDescription>
          </DialogHeader>
          {detail.data && (
            <div className="space-y-4">
              <dl className="grid grid-cols-2 gap-3 text-sm sm:grid-cols-3">
                <div>
                  <dt className="text-xs text-muted-foreground">Status</dt>
                  <dd className="mt-0.5">
                    <Badge variant={detail.data.status === "recorded" ? "default" : "destructive"}>
                      {detail.data.status === "recorded" ? "Tercatat" : "Dibatalkan"}
                    </Badge>
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Surat Jalan</dt>
                  <dd className="mt-0.5">{detail.data.delivery_note_number || "—"}</dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Dicatat Oleh</dt>
                  <dd className="mt-0.5">{detail.data.received_by_name}</dd>
                </div>
              </dl>
              {detail.data.notes && <p className="text-sm text-muted-foreground">Catatan: {detail.data.notes}</p>}
              {detail.data.void_reason && (
                <p className="text-sm text-destructive">
                  Alasan pembatalan ({formatDateTime(detail.data.voided_at)}): {detail.data.void_reason}
                </p>
              )}
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>#</TableHead>
                    <TableHead>Deskripsi</TableHead>
                    <TableHead className="text-right">Qty Terima</TableHead>
                    <TableHead>Kondisi</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {detail.data.items.map((it) => (
                    <TableRow key={it.id}>
                      <TableCell>{it.line_no}</TableCell>
                      <TableCell>{it.description}</TableCell>
                      <TableCell className="text-right tabular-nums">
                        {Number(it.quantity_received)} / {Number(it.ordered_quantity)} {it.unit}
                      </TableCell>
                      <TableCell>{CONDITION_LABEL[it.condition] ?? it.condition}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {canManage && detail.data.status === "recorded" && (
                <div className="flex justify-end pt-2">
                  <Button
                    variant="destructive"
                    size="sm"
                    onClick={() => setVoidTarget({ id: detail.data.id, number: detail.data.number })}
                  >
                    Batalkan (Void) GRN
                  </Button>
                </div>
              )}
            </div>
          )}
        </DialogContent>
      </Dialog>

      {voidTarget && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setVoidTarget(null)}
          title={`Batalkan ${voidTarget.number}?`}
          description="Kuantitas pada GRN ini akan dikembalikan ke sisa penerimaan PO. Aksi ini tidak dapat dibatalkan."
          confirmLabel="Batalkan GRN"
          destructive
          reasonLabel="Alasan pembatalan"
          reasonRequired
          onConfirm={async (reason) => {
            await voidGRN.mutateAsync({ id: voidTarget.id, reason });
            toast.success(`${voidTarget.number} dibatalkan`);
            setSelectedId(null);
          }}
        />
      )}
    </div>
  );
}
