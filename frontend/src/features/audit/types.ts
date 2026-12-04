export interface AuditLog {
  id: string;
  action: string;
  entity_type: string;
  entity_id: string | null;
  actor_user_id: string | null;
  actor_name: string | null;
  metadata: Record<string, unknown>;
  ip: string | null;
  request_id: string | null;
  created_at: string;
}

export interface AuditFilter {
  action?: string;
  entity_type?: string;
  from?: string;
  to?: string;
  cursor?: string;
}
