import { useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { OptionSelect } from "@/components/OptionSelect";
import { errorMessage } from "@/components/common";
import { useCreateGRN } from "./queries";
import type { GRNCondition, ReceiptLine } from "./types";

interface Props {
  poId: string;
  lines: ReceiptLine[];
  onClose: () => void;
}

interface RowState {
  po_item_id: string;
  description: string;
  unit: string;
  remaining: string;
  quantity: string;
  condition: GRNCondition;
  notes: string;
}

const CONDITION_OPTIONS = [
  { value: "good", label: "Baik" },
  { value: "partial", label: "Parsial" },
  { value: "damaged", label: "Rusak / Catatan" },
];

export function GRNFormDialog({ poId, lines, onClose }: Props) {
  const create = useCreateGRN(poId);
  const [receivedDate, setReceivedDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [deliveryNote, setDeliveryNote] = useState("");
  const [notes, setNotes] = useState("");
  const [rows, setRows] = useState<RowState[]>(() =>
    lines
      .filter((l) => Number(l.remaining_quantity) > 0)
      .map((l) => ({
        po_item_id: l.po_item_id,
        description: l.description,
        unit: l.unit,
        remaining: l.remaining_quantity,
        quantity: String(Number(l.remaining_quantity)),
        condition: "good",
        notes: "",
      })),
  );

  function updateRow(idx: number, patch: Partial<RowState>) {
    setRows((prev) => prev.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  }

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    const selected = rows
      .filter((r) => Number(r.quantity) > 0)
      .map((r) => ({
        po_item_id: r.po_item_id,
        quantity_received: r.quantity.trim(),
        condition: r.condition,
        notes: r.notes.trim() || undefined,
      }));
    if (selected.length === 0) {
      toast.error("Isi minimal satu kuantitas barang yang diterima.");
      return;
    }
    try {
      const res = await create.mutateAsync({
        received_date: receivedDate,
        delivery_note_number: deliveryNote.trim() || undefined,
        notes: notes.trim() || undefined,
        items: selected,
      });
      toast.success(`Penerimaan ${res.number} dicatat`);
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>Catat Penerimaan Barang (GRN)</DialogTitle>
          <DialogDescription>
            Masukkan jumlah barang yang diterima saat ini. Anda dapat mencatat penerimaan secara parsial maupun penuh.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={(e) => void onSubmit(e)} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="grn-date">Tanggal diterima</Label>
              <Input
                id="grn-date"
                type="date"
                value={receivedDate}
                onChange={(e) => setReceivedDate(e.target.value)}
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="grn-sj">Nomor surat jalan (opsional)</Label>
              <Input
                id="grn-sj"
                placeholder="Mis. SJ-2026-001"
                value={deliveryNote}
                onChange={(e) => setDeliveryNote(e.target.value)}
                maxLength={120}
              />
            </div>
          </div>

          <div className="space-y-2">
            <Label>Item yang diterima</Label>
            <div className="space-y-2 rounded-md border p-3">
              {rows.map((r, idx) => (
                <div key={r.po_item_id} className="grid gap-2 border-b pb-3 last:border-b-0 last:pb-0 sm:grid-cols-12 sm:items-end">
                  <div className="sm:col-span-5">
                    <div className="text-sm font-medium">{r.description}</div>
                    <div className="text-xs text-muted-foreground">
                      Sisa belum diterima: {Number(r.remaining)} {r.unit}
                    </div>
                  </div>
                  <div className="sm:col-span-3">
                    <Label className="text-xs">Qty terima</Label>
                    <Input
                      type="number"
                      step="any"
                      min="0"
                      max={Number(r.remaining)}
                      value={r.quantity}
                      onChange={(e) => updateRow(idx, { quantity: e.target.value })}
                    />
                  </div>
                  <div className="sm:col-span-4">
                    <Label className="text-xs">Kondisi</Label>
                    <OptionSelect
                      ariaLabel={`Kondisi ${r.description}`}
                      value={r.condition}
                      onChange={(v) => updateRow(idx, { condition: v as GRNCondition })}
                      options={CONDITION_OPTIONS}
                    />
                  </div>
                </div>
              ))}
            </div>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="grn-notes">Catatan penerimaan (opsional)</Label>
            <Textarea
              id="grn-notes"
              rows={2}
              placeholder="Catatan pemeriksaan kualitas / selisih..."
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              maxLength={2000}
            />
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? "Menyimpan..." : "Simpan Penerimaan"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
