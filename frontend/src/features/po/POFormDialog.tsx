import { useState } from "react";
import { toast } from "sonner";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { FieldError } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import { api } from "@/lib/api";
import { formatRupiah } from "@/lib/format";
import type { OrderLine, PODetail, QuotationDetail } from "@/lib/types";
import { validDecimal } from "@/features/pr/validation";
import { usePRQuotations } from "@/features/quotation/queries";
import { useActiveVendors } from "@/features/vendor/queries";
import { useCreatePO, useUpdatePO, type POInput } from "./queries";

interface LineState {
  included: boolean;
  quantity: string;
  unit_price: string;
}

interface Props {
  prId: string;
  lines: readonly OrderLine[]; // status pemesanan PR: sisa kuantitas per item
  existing?: PODetail; // mode ubah draft
  onClose: () => void;
}

// Sisa yang boleh dipesan: untuk draft yang sedang diubah, kuantitas PO ini sendiri ikut dihitung kembali.
function maxQuantity(line: OrderLine, existing?: PODetail): number {
  const own = existing?.items.find((i) => i.pr_item_id === line.pr_item_id);
  return Number(line.remaining_quantity) + (own ? Number(own.quantity) : 0);
}

export function POFormDialog({ prId, lines, existing, onClose }: Props) {
  const create = useCreatePO(prId);
  const update = useUpdatePO(existing?.id ?? "");
  const vendors = useActiveVendors();
  const quotations = usePRQuotations(prId, true);

  const [vendorId, setVendorId] = useState(existing?.vendor_id ?? "");
  const [quotationId, setQuotationId] = useState(existing?.quotation_id ?? "");
  const [delivery, setDelivery] = useState(existing?.expected_delivery ?? "");
  const [notes, setNotes] = useState(existing?.notes ?? "");
  const [touched, setTouched] = useState(false);
  const [state, setState] = useState<Record<string, LineState>>(() =>
    Object.fromEntries(
      lines.map((l) => {
        const own = existing?.items.find((i) => i.pr_item_id === l.pr_item_id);
        return [l.pr_item_id, { included: Boolean(own), quantity: own?.quantity ?? "", unit_price: own?.unit_price ?? "" }];
      }),
    ),
  );

  const setLine = (id: string, patch: Partial<LineState>) => setState((s) => ({ ...s, [id]: { ...s[id], ...patch } }));

  // Memilih quotation mengisi harga dari penawaran vendor tersebut (dapat diubah; backend yang memvalidasi).
  async function applyQuotation(id: string) {
    setQuotationId(id);
    if (!id) return;
    try {
      const q = await api<QuotationDetail>(`/quotations/${id}`);
      setVendorId(q.vendor_id);
      setState((s) => {
        const next = { ...s };
        for (const it of q.items) {
          const line = lines.find((l) => l.pr_item_id === it.pr_item_id);
          if (!line || maxQuantity(line, existing) <= 0) continue;
          const cur = next[it.pr_item_id];
          next[it.pr_item_id] = {
            included: true,
            quantity: cur?.quantity || String(maxQuantity(line, existing)),
            unit_price: it.unit_price,
          };
        }
        return next;
      });
    } catch {
      toast.error("Quotation tidak dapat dimuat; isi harga secara manual.");
    }
  }

  const chosen = lines.filter((l) => state[l.pr_item_id]?.included);
  const lineError = (l: OrderLine): string => {
    const s = state[l.pr_item_id];
    if (!validDecimal(s.quantity, 3, false)) return "Kuantitas harus > 0 (maks 3 desimal)";
    if (Number(s.quantity) > maxQuantity(l, existing)) return `Melebihi sisa (${maxQuantity(l, existing)})`;
    if (!validDecimal(s.unit_price, 2, true)) return "Harga harus angka >= 0 (maks 2 desimal)";
    return "";
  };
  const errors = chosen.map(lineError);
  const valid = vendorId !== "" && chosen.length > 0 && errors.every((e) => !e);
  const total = chosen.reduce((sum, l) => sum + Math.round(Number(state[l.pr_item_id].quantity) * Number(state[l.pr_item_id].unit_price) * 100) / 100, 0);

  const vendorQuotations = (quotations.data?.items ?? []).filter((q) => q.status !== "withdrawn" && (vendorId === "" || q.vendor_id === vendorId));

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={existing ? "Ubah draft PO" : "Buat Purchase Order"}
      description="Satu PO untuk satu vendor. Kuantitas dibatasi sisa PR yang belum dipesan; backend yang menegakkan batas dan budget."
      submitLabel="Simpan draft PO"
      canSubmit={valid}
      onSubmit={async () => {
        const input: POInput = {
          vendor_id: vendorId,
          quotation_id: quotationId || undefined,
          expected_delivery: delivery || undefined,
          notes: notes.trim() || undefined,
          items: chosen.map((l) => ({ pr_item_id: l.pr_item_id, quantity: state[l.pr_item_id].quantity.trim(), unit_price: state[l.pr_item_id].unit_price.trim() })),
        };
        if (existing) await update.mutateAsync({ ...input, quotation_id: quotationId || undefined });
        else await create.mutateAsync(input);
        toast.success("Draft PO disimpan");
      }}
    >
      <div className="max-h-[60vh] space-y-3 overflow-y-auto pr-1">
        <div className="space-y-2">
          <Label htmlFor="po-vendor">Vendor (wajib)</Label>
          <OptionSelect
            id="po-vendor"
            value={vendorId}
            onChange={(v) => {
              setVendorId(v);
              setQuotationId("");
            }}
            placeholder={vendors.isError ? "Daftar vendor tidak dapat dimuat" : "Pilih vendor..."}
            options={vendors.data?.items.map((v) => ({ value: v.id, label: `${v.code} — ${v.name}` })) ?? []}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="po-quotation">Quotation (opsional)</Label>
          <OptionSelect
            id="po-quotation"
            value={quotationId}
            onChange={applyQuotation}
            placeholder="Tanpa quotation"
            noneLabel="Tanpa quotation"
            options={vendorQuotations.map((q) => ({
              value: q.id,
              label: `${q.vendor_name}${q.reference_no ? ` · ${q.reference_no}` : ""} · ${formatRupiah(q.total_amount)}${q.status === "selected" ? " (terpilih)" : ""}`,
            }))}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="po-delivery">Perkiraan pengiriman</Label>
          <Input id="po-delivery" type="date" className="w-48" value={delivery} onChange={(e) => setDelivery(e.target.value)} />
        </div>

        <fieldset className="space-y-2 rounded-md border p-3">
          <legend className="px-1 text-sm font-medium">Item dipesan</legend>
          {lines.map((l) => {
            const max = maxQuantity(l, existing);
            const s = state[l.pr_item_id];
            const idx = chosen.findIndex((c) => c.pr_item_id === l.pr_item_id);
            return (
              <div key={l.pr_item_id} className="space-y-1">
                <div className="grid items-center gap-2 sm:grid-cols-[1fr_6rem_8rem]">
                  <label className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={s.included}
                      disabled={max <= 0}
                      aria-label={`Pesan item ${l.line_no}`}
                      onChange={(e) => {
                        setLine(l.pr_item_id, { included: e.target.checked, quantity: s.quantity || String(max) });
                        setTouched(true);
                      }}
                    />
                    <span>
                      {l.line_no}. {l.description} <span className="text-muted-foreground">(sisa {max} {l.unit})</span>
                    </span>
                  </label>
                  <Input aria-label={`Kuantitas item ${l.line_no}`} inputMode="decimal" disabled={!s.included} value={s.quantity} onChange={(e) => setLine(l.pr_item_id, { quantity: e.target.value })} />
                  <Input aria-label={`Harga satuan item ${l.line_no}`} inputMode="decimal" placeholder="harga" disabled={!s.included} value={s.unit_price} onChange={(e) => setLine(l.pr_item_id, { unit_price: e.target.value })} />
                </div>
                {touched && idx >= 0 && <FieldError message={errors[idx]} />}
              </div>
            );
          })}
          <div className="text-right text-sm font-medium tabular-nums" aria-live="polite">
            Total (pratinjau): {formatRupiah(total)}
          </div>
        </fieldset>
        <div className="space-y-2">
          <Label htmlFor="po-notes">Catatan</Label>
          <Input id="po-notes" value={notes} onChange={(e) => setNotes(e.target.value)} />
        </div>
      </div>
    </FormDialog>
  );
}
