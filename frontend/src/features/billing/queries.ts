import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Page } from "@/lib/types";
import type { CheckoutResult, Entitlements, Plan, PlanCode, Subscription, SubscriptionInvoice } from "./types";

export const billingKeys = {
  all: ["billing"] as const,
  plans: () => [...billingKeys.all, "plans"] as const,
  entitlements: () => [...billingKeys.all, "entitlements"] as const,
  subscription: () => [...billingKeys.all, "subscription"] as const,
  invoices: (cursor?: string) => [...billingKeys.all, "invoices", cursor ?? ""] as const,
};

export function usePlans() {
  return useQuery({
    queryKey: billingKeys.plans(),
    queryFn: ({ signal }) => api<{ plans: Plan[] }>("/billing/plans", { signal }).then((r) => r.plans),
    staleTime: 5 * 60_000,
  });
}

export function useEntitlements() {
  return useQuery({
    queryKey: billingKeys.entitlements(),
    queryFn: ({ signal }) => api<Entitlements>("/billing/entitlements", { signal }),
    staleTime: 60_000,
  });
}

export function useSubscription(enabled = true) {
  return useQuery({
    queryKey: billingKeys.subscription(),
    queryFn: ({ signal }) => api<Subscription>("/billing/subscription", { signal }),
    enabled,
  });
}

export function useInvoices(cursor?: string) {
  return useQuery({
    queryKey: billingKeys.invoices(cursor),
    queryFn: ({ signal }) =>
      api<Page<SubscriptionInvoice>>("/billing/invoices", {
        query: { limit: 20, cursor },
        signal,
      }),
  });
}

export function useCheckoutPlan() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (planCode: Exclude<PlanCode, "enterprise">) =>
      api<CheckoutResult>("/billing/checkout", {
        method: "POST",
        body: { plan_code: planCode },
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: billingKeys.all });
    },
  });
}

export function useCancelSubscription() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<Subscription>("/billing/cancel", { method: "POST" }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: billingKeys.all });
    },
  });
}
