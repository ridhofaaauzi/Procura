import { formatDate, formatDateTime, formatRupiah } from "@/lib/format";
import type { PODetail } from "@/lib/types";

const STATUS_TEXT: Record<string, string> = {
  draft: "DRAFT",
  issued: "TERBIT",
  cancelled: "DIBATALKAN",
};

// Lembar dokumen resmi Purchase Order khusus untuk cetak / simpan PDF (Ctrl+P / window.print).
export function POPrintSheet({ po, organizationName }: { po: PODetail; organizationName: string }) {
  return (
    <section
      aria-label="Dokumen Cetak Purchase Order"
      className="hidden bg-white text-slate-900 print:block"
    >
      <div className="flex items-start justify-between border-b-2 border-slate-900 pb-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-widest text-slate-500">{organizationName}</p>
          <h1 className="mt-1 text-2xl font-bold tracking-tight">PURCHASE ORDER</h1>
          <p className="mt-1 font-mono text-sm font-semibold">{po.number ?? "DRAFT PURCHASE ORDER"}</p>
        </div>
        <div className="text-right text-xs">
          <span className="inline-block rounded border border-slate-900 px-2.5 py-1 font-bold tracking-wider">
            {STATUS_TEXT[po.status] ?? po.status.toUpperCase()}
          </span>
          <p className="mt-2 text-slate-600">
            Tanggal: <span className="font-medium text-slate-900">{formatDate(po.issued_at ?? po.created_at)}</span>
          </p>
          {po.pr_number && (
            <p className="text-slate-600">
              Ref. PR: <span className="font-mono font-medium text-slate-900">{po.pr_number}</span>
            </p>
          )}
        </div>
      </div>

      <div className="mt-5 grid grid-cols-2 gap-6 text-xs">
        <div className="rounded border border-slate-300 p-3">
          <p className="font-semibold uppercase tracking-wider text-slate-500">Kepada Vendor</p>
          <p className="mt-1 text-sm font-bold text-slate-900">{po.vendor_name}</p>
        </div>
        <div className="rounded border border-slate-300 p-3">
          <p className="font-semibold uppercase tracking-wider text-slate-500">Detail Pengiriman</p>
          <p className="mt-1 text-slate-700">
            Perkiraan Kirim: <span className="font-semibold text-slate-900">{formatDate(po.expected_delivery)}</span>
          </p>
          <p className="mt-0.5 text-slate-700">
            Mata Uang: <span className="font-semibold text-slate-900">IDR (Rupiah)</span>
          </p>
        </div>
      </div>

      <table className="mt-6 w-full border-collapse text-xs">
        <thead>
          <tr className="border-y border-slate-900 bg-slate-100 text-left">
            <th className="px-2 py-2 font-semibold">#</th>
            <th className="px-2 py-2 font-semibold">Deskripsi Barang / Jasa</th>
            <th className="px-2 py-2 text-right font-semibold">Qty</th>
            <th className="px-2 py-2 font-semibold">Satuan</th>
            <th className="px-2 py-2 text-right font-semibold">Harga Satuan</th>
            <th className="px-2 py-2 text-right font-semibold">Jumlah</th>
          </tr>
        </thead>
        <tbody>
          {po.items.map((it) => (
            <tr key={it.pr_item_id} className="border-b border-slate-200">
              <td className="px-2 py-2 tabular-nums">{it.line_no}</td>
              <td className="px-2 py-2">{it.description}</td>
              <td className="px-2 py-2 text-right tabular-nums">{it.quantity}</td>
              <td className="px-2 py-2">{it.unit}</td>
              <td className="px-2 py-2 text-right tabular-nums">{formatRupiah(it.unit_price)}</td>
              <td className="px-2 py-2 text-right font-medium tabular-nums">{formatRupiah(it.line_total)}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="border-t-2 border-slate-900">
            <td colSpan={5} className="px-2 py-2.5 text-right text-sm font-bold">
              TOTAL
            </td>
            <td className="px-2 py-2.5 text-right text-sm font-bold tabular-nums">{formatRupiah(po.total_amount)}</td>
          </tr>
        </tfoot>
      </table>

      {po.notes && (
        <div className="mt-5 rounded border border-slate-300 p-3 text-xs">
          <p className="font-semibold uppercase tracking-wider text-slate-500">Catatan</p>
          <p className="mt-1 whitespace-pre-wrap text-slate-800">{po.notes}</p>
        </div>
      )}

      {po.cancel_reason && (
        <div className="mt-4 rounded border border-red-400 bg-red-50 p-3 text-xs text-red-900">
          <p className="font-semibold">Alasan Pembatalan:</p>
          <p className="mt-0.5">{po.cancel_reason}</p>
        </div>
      )}

      <div className="mt-12 grid grid-cols-3 gap-6 text-center text-xs">
        <div>
          <p className="font-medium text-slate-600">Disiapkan oleh</p>
          <div className="mt-14 border-t border-slate-400 pt-1 text-slate-500">Procurement</div>
        </div>
        <div>
          <p className="font-medium text-slate-600">Disetujui oleh</p>
          <div className="mt-14 border-t border-slate-400 pt-1 text-slate-500">Manajemen / Finance</div>
        </div>
        <div>
          <p className="font-medium text-slate-600">Diterima oleh Vendor</p>
          <div className="mt-14 border-t border-slate-400 pt-1 text-slate-500">{po.vendor_name}</div>
        </div>
      </div>

      <p className="mt-8 border-t border-slate-200 pt-2 text-[10px] text-slate-400">
        Dicetak dari Procura · Dibuat {formatDateTime(po.created_at)}
      </p>
    </section>
  );
}
