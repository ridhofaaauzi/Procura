-- +goose Up
CREATE TABLE audit_logs (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id     uuid REFERENCES organizations(id),   -- NULL untuk kejadian lintas organisasi (mis. login gagal)
  actor_user_id       uuid REFERENCES users(id),
  actor_membership_id uuid REFERENCES memberships(id),
  action              text NOT NULL,                       -- mis. role.permissions_update
  entity_type         text NOT NULL,
  entity_id           text,
  metadata            jsonb NOT NULL DEFAULT '{}'::jsonb,
  ip                  inet,
  user_agent          text,
  request_id          text,
  created_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_audit_org_time   ON audit_logs (organization_id, created_at DESC, id DESC);
CREATE INDEX ix_audit_org_entity ON audit_logs (organization_id, entity_type, entity_id);
CREATE INDEX ix_audit_org_action ON audit_logs (organization_id, action);

-- Append-only: audit log tidak boleh diubah atau dihapus (PRD 8.2).
-- +goose StatementBegin
CREATE FUNCTION audit_logs_immutable() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'audit_logs bersifat append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER audit_logs_no_change BEFORE UPDATE OR DELETE ON audit_logs
  FOR EACH ROW EXECUTE FUNCTION audit_logs_immutable();
CREATE TRIGGER audit_logs_no_truncate BEFORE TRUNCATE ON audit_logs
  FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_immutable();

-- +goose Down
DROP TABLE audit_logs;
DROP FUNCTION audit_logs_immutable();
