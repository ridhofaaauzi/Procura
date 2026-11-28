-- +goose Up
-- Departemen dan vendor (PRD FR-ORG-06, FR-VEN-01/02). Relasi tenant-sensitive memakai composite FK (PRD 7.2).
CREATE TABLE departments (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id       uuid NOT NULL REFERENCES organizations(id),
  code                  citext NOT NULL CHECK (char_length(code) BETWEEN 1 AND 32),
  name                  text   NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
  manager_membership_id uuid,
  status                text   NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, code),
  UNIQUE (organization_id, id),
  FOREIGN KEY (organization_id, manager_membership_id) REFERENCES memberships (organization_id, id)
);

CREATE TABLE department_members (
  organization_id uuid NOT NULL,
  department_id   uuid NOT NULL,
  membership_id   uuid NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (department_id, membership_id),
  FOREIGN KEY (organization_id, department_id) REFERENCES departments (organization_id, id),
  FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_department_members_membership ON department_members (membership_id);

CREATE TABLE vendors (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  code            citext NOT NULL CHECK (char_length(code) BETWEEN 1 AND 32),
  name            text   NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
  tax_id          text,
  contact_name    text,
  email           citext,
  phone           text,
  address         text,
  notes           text,
  status          text   NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive','blocked')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, code),
  UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX uq_vendors_tax_id ON vendors (organization_id, tax_id) WHERE tax_id IS NOT NULL;

-- +goose Down
DROP TABLE vendors;
DROP TABLE department_members;
DROP TABLE departments;
