import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Budget, BudgetTransaction, Page } from "@/lib/types";

export interface BudgetFilter {
  fiscalYear: string;
  departmentId: string;
}

export const budgetKeys = {
  all: ["budgets"] as const,
  lists: () => [...budgetKeys.all, "list"] as const,
  list: (f: BudgetFilter) => [...budgetKeys.lists(), f] as const,
  detail: (id: string) => [...budgetKeys.all, "detail", id] as const,
  transactions: (id: string) => [...budgetKeys.all, "transactions", id] as const,
};

export function useBudgetList(filter: BudgetFilter) {
  return useInfiniteQuery({
    queryKey: budgetKeys.list(filter),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      api<Page<Budget>>("/budgets", {
        query: { fiscal_year: filter.fiscalYear, department_id: filter.departmentId, limit: 50, cursor: pageParam },
        signal,
      }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export function useBudgetDetail(id: string) {
  return useQuery({
    queryKey: budgetKeys.detail(id),
    queryFn: ({ signal }) => api<Budget>(`/budgets/${id}`, { signal }),
  });
}

export function useBudgetTransactions(id: string) {
  return useInfiniteQuery({
    queryKey: budgetKeys.transactions(id),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      api<Page<BudgetTransaction>>(`/budgets/${id}/transactions`, { query: { limit: 20, cursor: pageParam }, signal }),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
}

export interface CreateBudgetInput {
  fiscal_year: number;
  department_id: string | null; // null = budget seluruh organisasi
  amount: string;
}

export function useCreateBudget() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateBudgetInput) => api<Budget>("/budgets", { body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: budgetKeys.all }),
  });
}

export function useUpdateBudget(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (amount: string) => api<Budget>(`/budgets/${id}`, { method: "PATCH", body: { amount } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: budgetKeys.all }),
  });
}

// Nominal uang: string desimal positif maksimum 2 angka di belakang koma (aturan backend; backend tetap memvalidasi).
export function validAmount(v: string): boolean {
  return /^\d+(\.\d{1,2})?$/.test(v.trim()) && Number(v) > 0;
}
