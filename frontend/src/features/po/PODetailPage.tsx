import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { Printer } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { DetailSkeleton, ErrorState, PageHeader } from "@/components/common";
import { ReasonDialog } from "@/components/ReasonDialog";
import { AttachmentsSection } from "@/features/attachment/AttachmentsSection";
import { POGoodsReceiptsSection } from "@/features/grn/POGoodsReceiptsSection";
import { useAuth } from "@/providers/auth";
import { formatDate, formatDateTime, formatRupiah } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import type { PODetail } from "@/lib/types";
import { POFormDialog } from "./POFormDialog";
import { POPrintSheet } from "./POPrintSheet";
import { POStatusBadge } from "./POStatusBadge";
import { useOrderStatus, usePOAction, usePODetail } from "./queries";

export function PODetailPage() {
  const { id = "" } = useParams();
  const po = usePODetail(id);
  if (po.isPending) return <DetailSkeleton />;
  if (po.isError) return <ErrorState error={po.error} onRetry={() => po.refetch()} />;
  return <POView po={po.data} />;
}

type Action = "issue" | "cancel" | "edit" | null;

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-xs uppercase tracking-wide text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 text-sm">{children}</dd>
    </div>
  );
}

function POView({ po }: { po: PODetail }) {
  const { can, activeMembership } = useAuth();
  const canManage = can(PERM.PO_MANAGE);
  const [action, setAction] = useState<Action>(null);
  const run = usePOAction(po.id);
  // sisa kuantitas hanya dibutuhkan saat mengubah draft
  const orderStatus = useOrderStatus(po.purchase_request_id, canManage && po.status === "draft");

  return (
    <div>
      <POPrintSheet po={po} organizationName={activeMembership?.organization_name ?? "Procura"} />
      <div className="print:hidden">
      <PageHeader
        breadcrumbs={[
          { label: "Purchase Order", to: "/purchase-orders" },
          { label: po.number ?? "Draft PO" },
        ]}
        title={po.number ?? "Draft Purchase Order"}
        description={`${po.vendor_name} · dari ${po.pr_number ?? "PR"}`}
        actions={
          <>
            <Button variant="outline" asChild>
              <Link to="/purchase-orders">Kembali</Link>
            </Button>
            <Button variant="outline" onClick={() => window.print()}>
              <Printer className="size-4" /> Cetak / PDF
            </Button>
            {canManage && po.status === "draft" && (
              <>
                <Button variant="outline" disabled={!orderStatus.data} onClick={() => setAction("edit")}>
                  Ubah
                </Button>
                <Button onClick={() => setAction("issue")}>Terbitkan</Button>
              </>
            )}
            {canManage && po.status !== "cancelled" && (
              <Button variant="destructive" onClick={() => setAction("cancel")}>
                Batalkan PO
              </Button>
            )}
          </>
        }
      />
      <div className="space-y-6">
        <Card>
          <CardContent className="pt-6">
            <dl className="grid grid-cols-2 gap-4 md:grid-cols-4">
              <Field label="Status">
                <POStatusBadge status={po.status} />
              </Field>
              <Field label="Purchase Request">
                <Link to={`/purchase-requests/${po.purchase_request_id}`} className="underline">
                  {po.pr_number ?? "Buka PR"}
                </Link>
              </Field>
              <Field label="Perkiraan pengiriman">{formatDate(po.expected_delivery)}</Field>
              <Field label="Total">
                <span className="font-semibold tabular-nums">{formatRupiah(po.total_amount)}</span>
              </Field>
              <Field label="Dibuat">{formatDateTime(po.created_at)}</Field>
              <Field label="Diterbitkan">{formatDateTime(po.issued_at)}</Field>
              {po.cancelled_at && <Field label="Dibatalkan">{formatDateTime(po.cancelled_at)}</Field>}
            </dl>
            {po.cancel_reason && <p className="mt-4 text-sm">Alasan pembatalan: {po.cancel_reason}</p>}
            {po.notes && <p className="mt-2 whitespace-pre-wrap text-sm">Catatan: {po.notes}</p>}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Item</CardTitle>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>#</TableHead>
                  <TableHead>Deskripsi</TableHead>
                  <TableHead className="text-right">Qty PO</TableHead>
                  <TableHead>Satuan</TableHead>
                  <TableHead className="text-right">Harga</TableHead>
                  <TableHead className="text-right">Jumlah</TableHead>
                  <TableHead className="text-right">Estimasi PR</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {po.items.map((it) => (
                  <TableRow key={it.pr_item_id}>
                    <TableCell>{it.line_no}</TableCell>
                    <TableCell>{it.description}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {it.quantity} <span className="text-muted-foreground">/ {it.pr_quantity}</span>
                    </TableCell>
                    <TableCell>{it.unit}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatRupiah(it.unit_price)}</TableCell>
                    <TableCell className="text-right tabular-nums">{formatRupiah(it.line_total)}</TableCell>
                    <TableCell className="text-right tabular-nums text-muted-foreground">{formatRupiah(it.pr_estimated_unit_price)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
              <TableFooter>
                <TableRow>
                  <TableCell colSpan={5} className="text-right">
                    Total
                  </TableCell>
                  <TableCell className="text-right font-semibold tabular-nums">{formatRupiah(po.total_amount)}</TableCell>
                  <TableCell />
                </TableRow>
              </TableFooter>
            </Table>
          </CardContent>
        </Card>

        {po.status === "issued" && <POGoodsReceiptsSection poId={po.id} canManage={canManage} />}

        <AttachmentsSection entityType="purchase_order" entityId={po.id} canEdit={canManage && po.status === "draft"} />
      </div>
      </div>

      {action === "edit" && orderStatus.data && (
        <POFormDialog prId={po.purchase_request_id} lines={orderStatus.data.lines} existing={po} onClose={() => setAction(null)} />
      )}
      {action === "issue" && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setAction(null)}
          title="Terbitkan PO?"
          description="PO diberi nomor dan dibekukan, dan nilainya dipindahkan dari reservation PR ke budget terpakai. Jika budget tidak mencukupi, PO tetap draft."
          confirmLabel="Terbitkan"
          onConfirm={async () => {
            await run.mutateAsync({ action: "issue" });
            toast.success("PO diterbitkan");
          }}
        />
      )}
      {action === "cancel" && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setAction(null)}
          title="Batalkan PO?"
          description={po.status === "issued" ? "Budget dan kuantitas PR dikembalikan. Pembatalan tidak dapat dibatalkan." : "Draft PO dibatalkan dan kuantitasnya kembali tersedia."}
          confirmLabel="Batalkan PO"
          destructive
          reasonLabel="Alasan pembatalan"
          reasonRequired
          onConfirm={async (reason) => {
            await run.mutateAsync({ action: "cancel", reason });
            toast.success("PO dibatalkan");
          }}
        />
      )}
    </div>
  );
}
