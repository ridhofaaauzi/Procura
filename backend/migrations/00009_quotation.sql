-- +goose Up
-- Target composite FK agar quotation tidak bisa merujuk revision/item milik PR atau tenant lain (PRD 7.2).
ALTER TABLE pr_revisions ADD CONSTRAINT pr_revisions_org_pr_id_key UNIQUE (organization_id, purchase_request_id, id);
ALTER TABLE pr_items     ADD CONSTRAINT pr_items_org_revision_id_key UNIQUE (organization_id, revision_id, id);

CREATE TABLE quotations (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id     uuid NOT NULL,
  purchase_request_id uuid NOT NULL,
  revision_id         uuid NOT NULL,
  vendor_id           uuid NOT NULL,
  reference_no        text CHECK (char_length(reference_no) <= 100),
  valid_until         date,
  notes               text CHECK (char_length(notes) <= 2000),
  status              text NOT NULL DEFAULT 'received' CHECK (status IN ('received','selected','withdrawn')),
  selection_reason    text,
  selected_at         timestamptz,
  selected_by         uuid,
  created_by          uuid NOT NULL,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'selected') = (selected_at IS NOT NULL)),
  UNIQUE (organization_id, id),
  UNIQUE (organization_id, id, revision_id),
  FOREIGN KEY (organization_id, purchase_request_id, revision_id) REFERENCES pr_revisions (organization_id, purchase_request_id, id),
  FOREIGN KEY (organization_id, vendor_id)   REFERENCES vendors (organization_id, id),
  FOREIGN KEY (organization_id, created_by)  REFERENCES memberships (organization_id, id),
  FOREIGN KEY (organization_id, selected_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_quotations_pr ON quotations (organization_id, purchase_request_id, created_at DESC);
CREATE INDEX ix_quotations_vendor ON quotations (organization_id, vendor_id);
-- Satu quotation terpilih per revision; satu quotation hidup per vendor per revision.
CREATE UNIQUE INDEX uq_quotation_selected ON quotations (revision_id) WHERE status = 'selected';
CREATE UNIQUE INDEX uq_quotation_vendor_live ON quotations (revision_id, vendor_id) WHERE status <> 'withdrawn';

CREATE TABLE quotation_items (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  quotation_id    uuid NOT NULL,
  revision_id     uuid NOT NULL,
  pr_item_id      uuid NOT NULL,
  unit_price      numeric(18,2) NOT NULL CHECK (unit_price >= 0),
  notes           text CHECK (char_length(notes) <= 1000),
  UNIQUE (quotation_id, pr_item_id),
  FOREIGN KEY (organization_id, quotation_id, revision_id) REFERENCES quotations (organization_id, id, revision_id),
  FOREIGN KEY (organization_id, revision_id, pr_item_id)   REFERENCES pr_items (organization_id, revision_id, id)
);

-- +goose Down
DROP TABLE quotation_items;
DROP TABLE quotations;
ALTER TABLE pr_items DROP CONSTRAINT pr_items_org_revision_id_key;
ALTER TABLE pr_revisions DROP CONSTRAINT pr_revisions_org_pr_id_key;
