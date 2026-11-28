-- +goose Up
-- Penomoran dokumen per organisasi per tahun (TBD-08); dipakai PR dan nanti PO.
CREATE TABLE document_counters (
  organization_id uuid NOT NULL REFERENCES organizations(id),
  doc_type        text NOT NULL CHECK (doc_type IN ('PR','PO')),
  year            integer NOT NULL,
  last_value      integer NOT NULL DEFAULT 0,
  PRIMARY KEY (organization_id, doc_type, year)
);

CREATE TABLE purchase_requests (
  id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id        uuid NOT NULL REFERENCES organizations(id),
  department_id          uuid NOT NULL,
  requester_membership_id uuid NOT NULL,
  number                 text,                         -- diberikan saat submit pertama
  status                 text NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft','in_approval','approved','rejected','cancelled')),
  current_revision_no    integer NOT NULL DEFAULT 1 CHECK (current_revision_no >= 1),
  submitted_at           timestamptz,                  -- submit pertama
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, id),
  UNIQUE (organization_id, number),
  FOREIGN KEY (organization_id, department_id)          REFERENCES departments (organization_id, id),
  FOREIGN KEY (organization_id, requester_membership_id) REFERENCES memberships (organization_id, id),
  CONSTRAINT pr_number_after_submit CHECK (status = 'draft' OR number IS NOT NULL OR status = 'cancelled')
);
CREATE INDEX ix_pr_org_created ON purchase_requests (organization_id, created_at DESC, id DESC);
CREATE INDEX ix_pr_requester ON purchase_requests (organization_id, requester_membership_id);
CREATE INDEX ix_pr_department ON purchase_requests (organization_id, department_id);

CREATE TABLE pr_revisions (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id     uuid NOT NULL,
  purchase_request_id uuid NOT NULL,
  revision_no         integer NOT NULL CHECK (revision_no >= 1),
  title               text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
  justification       text,
  needed_by           date,
  submitted_at        timestamptz,                     -- terisi = revision dibekukan
  created_at          timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, id),
  UNIQUE (organization_id, purchase_request_id, revision_no),
  FOREIGN KEY (organization_id, purchase_request_id) REFERENCES purchase_requests (organization_id, id)
);

CREATE TABLE pr_items (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  revision_id     uuid NOT NULL,
  line_no         integer NOT NULL CHECK (line_no >= 1),
  description     text NOT NULL CHECK (char_length(description) BETWEEN 1 AND 500),
  quantity        numeric(18,3) NOT NULL CHECK (quantity > 0),
  unit            text NOT NULL CHECK (char_length(unit) BETWEEN 1 AND 32),
  unit_price      numeric(18,2) NOT NULL CHECK (unit_price >= 0),   -- estimasi
  notes           text,
  UNIQUE (organization_id, id),
  UNIQUE (revision_id, line_no),
  FOREIGN KEY (organization_id, revision_id) REFERENCES pr_revisions (organization_id, id)
);

-- Revision yang sudah disubmit tidak boleh berubah (FR-AUD-03, PRD 7.2).
-- +goose StatementBegin
CREATE FUNCTION pr_revision_frozen() RETURNS trigger AS $$
BEGIN
  IF OLD.submitted_at IS NOT NULL THEN
    RAISE EXCEPTION 'pr_revisions yang sudah disubmit bersifat immutable';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pr_item_frozen() RETURNS trigger AS $$
DECLARE rev uuid;
BEGIN
  IF TG_OP = 'DELETE' THEN rev := OLD.revision_id; ELSE rev := NEW.revision_id; END IF;
  IF EXISTS (SELECT 1 FROM pr_revisions WHERE id = rev AND submitted_at IS NOT NULL) THEN
    RAISE EXCEPTION 'item dari revision yang sudah disubmit bersifat immutable';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER pr_revisions_frozen BEFORE UPDATE OR DELETE ON pr_revisions
  FOR EACH ROW EXECUTE FUNCTION pr_revision_frozen();
CREATE TRIGGER pr_items_frozen BEFORE INSERT OR UPDATE OR DELETE ON pr_items
  FOR EACH ROW EXECUTE FUNCTION pr_item_frozen();

-- +goose Down
DROP TABLE pr_items;
DROP TABLE pr_revisions;
DROP TABLE purchase_requests;
DROP FUNCTION pr_item_frozen();
DROP FUNCTION pr_revision_frozen();
DROP TABLE document_counters;
