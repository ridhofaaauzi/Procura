import { formatDate, formatDateTime, formatRupiah } from "@/lib/format";
import type { SubscriptionInvoice } from "./types";

interface Props {
  invoice: SubscriptionInvoice;
  organizationName: string;
}

const STATUS_TEXT: Record<string, string> = {
  paid: "LUNAS",
  open: "MENUNGGU PEMBAYARAN",
  failed: "GAGAL",
  void: "DIBATALKAN",
};

export function InvoicePrintSheet({ invoice, organizationName }: Props) {
  return (
    <div className="hidden print:block text-black">
      <div className="flex items-start justify-between border-b-2 border-black pb-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">INVOICE LANGGANAN</h1>
          <p className="mt-1 text-sm text-neutral-700">Procura — Procurement Management SaaS</p>
        </div>
        <div className="text-right text-sm">
          <div className="font-mono font-semibold">{invoice.invoice_number}</div>
          <div className="mt-1 inline-block rounded border border-black px-2 py-0.5 text-xs font-semibold">
            {STATUS_TEXT[invoice.status] ?? invoice.status.toUpperCase()}
          </div>
        </div>
      </div>

      <div className="mt-6 grid grid-cols-2 gap-6 text-sm">
        <div>
          <div className="text-xs font-semibold uppercase tracking-wide text-neutral-600">Ditagihkan Kepada</div>
          <div className="mt-1 font-semibold">{organizationName}</div>
        </div>
        <div className="text-right">
          <div className="text-xs font-semibold uppercase tracking-wide text-neutral-600">Detail Tanggal</div>
          <div className="mt-1">Tanggal Terbit: {formatDate(invoice.created_at)}</div>
          <div>
            Periode: {formatDate(invoice.period_start)} – {formatDate(invoice.period_end)}
          </div>
          {invoice.paid_at && <div>Dibayar: {formatDateTime(invoice.paid_at)}</div>}
        </div>
      </div>

      <table className="mt-8 w-full border-collapse text-sm">
        <thead>
          <tr className="border-y border-black text-left">
            <th className="py-2 font-semibold">Deskripsi</th>
            <th className="py-2 font-semibold">Periode</th>
            <th className="py-2 text-right font-semibold">Nominal ({invoice.currency})</th>
          </tr>
        </thead>
        <tbody>
          <tr className="border-b border-neutral-300">
            <td className="py-3">
              Langganan Procura — Paket <span className="capitalize font-medium">{invoice.plan_code}</span>
            </td>
            <td className="py-3">
              {formatDate(invoice.period_start)} – {formatDate(invoice.period_end)}
            </td>
            <td className="py-3 text-right font-mono">{formatRupiah(invoice.amount_idr)}</td>
          </tr>
        </tbody>
        <tfoot>
          <tr className="border-t-2 border-black font-semibold">
            <td colSpan={2} className="py-3 text-right">
              Total Tagihan
            </td>
            <td className="py-3 text-right font-mono">{formatRupiah(invoice.amount_idr)}</td>
          </tr>
        </tfoot>
      </table>

      <div className="mt-10 border-t border-neutral-300 pt-4 text-xs text-neutral-600">
        <p>Metode/Provider: {invoice.provider ?? "Internal"}</p>
        <p className="mt-1">Dokumen ini dihasilkan secara elektronik oleh Procura dan sah sebagai bukti tagihan/pembayaran.</p>
      </div>
    </div>
  );
}
