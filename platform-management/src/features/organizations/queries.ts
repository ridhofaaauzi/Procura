import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi } from "@/lib/api";
import { adminKeys } from "@/lib/queryKeys";
import type { OrgSummary, Page, PlanCode } from "@/lib/types";

export function useOrganizations(filter: { q: string; plan: string; status: string }) {
  return useQuery({
    queryKey: adminKeys.organizations(filter),
    queryFn: ({ signal }) =>
      adminApi<Page<OrgSummary>>("/organizations", {
        query: { q: filter.q, plan: filter.plan, status: filter.status, limit: 50 },
        signal,
      }),
  });
}

export function useOverrideOrgPlan() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { orgID: string; plan_code: PlanCode; status: string; period_days: number; note: string }) =>
      adminApi<OrgSummary>(`/organizations/${vars.orgID}/subscription`, {
        method: "PUT",
        body: {
          plan_code: vars.plan_code,
          status: vars.status,
          period_days: vars.period_days,
          note: vars.note,
        },
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: adminKeys.organizationsAll() });
      void qc.invalidateQueries({ queryKey: adminKeys.overview() });
      void qc.invalidateQueries({ queryKey: adminKeys.auditLogs() });
    },
  });
}

export function useUpdateOrgStatus() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { orgID: string; status: "active" | "suspended"; reason: string }) =>
      adminApi<OrgSummary>(`/organizations/${vars.orgID}/status`, {
        method: "PATCH",
        body: { status: vars.status, reason: vars.reason },
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: adminKeys.organizationsAll() });
      void qc.invalidateQueries({ queryKey: adminKeys.overview() });
      void qc.invalidateQueries({ queryKey: adminKeys.auditLogs() });
    },
  });
}
