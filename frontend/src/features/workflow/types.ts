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
