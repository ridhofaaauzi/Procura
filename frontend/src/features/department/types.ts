export interface Department {
  id: string;
  code: string;
  name: string;
  status: string;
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
