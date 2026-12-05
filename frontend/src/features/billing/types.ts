export type PlanCode = "starter" | "growth" | "enterprise";
export type SubscriptionStatus = "trialing" | "active" | "past_due" | "cancelled";
export type InvoiceStatus = "open" | "paid" | "failed" | "void";

export interface Plan {
  code: PlanCode;
  name: string;
  price_idr: number;
  billing_interval: "month" | "year" | "custom";
  max_active_members: number | null;
  features: Record<string, boolean>;
  sort_order: number;
}

export interface SubscriptionUsage {
  active_members: number;
  pending_invitations: number;
  max_active_members: number | null;
}

export interface Subscription {
  organization_id: string;
  plan_code: PlanCode;
  plan_name: string;
  price_idr: number;
  billing_interval: "month" | "year" | "custom";
  status: SubscriptionStatus;
  current_period_start: string;
  current_period_end: string | null;
  trial_ends_at: string | null;
  grace_period_ends_at: string | null;
  cancel_at_period_end: boolean;
  features: Record<string, boolean>;
  usage: SubscriptionUsage;
}

export interface SubscriptionInvoice {
  id: string;
  plan_code: PlanCode;
  invoice_number: string;
  amount_idr: number;
  currency: string;
  status: InvoiceStatus;
  period_start: string;
  period_end: string;
  payment_url: string | null;
  paid_at: string | null;
  provider: string | null;
  created_at: string;
}

export interface CheckoutResult {
  subscription: Subscription;
  invoice?: SubscriptionInvoice;
  payment_url?: string;
  mode: string;
}

export interface Entitlements {
  plan_code: PlanCode;
  plan_name: string;
  status: SubscriptionStatus;
  features: Record<string, boolean>;
  usage: SubscriptionUsage;
}
