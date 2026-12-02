import { useState } from "react";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ErrorState, FieldError, ListSkeleton, StatusBadge } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import { ReasonDialog } from "@/components/ReasonDialog";
import { useAuth } from "@/providers/auth";
import { formatDate, formatRupiah } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import type { PRDetail, Quotation, QuotationDetail } from "@/lib/types";
import { validDecimal } from "@/features/pr/validation";
import { AttachmentsSection } from "@/features/attachment/AttachmentsSection";
import { useActiveVendors } from "@/features/vendor/queries";
import { useCreateQuotation, usePRQuotations, useQuotationAction, useQuotationDetail, useUpdateQuotation, type QuotationAction } from "./queries";

const STATUS_LABEL: Record<string, string> = { received: "Diterima", selected: "Terpilih", withdrawn: "Ditarik" };
const STATUS_STYLE: Record<string, string> = { received: "pending", selected: "approved", withdrawn: "cancelled" };
// Backend hanya menerima quotation baru untuk PR yang hidup pada revision aktif.
const OPEN_STATUSES = ["in_approval", "approved"];

export function QuotationsSection({ pr }: { pr: PRDetail }) {
  const { can } = useAuth();
  const canManage = can(PERM.QUOTATION_MANAGE);
  const list = usePRQuotations(pr.id, true);
  const [creating, setCreating] = useState(false);
  const rows = list.data?.items ?? [];

  return (
    <Card>
      <CardHeader>
        <CardTitle>Quotation</CardTitle>
        {canManage && OPEN_STATUSES.includes(pr.status) && (
          <CardAction>
            <Button size="sm" onClick={() => setCreating(true)}>
              <Plus className="size-4" /> Catat quotation
            </Button>
          </CardAction>
        )}
      </CardHeader>
      <CardContent>
        {list.isPending ? (
          <ListSkeleton rows={2} />
        ) : list.isError ? (
          <ErrorState error={list.error} onRetry={() => list.refetch()} />
        ) : rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            Belum ada quotation untuk revision ini.
            {!OPEN_STATUSES.includes(pr.status) && " Quotation hanya dapat dicatat saat PR dalam approval atau sudah disetujui."}
          </p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Vendor</TableHead>
                <TableHead>Referensi</TableHead>
                <TableHead>Berlaku s.d.</TableHead>
                <TableHead>Item</TableHead>
                <TableHead className="text-right">Total</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className="w-1" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((q) => (
                <QuotationRow key={q.id} pr={pr} q={q} canManage={canManage} prOpen={OPEN_STATUSES.includes(pr.status)} />
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
      {creating && <CreateQuotationDialog pr={pr} onClose={() => setCreating(false)} />}
    </Card>
  );
}

function QuotationRow({ pr, q, canManage, prOpen }: { pr: PRDetail; q: Quotation; canManage: boolean; prOpen: boolean }) {
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [action, setAction] = useState<QuotationAction | null>(null);
  const detail = useQuotationDetail(q.id, open || editing);
  const run = useQuotationAction();

  const spec: Record<QuotationAction, { title: string; description: string; label: string; success: string; reason: boolean; destructive?: boolean }> = {
    select: { title: `Pilih quotation ${q.vendor_name}?`, description: "Hanya satu quotation per revision yang dapat dipilih; memilih ini menggantikan pilihan sebelumnya.", label: "Pilih", success: "Quotation dipilih", reason: true },
    unselect: { title: "Batalkan pilihan?", description: "Quotation kembali berstatus diterima.", label: "Batalkan pilihan", success: "Pilihan dibatalkan", reason: false },
    withdraw: { title: `Tarik quotation ${q.vendor_name}?`, description: "Penarikan bersifat final.", label: "Tarik", success: "Quotation ditarik", reason: false, destructive: true },
  };

  return (
    <>
      <TableRow data-state={q.status === "selected" ? "selected" : undefined} className={q.status === "withdrawn" ? "text-muted-foreground" : undefined}>
        <TableCell className="font-medium">
          <button type="button" className="underline-offset-2 hover:underline" aria-expanded={open} onClick={() => setOpen(!open)}>
            {q.vendor_name}
          </button>
        </TableCell>
        <TableCell>{q.reference_no ?? "—"}</TableCell>
        <TableCell>{formatDate(q.valid_until)}</TableCell>
        <TableCell>
          {q.item_count}/{q.pr_item_count}
        </TableCell>
        <TableCell className="text-right tabular-nums">{formatRupiah(q.total_amount)}</TableCell>
        <TableCell>
          <StatusBadge status={STATUS_STYLE[q.status] ?? q.status} label={STATUS_LABEL[q.status] ?? q.status} />
        </TableCell>
        <TableCell className="whitespace-nowrap">
          {canManage && prOpen && q.status === "received" && (
            <Button size="sm" variant="outline" className="mr-1" onClick={() => setEditing(true)}>
              Ubah
            </Button>
          )}
          {canManage && q.status === "received" && (
            <Button size="sm" variant="outline" onClick={() => setAction("select")}>
              Pilih
            </Button>
          )}
          {canManage && q.status === "selected" && (
            <Button size="sm" variant="outline" onClick={() => setAction("unselect")}>
              Batalkan pilihan
            </Button>
          )}
          {canManage && q.status !== "withdrawn" && (
            <Button size="sm" variant="ghost" onClick={() => setAction("withdraw")}>
              Tarik
            </Button>
          )}
        </TableCell>
      </TableRow>
      {open && (
        <TableRow>
          <TableCell colSpan={7} className="bg-muted/30">
            {detail.isPending ? (
              <ListSkeleton rows={2} />
            ) : detail.isError ? (
              <ErrorState error={detail.error} onRetry={() => detail.refetch()} />
            ) : (
              <div className="space-y-2 text-sm">
                {q.selection_reason && <p>Alasan dipilih: {q.selection_reason}</p>}
                {q.notes && <p>Catatan: {q.notes}</p>}
                <ul className="space-y-0.5">
                  {detail.data.items.map((it) => (
                    <li key={it.pr_item_id}>
                      {it.line_no}. {it.description} — {it.quantity} {it.unit} × {formatRupiah(it.unit_price)} = {formatRupiah(it.line_total)}{" "}
                      <span className="text-muted-foreground">(estimasi {formatRupiah(it.estimated_unit_price)})</span>
                    </li>
                  ))}
                </ul>
                <AttachmentsSection entityType="quotation" entityId={q.id} canEdit={canManage && prOpen && q.status !== "withdrawn"} compact />
              </div>
            )}
          </TableCell>
        </TableRow>
      )}
      {editing && detail.data && <EditQuotationDialog pr={pr} existing={detail.data} onClose={() => setEditing(false)} />}
      {action && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setAction(null)}
          title={spec[action].title}
          description={spec[action].description}
          confirmLabel={spec[action].label}
          destructive={spec[action].destructive}
          reasonLabel={spec[action].reason ? "Alasan memilih" : undefined}
          reasonRequired={spec[action].reason}
          onConfirm={async (reason) => {
            await run.mutateAsync({ id: q.id, action, reason: spec[action].reason ? reason : undefined });
            toast.success(spec[action].success);
          }}
        />
      )}
    </>
  );
}

function CreateQuotationDialog({ pr, onClose }: { pr: PRDetail; onClose: () => void }) {
  const create = useCreateQuotation(pr.id);
  const vendors = useActiveVendors();
  const [vendorId, setVendorId] = useState("");
  const [ref, setRef] = useState("");
  const [validUntil, setValidUntil] = useState("");
  const [notes, setNotes] = useState("");
  // harga per item PR; kosong = vendor tidak menawar item tersebut (boleh sebagian)
  const [prices, setPrices] = useState<Record<string, string>>({});
  const [touched, setTouched] = useState(false);

  const quoted = pr.revision.items.filter((it) => (prices[it.id] ?? "").trim() !== "");
  const badPrice = quoted.some((it) => !validDecimal(prices[it.id], 2, true));
  const valid = vendorId !== "" && quoted.length > 0 && !badPrice;

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title="Catat quotation"
      description="Isi harga satuan untuk item yang ditawar vendor. Item yang dikosongkan dianggap tidak ditawar."
      submitLabel="Simpan quotation"
      canSubmit={valid}
      onSubmit={async () => {
        await create.mutateAsync({
          vendor_id: vendorId,
          reference_no: ref.trim() || undefined,
          valid_until: validUntil || undefined,
          notes: notes.trim() || undefined,
          items: quoted.map((it) => ({ pr_item_id: it.id, unit_price: prices[it.id].trim() })),
        });
        toast.success("Quotation dicatat");
      }}
    >
      <div className="max-h-[60vh] space-y-3 overflow-y-auto pr-1">
        <div className="space-y-2">
          <Label htmlFor="q-vendor">Vendor (wajib)</Label>
          <OptionSelect
            id="q-vendor"
            value={vendorId}
            onChange={setVendorId}
            placeholder={vendors.isError ? "Daftar vendor tidak dapat dimuat" : "Pilih vendor..."}
            options={vendors.data?.items.map((v) => ({ value: v.id, label: `${v.code} — ${v.name}` })) ?? []}
          />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="q-ref">No. referensi</Label>
            <Input id="q-ref" value={ref} onChange={(e) => setRef(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="q-valid">Berlaku sampai</Label>
            <Input id="q-valid" type="date" value={validUntil} onChange={(e) => setValidUntil(e.target.value)} />
          </div>
        </div>
        <fieldset className="space-y-2 rounded-md border p-3">
          <legend className="px-1 text-sm font-medium">Harga satuan per item</legend>
          {pr.revision.items.map((it) => (
            <div key={it.id} className="grid items-center gap-2 sm:grid-cols-[1fr_9rem]">
              <Label htmlFor={`qp-${it.id}`} className="font-normal">
                {it.line_no}. {it.description} <span className="text-muted-foreground">({it.quantity} {it.unit}, estimasi {formatRupiah(it.unit_price)})</span>
              </Label>
              <Input
                id={`qp-${it.id}`}
                inputMode="decimal"
                placeholder="tidak ditawar"
                value={prices[it.id] ?? ""}
                onChange={(e) => {
                  setPrices((p) => ({ ...p, [it.id]: e.target.value }));
                  setTouched(true);
                }}
              />
            </div>
          ))}
          {touched && badPrice && <FieldError message="Harga harus angka >= 0 dengan maksimum 2 desimal" />}
          {touched && quoted.length === 0 && <FieldError message="Isi minimal satu harga item" />}
        </fieldset>
        <div className="space-y-2">
          <Label htmlFor="q-notes">Catatan</Label>
          <Input id="q-notes" value={notes} onChange={(e) => setNotes(e.target.value)} />
        </div>
      </div>
    </FormDialog>
  );
}

function EditQuotationDialog({ pr, existing, onClose }: { pr: PRDetail; existing: QuotationDetail; onClose: () => void }) {
  const update = useUpdateQuotation(existing.id);
  const [ref, setRef] = useState(existing.reference_no ?? "");
  const [validUntil, setValidUntil] = useState(existing.valid_until ?? "");
  const [notes, setNotes] = useState(existing.notes ?? "");
  const [prices, setPrices] = useState<Record<string, string>>(() =>
    Object.fromEntries(existing.items.map((it) => [it.pr_item_id, it.unit_price])),
  );
  const [touched, setTouched] = useState(false);

  const quoted = pr.revision.items.filter((it) => (prices[it.id] ?? "").trim() !== "");
  const badPrice = quoted.some((it) => !validDecimal(prices[it.id], 2, true));
  const valid = quoted.length > 0 && !badPrice;

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Ubah quotation — ${existing.vendor_name}`}
      description="Ubah referensi, tanggal berlaku, catatan, atau harga satuan per item. Mengosongkan kolom mengosongkan nilainya."
      submitLabel="Simpan perubahan"
      canSubmit={valid}
      onSubmit={async () => {
        await update.mutateAsync({
          reference_no: ref.trim(),
          valid_until: validUntil,
          notes: notes.trim(),
          items: quoted.map((it) => ({ pr_item_id: it.id, unit_price: prices[it.id].trim() })),
        });
        toast.success("Quotation diperbarui");
      }}
    >
      <div className="max-h-[60vh] space-y-3 overflow-y-auto pr-1">
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-2">
            <Label htmlFor="eq-ref">No. referensi</Label>
            <Input id="eq-ref" value={ref} onChange={(e) => setRef(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="eq-valid">Berlaku sampai</Label>
            <Input id="eq-valid" type="date" value={validUntil} onChange={(e) => setValidUntil(e.target.value)} />
          </div>
        </div>
        <fieldset className="space-y-2 rounded-md border p-3">
          <legend className="px-1 text-sm font-medium">Harga satuan per item</legend>
          {pr.revision.items.map((it) => (
            <div key={it.id} className="grid items-center gap-2 sm:grid-cols-[1fr_9rem]">
              <Label htmlFor={`eqp-${it.id}`} className="font-normal">
                {it.line_no}. {it.description}{" "}
                <span className="text-muted-foreground">
                  ({it.quantity} {it.unit}, estimasi {formatRupiah(it.unit_price)})
                </span>
              </Label>
              <Input
                id={`eqp-${it.id}`}
                inputMode="decimal"
                placeholder="tidak ditawar"
                value={prices[it.id] ?? ""}
                onChange={(e) => {
                  setPrices((p) => ({ ...p, [it.id]: e.target.value }));
                  setTouched(true);
                }}
              />
            </div>
          ))}
          {touched && badPrice && <FieldError message="Harga harus angka >= 0 dengan maksimum 2 desimal" />}
          {touched && quoted.length === 0 && <FieldError message="Isi minimal satu harga item" />}
        </fieldset>
        <div className="space-y-2">
          <Label htmlFor="eq-notes">Catatan</Label>
          <Input id="eq-notes" value={notes} onChange={(e) => setNotes(e.target.value)} />
        </div>
      </div>
    </FormDialog>
  );
}
