import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi } from "@/lib/api";
import { adminKeys } from "@/lib/queryKeys";
import type { AdminInvoice, Page, WebhookEventItem } from "@/lib/types";

export interface ReconcileResult {
  invoice_id: string;
  invoice_number: string;
  previous_status: string;
  current_status: string;
  gateway_status: string;
  already_processed: boolean;
}

export function useAdminInvoices(status: string) {
  return useQuery({
    queryKey: adminKeys.invoices(status),
    queryFn: ({ signal }) => adminApi<Page<AdminInvoice>>("/invoices", { query: { status, limit: 50 }, signal }),
  });
}

export function useWebhookEvents() {
  return useQuery({
    queryKey: adminKeys.webhooks(),
    queryFn: ({ signal }) => adminApi<{ items: WebhookEventItem[] }>("/webhooks", { query: { limit: 30 }, signal }),
  });
}

export function useReconcileInvoice() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (invoiceId: string) =>
      adminApi<ReconcileResult>(`/invoices/${invoiceId}/reconcile`, { method: "POST" }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: adminKeys.invoicesAll() });
      void qc.invalidateQueries({ queryKey: adminKeys.webhooks() });
      void qc.invalidateQueries({ queryKey: adminKeys.organizationsAll() });
      void qc.invalidateQueries({ queryKey: adminKeys.overview() });
      void qc.invalidateQueries({ queryKey: adminKeys.auditLogs() });
    },
  });
}
