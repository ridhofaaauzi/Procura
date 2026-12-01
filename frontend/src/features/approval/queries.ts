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

// Apakah saya punya tugas approval aktif pada PR ini? Difilter di server (bukan dari halaman pertama inbox).
export function useMyApprovalTask(prId: string, enabled: boolean) {
  return useQuery({
    queryKey: approvalKeys.task(prId),
    queryFn: ({ signal }) => api<Page<InboxItem>>("/approvals/inbox", { query: { purchase_request_id: prId, limit: 1 }, signal }),
    enabled,
    select: (page) => page.items.length > 0,
  });
}
