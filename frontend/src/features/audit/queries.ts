import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Page } from "@/lib/types";
import type { AuditFilter, AuditLog } from "./types";

export const auditKeys = {
  all: ["audit-logs"] as const,
  list: (f: AuditFilter) => [...auditKeys.all, f] as const,
};

export function useAuditLogs(filter: AuditFilter) {
  return useQuery({
    queryKey: auditKeys.list(filter),
    queryFn: ({ signal }) =>
      api<Page<AuditLog>>("/audit-logs", {
        query: {
          limit: 30,
          action: filter.action || undefined,
          entity_type: filter.entity_type || undefined,
          from: filter.from || undefined,
          to: filter.to || undefined,
          cursor: filter.cursor || undefined,
        },
        signal,
      }),
  });
}
