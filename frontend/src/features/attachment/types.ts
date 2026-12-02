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
