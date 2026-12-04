export type PlanCode = "starter" | "growth" | "enterprise";

export interface AdminProfile {
  id: string;
  email: string;
  full_name: string;
  status: "active" | "disabled";
  last_login_at: string | null;
}

export interface AdminSession {
  access_token: string;
  access_expires_at: string;
  admin: AdminProfile;
}

export interface PlatformOverview {
  total_organizations: number;
  active_organizations: number;
  suspended_organizations: number;
  past_due_organizations: number;
  total_active_users: number;
  plans_breakdown: Record<string, number>;
  mrr_idr: number;
  open_invoices: number;
  paid_invoices_30d: number;
  revenue_30d_idr: number;
}

export interface OrgSummary {
  id: string;
  name: string;
  slug: string;
  status: "active" | "suspended";
  plan_code: PlanCode;
  plan_name: string;
  subscription_status: "trialing" | "active" | "past_due" | "cancelled";
  current_period_end: string | null;
  grace_period_ends_at: string | null;
  cancel_at_period_end: boolean;
  active_members: number;
  max_active_members: number | null;
  created_at: string;
}

export interface Page<T> {
  items: T[];
  next_cursor?: string;
}

export interface AdminInvoice {
  id: string;
  organization_id: string;
  organization_name: string;
  plan_code: PlanCode;
  invoice_number: string;
  amount_idr: number;
  currency: string;
  status: "open" | "paid" | "failed" | "void";
  provider: string | null;
  paid_at: string | null;
  created_at: string;
}

export interface WebhookEventItem {
  provider: string;
  event_id: string;
  event_type: string;
  processed_at: string;
}

export interface AdminAuditLog {
  id: string;
  admin_email: string | null;
  admin_name: string | null;
  action: string;
  target_organization_id: string | null;
  target_organization_name: string | null;
  entity_type: string;
  entity_id: string;
  metadata: Record<string, unknown>;
  ip_address: string | null;
  created_at: string;
}
