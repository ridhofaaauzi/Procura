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
