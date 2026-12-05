import { useState } from "react";
import { PackageCheck, Plus } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ErrorState } from "@/components/common";
import { ReasonDialog } from "@/components/ReasonDialog";
import { formatDate, formatDateTime } from "@/lib/format";
import { GRNFormDialog } from "./GRNFormDialog";
import { usePOGoodsReceipts, usePOReceiptStatus, useVoidGRN } from "./queries";

interface Props {
  poId: string;
  canManage: boolean;
}

export function POGoodsReceiptsSection({ poId, canManage }: Props) {
  const status = usePOReceiptStatus(poId);
  const receipts = usePOGoodsReceipts(poId);
  const voidGRN = useVoidGRN();
  const [openForm, setOpenForm] = useState(false);
  const [voidTarget, setVoidTarget] = useState<{ id: string; number: string } | null>(null);

  if (status.isError) return <ErrorState error={status.error} onRetry={() => status.refetch()} />;

  const fully = status.data?.fully_received ?? false;
  const partial = status.data?.partially_received ?? false;
  const lines = status.data?.lines ?? [];
  const items = receipts.data?.items ?? [];

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
        <div>
          <CardTitle className="flex items-center gap-2 text-base">
            <PackageCheck className="size-4" />
            Penerimaan Barang (GRN)
            {status.data && (
              <Badge variant={fully ? "default" : partial ? "secondary" : "outline"}>
                {fully ? "Diterima Penuh" : partial ? "Diterima Sebagian" : "Belum Diterima"}
              </Badge>
            )}
          </CardTitle>
          <CardDescription>Progres penerimaan fisik per item PO dan riwayat dokumen GRN.</CardDescription>
        </div>
        {canManage && status.data && !fully && (
          <Button size="sm" onClick={() => setOpenForm(true)}>
            <Plus className="size-4" /> Catat Penerimaan
          </Button>
        )}
      </CardHeader>
      <CardContent className="space-y-5">
        {lines.length > 0 && (
          <div>
            <h4 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">Ringkasan per Item</h4>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>#</TableHead>
                  <TableHead>Deskripsi</TableHead>
                  <TableHead className="text-right">Dipesan</TableHead>
                  <TableHead className="text-right">Diterima</TableHead>
                  <TableHead className="text-right">Sisa</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {lines.map((l) => (
                  <TableRow key={l.po_item_id}>
                    <TableCell>{l.line_no}</TableCell>
                    <TableCell>{l.description}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {Number(l.ordered_quantity)} {l.unit}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {Number(l.received_quantity)} {l.unit}
                    </TableCell>
                    <TableCell className="text-right font-medium tabular-nums">
                      {Number(l.remaining_quantity)} {l.unit}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}

        <div>
          <h4 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">Riwayat Dokumen GRN</h4>
          {items.length === 0 ? (
            <p className="text-sm text-muted-foreground">Belum ada penerimaan barang tercatat untuk PO ini.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Nomor GRN</TableHead>
                  <TableHead>Tgl Terima</TableHead>
                  <TableHead>Surat Jalan</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Total Qty</TableHead>
                  <TableHead>Dicatat oleh</TableHead>
                  {canManage && <TableHead className="text-right">Aksi</TableHead>}
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((g) => (
                  <TableRow key={g.id}>
                    <TableCell className="font-mono text-xs font-medium">{g.number}</TableCell>
                    <TableCell>{formatDate(g.received_date)}</TableCell>
                    <TableCell>{g.delivery_note_number || "—"}</TableCell>
                    <TableCell>
                      <Badge variant={g.status === "recorded" ? "default" : "destructive"}>
                        {g.status === "recorded" ? "Tercatat" : "Dibatalkan"}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{Number(g.total_quantity)}</TableCell>
                    <TableCell>
                      <div className="text-xs">{g.received_by_name}</div>
                      <div className="text-[11px] text-muted-foreground">{formatDateTime(g.created_at)}</div>
                    </TableCell>
                    {canManage && (
                      <TableCell className="text-right">
                        {g.status === "recorded" ? (
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => setVoidTarget({ id: g.id, number: g.number })}
                          >
                            Batalkan
                          </Button>
                        ) : (
                          <span className="text-xs text-muted-foreground" title={g.void_reason ?? undefined}>
                            Void
                          </span>
                        )}
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </CardContent>

      {openForm && status.data && <GRNFormDialog poId={poId} lines={status.data.lines} onClose={() => setOpenForm(false)} />}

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
          }}
        />
      )}
    </Card>
  );
}
