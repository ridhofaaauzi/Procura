-- +goose Up
-- Goods Receipt Note (GRN / Penerimaan Barang) untuk Purchase Order berstatus issued.
-- Mendukung penerimaan parsial maupun penuh, validasi kuantitas kumulatif per item PO,
-- serta pembatalan (void) yang immutable untuk audit trail.

ALTER TABLE document_counters DROP CONSTRAINT document_counters_doc_type_check;
ALTER TABLE document_counters ADD CONSTRAINT document_counters_doc_type_check
  CHECK (doc_type IN ('PR','PO','GRN'));

CREATE TABLE goods_receipts (
  id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id      uuid NOT NULL,
  purchase_order_id    uuid NOT NULL,
  number               text NOT NULL,
  status               text NOT NULL DEFAULT 'recorded' CHECK (status IN ('recorded','voided')),
  received_date        date NOT NULL,
  delivery_note_number text CHECK (char_length(delivery_note_number) <= 120),
  notes                text CHECK (char_length(notes) <= 2000),
  void_reason          text CHECK (char_length(void_reason) <= 1000),
  received_by          uuid NOT NULL,
  voided_by            uuid,
  voided_at            timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'voided') = (voided_at IS NOT NULL)),
  UNIQUE (organization_id, id),
  UNIQUE (organization_id, number),
  FOREIGN KEY (organization_id, purchase_order_id) REFERENCES purchase_orders (organization_id, id),
  FOREIGN KEY (organization_id, received_by)       REFERENCES memberships (organization_id, id),
  FOREIGN KEY (organization_id, voided_by)         REFERENCES memberships (organization_id, id)
);

CREATE INDEX ix_grn_po ON goods_receipts (organization_id, purchase_order_id, created_at DESC);
CREATE INDEX ix_grn_org_created ON goods_receipts (organization_id, created_at DESC, id DESC);

CREATE TABLE goods_receipt_items (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id   uuid NOT NULL,
  goods_receipt_id  uuid NOT NULL,
  purchase_order_id uuid NOT NULL,
  po_item_id        uuid NOT NULL,
  quantity_received numeric(18,3) NOT NULL CHECK (quantity_received > 0),
  condition         text NOT NULL DEFAULT 'good' CHECK (condition IN ('good','damaged','partial')),
  notes             text CHECK (char_length(notes) <= 1000),
  UNIQUE (goods_receipt_id, po_item_id),
  FOREIGN KEY (organization_id, goods_receipt_id) REFERENCES goods_receipts (organization_id, id),
  FOREIGN KEY (po_item_id) REFERENCES po_items (id)
);

CREATE INDEX ix_grn_items_po_item ON goods_receipt_items (po_item_id);

-- Guard immutabilitas GRN: tidak boleh dihapus; hanya status recorded -> voided yang diizinkan.
-- +goose StatementBegin
CREATE FUNCTION goods_receipt_guard() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'goods_receipts tidak boleh dihapus';
  END IF;
  IF OLD.status = 'voided' THEN
    RAISE EXCEPTION 'goods_receipts yang sudah dibatalkan bersifat immutable';
  END IF;
  IF OLD.status = 'recorded' AND (
       NEW.status NOT IN ('recorded','voided')
    OR NEW.number <> OLD.number
    OR NEW.purchase_order_id <> OLD.purchase_order_id
    OR NEW.received_date <> OLD.received_date
    OR NEW.delivery_note_number IS DISTINCT FROM OLD.delivery_note_number
    OR NEW.notes IS DISTINCT FROM OLD.notes) THEN
    RAISE EXCEPTION 'goods_receipts yang sudah dicatat hanya dapat dibatalkan (void)';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Guard item GRN: append-only (tidak boleh diubah atau dihapus).
-- +goose StatementBegin
CREATE FUNCTION goods_receipt_item_immutable() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'goods_receipt_items bersifat append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Guard kuantitas kumulatif: total kuantitas diterima pada GRN aktif tidak boleh melebihi kuantitas PO.
-- +goose StatementBegin
CREATE FUNCTION goods_receipt_item_cumulative() RETURNS trigger AS $$
DECLARE received numeric; ordered numeric;
BEGIN
  SELECT COALESCE(SUM(gi.quantity_received), 0) INTO received
  FROM goods_receipt_items gi
  JOIN goods_receipts gr ON gr.organization_id = gi.organization_id AND gr.id = gi.goods_receipt_id
  WHERE gi.po_item_id = NEW.po_item_id AND gr.status = 'recorded';

  SELECT quantity INTO ordered FROM po_items WHERE id = NEW.po_item_id;
  IF received > ordered THEN
    RAISE EXCEPTION 'kuantitas kumulatif penerimaan (%) melebihi kuantitas PO (%)', received, ordered;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER goods_receipts_guard BEFORE UPDATE OR DELETE ON goods_receipts
  FOR EACH ROW EXECUTE FUNCTION goods_receipt_guard();

CREATE TRIGGER goods_receipt_items_immutable BEFORE UPDATE OR DELETE ON goods_receipt_items
  FOR EACH ROW EXECUTE FUNCTION goods_receipt_item_immutable();

CREATE TRIGGER goods_receipt_items_cumulative AFTER INSERT ON goods_receipt_items
  FOR EACH ROW EXECUTE FUNCTION goods_receipt_item_cumulative();

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_app') THEN
    REVOKE DELETE, TRUNCATE ON goods_receipts FROM procura_app;
    REVOKE UPDATE, DELETE, TRUNCATE ON goods_receipt_items FROM procura_app;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS goods_receipt_items;
DROP TABLE IF EXISTS goods_receipts;
DROP FUNCTION IF EXISTS goods_receipt_item_cumulative();
DROP FUNCTION IF EXISTS goods_receipt_item_immutable();
DROP FUNCTION IF EXISTS goods_receipt_guard();
ALTER TABLE document_counters DROP CONSTRAINT document_counters_doc_type_check;
ALTER TABLE document_counters ADD CONSTRAINT document_counters_doc_type_check
  CHECK (doc_type IN ('PR','PO'));
