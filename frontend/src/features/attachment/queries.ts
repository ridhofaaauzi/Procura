import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { AttachmentEntityType, AttachmentItem } from "@/lib/types";

export const attachmentKeys = {
  list: (entityType: AttachmentEntityType, entityId: string) => ["attachments", entityType, entityId] as const,
};

function basePath(entityType: AttachmentEntityType, entityId: string): string {
  switch (entityType) {
    case "purchase_request":
      return `/purchase-requests/${entityId}/attachments`;
    case "quotation":
      return `/quotations/${entityId}/attachments`;
    case "purchase_order":
      return `/purchase-orders/${entityId}/attachments`;
  }
}

export function useAttachments(entityType: AttachmentEntityType, entityId: string, enabled = true) {
  return useQuery({
    queryKey: attachmentKeys.list(entityType, entityId),
    queryFn: ({ signal }) => api<{ items: AttachmentItem[] }>(basePath(entityType, entityId), { signal }),
    enabled: Boolean(entityId) && enabled,
  });
}

export function useUploadAttachment(entityType: AttachmentEntityType, entityId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData();
      form.append("file", file);
      return api<AttachmentItem>(basePath(entityType, entityId), {
        method: "POST",
        body: form,
        timeoutMs: 120_000,
      });
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: attachmentKeys.list(entityType, entityId) });
    },
  });
}

export function useDeleteAttachment(entityType: AttachmentEntityType, entityId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<void>(`/attachments/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: attachmentKeys.list(entityType, entityId) });
    },
  });
}
