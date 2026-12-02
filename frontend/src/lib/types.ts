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

export interface DepartmentMember {
  membership_id: string;
  user_id: string;
  full_name: string;
  email: string;
}

export interface DepartmentFull extends Department {
  manager_membership_id: string | null;
  created_at: string;
  updated_at: string;
}

export interface DepartmentDetail extends DepartmentFull {
  members: DepartmentMember[];
}

export interface Member {
  membership_id: string;
  user_id: string;
  email: string;
  full_name: string;
  role: string;
  status: string;
}

export interface Budget {
  id: string;
  fiscal_year: number;
  department_id: string | null; // null = budget seluruh organisasi
  department_name: string | null;
  amount: string;
  reserved_amount: string;
  used_amount: string;
  available_amount: string;
  created_at: string;
  updated_at: string;
}

export interface BudgetTransaction {
  id: string;
  type: string;
  amount: string;
  reference_type: string;
  reference_id: string;
  created_by: string | null;
  created_at: string;
}

export interface Role {
  id: string;
  code: string;
  name: string;
  is_system: boolean;
  permissions: string[];
}

export interface PermissionCatalogItem {
  code: string;
  description: string;
}

export interface MemberPermissionOverride {
  permission: string;
  effect: "grant" | "deny";
}

export interface MemberPermissionsDetail {
  role: string;
  effective: string[];
  overrides: MemberPermissionOverride[];
}

export interface WorkflowApprover {
  type: "membership" | "department_manager";
  membership_id: string | null;
  full_name: string | null;
}

export interface WorkflowStage {
  stage_no: number;
  name: string;
  approvers: WorkflowApprover[];
}

export interface Workflow {
  id: string;
  department_id: string | null; // null = default organisasi
  department_name: string | null;
  version: number;
  stages: WorkflowStage[];
  updated_at: string;
}

export interface Vendor {
  id: string;
  code: string;
  name: string;
  tax_id: string | null;
  contact_name: string | null;
  email: string | null;
  phone: string | null;
  address: string | null;
  notes: string | null;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface Quotation {
  id: string;
  purchase_request_id: string;
  pr_number: string | null;
  revision_no: number;
  vendor_id: string;
  vendor_name: string;
  reference_no: string | null;
  valid_until: string | null;
  notes: string | null;
  status: string;
  selection_reason: string | null;
  selected_at: string | null;
  total_amount: string;
  item_count: number;
  pr_item_count: number;
  created_at: string;
  updated_at: string;
}

export interface QuotationItem {
  pr_item_id: string;
  line_no: number;
  description: string;
  quantity: string;
  unit: string;
  estimated_unit_price: string;
  unit_price: string;
  line_total: string;
  notes: string | null;
}

export interface QuotationDetail extends Quotation {
  items: QuotationItem[];
}

export interface PO {
  id: string;
  number: string | null;
  status: string;
  purchase_request_id: string;
  pr_number: string | null;
  revision_no: number;
  vendor_id: string;
  vendor_name: string;
  quotation_id: string | null;
  expected_delivery: string | null;
  notes: string | null;
  total_amount: string;
  item_count: number;
  issued_at: string | null;
  cancelled_at: string | null;
  cancel_reason: string | null;
  created_at: string;
  updated_at: string;
}

export interface POItem {
  pr_item_id: string;
  line_no: number;
  description: string;
  unit: string;
  quantity: string;
  unit_price: string;
  line_total: string;
  pr_quantity: string;
  pr_estimated_unit_price: string;
  notes: string | null;
}

export interface PODetail extends PO {
  items: POItem[];
}

export interface OrderLine {
  pr_item_id: string;
  line_no: number;
  description: string;
  unit: string;
  quantity: string;
  ordered_quantity: string;
  issued_quantity: string;
  remaining_quantity: string;
}

export interface OrderStatus {
  lines: OrderLine[];
  fully_ordered: boolean;
}

export type AttachmentEntityType = "purchase_request" | "quotation" | "purchase_order";

export interface AttachmentItem {
  id: string;
  entity_type: AttachmentEntityType;
  entity_id: string;
  file_name: string;
  content_type: string;
  size_bytes: number;
  sha256: string;
  uploaded_by_membership_id: string;
  uploader_name: string;
  created_at: string;
}
