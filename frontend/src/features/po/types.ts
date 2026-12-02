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
