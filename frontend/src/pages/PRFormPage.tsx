import { useEffect, useState, type FormEvent } from "react";
import { useNavigate, useParams, Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { ErrorState, FieldError, ListSkeleton, PageHeader, errorMessage } from "@/components/common";
import { api } from "@/lib/api";
import { formatRupiah } from "@/lib/format";
import type { Department, Page, PRDetail } from "@/lib/types";

export interface ItemForm {
  description: string;
  quantity: string;
  unit: string;
  unit_price: string;
  notes: string;
}

export const emptyItem = (): ItemForm => ({ description: "", quantity: "1", unit: "unit", unit_price: "0", notes: "" });

// Desimal positif dengan maksimum `dp` angka di belakang koma (sama dengan aturan backend).
export function validDecimal(v: string, dp: number, allowZero: boolean): boolean {
  if (!new RegExp(`^\\d+(\\.\\d{1,${dp}})?$`).test(v.trim())) return false;
  return allowZero || Number(v) > 0;
}

export function validateItems(items: ItemForm[]): string[] {
  return items.map((it) => {
    if (!it.description.trim()) return "Deskripsi wajib diisi";
    if (!validDecimal(it.quantity, 3, false)) return "Kuantitas harus > 0 (maks 3 desimal)";
    if (!it.unit.trim()) return "Satuan wajib diisi";
    if (!validDecimal(it.unit_price, 2, true)) return "Harga harus angka >= 0 (maks 2 desimal)";
    return "";
  });
}

export function lineTotal(it: ItemForm): number {
  const q = Number(it.quantity);
  const p = Number(it.unit_price);
  return Number.isFinite(q) && Number.isFinite(p) ? Math.round(q * p * 100) / 100 : 0;
}

export function PRFormPage() {
  const { id } = useParams();
  const editing = Boolean(id);
  const navigate = useNavigate();
  const qc = useQueryClient();

  const departments = useQuery({
    queryKey: ["departments", "active"],
    queryFn: () => api<Page<Department>>("/departments", { query: { status: "active", limit: 100 } }),
  });
  const existing = useQuery({
    queryKey: ["pr", "detail", id],
    queryFn: () => api<PRDetail>(`/purchase-requests/${id}`),
    enabled: editing,
  });

  const [departmentId, setDepartmentId] = useState("");
  const [title, setTitle] = useState("");
  const [justification, setJustification] = useState("");
  const [neededBy, setNeededBy] = useState("");
  const [items, setItems] = useState<ItemForm[]>([emptyItem()]);
  const [touched, setTouched] = useState(false);
  const [loaded, setLoaded] = useState(!editing);

  useEffect(() => {
    const d = existing.data;
    if (!d || loaded) return;
    setDepartmentId(d.department_id);
    setTitle(d.revision.title);
    setJustification(d.revision.justification ?? "");
    setNeededBy(d.revision.needed_by ?? "");
    setItems(
      d.revision.items.map((i) => ({
        description: i.description,
        quantity: i.quantity,
        unit: i.unit,
        unit_price: i.unit_price,
        notes: i.notes ?? "",
      })),
    );
    setLoaded(true);
  }, [existing.data, loaded]);

  const itemErrors = validateItems(items);
  const errors = {
    department: departmentId ? "" : "Pilih departemen",
    title: title.trim() ? "" : "Judul wajib diisi",
    items: items.length === 0 ? "Minimal satu item" : "",
  };
  const valid = !errors.department && !errors.title && !errors.items && itemErrors.every((e) => !e);
  const total = items.reduce((s, it) => s + lineTotal(it), 0);

  const payloadItems = () =>
    items.map((it) => ({
      description: it.description.trim(),
      quantity: Number(it.quantity),
      unit: it.unit.trim(),
      unit_price: Number(it.unit_price),
      notes: it.notes.trim() || null,
    }));

  const save = useMutation({
    mutationFn: async () => {
      if (editing) {
        await api(`/purchase-requests/${id}`, {
          method: "PATCH",
          body: { department_id: departmentId, title: title.trim(), justification, needed_by: neededBy },
        });
        return api<PRDetail>(`/purchase-requests/${id}/items`, { method: "PUT", body: payloadItems() });
      }
      return api<PRDetail>("/purchase-requests", {
        body: {
          department_id: departmentId,
          title: title.trim(),
          justification: justification.trim() || null,
          needed_by: neededBy || null,
          items: payloadItems(),
        },
      });
    },
    onSuccess: (pr) => {
      qc.invalidateQueries({ queryKey: ["pr"] });
      toast.success("Draft PR disimpan");
      navigate(`/purchase-requests/${pr.id}`);
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (valid) save.mutate();
  }

  const update = (i: number, patch: Partial<ItemForm>) => setItems(items.map((it, k) => (k === i ? { ...it, ...patch } : it)));

  if (editing && existing.isPending) return <ListSkeleton />;
  if (editing && existing.isError) return <ErrorState error={existing.error} onRetry={() => existing.refetch()} />;
  if (editing && existing.data && existing.data.status !== "draft") {
    return <ErrorState error={new Error("Hanya PR berstatus draft yang dapat diubah.")} />;
  }

  return (
    <form onSubmit={submit} noValidate>
      <PageHeader
        title={editing ? "Ubah draft PR" : "Buat Purchase Request"}
        actions={
          <>
            <Button type="button" variant="outline" asChild>
              <Link to={editing ? `/purchase-requests/${id}` : "/purchase-requests"}>Batal</Link>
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
          <select
            id="dept"
            className="h-9 w-full rounded-md border bg-background px-3 text-sm"
            value={departmentId}
            onChange={(e) => setDepartmentId(e.target.value)}
          >
            <option value="">Pilih departemen...</option>
            {departments.data?.items.map((d) => (
              <option key={d.id} value={d.id}>
                {d.code} — {d.name}
              </option>
            ))}
          </select>
          {departments.isError && <FieldError message="Daftar departemen tidak dapat dimuat." />}
          {touched && <FieldError message={errors.department} />}
        </div>
        <div className="space-y-2">
          <Label htmlFor="title">Judul</Label>
          <Input id="title" value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
          {touched && <FieldError message={errors.title} />}
        </div>
        <div className="space-y-2">
          <Label htmlFor="just">Justifikasi (opsional)</Label>
          <Textarea id="just" value={justification} onChange={(e) => setJustification(e.target.value)} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="needed">Dibutuhkan pada (opsional)</Label>
          <Input id="needed" type="date" className="w-48" value={neededBy} onChange={(e) => setNeededBy(e.target.value)} />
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
                <Input id={`d${i}`} placeholder="Deskripsi" value={it.description} onChange={(e) => update(i, { description: e.target.value })} />
              </div>
              <Input aria-label={`Kuantitas item ${i + 1}`} inputMode="decimal" value={it.quantity} onChange={(e) => update(i, { quantity: e.target.value })} />
              <Input aria-label={`Satuan item ${i + 1}`} value={it.unit} onChange={(e) => update(i, { unit: e.target.value })} />
              <Input aria-label={`Harga satuan item ${i + 1}`} inputMode="decimal" value={it.unit_price} onChange={(e) => update(i, { unit_price: e.target.value })} />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={`Hapus item ${i + 1}`}
                disabled={items.length === 1}
                onClick={() => setItems(items.filter((_, k) => k !== i))}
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
        <Button type="button" variant="outline" size="sm" onClick={() => setItems([...items, emptyItem()])} disabled={items.length >= 200}>
          <Plus className="size-4" /> Tambah item
        </Button>
        <div className="text-right text-lg font-semibold tabular-nums" aria-live="polite">
          Total: {formatRupiah(total)}
        </div>
      </div>
    </form>
  );
}
