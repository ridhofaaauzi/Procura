import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { DepartmentDetail, DepartmentFull, Page } from "@/lib/types";

export interface DepartmentFilter {
  status: string;
  q: string;
}

export const departmentKeys = {
  // prefix "departments" juga dipakai daftar departemen aktif di form PR (features/pr/keys.ts)
  all: ["departments"] as const,
  lists: () => [...departmentKeys.all, "list"] as const,
  list: (f: DepartmentFilter) => [...departmentKeys.lists(), f] as const,
  detail: (id: string) => [...departmentKeys.all, "detail", id] as const,
};

export function useDepartmentList(filter: DepartmentFilter) {
  return useInfiniteQuery({
    queryKey: departmentKeys.list(filter),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      api<Page<DepartmentFull>>("/departments", { query: { status: filter.status, q: filter.q, limit: 50, cursor: pageParam }, signal }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export function useDepartmentDetail(id: string) {
  return useQuery({
    queryKey: departmentKeys.detail(id),
    queryFn: ({ signal }) => api<DepartmentDetail>(`/departments/${id}`, { signal }),
  });
}

export interface CreateDepartmentInput {
  code: string;
  name: string;
  manager_membership_id?: string;
}

export function useCreateDepartment() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateDepartmentInput) => api<DepartmentFull>("/departments", { body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: departmentKeys.all }),
  });
}

export interface UpdateDepartmentInput {
  name?: string;
  status?: string;
  // null mengosongkan manajer; undefined = tidak diubah
  manager_membership_id?: string | null;
}

export function useUpdateDepartment(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: UpdateDepartmentInput) => api<DepartmentFull>(`/departments/${id}`, { method: "PATCH", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: departmentKeys.all }),
  });
}

export function useDepartmentMember(id: string) {
  const qc = useQueryClient();
  const done = () => qc.invalidateQueries({ queryKey: departmentKeys.detail(id) });
  return {
    add: useMutation({
      mutationFn: (membershipId: string) => api(`/departments/${id}/members/${membershipId}`, { method: "PUT", body: {} }),
      onSuccess: done,
    }),
    remove: useMutation({
      mutationFn: (membershipId: string) => api(`/departments/${id}/members/${membershipId}`, { method: "DELETE" }),
      onSuccess: done,
    }),
  };
}
