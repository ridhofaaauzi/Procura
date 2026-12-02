import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, FieldError, PageHeader, StatusBadge, TableSkeleton } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import { useAuth } from "@/providers/auth";
import { PERM } from "@/lib/permissions";
import type { Vendor } from "@/lib/types";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useCreateVendor, useUpdateVendor, useVendorList, type VendorInput } from "./queries";

const STATUS_LABEL: Record<string, string> = { active: "Aktif", inactive: "Nonaktif", blocked: "Diblokir" };
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function VendorsPage() {
  const { can } = useAuth();
  const canManage = can(PERM.VENDOR_MANAGE);
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const q = params.get("q") ?? "";
  const [dialog, setDialog] = useState<{ vendor?: Vendor } | null>(null);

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

  const list = useVendorList({ status, q });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div>
      <PageHeader
        title="Vendor"
        description="Pemasok yang dapat memberi quotation dan menerima Purchase Order."
        actions={
          canManage && (
            <Button onClick={() => setDialog({})}>
              <Plus className="size-4" /> Vendor baru
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <Input className="w-full sm:w-64" placeholder="Cari nama, kode, atau NPWP..." aria-label="Cari" value={qInput} onChange={(e) => setQInput(e.target.value)} />
        <OptionSelect
          ariaLabel="Filter status"
          className="w-40"
          value={status}
          onChange={(v) => setParam("status", v)}
          noneLabel="Semua status"
          options={Object.entries(STATUS_LABEL).map(([value, label]) => ({ value, label }))}
        />
      </div>

      {list.isPending ? (
        <TableSkeleton rows={6} cols={5} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="Belum ada vendor" hint={q || status ? "Ubah filter pencarian Anda." : "Tambahkan vendor agar quotation dan PO dapat dibuat."} />
      ) : (
        <>
          <div className="rounded-lg border bg-background">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Kode</TableHead>
                  <TableHead>Nama</TableHead>
                  <TableHead>Kontak</TableHead>
                  <TableHead>NPWP</TableHead>
                  <TableHead>Status</TableHead>
                  {canManage && <TableHead className="w-20" />}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((v) => (
                  <TableRow key={v.id}>
                    <TableCell className="font-mono text-xs">{v.code}</TableCell>
                    <TableCell className="font-medium">{v.name}</TableCell>
                    <TableCell className="text-sm">
                      {v.contact_name ?? "—"}
                      {v.email && <div className="text-xs text-muted-foreground">{v.email}</div>}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{v.tax_id ?? "—"}</TableCell>
                    <TableCell>
                      <StatusBadge status={v.status === "active" ? "approved" : v.status === "blocked" ? "rejected" : "cancelled"} label={STATUS_LABEL[v.status] ?? v.status} />
                    </TableCell>
                    {canManage && (
                      <TableCell>
                        <Button variant="ghost" size="sm" aria-label={`Ubah ${v.name}`} onClick={() => setDialog({ vendor: v })}>
                          Ubah
                        </Button>
                      </TableCell>
                    )}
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
      {dialog && <VendorDialog vendor={dialog.vendor} onClose={() => setDialog(null)} />}
    </div>
  );
}

function VendorDialog({ vendor, onClose }: { vendor?: Vendor; onClose: () => void }) {
  const create = useCreateVendor();
  const update = useUpdateVendor(vendor?.id ?? "");
  const [code, setCode] = useState("");
  const [status, setStatus] = useState(vendor?.status ?? "active");
  const [f, setF] = useState<VendorInput>({
    name: vendor?.name ?? "",
    tax_id: vendor?.tax_id ?? "",
    contact_name: vendor?.contact_name ?? "",
    email: vendor?.email ?? "",
    phone: vendor?.phone ?? "",
    address: vendor?.address ?? "",
    notes: vendor?.notes ?? "",
  });
  const set = (k: keyof VendorInput) => (e: { target: { value: string } }) => setF((cur) => ({ ...cur, [k]: e.target.value }));

  const emailOk = f.email.trim() === "" || EMAIL_RE.test(f.email.trim());
  const valid = f.name.trim() !== "" && emailOk && (vendor || code.trim() !== "");

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={vendor ? `Ubah ${vendor.name}` : "Vendor baru"}
      description={vendor ? "Kosongkan kolom opsional untuk menghapus isinya." : "Kode unik per organisasi dan tidak dapat diubah."}
      submitLabel={vendor ? "Simpan" : "Buat"}
      canSubmit={Boolean(valid)}
      onSubmit={async () => {
        const trimmed = Object.fromEntries(Object.entries(f).map(([k, v]) => [k, v.trim()])) as unknown as VendorInput;
        if (vendor) await update.mutateAsync({ ...trimmed, status });
        else await create.mutateAsync({ ...trimmed, code: code.trim() });
        toast.success(vendor ? "Vendor disimpan" : "Vendor dibuat");
      }}
    >
      <div className="max-h-[60vh] space-y-3 overflow-y-auto pr-1">
        {!vendor && (
          <div className="space-y-2">
            <Label htmlFor="v-code">Kode (wajib)</Label>
            <Input id="v-code" value={code} maxLength={20} onChange={(e) => setCode(e.target.value)} />
          </div>
        )}
        <div className="space-y-2">
          <Label htmlFor="v-name">Nama (wajib)</Label>
          <Input id="v-name" value={f.name} maxLength={200} onChange={set("name")} />
        </div>
        {vendor && (
          <div className="space-y-2">
            <Label htmlFor="v-status">Status</Label>
            <OptionSelect id="v-status" value={status} onChange={setStatus} options={Object.entries(STATUS_LABEL).map(([value, label]) => ({ value, label }))} />
          </div>
        )}
        <div className="space-y-2">
          <Label htmlFor="v-tax">NPWP</Label>
          <Input id="v-tax" value={f.tax_id} onChange={set("tax_id")} />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="v-contact">Nama kontak</Label>
            <Input id="v-contact" value={f.contact_name} onChange={set("contact_name")} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="v-phone">Telepon</Label>
            <Input id="v-phone" value={f.phone} onChange={set("phone")} />
          </div>
        </div>
        <div className="space-y-2">
          <Label htmlFor="v-email">Email</Label>
          <Input id="v-email" type="email" value={f.email} onChange={set("email")} />
          {!emailOk && <FieldError message="Format email tidak valid" />}
        </div>
        <div className="space-y-2">
          <Label htmlFor="v-address">Alamat</Label>
          <Textarea id="v-address" value={f.address} onChange={set("address")} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="v-notes">Catatan</Label>
          <Textarea id="v-notes" value={f.notes} onChange={set("notes")} />
        </div>
      </div>
    </FormDialog>
  );
}
