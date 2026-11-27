-- +goose Up
-- Katalog permission global; role dan override bersifat per organisasi (PRD 3.2, FR-IAM-*).
CREATE TABLE permissions (
  code        text PRIMARY KEY,
  description text NOT NULL
);

INSERT INTO permissions (code, description) VALUES
  ('org.read',          'Melihat profil organisasi'),
  ('org.manage',        'Mengubah profil dan pengaturan organisasi'),
  ('member.read',       'Melihat anggota organisasi'),
  ('member.invite',     'Mengundang anggota baru'),
  ('member.manage',     'Mengubah role dan override permission anggota'),
  ('role.manage',       'Mengubah permission pada role'),
  ('department.read',   'Melihat departemen'),
  ('department.manage', 'Mengelola departemen'),
  ('vendor.read',       'Melihat vendor'),
  ('vendor.manage',     'Mengelola vendor'),
  ('quotation.read',    'Melihat quotation'),
  ('quotation.manage',  'Mencatat dan mengubah quotation'),
  ('pr.create',         'Membuat Purchase Request'),
  ('pr.read',           'Melihat PR milik sendiri'),
  ('pr.read_all',       'Melihat seluruh PR organisasi'),
  ('pr.approve',        'Menyetujui atau menolak PR'),
  ('budget.read',       'Melihat budget'),
  ('budget.manage',     'Mengelola budget'),
  ('po.read',           'Melihat Purchase Order'),
  ('po.manage',         'Membuat dan mengelola Purchase Order'),
  ('audit.read',        'Melihat audit trail');

-- Template default permission per role sistem; disalin ke organisasi baru dan di-backfill di bawah.
CREATE TABLE role_template_permissions (
  role_code       text NOT NULL,
  permission_code text NOT NULL REFERENCES permissions(code),
  PRIMARY KEY (role_code, permission_code)
);

INSERT INTO role_template_permissions (role_code, permission_code)
SELECT 'owner', code FROM permissions;

INSERT INTO role_template_permissions (role_code, permission_code) VALUES
  ('admin','org.read'),('admin','org.manage'),('admin','member.read'),('admin','member.invite'),
  ('admin','member.manage'),('admin','role.manage'),('admin','department.read'),('admin','department.manage'),
  ('admin','audit.read'),
  ('requester','org.read'),('requester','department.read'),('requester','pr.create'),
  ('requester','pr.read'),('requester','vendor.read'),
  ('dept_manager','org.read'),('dept_manager','department.read'),('dept_manager','member.read'),
  ('dept_manager','pr.read'),('dept_manager','pr.approve'),('dept_manager','budget.read'),
  ('procurement','org.read'),('procurement','department.read'),('procurement','vendor.read'),
  ('procurement','vendor.manage'),('procurement','quotation.read'),('procurement','quotation.manage'),
  ('procurement','pr.read'),('procurement','pr.read_all'),('procurement','po.read'),('procurement','po.manage'),
  ('finance','org.read'),('finance','department.read'),('finance','budget.read'),('finance','budget.manage'),
  ('finance','pr.read'),('finance','pr.read_all'),('finance','po.read'),('finance','audit.read');

CREATE TABLE role_permissions (
  organization_id uuid NOT NULL,
  role_id         uuid NOT NULL,
  permission_code text NOT NULL REFERENCES permissions(code),
  PRIMARY KEY (role_id, permission_code),
  FOREIGN KEY (organization_id, role_id) REFERENCES roles (organization_id, id) ON DELETE CASCADE
);

INSERT INTO role_permissions (organization_id, role_id, permission_code)
SELECT r.organization_id, r.id, t.permission_code
FROM roles r JOIN role_template_permissions t ON t.role_code = r.code
WHERE r.is_system;

-- Custom grant/deny per membership. Aturan: deny selalu menang atas grant dan role (TBD-01).
CREATE TABLE membership_permission_overrides (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  membership_id   uuid NOT NULL,
  permission_code text NOT NULL REFERENCES permissions(code),
  effect          text NOT NULL CHECK (effect IN ('grant','deny')),
  created_by      uuid NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (membership_id, permission_code),
  FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id),
  FOREIGN KEY (organization_id, created_by)    REFERENCES memberships (organization_id, id)
);

-- +goose Down
DROP TABLE membership_permission_overrides;
DROP TABLE role_permissions;
DROP TABLE role_template_permissions;
DROP TABLE permissions;
