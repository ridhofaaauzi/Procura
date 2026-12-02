export type PRStatus = "draft" | "in_approval" | "approved" | "rejected" | "cancelled";

export interface PR {
  id: string;
  number: string | null;
  status: PRStatus;
  department_id: string;
  department_name: string;
  requester_membership_id: string;
  requester_name: string;
  current_revision_no: number;
  title: string;
  needed_by: string | null;
  total_amount: string;
  submitted_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface PRItem {
  id: string;
  line_no: number;
  description: string;
  quantity: string;
  unit: string;
  unit_price: string;
  line_total: string;
  notes: string | null;
}

export interface PRRevision {
  revision_no: number;
  title: string;
  justification: string | null;
  needed_by: string | null;
  submitted_at: string | null;
  total_amount: string;
  items: PRItem[];
}

export interface PRDetail extends PR {
  revision: PRRevision;
  revisions: { revision_no: number; submitted_at: string | null; total_amount: string }[];
}

export interface TimelineEvent {
  action: string;
  actor_name: string | null;
  metadata: Record<string, unknown> | null;
  created_at: string;
}
