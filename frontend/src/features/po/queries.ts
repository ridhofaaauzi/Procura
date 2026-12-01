import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { OrderStatus, Page, PO, PODetail } from "@/lib/types";
import { budgetKeys } from "@/features/budget/queries";
import { notificationKeys } from "@/features/notification/keys";

export interface POFilter {
  status: string;
  q: string;
}

export const poKeys = {
  all: ["purchase-orders"] as const,
  lists: () => [...poKeys.all, "list"] as const,
  list: (f: POFilter) => [...poKeys.lists(), f] as const,
  detail: (id: string) => [...poKeys.all, "detail", id] as const,
  forPR: (prId: string) => [...poKeys.all, "pr", prId] as const,
  orderStatus: (prId: string) => [...poKeys.all, "order-status", prId] as const,
};

export function usePOList(filter: POFilter) {
  return useInfiniteQuery({
    queryKey: poKeys.list(filter),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      api<Page<PO>>("/purchase-orders", { query: { status: filter.status, q: filter.q, limit: 20, cursor: pageParam }, signal }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export function usePODetail(id: string) {
  return useQuery({
    queryKey: poKeys.detail(id),
    queryFn: ({ signal }) => api<PODetail>(`/purchase-orders/${id}`, { signal }),
  });
}

export function usePRPurchaseOrders(prId: string, enabled: boolean) {
  return useQuery({
    queryKey: poKeys.forPR(prId),
    queryFn: ({ signal }) => api<Page<PO>>(`/purchase-requests/${prId}/purchase-orders`, { query: { limit: 100 }, signal }),
    enabled,
  });
}

// Kuantitas dipesan dan sisa per item PR (sumber kebenaran batas kuantitas PO).
export function useOrderStatus(prId: string, enabled: boolean) {
  return useQuery({
    queryKey: poKeys.orderStatus(prId),
    queryFn: ({ signal }) => api<OrderStatus>(`/purchase-requests/${prId}/order-status`, { signal }),
    enabled,
  });
}

export interface POItemInput {
  pr_item_id: string;
  quantity: string;
  unit_price: string;
}

export interface POInput {
  vendor_id: string;
  quotation_id?: string;
  expected_delivery?: string;
  notes?: string;
  items: POItemInput[];
}

function useInvalidatePO() {
  const qc = useQueryClient();
  // PO mengubah sisa kuantitas PR; terbit/batal juga mengubah budget dan memicu notifikasi.
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: poKeys.all }),
      qc.invalidateQueries({ queryKey: budgetKeys.all }),
      qc.invalidateQueries({ queryKey: notificationKeys.all }),
    ]);
}

export function useCreatePO(prId: string) {
  const invalidate = useInvalidatePO();
  return useMutation({
    mutationFn: (input: POInput) => api<PODetail>(`/purchase-requests/${prId}/purchase-orders`, { body: input }),
    onSuccess: invalidate,
  });
}

export function useUpdatePO(id: string) {
  const invalidate = useInvalidatePO();
  return useMutation({
    mutationFn: (input: POInput) => api<PODetail>(`/purchase-orders/${id}`, { method: "PATCH", body: input }),
    onSuccess: invalidate,
  });
}

export function usePOAction(id: string) {
  const invalidate = useInvalidatePO();
  return useMutation({
    mutationFn: ({ action, reason }: { action: "issue" | "cancel"; reason?: string }) =>
      api<PODetail>(`/purchase-orders/${id}/${action}`, { method: "POST", body: reason ? { reason } : {} }),
    onSuccess: invalidate,
  });
}
