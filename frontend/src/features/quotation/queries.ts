import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Page, Quotation, QuotationDetail } from "@/lib/types";

export const quotationKeys = {
  all: ["quotations"] as const,
  forPR: (prId: string) => [...quotationKeys.all, "pr", prId] as const,
  detail: (id: string) => [...quotationKeys.all, "detail", id] as const,
};

// Quotation untuk satu PR (revision aktif). Butuh quotation.read.
export function usePRQuotations(prId: string, enabled: boolean) {
  return useQuery({
    queryKey: quotationKeys.forPR(prId),
    queryFn: ({ signal }) => api<Page<Quotation>>(`/purchase-requests/${prId}/quotations`, { query: { limit: 100 }, signal }),
    enabled,
  });
}

// Dimuat hanya saat baris dibuka (rincian harga per item).
export function useQuotationDetail(id: string, enabled: boolean) {
  return useQuery({
    queryKey: quotationKeys.detail(id),
    queryFn: ({ signal }) => api<QuotationDetail>(`/quotations/${id}`, { signal }),
    enabled,
  });
}

export interface CreateQuotationInput {
  vendor_id: string;
  reference_no?: string;
  valid_until?: string;
  notes?: string;
  items: { pr_item_id: string; unit_price: string }[];
}

export interface UpdateQuotationInput {
  reference_no?: string;
  valid_until?: string;
  notes?: string;
  items?: { pr_item_id: string; unit_price: string }[];
}

export function useCreateQuotation(prId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateQuotationInput) => api<QuotationDetail>(`/purchase-requests/${prId}/quotations`, { body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: quotationKeys.all }),
  });
}

export function useUpdateQuotation(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateQuotationInput) => api<QuotationDetail>(`/quotations/${id}`, { method: "PATCH", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: quotationKeys.all }),
  });
}

export type QuotationAction = "select" | "unselect" | "withdraw";

export function useQuotationAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, action, reason }: { id: string; action: QuotationAction; reason?: string }) =>
      api<QuotationDetail>(`/quotations/${id}/${action}`, { method: "POST", body: reason ? { reason } : {} }),
    onSuccess: () => qc.invalidateQueries({ queryKey: quotationKeys.all }),
  });
}
