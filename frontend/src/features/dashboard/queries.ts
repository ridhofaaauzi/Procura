import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";

export interface BudgetLine {
  department_id: string | null;
  department_name: string | null;
  amount: string;
  reserved_amount: string;
  used_amount: string;
  available_amount: string;
}

// Setiap bagian hanya ada bila pengguna berhak atas data sumbernya (ditentukan backend).
export interface DashboardSummary {
  fiscal_year: number;
  pr?: { scope: "all" | "mine"; total: number; by_status: Record<string, number> };
  approvals?: { pending: number };
  po?: { total: number; by_status: Record<string, number>; issued_amount: string };
  budget?: {
    amount: string;
    reserved_amount: string;
    used_amount: string;
    available_amount: string;
    departments: BudgetLine[];
    organization: BudgetLine | null;
  };
}

export const dashboardKeys = {
  all: ["dashboard"] as const,
  summary: (year: number | null) => [...dashboardKeys.all, year] as const,
};

export function useDashboard(year: number | null) {
  return useQuery({
    queryKey: dashboardKeys.summary(year),
    queryFn: ({ signal }) => api<DashboardSummary>("/dashboard", { query: { fiscal_year: year ?? undefined }, signal }),
    staleTime: 30_000,
  });
}

// Persentase terpakai + direservasi dari anggaran; hanya untuk bar visual (angka resmi tetap dari backend).
export function usagePct(amount: string, reserved: string, used: string): number {
  const a = Number(amount);
  if (!(a > 0)) return 0;
  return Math.max(0, Math.min(100, Math.round(((Number(reserved) + Number(used)) / a) * 100)));
}
