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
