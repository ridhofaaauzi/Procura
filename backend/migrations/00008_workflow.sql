-- +goose Up
-- Permission baru untuk konfigurasi workflow; owner dan admin (template + backfill organisasi yang sudah ada).
INSERT INTO permissions (code, description) VALUES ('workflow.manage', 'Mengelola workflow approval');
INSERT INTO role_template_permissions (role_code, permission_code) VALUES
  ('owner','workflow.manage'), ('admin','workflow.manage');
INSERT INTO role_permissions (organization_id, role_id, permission_code)
SELECT r.organization_id, r.id, 'workflow.manage' FROM roles r WHERE r.is_system AND r.code IN ('owner','admin');

-- ---------- konfigurasi ----------
CREATE TABLE workflows (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  department_id   uuid,                                   -- NULL = default organisasi
  version         integer NOT NULL DEFAULT 1,
  updated_by      uuid,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, id),
  FOREIGN KEY (organization_id, department_id) REFERENCES departments (organization_id, id),
  FOREIGN KEY (organization_id, updated_by)    REFERENCES memberships (organization_id, id)
);
CREATE UNIQUE INDEX uq_workflows_department ON workflows (organization_id, department_id) WHERE department_id IS NOT NULL;
CREATE UNIQUE INDEX uq_workflows_default ON workflows (organization_id) WHERE department_id IS NULL;

CREATE TABLE workflow_stages (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  workflow_id     uuid NOT NULL,
  stage_no        integer NOT NULL CHECK (stage_no >= 1),
  name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
  UNIQUE (organization_id, id),
  UNIQUE (workflow_id, stage_no),
  FOREIGN KEY (organization_id, workflow_id) REFERENCES workflows (organization_id, id) ON DELETE CASCADE
);

CREATE TABLE workflow_stage_approvers (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  stage_id        uuid NOT NULL,
  approver_type   text NOT NULL CHECK (approver_type IN ('membership','department_manager')),
  membership_id   uuid,
  CHECK ((approver_type = 'membership') = (membership_id IS NOT NULL)),
  FOREIGN KEY (organization_id, stage_id)      REFERENCES workflow_stages (organization_id, id) ON DELETE CASCADE,
  FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id)
);
CREATE UNIQUE INDEX uq_wsa_membership ON workflow_stage_approvers (stage_id, membership_id) WHERE membership_id IS NOT NULL;
CREATE UNIQUE INDEX uq_wsa_manager ON workflow_stage_approvers (stage_id) WHERE approver_type = 'department_manager';

-- ---------- approval cycle (snapshot + keputusan) ----------
CREATE TABLE approval_cycles (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id     uuid NOT NULL,
  purchase_request_id uuid NOT NULL,
  revision_id         uuid NOT NULL,
  cycle_no            integer NOT NULL CHECK (cycle_no >= 1),
  workflow_id         uuid,                               -- asal snapshot; tanpa FK karena workflow dapat diganti
  workflow_version    integer,
  fiscal_year         integer NOT NULL,
  status              text NOT NULL DEFAULT 'in_progress'
                      CHECK (status IN ('in_progress','approved','rejected','cancelled')),
  current_stage_no    integer,
  started_by          uuid,
  started_at          timestamptz NOT NULL DEFAULT now(),
  completed_at        timestamptz,
  UNIQUE (organization_id, id),
  UNIQUE (organization_id, purchase_request_id, cycle_no),
  UNIQUE (organization_id, revision_id),
  FOREIGN KEY (organization_id, purchase_request_id) REFERENCES purchase_requests (organization_id, id),
  FOREIGN KEY (organization_id, revision_id)         REFERENCES pr_revisions (organization_id, id),
  FOREIGN KEY (organization_id, started_by)          REFERENCES memberships (organization_id, id)
);
-- Hanya satu cycle berjalan per PR.
CREATE UNIQUE INDEX uq_cycle_in_progress ON approval_cycles (purchase_request_id) WHERE status = 'in_progress';

CREATE TABLE approval_cycle_stages (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  cycle_id        uuid NOT NULL,
  stage_no        integer NOT NULL,
  name            text NOT NULL,
  status          text NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending','active','approved','rejected','skipped','cancelled')),
  UNIQUE (organization_id, id),
  UNIQUE (cycle_id, stage_no),
  FOREIGN KEY (organization_id, cycle_id) REFERENCES approval_cycles (organization_id, id)
);

CREATE TABLE approval_tasks (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  cycle_id        uuid NOT NULL,
  stage_id        uuid NOT NULL,
  membership_id   uuid NOT NULL,
  source          text NOT NULL CHECK (source IN ('membership','department_manager')),
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled')),
  comment         text,
  decided_at      timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (stage_id, membership_id),
  FOREIGN KEY (organization_id, cycle_id)      REFERENCES approval_cycles (organization_id, id),
  FOREIGN KEY (organization_id, stage_id)      REFERENCES approval_cycle_stages (organization_id, id),
  FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_tasks_membership_pending ON approval_tasks (membership_id) WHERE status = 'pending';
CREATE INDEX ix_tasks_cycle ON approval_tasks (cycle_id);

-- Keputusan tidak boleh diubah atau dihapus (FR-APR-06/07, FR-AUD-03).
-- +goose StatementBegin
CREATE FUNCTION approval_task_final() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'approval_tasks tidak boleh dihapus';
  END IF;
  IF OLD.status <> 'pending' THEN
    RAISE EXCEPTION 'approval_tasks yang sudah diputuskan bersifat immutable';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER approval_tasks_final BEFORE UPDATE OR DELETE ON approval_tasks
  FOR EACH ROW EXECUTE FUNCTION approval_task_final();

-- +goose Down
DROP TABLE approval_tasks;
DROP FUNCTION approval_task_final();
DROP TABLE approval_cycle_stages;
DROP TABLE approval_cycles;
DROP TABLE workflow_stage_approvers;
DROP TABLE workflow_stages;
DROP TABLE workflows;
DELETE FROM membership_permission_overrides WHERE permission_code = 'workflow.manage';
DELETE FROM role_permissions WHERE permission_code = 'workflow.manage';
DELETE FROM role_template_permissions WHERE permission_code = 'workflow.manage';
DELETE FROM permissions WHERE code = 'workflow.manage';
