import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, FieldError, PageHeader, TableSkeleton } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import { useAuth } from "@/providers/auth";
import { formatRupiah } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import type { Budget } from "@/lib/types";
import { useDepartments } from "@/features/pr/queries";
import { useBudgetList, useCreateBudget, useUpdateBudget, validAmount } from "./queries";

const ORG_WIDE = "org";

export function BudgetsPage() {
  const { can } = useAuth();
  const [params, setParams] = useSearchParams();
  const fiscalYear = params.get("year") ?? String(new Date().getFullYear());
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Budget | null>(null);
  const canManage = can(PERM.BUDGET_MANAGE);

  const list = useBudgetList({ fiscalYear, departmentId: "" });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader
        title="Budget"
        description="Anggaran tahunan per departemen dan seluruh organisasi, beserta penggunaannya."
        actions={
          can(PERM.BUDGET_MANAGE) && (
            <Button onClick={() => setCreating(true)}>
              <Plus className="size-4" /> Budget baru
            </Button>
          )
        }
      />
      <div className="mb-4 flex items-center gap-2">
        <Label htmlFor="year">Tahun anggaran</Label>
        <Input
          id="year"
          className="w-28"
          inputMode="numeric"
          value={fiscalYear}
          onChange={(e) => setParams({ year: e.target.value.replace(/\D/g, "").slice(0, 4) }, { replace: true })}
        />
      </div>

      {list.isPending ? (
        <TableSkeleton rows={5} cols={5} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title={`Belum ada budget tahun ${fiscalYear}`} hint="PR tidak dapat disetujui akhir tanpa budget departemennya." />
      ) : (
        <>
          <div className="rounded-lg border bg-background">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Departemen</TableHead>
                  <TableHead className="text-right">Anggaran</TableHead>
                  <TableHead className="text-right">Direservasi</TableHead>
                  <TableHead className="text-right">Terpakai</TableHead>
                  <TableHead className="text-right">Tersedia</TableHead>
                  <TableHead className="w-32">Penggunaan</TableHead>
                  {canManage && <TableHead className="w-1" />}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((b) => {
                  // hanya visual; angka resmi tetap string dari backend
                  const used = Number(b.reserved_amount) + Number(b.used_amount);
                  const pct = Number(b.amount) > 0 ? Math.min(100, Math.round((used / Number(b.amount)) * 100)) : 0;
                  return (
                    <TableRow key={b.id}>
                      <TableCell>
                        <Link to={`/budgets/${b.id}`} className="font-medium hover:underline">
                          {b.department_name ?? "Seluruh organisasi"}
                        </Link>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">{formatRupiah(b.amount)}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatRupiah(b.reserved_amount)}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatRupiah(b.used_amount)}</TableCell>
                      <TableCell className="text-right font-medium tabular-nums">{formatRupiah(b.available_amount)}</TableCell>
                      <TableCell>
                        <div className="h-2 w-full rounded-full bg-muted" role="img" aria-label={`${pct}% terpakai atau direservasi`}>
                          <div className="h-2 rounded-full bg-primary" style={{ width: `${pct}%` }} />
                        </div>
                        <span className="text-xs text-muted-foreground">{pct}%</span>
                      </TableCell>
                      {canManage && (
                        <TableCell className="text-right">
                          <Button variant="ghost" size="sm" onClick={() => setEditing(b)}>
                            Ubah
                          </Button>
                        </TableCell>
                      )}
                    </TableRow>
                  );
                })}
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

      {creating && <CreateBudgetDialog defaultYear={fiscalYear} onClose={() => setCreating(false)} />}
      {editing && <EditBudgetDialog budget={editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

function EditBudgetDialog({ budget, onClose }: { budget: Budget; onClose: () => void }) {
  const update = useUpdateBudget(budget.id);
  const [amount, setAmount] = useState(budget.amount);
  const ok = validAmount(amount);
  const committed = Number(budget.reserved_amount) + Number(budget.used_amount);

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Ubah anggaran — ${budget.department_name ?? "Seluruh organisasi"}`}
      description={`Tahun ${budget.fiscal_year}. Tidak boleh di bawah jumlah yang sudah direservasi dan terpakai (${formatRupiah(committed)}).`}
      submitLabel="Simpan"
      canSubmit={ok && amount.trim() !== budget.amount}
      onSubmit={async () => {
        await update.mutateAsync(amount.trim());
        toast.success("Anggaran diubah");
      }}
    >
      <div className="space-y-2">
        <Label htmlFor="edit-budget-amount">Jumlah anggaran (Rp)</Label>
        <Input id="edit-budget-amount" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
        {amount !== "" && !ok && <FieldError message="Angka > 0, maksimum 2 desimal" />}
      </div>
    </FormDialog>
  );
}

function CreateBudgetDialog({ defaultYear, onClose }: { defaultYear: string; onClose: () => void }) {
  const create = useCreateBudget();
  const departments = useDepartments();
  const [year, setYear] = useState(defaultYear);
  const [target, setTarget] = useState(""); // department id atau ORG_WIDE
  const [amount, setAmount] = useState("");
  const [touched, setTouched] = useState(false);

  const yearOk = /^\d{4}$/.test(year);
  const amountOk = validAmount(amount);
  const valid = yearOk && target !== "" && amountOk;

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title="Budget baru"
      description="Budget departemen adalah sumber utama; budget organisasi (jika ada) menjadi batas atas tambahan."
      submitLabel="Buat"
      canSubmit={valid}
      onSubmit={async () => {
        await create.mutateAsync({
          fiscal_year: Number(year),
          department_id: target === ORG_WIDE ? null : target,
          amount: amount.trim(),
        });
        toast.success("Budget dibuat");
      }}
    >
      <div className="space-y-2">
        <Label htmlFor="b-year">Tahun anggaran</Label>
        <Input id="b-year" className="w-28" inputMode="numeric" value={year} onChange={(e) => { setYear(e.target.value); setTouched(true); }} />
        {touched && !yearOk && <FieldError message="Tahun harus 4 digit" />}
      </div>
      <div className="space-y-2">
        <Label htmlFor="b-target">Untuk</Label>
        <OptionSelect
          id="b-target"
          value={target}
          onChange={setTarget}
          placeholder="Pilih departemen..."
          options={[
            { value: ORG_WIDE, label: "Seluruh organisasi (batas atas)" },
            ...(departments.data?.items.map((d) => ({ value: d.id, label: `${d.code} — ${d.name}` })) ?? []),
          ]}
        />
      </div>
      <div className="space-y-2">
        <Label htmlFor="b-amount">Jumlah anggaran (Rp)</Label>
        <Input id="b-amount" inputMode="decimal" value={amount} onChange={(e) => { setAmount(e.target.value); setTouched(true); }} />
        {touched && amount !== "" && !amountOk && <FieldError message="Angka > 0, maksimum 2 desimal" />}
      </div>
    </FormDialog>
  );
}
