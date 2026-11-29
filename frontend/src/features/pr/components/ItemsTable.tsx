import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatRupiah } from "@/lib/format";
import type { PRRevision } from "@/lib/types";

export function ItemsTable({ revision }: { revision: PRRevision }) {
  return (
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
              <TableHead className="text-right">Qty</TableHead>
              <TableHead>Satuan</TableHead>
              <TableHead className="text-right">Harga</TableHead>
              <TableHead className="text-right">Jumlah</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {revision.items.map((it) => (
              <TableRow key={it.id}>
                <TableCell>{it.line_no}</TableCell>
                <TableCell>{it.description}</TableCell>
                <TableCell className="text-right tabular-nums">{it.quantity}</TableCell>
                <TableCell>{it.unit}</TableCell>
                <TableCell className="text-right tabular-nums">{formatRupiah(it.unit_price)}</TableCell>
                <TableCell className="text-right tabular-nums">{formatRupiah(it.line_total)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
          <TableFooter>
            <TableRow>
              <TableCell colSpan={5} className="text-right">
                Total
              </TableCell>
              <TableCell className="text-right font-semibold tabular-nums">{formatRupiah(revision.total_amount)}</TableCell>
            </TableRow>
          </TableFooter>
        </Table>
      </CardContent>
    </Card>
  );
}
