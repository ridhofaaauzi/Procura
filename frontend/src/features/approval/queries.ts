import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { InboxItem, Page } from "@/lib/types";
import { approvalKeys } from "./keys";

export function useInbox(enabled = true) {
  return useInfiniteQuery({
    enabled,
    queryKey: approvalKeys.inbox(),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => api<Page<InboxItem>>("/approvals/inbox", { query: { limit: 20, cursor: pageParam }, signal }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export function useInboxCount(enabled = true) {
  return useQuery({
    enabled,
    queryKey: approvalKeys.inboxCount(),
    queryFn: ({ signal }) => api<{ count: number }>("/approvals/inbox/count", { signal }),
    select: (d) => d.count,
    staleTime: 30_000,
    refetchInterval: 60_000,
  });
}

// Apakah saya punya tugas approval aktif pada PR ini? Difilter di server (bukan dari halaman pertama inbox).
export function useMyApprovalTask(prId: string, enabled: boolean) {
  return useQuery({
    queryKey: approvalKeys.task(prId),
    queryFn: ({ signal }) => api<Page<InboxItem>>("/approvals/inbox", { query: { purchase_request_id: prId, limit: 1 }, signal }),
    enabled,
    select: (page) => page.items.length > 0,
  });
}
