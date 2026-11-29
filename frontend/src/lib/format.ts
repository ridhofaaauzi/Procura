const rupiah = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
});

// Nilai uang dari API berupa string desimal; hanya ditampilkan, tidak dipakai untuk logika.
export function formatRupiah(v: string | number | null | undefined): string {
  if (v === null || v === undefined || v === "") return "-";
  const n = Number(v);
  return Number.isFinite(n) ? rupiah.format(n) : String(v);
}

export function formatDate(v: string | null | undefined): string {
  if (!v) return "-";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? v : d.toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" });
}

export function formatDateTime(v: string | null | undefined): string {
  if (!v) return "-";
  const d = new Date(v);
  return Number.isNaN(d.getTime())
    ? v
    : d.toLocaleString("id-ID", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}

export const PR_STATUS_LABEL: Record<string, string> = {
  draft: "Draft",
  in_approval: "Dalam approval",
  approved: "Disetujui",
  rejected: "Ditolak",
  cancelled: "Dibatalkan",
};

export const TIMELINE_LABEL: Record<string, string> = {
  "pr.create": "PR dibuat",
  "pr.update": "PR diubah",
  "pr.items_replace": "Item diperbarui",
  "pr.submit": "PR diajukan",
  "pr.cancel": "PR dibatalkan",
  "pr.approval_start": "Approval dimulai",
  "pr.approve": "Disetujui satu approver",
  "pr.reject": "Ditolak",
  "pr.approved": "Seluruh approval selesai",
  "pr.revise": "Revisi dibuat",
};
