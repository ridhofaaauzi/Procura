import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { CreateGRNInput, GRNDetail, GRNPage, ReceiptStatus } from "./types";

export const grnKeys = {
  all: ["goods-receipts"] as const,
  list: (filter: { status?: string; q?: string; purchase_order_id?: string }) => [...grnKeys.all, "list", filter] as const,
  forPO: (poId: string) => [...grnKeys.all, "po", poId] as const,
  status: (poId: string) => [...grnKeys.all, "status", poId] as const,
  detail: (id: string) => [...grnKeys.all, "detail", id] as const,
};

export function useGRNList(filter: { status?: string; q?: string; purchase_order_id?: string }) {
  return useInfiniteQuery({
    queryKey: grnKeys.list(filter),
    queryFn: ({ pageParam }) =>
      api<GRNPage>("/goods-receipts", {
        query: {
          status: filter.status || undefined,
          q: filter.q || undefined,
          purchase_order_id: filter.purchase_order_id || undefined,
          cursor: pageParam || undefined,
        },
      }),
    initialPageParam: "",
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
}

export function usePOGoodsReceipts(poId: string, enabled = true) {
  return useQuery({
    queryKey: grnKeys.forPO(poId),
    queryFn: () => api<GRNPage>(`/purchase-orders/${poId}/goods-receipts`, { query: { limit: 50 } }),
    enabled: Boolean(poId) && enabled,
  });
}

export function usePOReceiptStatus(poId: string, enabled = true) {
  return useQuery({
    queryKey: grnKeys.status(poId),
    queryFn: () => api<ReceiptStatus>(`/purchase-orders/${poId}/receipt-status`),
    enabled: Boolean(poId) && enabled,
  });
}

export function useGRNDetail(id: string | null) {
  return useQuery({
    queryKey: grnKeys.detail(id ?? ""),
    queryFn: () => api<GRNDetail>(`/goods-receipts/${id}`),
    enabled: Boolean(id),
  });
}

export function useCreateGRN(poId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateGRNInput) => api<GRNDetail>(`/purchase-orders/${poId}/goods-receipts`, { method: "POST", body: input }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: grnKeys.all });
    },
  });
}

export function useVoidGRN() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) =>
      api<GRNDetail>(`/goods-receipts/${id}/void`, { method: "POST", body: { reason } }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: grnKeys.all });
    },
  });
}
