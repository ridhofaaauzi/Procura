export interface ItemForm {
  description: string;
  quantity: string;
  unit: string;
  unit_price: string;
  notes: string;
}

export const emptyItem = (): ItemForm => ({ description: "", quantity: "1", unit: "unit", unit_price: "0", notes: "" });

export const MAX_ITEMS = 200;

// Desimal positif dengan maksimum `dp` angka di belakang koma (sama dengan aturan backend).
// Validasi ini hanya untuk UX; backend tetap memvalidasi dan menghitung total sebenarnya.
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

// Hanya pratinjau di form; total resmi selalu dari respons backend.
export function lineTotal(it: ItemForm): number {
  const q = Number(it.quantity);
  const p = Number(it.unit_price);
  return Number.isFinite(q) && Number.isFinite(p) ? Math.round(q * p * 100) / 100 : 0;
}

export function toPayloadItems(items: ItemForm[]) {
  return items.map((it) => ({
    description: it.description.trim(),
    quantity: Number(it.quantity),
    unit: it.unit.trim(),
    unit_price: Number(it.unit_price),
    notes: it.notes.trim() || null,
  }));
}
