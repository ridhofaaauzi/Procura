import { useQuery } from "@tanstack/react-query";
import { adminApi } from "@/lib/api";
import { adminKeys } from "@/lib/queryKeys";
import type { AdminAuditLog } from "@/lib/types";

export function useAdminAuditLogs() {
  return useQuery({
    queryKey: adminKeys.auditLogs(),
    queryFn: ({ signal }) => adminApi<{ items: AdminAuditLog[] }>("/audit-logs", { query: { limit: 50 }, signal }),
  });
}
