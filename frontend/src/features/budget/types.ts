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
