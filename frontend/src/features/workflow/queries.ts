import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Workflow } from "@/lib/types";
import type { DraftStage } from "./draft";
import { toPayload } from "./draft";

export const workflowKeys = {
  all: ["workflows"] as const,
  list: () => [...workflowKeys.all, "list"] as const,
};

export function useWorkflows() {
  return useQuery({
    queryKey: workflowKeys.list(),
    queryFn: ({ signal }) => api<{ workflows: Workflow[] }>("/workflows", { signal }).then((r) => r.workflows),
  });
}

// departmentId null = workflow default organisasi
export function useSaveWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ departmentId, stages }: { departmentId: string | null; stages: DraftStage[] }) =>
      api<Workflow>(departmentId ? `/workflows/departments/${departmentId}` : "/workflows/default", {
        method: "PUT",
        body: toPayload(stages),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: workflowKeys.all }),
  });
}

export function useDeleteDepartmentWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (departmentId: string) => api(`/workflows/departments/${departmentId}`, { method: "DELETE" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: workflowKeys.all }),
  });
}
