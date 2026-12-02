import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { DetailSkeleton, EmptyState, ErrorState, FieldError, ListSkeleton, PageHeader } from "@/components/common";
import { ExportButton } from "@/components/ExportButton";
import { FormDialog } from "@/components/FormDialog";
import { useAuth } from "@/providers/auth";
import { formatDateTime, formatRupiah } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import type { Budget } from "@/lib/types";
import { useBudgetDetail, useBudgetTransactions, useUpdateBudget, validAmount } from "./queries";

// reference_id menunjuk revision PR (bukan id PR), jadi hanya label jenis yang ditampilkan.
const REF_LABEL: Record<string, string> = { pr_revision: "Revisi Purchase Request" };

const TYPE_LABEL: Record<string, string> = {
  reserve: "Reservasi",
  release: "Pelepasan",
  consume: "Pemakaian",
  restore: "Pemulihan",
};

export function BudgetDetailPage() {
  const { id = "" } = useParams();
  const budget = useBudgetDetail(id);
  if (budget.isPending) return <DetailSkeleton />;
  if (budget.isError) return <ErrorState error={budget.error} onRetry={() => budget.refetch()} />;
  return <BudgetView budget={budget.data} />;
}

function BudgetView({ budget }: { budget: Budget }) {
  const { can } = useAuth();
  const [editing, setEditing] = useState(false);
  const tx = useBudgetTransactions(budget.id);
  const rows = tx.data?.pages.flatMap((p) => p.items) ?? [];

  const figures: [string, string][] = [
    ["Anggaran", budget.amount],
    ["Direservasi", budget.reserved_amount],
    ["Terpakai", budget.used_amount],
    ["Tersedia", budget.available_amount],
  ];

  return (
    <div>
      <PageHeader
        breadcrumbs={[
          { label: "Budget", to: `/budgets?year=${budget.fiscal_year}` },
          { label: budget.department_name ?? "Seluruh organisasi" },
        ]}
        title={budget.department_name ?? "Seluruh organisasi"}
        description={`Tahun anggaran ${budget.fiscal_year}`}
        actions={
          <>
            <Button variant="outline" asChild>
              <Link to={`/budgets?year=${budget.fiscal_year}`}>Kembali</Link>
            </Button>
            <ExportButton path={`/budgets/${budget.id}/transactions/export.csv`} fallbackName="budget-ledger.csv" label="Export ledger" />
            {can(PERM.BUDGET_MANAGE) && <Button onClick={() => setEditing(true)}>Ubah anggaran</Button>}
          </>
        }
      />
      <div className="mb-6 grid grid-cols-2 gap-4 md:grid-cols-4">
        {figures.map(([label, value]) => (
          <Card key={label}>
            <CardContent className="pt-6">
              <div className="text-xs uppercase tracking-wide text-muted-foreground">{label}</div>
              <div className="mt-1 text-xl font-semibold tabular-nums">{formatRupiah(value)}</div>
            </CardContent>
          </Card>
        ))}
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Riwayat transaksi</CardTitle>
        </CardHeader>
        <CardContent>
          {tx.isPending ? (
            <ListSkeleton rows={3} />
          ) : tx.isError ? (
            <ErrorState error={tx.error} onRetry={() => tx.refetch()} />
          ) : rows.length === 0 ? (
            <EmptyState title="Belum ada transaksi" hint="Reservasi muncul saat approval akhir PR, pemakaian saat PO terbit." />
          ) : (
            <>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Waktu</TableHead>
                    <TableHead>Jenis</TableHead>
                    <TableHead className="text-right">Jumlah</TableHead>
                    <TableHead>Referensi</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((t) => (
                    <TableRow key={t.id}>
                      <TableCell>{formatDateTime(t.created_at)}</TableCell>
                      <TableCell>{TYPE_LABEL[t.type] ?? t.type}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatRupiah(t.amount)}</TableCell>
                      <TableCell>
                        {REF_LABEL[t.reference_type] ?? t.reference_type}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {tx.hasNextPage && (
                <div className="mt-4 text-center">
                  <Button variant="outline" onClick={() => tx.fetchNextPage()} disabled={tx.isFetchingNextPage}>
                    {tx.isFetchingNextPage ? "Memuat..." : "Muat lebih banyak"}
                  </Button>
                </div>
              )}
            </>
          )}
        </CardContent>
      </Card>

      {editing && <EditAmountDialog budget={budget} onClose={() => setEditing(false)} />}
    </div>
  );
}

function EditAmountDialog({ budget, onClose }: { budget: Budget; onClose: () => void }) {
  const update = useUpdateBudget(budget.id);
  const [amount, setAmount] = useState(budget.amount);
  const ok = validAmount(amount);
  const committed = Number(budget.reserved_amount) + Number(budget.used_amount);

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title="Ubah anggaran"
      description={`Tidak boleh di bawah jumlah yang sudah direservasi dan terpakai (${formatRupiah(committed)}). Backend yang memvalidasi.`}
      submitLabel="Simpan"
      canSubmit={ok && amount.trim() !== budget.amount}
      onSubmit={async () => {
        await update.mutateAsync(amount.trim());
        toast.success("Anggaran diubah");
      }}
    >
      <div className="space-y-2">
        <Label htmlFor="amount">Jumlah anggaran (Rp)</Label>
        <Input id="amount" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
        {amount !== "" && !ok && <FieldError message="Angka > 0, maksimum 2 desimal" />}
      </div>
    </FormDialog>
  );
}
