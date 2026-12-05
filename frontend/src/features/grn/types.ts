export type GRNStatus = "recorded" | "voided";
export type GRNCondition = "good" | "damaged" | "partial";

export interface GoodsReceipt {
  id: string;
  number: string;
  status: GRNStatus;
  purchase_order_id: string;
  po_number: string | null;
  vendor_id: string;
  vendor_name: string;
  received_date: string;
  delivery_note_number: string | null;
  notes: string | null;
  void_reason: string | null;
  received_by: string;
  received_by_name: string;
  voided_at: string | null;
  item_count: number;
  total_quantity: string;
  created_at: string;
  updated_at: string;
}

export interface GRNItem {
  id: string;
  po_item_id: string;
  line_no: number;
  description: string;
  unit: string;
  ordered_quantity: string;
  quantity_received: string;
  condition: GRNCondition;
  notes: string | null;
}

export interface GRNDetail extends GoodsReceipt {
  items: GRNItem[];
}

export interface GRNPage {
  items: GoodsReceipt[];
  next_cursor?: string;
}

export interface ReceiptLine {
  po_item_id: string;
  pr_item_id: string;
  line_no: number;
  description: string;
  unit: string;
  ordered_quantity: string;
  received_quantity: string;
  remaining_quantity: string;
}

export interface ReceiptStatus {
  lines: ReceiptLine[];
  fully_received: boolean;
  partially_received: boolean;
}

export interface CreateGRNInput {
  received_date: string;
  delivery_note_number?: string;
  notes?: string;
  items: {
    po_item_id: string;
    quantity_received: string;
    condition: GRNCondition;
    notes?: string;
  }[];
}
