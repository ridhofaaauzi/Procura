-- +goose Up
-- ---------- ledger budget: konsumsi oleh dokumen (PO) dan pengembaliannya ----------
ALTER TABLE budget_transactions DROP CONSTRAINT budget_transactions_type_check;
ALTER TABLE budget_transactions ADD CONSTRAINT budget_transactions_type_check
  CHECK (type IN ('reserve','release','consume','restore'));
ALTER TABLE budget_transactions ADD COLUMN document_type text, ADD COLUMN document_id uuid;
ALTER TABLE budget_transactions ADD CONSTRAINT budget_transactions_document_check
  CHECK ((document_type IS NULL) = (document_id IS NULL));
CREATE INDEX ix_budget_tx_document ON budget_transactions (organization_id, document_type, document_id)
  WHERE document_id IS NOT NULL;

-- ---------- target composite FK untuk PO ----------
ALTER TABLE quotations ADD CONSTRAINT quotations_org_id_vendor_key UNIQUE (organization_id, id, vendor_id);

-- ---------- Purchase Order ----------
CREATE TABLE purchase_orders (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id     uuid NOT NULL,
  purchase_request_id uuid NOT NULL,
  revision_id         uuid NOT NULL,
  vendor_id           uuid NOT NULL,
  quotation_id        uuid,
  number              text,                              -- diberikan saat issue (TBD-08)
  status              text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','issued','cancelled')),
  expected_delivery   date,
  notes               text CHECK (char_length(notes) <= 2000),
  cancel_reason       text,
  created_by          uuid NOT NULL,
  issued_by           uuid,
  issued_at           timestamptz,
  cancelled_by        uuid,
  cancelled_at        timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CHECK (status <> 'issued' OR (number IS NOT NULL AND issued_at IS NOT NULL)),
  CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL)),
  UNIQUE (organization_id, id),
  UNIQUE (organization_id, id, revision_id),
  UNIQUE (organization_id, number),
  FOREIGN KEY (organization_id, purchase_request_id, revision_id) REFERENCES pr_revisions (organization_id, purchase_request_id, id),
  FOREIGN KEY (organization_id, vendor_id) REFERENCES vendors (organization_id, id),
  -- quotation rujukan harus milik revision dan vendor yang sama
  FOREIGN KEY (organization_id, quotation_id, revision_id) REFERENCES quotations (organization_id, id, revision_id),
  FOREIGN KEY (organization_id, quotation_id, vendor_id)   REFERENCES quotations (organization_id, id, vendor_id),
  FOREIGN KEY (organization_id, created_by)   REFERENCES memberships (organization_id, id),
  FOREIGN KEY (organization_id, issued_by)    REFERENCES memberships (organization_id, id),
  FOREIGN KEY (organization_id, cancelled_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_po_pr ON purchase_orders (organization_id, purchase_request_id, created_at DESC);
CREATE INDEX ix_po_vendor ON purchase_orders (organization_id, vendor_id);
CREATE INDEX ix_po_org_created ON purchase_orders (organization_id, created_at DESC, id DESC);

CREATE TABLE po_items (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id   uuid NOT NULL,
  purchase_order_id uuid NOT NULL,
  revision_id       uuid NOT NULL,
  pr_item_id        uuid NOT NULL,
  line_no           integer NOT NULL CHECK (line_no >= 1),
  quantity          numeric(18,3) NOT NULL CHECK (quantity > 0),
  unit_price        numeric(18,2) NOT NULL CHECK (unit_price >= 0),
  notes             text CHECK (char_length(notes) <= 1000),
  UNIQUE (purchase_order_id, line_no),
  UNIQUE (purchase_order_id, pr_item_id),
  FOREIGN KEY (organization_id, purchase_order_id, revision_id) REFERENCES purchase_orders (organization_id, id, revision_id),
  FOREIGN KEY (organization_id, revision_id, pr_item_id)        REFERENCES pr_items (organization_id, revision_id, id)
);
CREATE INDEX ix_po_items_pr_item ON po_items (pr_item_id);

-- PO tidak pernah dihapus; PO yang sudah terbit hanya boleh berubah menjadi cancelled; cancelled final.
-- +goose StatementBegin
CREATE FUNCTION purchase_order_guard() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'purchase_orders tidak boleh dihapus';
  END IF;
  IF OLD.status = 'cancelled' THEN
    RAISE EXCEPTION 'purchase_orders yang dibatalkan bersifat immutable';
  END IF;
  IF OLD.status = 'issued' AND (
       NEW.status NOT IN ('issued','cancelled')
    OR NEW.number IS DISTINCT FROM OLD.number
    OR NEW.vendor_id <> OLD.vendor_id
    OR NEW.revision_id <> OLD.revision_id
    OR NEW.purchase_request_id <> OLD.purchase_request_id
    OR NEW.quotation_id IS DISTINCT FROM OLD.quotation_id
    OR NEW.expected_delivery IS DISTINCT FROM OLD.expected_delivery
    OR NEW.notes IS DISTINCT FROM OLD.notes) THEN
    RAISE EXCEPTION 'purchase_orders yang sudah terbit hanya dapat dibatalkan';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Item hanya berubah selagi PO draft.
-- +goose StatementBegin
CREATE FUNCTION po_item_frozen() RETURNS trigger AS $$
DECLARE po uuid;
BEGIN
  IF TG_OP = 'DELETE' THEN po := OLD.purchase_order_id; ELSE po := NEW.purchase_order_id; END IF;
  IF EXISTS (SELECT 1 FROM purchase_orders WHERE id = po AND status <> 'draft') THEN
    RAISE EXCEPTION 'item PO yang sudah terbit atau dibatalkan bersifat immutable';
  END IF;
  IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Pagar kuantitas kumulatif (FR-PO-04): total kuantitas PO non-cancelled per item PR tidak boleh melebihi kuantitas PR.
-- Serialisasi antar-transaksi dijamin aplikasi (lock baris PR); trigger ini mencegah pelanggaran lewat jalur lain.
-- +goose StatementBegin
CREATE FUNCTION po_item_cumulative() RETURNS trigger AS $$
DECLARE ordered numeric; allowed numeric;
BEGIN
  SELECT COALESCE(SUM(pi.quantity), 0) INTO ordered FROM po_items pi
    JOIN purchase_orders po ON po.organization_id = pi.organization_id AND po.id = pi.purchase_order_id
    WHERE pi.pr_item_id = NEW.pr_item_id AND po.status <> 'cancelled';
  SELECT quantity INTO allowed FROM pr_items WHERE id = NEW.pr_item_id;
  IF ordered > allowed THEN
    RAISE EXCEPTION 'kuantitas kumulatif PO (%) melebihi kuantitas PR (%)', ordered, allowed;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER purchase_orders_guard BEFORE UPDATE OR DELETE ON purchase_orders
  FOR EACH ROW EXECUTE FUNCTION purchase_order_guard();
CREATE TRIGGER po_items_frozen BEFORE INSERT OR UPDATE OR DELETE ON po_items
  FOR EACH ROW EXECUTE FUNCTION po_item_frozen();
CREATE TRIGGER po_items_cumulative AFTER INSERT OR UPDATE ON po_items
  FOR EACH ROW EXECUTE FUNCTION po_item_cumulative();

-- +goose Down
DROP TABLE po_items;
DROP TABLE purchase_orders;
DROP FUNCTION po_item_cumulative();
DROP FUNCTION po_item_frozen();
DROP FUNCTION purchase_order_guard();
ALTER TABLE quotations DROP CONSTRAINT quotations_org_id_vendor_key;
DROP INDEX ix_budget_tx_document;
ALTER TABLE budget_transactions DROP CONSTRAINT budget_transactions_document_check;
ALTER TABLE budget_transactions DROP COLUMN document_type, DROP COLUMN document_id;
ALTER TABLE budget_transactions DROP CONSTRAINT budget_transactions_type_check;
ALTER TABLE budget_transactions ADD CONSTRAINT budget_transactions_type_check CHECK (type IN ('reserve','release','consume'));
