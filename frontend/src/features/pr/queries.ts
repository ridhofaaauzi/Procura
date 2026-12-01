import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Cycle, Department, Page, PR, PRDetail, TimelineEvent } from "@/lib/types";
import { approvalKeys } from "@/features/approval/keys";
import { notificationKeys } from "@/features/notification/keys";
import { budgetKeys } from "@/features/budget/queries";
import { poKeys } from "@/features/po/queries";
import { prKeys, type PRListFilter } from "./keys";

export const PR_PAGE_SIZE = 20;

export function usePRList(filter: PRListFilter) {
  return useInfiniteQuery({
    queryKey: prKeys.list(filter),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      api<Page<PR>>("/purchase-requests", {
        query: { status: filter.status, q: filter.q, mine: filter.mine || undefined, limit: PR_PAGE_SIZE, cursor: pageParam },
        signal,
      }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export function usePRDetail(id: string, enabled = true) {
  return useQuery({
    queryKey: prKeys.detail(id),
    queryFn: ({ signal }) => api<PRDetail>(`/purchase-requests/${id}`, { signal }),
    enabled,
  });
}

export function usePRTimeline(id: string) {
  return useQuery({
    queryKey: prKeys.timeline(id),
    queryFn: ({ signal }) => api<{ events: TimelineEvent[] }>(`/purchase-requests/${id}/timeline`, { signal }).then((r) => r.events),
  });
}

export function usePRApprovals(id: string) {
  return useQuery({
    queryKey: prKeys.approvals(id),
    queryFn: ({ signal }) => api<{ cycles: Cycle[] }>(`/purchase-requests/${id}/approvals`, { signal }).then((r) => r.cycles),
  });
}

export function useDepartments() {
  return useQuery({
    queryKey: prKeys.departments(),
    queryFn: ({ signal }) => api<Page<Department>>("/departments", { query: { status: "active", limit: 100 }, signal }),
    staleTime: 5 * 60_000, // data referensi jarang berubah
  });
}

export type PRAction = "submit" | "cancel" | "revise" | "approve" | "reject";

// Aksi yang mengubah status PR. Status baru selalu berasal dari server: setelah sukses kita hanya
// membatalkan cache yang terdampak, bukan mengubah state lokal.
export function usePRAction(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ action, body }: { action: PRAction; body?: unknown }) =>
      api(`/purchase-requests/${id}/${action}`, { method: "POST", body: body ?? {} }),
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: prKeys.detail(id) }),
        qc.invalidateQueries({ queryKey: prKeys.timeline(id) }),
        qc.invalidateQueries({ queryKey: prKeys.approvals(id) }),
        qc.invalidateQueries({ queryKey: prKeys.lists() }),
        qc.invalidateQueries({ queryKey: approvalKeys.all }),
        qc.invalidateQueries({ queryKey: notificationKeys.all }),
        // membatalkan PR approved membatalkan PO draft dan melepas reservation budget
        qc.invalidateQueries({ queryKey: poKeys.all }),
        qc.invalidateQueries({ queryKey: budgetKeys.all }),
      ]),
  });
}

export function useSavePR(editId?: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      department_id: string;
      title: string;
      justification: string;
      needed_by: string;
      items: unknown[];
    }) => {
      if (editId) {
        await api(`/purchase-requests/${editId}`, {
          method: "PATCH",
          body: { department_id: input.department_id, title: input.title, justification: input.justification, needed_by: input.needed_by },
        });
        return api<PRDetail>(`/purchase-requests/${editId}/items`, { method: "PUT", body: input.items });
      }
      return api<PRDetail>("/purchase-requests", {
        body: {
          department_id: input.department_id,
          title: input.title,
          justification: input.justification.trim() || null,
          needed_by: input.needed_by || null,
          items: input.items,
        },
      });
    },
    onSuccess: (pr) =>
      Promise.all([qc.invalidateQueries({ queryKey: prKeys.lists() }), qc.invalidateQueries({ queryKey: prKeys.detail(pr.id) })]),
  });
}
