import { useState } from "react";
import { RefreshCw } from "lucide-react";
import { toast } from "sonner";
import { ErrorState } from "@/components/Feedback";
import { errorMessage, formatDateTime, formatRupiah } from "@/lib/format";
import { useAdminInvoices, useReconcileInvoice, useWebhookEvents } from "./queries";

export function BillingPage() {
  const [status, setStatus] = useState("");
  const [reconcilingId, setReconcilingId] = useState<string | null>(null);

  const invQ = useAdminInvoices(status);
  const whQ = useWebhookEvents();
  const reconcileMut = useReconcileInvoice();

  async function onReconcile(invoiceId: string) {
    setReconcilingId(invoiceId);
    try {
      const res = await reconcileMut.mutateAsync(invoiceId);
      toast.success(
        `Invoice ${res.invoice_number} disinkronkan: ${res.previous_status} → ${res.current_status} (${res.gateway_status}).`,
      );
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setReconcilingId(null);
    }
  }

  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Tagihan & Webhook Midtrans</h1>
        <p className="text-sm text-slate-500">Pemantauan invoice lintas organisasi, rekonsiliasi status Midtrans, dan event webhook.</p>
      </div>

      <section className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-base font-semibold">Riwayat Invoice Lintas Organisasi</h2>
          <select
            value={status}
            onChange={(e) => setStatus(e.target.value)}
            aria-label="Filter status invoice"
            className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
          >
            <option value="">Semua Status</option>
            <option value="open">Open</option>
            <option value="paid">Paid</option>
            <option value="failed">Failed</option>
            <option value="void">Void</option>
          </select>
        </div>

        {invQ.isError ? (
          <ErrorState error={invQ.error} onRetry={() => void invQ.refetch()} />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-border bg-card shadow-xs">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-border bg-muted/50 text-xs uppercase text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">Nomor Invoice</th>
                  <th className="px-4 py-3">Organisasi</th>
                  <th className="px-4 py-3">Paket</th>
                  <th className="px-4 py-3 text-right">Nominal</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3">Tanggal</th>
                  <th className="px-4 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {(invQ.data?.items ?? []).length === 0 ? (
                  <tr>
                    <td colSpan={7} className="px-4 py-6 text-center text-slate-500">
                      {invQ.isLoading ? "Memuat invoice..." : "Belum ada invoice."}
                    </td>
                  </tr>
                ) : (
                  invQ.data?.items.map((inv) => (
                    <tr key={inv.id}>
                      <td className="px-4 py-3 font-mono text-xs font-medium">{inv.invoice_number}</td>
                      <td className="px-4 py-3">{inv.organization_name}</td>
                      <td className="px-4 py-3 capitalize">{inv.plan_code}</td>
                      <td className="px-4 py-3 text-right font-mono text-xs">{formatRupiah(inv.amount_idr)}</td>
                      <td className="px-4 py-3 text-xs font-medium uppercase">{inv.status}</td>
                      <td className="px-4 py-3 text-xs text-slate-500">{formatDateTime(inv.created_at)}</td>
                      <td className="px-4 py-3 text-right">
                        {inv.status === "open" && inv.provider === "midtrans" ? (
                          <button
                            type="button"
                            disabled={reconcilingId === inv.id}
                            onClick={() => void onReconcile(inv.id)}
                            className="inline-flex items-center gap-1.5 rounded-lg border border-primary/25 bg-primary/8 px-2.5 py-1 text-xs font-medium text-primary transition-colors hover:bg-primary/15 disabled:opacity-50"
                          >
                            <RefreshCw className={`size-3 ${reconcilingId === inv.id ? "animate-spin" : ""}`} />
                            Sinkronkan Status
                          </button>
                        ) : (
                          <span className="text-xs text-slate-400">-</span>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="space-y-3">
        <h2 className="text-base font-semibold">Log Event Webhook Terakhir</h2>
        {whQ.isError ? (
          <ErrorState error={whQ.error} onRetry={() => void whQ.refetch()} />
        ) : (
          <div className="overflow-x-auto rounded-xl border border-border bg-card shadow-xs">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-border bg-muted/50 text-xs uppercase text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">Provider</th>
                  <th className="px-4 py-3">Event ID</th>
                  <th className="px-4 py-3">Tipe</th>
                  <th className="px-4 py-3">Diproses</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {(whQ.data?.items ?? []).length === 0 ? (
                  <tr>
                    <td colSpan={4} className="px-4 py-6 text-center text-slate-500">
                      {whQ.isLoading ? "Memuat webhook..." : "Belum ada event webhook."}
                    </td>
                  </tr>
                ) : (
                  whQ.data?.items.map((w) => (
                    <tr key={`${w.provider}-${w.event_id}`}>
                      <td className="px-4 py-3 capitalize">{w.provider}</td>
                      <td className="px-4 py-3 font-mono text-xs">{w.event_id}</td>
                      <td className="px-4 py-3 font-mono text-xs">{w.event_type}</td>
                      <td className="px-4 py-3 text-xs text-slate-500">{formatDateTime(w.processed_at)}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
