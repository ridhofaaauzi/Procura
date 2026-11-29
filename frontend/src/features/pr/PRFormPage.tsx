import { useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { ApiError } from "@/lib/api";
import { ErrorState, FieldError, ListSkeleton, PageHeader, errorMessage } from "@/components/common";
import { formatRupiah } from "@/lib/format";
import type { PRDetail } from "@/lib/types";
import { useDepartments, usePRDetail, useSavePR } from "./queries";
import { MAX_ITEMS, emptyItem, lineTotal, toPayloadItems, validateItems, type ItemForm } from "./validation";

interface FormState {
  departmentId: string;
  title: string;
  justification: string;
  neededBy: string;
  items: ItemForm[];
}

const blankForm = (): FormState => ({ departmentId: "", title: "", justification: "", neededBy: "", items: [emptyItem()] });

function fromDetail(d: PRDetail): FormState {
  return {
    departmentId: d.department_id,
    title: d.revision.title,
    justification: d.revision.justification ?? "",
    neededBy: d.revision.needed_by ?? "",
    items: d.revision.items.map((i) => ({
      description: i.description,
      quantity: i.quantity,
      unit: i.unit,
      unit_price: i.unit_price,
      notes: i.notes ?? "",
    })),
  };
}

export function PRFormPage() {
  const { id } = useParams();
  const existing = usePRDetail(id ?? "", Boolean(id));

  if (id && existing.isPending) return <ListSkeleton />;
  if (id && existing.isError) return <ErrorState error={existing.error} onRetry={() => existing.refetch()} />;
  if (existing.data && existing.data.status !== "draft") {
    return <ErrorState error={new ApiError(409, "invalid_state", "Hanya PR berstatus draft yang dapat diubah.")} />;
  }
  // Form diinisialisasi dari data server saat mount (key menjaga agar PR lain tidak mewarisi isian lama).
  return <PRForm key={id ?? "new"} editId={id} initial={existing.data ? fromDetail(existing.data) : blankForm()} />;
}

function PRForm({ editId, initial }: { editId?: string; initial: FormState }) {
  const navigate = useNavigate();
  const departments = useDepartments();
  const save = useSavePR(editId);
  const [form, setForm] = useState<FormState>(initial);
  const [touched, setTouched] = useState(false);

  const { departmentId, title, justification, neededBy, items } = form;
  const patch = (p: Partial<FormState>) => setForm((f) => ({ ...f, ...p }));
  const updateItem = (i: number, p: Partial<ItemForm>) => patch({ items: items.map((it, k) => (k === i ? { ...it, ...p } : it)) });

  const itemErrors = validateItems(items);
  const errors = {
    department: departmentId ? "" : "Pilih departemen",
    title: title.trim() ? "" : "Judul wajib diisi",
    items: items.length === 0 ? "Minimal satu item" : "",
  };
  const valid = !errors.department && !errors.title && !errors.items && itemErrors.every((e) => !e);
  const total = items.reduce((s, it) => s + lineTotal(it), 0); // pratinjau; total resmi dihitung backend

  function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (!valid || save.isPending) return; // cegah kirim ganda
    save.mutate(
      {
        department_id: departmentId,
        title: title.trim(),
        justification,
        needed_by: neededBy,
        items: toPayloadItems(items),
      },
      {
        onSuccess: (pr) => {
          toast.success("Draft PR disimpan");
          navigate(`/purchase-requests/${pr.id}`);
        },
      },
    );
  }

  return (
    <form onSubmit={submit} noValidate>
      <PageHeader
        title={editId ? "Ubah draft PR" : "Buat Purchase Request"}
        actions={
          <>
            <Button type="button" variant="outline" asChild>
              <Link to={editId ? `/purchase-requests/${editId}` : "/purchase-requests"}>Batal</Link>
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? "Menyimpan..." : "Simpan draft"}
            </Button>
          </>
        }
      />
      {save.isError && (
        <p role="alert" className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 p-3 text-sm text-destructive">
          {errorMessage(save.error)}
        </p>
      )}

      <div className="grid max-w-3xl gap-4">
        <div className="space-y-2">
          <Label htmlFor="dept">Departemen</Label>
          <Select value={departmentId} onValueChange={(v) => patch({ departmentId: v })}>
            <SelectTrigger id="dept" className="w-full">
              <SelectValue placeholder="Pilih departemen..." />
            </SelectTrigger>
            <SelectContent>
              {departments.data?.items.map((d) => (
                <SelectItem key={d.id} value={d.id}>
                  {d.code} — {d.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {departments.isError && <FieldError message="Daftar departemen tidak dapat dimuat." />}
          {touched && <FieldError message={errors.department} />}
        </div>
        <div className="space-y-2">
          <Label htmlFor="title">Judul</Label>
          <Input id="title" value={title} maxLength={200} onChange={(e) => patch({ title: e.target.value })} />
          {touched && <FieldError message={errors.title} />}
        </div>
        <div className="space-y-2">
          <Label htmlFor="just">Justifikasi (opsional)</Label>
          <Textarea id="just" value={justification} onChange={(e) => patch({ justification: e.target.value })} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="needed">Dibutuhkan pada (opsional)</Label>
          <Input id="needed" type="date" className="w-48" value={neededBy} onChange={(e) => patch({ neededBy: e.target.value })} />
        </div>
      </div>

      <h2 className="mb-2 mt-8 text-lg font-semibold">Item</h2>
      <div className="space-y-3">
        {items.map((it, i) => (
          <div key={i} className="rounded-lg border bg-background p-3">
            <div className="grid gap-2 md:grid-cols-[2fr_1fr_1fr_1.2fr_auto]">
              <div>
                <Label htmlFor={`d${i}`} className="sr-only">
                  Deskripsi item {i + 1}
                </Label>
                <Input id={`d${i}`} placeholder="Deskripsi" value={it.description} onChange={(e) => updateItem(i, { description: e.target.value })} />
              </div>
              <Input aria-label={`Kuantitas item ${i + 1}`} inputMode="decimal" value={it.quantity} onChange={(e) => updateItem(i, { quantity: e.target.value })} />
              <Input aria-label={`Satuan item ${i + 1}`} value={it.unit} onChange={(e) => updateItem(i, { unit: e.target.value })} />
              <Input aria-label={`Harga satuan item ${i + 1}`} inputMode="decimal" value={it.unit_price} onChange={(e) => updateItem(i, { unit_price: e.target.value })} />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={`Hapus item ${i + 1}`}
                disabled={items.length === 1}
                onClick={() => patch({ items: items.filter((_, k) => k !== i) })}
              >
                <Trash2 className="size-4" />
              </Button>
            </div>
            <div className="mt-1 flex justify-between text-xs text-muted-foreground">
              <span>Jumlah: {formatRupiah(lineTotal(it))}</span>
            </div>
            {touched && <FieldError message={itemErrors[i]} />}
          </div>
        ))}
      </div>
      <div className="mt-3 flex items-center justify-between">
        <Button type="button" variant="outline" size="sm" onClick={() => patch({ items: [...items, emptyItem()] })} disabled={items.length >= MAX_ITEMS}>
          <Plus className="size-4" /> Tambah item
        </Button>
        <div className="text-right text-lg font-semibold tabular-nums" aria-live="polite">
          Total: {formatRupiah(total)}
        </div>
      </div>
    </form>
  );
}
