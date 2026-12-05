-- +goose Up
-- Hardening append-only & least-privilege untuk tabel Platform Admin dan Billing di produksi:
-- 1. platform_admin_audit_logs & billing_webhook_events bersifat append-only (trigger + pencabutan hak procura_app).
-- 2. subscription_invoices tidak boleh dihapus secara permanen oleh procura_app.
-- 3. plans bersifat read-only bagi procura_app (dikelola lewat migration pemilik skema).

CREATE TRIGGER platform_admin_audit_logs_no_change
  BEFORE UPDATE OR DELETE ON platform_admin_audit_logs
  FOR EACH ROW EXECUTE FUNCTION audit_logs_immutable();

CREATE TRIGGER platform_admin_audit_logs_no_truncate
  BEFORE TRUNCATE ON platform_admin_audit_logs
  FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_immutable();

CREATE TRIGGER billing_webhook_events_no_change
  BEFORE UPDATE OR DELETE ON billing_webhook_events
  FOR EACH ROW EXECUTE FUNCTION audit_logs_immutable();

CREATE TRIGGER billing_webhook_events_no_truncate
  BEFORE TRUNCATE ON billing_webhook_events
  FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_immutable();

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_app') THEN
    REVOKE UPDATE, DELETE, TRUNCATE ON platform_admin_audit_logs FROM procura_app;
    REVOKE UPDATE, DELETE, TRUNCATE ON billing_webhook_events FROM procura_app;
    REVOKE DELETE, TRUNCATE ON subscription_invoices FROM procura_app;
    REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON plans FROM procura_app;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS billing_webhook_events_no_truncate ON billing_webhook_events;
DROP TRIGGER IF EXISTS billing_webhook_events_no_change ON billing_webhook_events;
DROP TRIGGER IF EXISTS platform_admin_audit_logs_no_truncate ON platform_admin_audit_logs;
DROP TRIGGER IF EXISTS platform_admin_audit_logs_no_change ON platform_admin_audit_logs;
