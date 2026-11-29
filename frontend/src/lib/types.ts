export interface Session {
  access_token: string;
  access_expires_at: string;
  refresh_token: string;
  organization_id: string;
}

export interface Membership {
  membership_id: string;
  organization_id: string;
  organization_name: string;
  role: string;
}

export interface Me {
  id: string;
  email: string;
  full_name: string;
  active_organization_id: string;
  memberships: Membership[];
}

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

export interface TaskView {
  membership_id: string;
  full_name: string;
  source: string;
  status: string;
  comment: string | null;
  decided_at: string | null;
}

export interface StageView {
  stage_no: number;
  name: string;
  status: string;
  approvers: TaskView[];
}

export interface Cycle {
  id: string;
  cycle_no: number;
  revision_no: number;
  status: string;
  current_stage_no: number | null;
  started_at: string;
  completed_at: string | null;
  stages: StageView[];
}

export interface InboxItem {
  purchase_request_id: string;
  number: string | null;
  title: string;
  department_name: string;
  requester_name: string;
  total_amount: string;
  revision_no: number;
  cycle_no: number;
  stage_no: number;
  stage_name: string;
  task_id: string;
  submitted_at: string;
}

export interface Department {
  id: string;
  code: string;
  name: string;
  status: string;
}

export interface Notification {
  id: string;
  type: string;
  title: string;
  body: string;
  entity_type: string | null;
  entity_id: string | null;
  read_at: string | null;
  created_at: string;
}

export interface Page<T> {
  items: T[];
  next_cursor?: string;
}
