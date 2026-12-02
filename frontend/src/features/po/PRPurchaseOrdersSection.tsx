import { useState } from "react";
import { Link } from "react-router-dom";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ErrorState, ListSkeleton } from "@/components/common";
import { useAuth } from "@/providers/auth";
import { formatRupiah } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import type { PRDetail } from "@/lib/types";
import { POFormDialog } from "./POFormDialog";
import { POStatusBadge } from "./POStatusBadge";
import { useOrderStatus, usePRPurchaseOrders } from "./queries";

// Hanya untuk PR yang sudah disetujui: ringkasan pemesanan per item, daftar PO, dan pembuatan PO baru.
export function PRPurchaseOrdersSection({ pr }: { pr: PRDetail }) {
  const { can } = useAuth();
  const canManage = can(PERM.PO_MANAGE);
  const [creating, setCreating] = useState(false);
  const orders = usePRPurchaseOrders(pr.id, true);
  const status = useOrderStatus(pr.id, true);
  const rows = orders.data?.items ?? [];

  return (
    <Card>
      <CardHeader>
        <CardTitle>Purchase Order</CardTitle>
        {canManage && status.data && !status.data.fully_ordered && (
          <CardAction>
            <Button size="sm" onClick={() => setCreating(true)}>
              <Plus className="size-4" /> Buat PO
            </Button>
          </CardAction>
        )}
      </CardHeader>
      <CardContent className="space-y-4">
        {status.isError && <ErrorState error={status.error} onRetry={() => status.refetch()} />}
        {status.data && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Item</TableHead>
                <TableHead className="text-right">Qty PR</TableHead>
                <TableHead className="text-right">Dipesan</TableHead>
                <TableHead className="text-right">Terbit</TableHead>
                <TableHead className="text-right">Sisa</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {status.data.lines.map((l) => (
                <TableRow key={l.pr_item_id}>
                  <TableCell>
                    {l.line_no}. {l.description}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">
                    {l.quantity} {l.unit}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">{l.ordered_quantity}</TableCell>
                  <TableCell className="text-right tabular-nums">{l.issued_quantity}</TableCell>
                  <TableCell className="text-right font-medium tabular-nums">{l.remaining_quantity}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        {status.data?.fully_ordered && <p className="text-sm text-muted-foreground">Seluruh kuantitas PR sudah dipesan.</p>}

        {orders.isPending ? (
          <ListSkeleton rows={2} />
        ) : orders.isError ? (
          <ErrorState error={orders.error} onRetry={() => orders.refetch()} />
        ) : rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">Belum ada PO untuk PR ini.</p>
        ) : (
          <ul className="divide-y rounded-md border">
            {rows.map((po) => (
              <li key={po.id} className="flex items-center justify-between gap-2 px-3 py-2 text-sm">
                <Link to={`/purchase-orders/${po.id}`} className="font-medium hover:underline">
                  {po.number ?? "(draft)"} · {po.vendor_name}
                </Link>
                <span className="flex items-center gap-3">
                  <span className="tabular-nums">{formatRupiah(po.total_amount)}</span>
                  <POStatusBadge status={po.status} />
                </span>
              </li>
            ))}
          </ul>
        )}
      </CardContent>
      {creating && status.data && <POFormDialog prId={pr.id} lines={status.data.lines} onClose={() => setCreating(false)} />}
    </Card>
  );
}
