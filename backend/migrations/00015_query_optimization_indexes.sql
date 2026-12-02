-- +goose Up
-- Optimasi query & skala besar: composite index filter+keyset sort, partial index dashboard,
-- serta pg_trgm GIN index untuk pencarian ILIKE '%...%'.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Purchase Requests: filter status / requester + keyset sort tanpa Sort di memori
CREATE INDEX ix_pr_org_status_created
    ON purchase_requests (organization_id, status, created_at DESC, id DESC);
CREATE INDEX ix_pr_org_req_created
    ON purchase_requests (organization_id, requester_membership_id, created_at DESC, id DESC);
-- Digantikan oleh ix_pr_org_req_created yang memiliki prefix (organization_id, requester_membership_id) identik
DROP INDEX IF EXISTS ix_pr_requester;

-- Purchase Orders: filter status + keyset sort & partial index untuk agregasi PO terbit per tahun di Dashboard
CREATE INDEX ix_po_org_status_created
    ON purchase_orders (organization_id, status, created_at DESC, id DESC);
CREATE INDEX ix_po_org_issued_at
    ON purchase_orders (organization_id, issued_at)
    WHERE status = 'issued';

-- Audit Logs: filter actor/action/entity + keyset sort tanpa Sort di memori
CREATE INDEX ix_audit_org_actor_time
    ON audit_logs (organization_id, actor_user_id, created_at DESC, id DESC)
    WHERE actor_user_id IS NOT NULL;
CREATE INDEX ix_audit_org_action_time
    ON audit_logs (organization_id, action, created_at DESC, id DESC);
CREATE INDEX ix_audit_org_entity_time
    ON audit_logs (organization_id, entity_type, entity_id, created_at DESC, id DESC);
-- Digantikan oleh versi *_time yang memiliki prefix identik
DROP INDEX IF EXISTS ix_audit_org_action;
DROP INDEX IF EXISTS ix_audit_org_entity;

-- Trigram GIN index untuk pencarian substring (ILIKE '%...%') pada PR, PO, dan Vendor
CREATE INDEX ix_pr_revisions_title_trgm ON pr_revisions USING gin (title gin_trgm_ops);
CREATE INDEX ix_pr_number_trgm ON purchase_requests USING gin (number gin_trgm_ops) WHERE number IS NOT NULL;
CREATE INDEX ix_po_number_trgm ON purchase_orders USING gin (number gin_trgm_ops) WHERE number IS NOT NULL;
CREATE INDEX ix_vendors_name_trgm ON vendors USING gin (name gin_trgm_ops);

-- +goose Down
DROP INDEX IF EXISTS ix_vendors_name_trgm;
DROP INDEX IF EXISTS ix_po_number_trgm;
DROP INDEX IF EXISTS ix_pr_number_trgm;
DROP INDEX IF EXISTS ix_pr_revisions_title_trgm;

CREATE INDEX IF NOT EXISTS ix_audit_org_action ON audit_logs (organization_id, action);
CREATE INDEX IF NOT EXISTS ix_audit_org_entity ON audit_logs (organization_id, entity_type, entity_id);
DROP INDEX IF EXISTS ix_audit_org_entity_time;
DROP INDEX IF EXISTS ix_audit_org_action_time;
DROP INDEX IF EXISTS ix_audit_org_actor_time;

DROP INDEX IF EXISTS ix_po_org_issued_at;
DROP INDEX IF EXISTS ix_po_org_status_created;

CREATE INDEX IF NOT EXISTS ix_pr_requester ON purchase_requests (organization_id, requester_membership_id);
DROP INDEX IF EXISTS ix_pr_org_req_created;
DROP INDEX IF EXISTS ix_pr_org_status_created;
