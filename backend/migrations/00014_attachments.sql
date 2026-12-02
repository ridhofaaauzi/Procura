-- +goose Up
-- Lampiran dokumen (TBD-09): melekat pada Purchase Request, Quotation, atau Purchase Order.
-- Batas 10 MB per berkas dan maksimal 10 berkas per dokumen (dijaga di transaksi service dengan lock baris dokumen induk).
-- Tipe yang diizinkan hanya PDF, JPG, dan PNG (diverifikasi dari isi berkas/magic bytes, bukan ekstensi).
CREATE TABLE attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    entity_type TEXT NOT NULL CHECK (entity_type IN ('purchase_request', 'quotation', 'purchase_order')),
    entity_id UUID NOT NULL,
    file_name TEXT NOT NULL CHECK (length(file_name) BETWEEN 1 AND 255),
    content_type TEXT NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 10485760),
    sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
    storage_key TEXT NOT NULL UNIQUE,
    uploaded_by_membership_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT attachments_uploader_fk FOREIGN KEY (organization_id, uploaded_by_membership_id)
        REFERENCES memberships(organization_id, id)
);

CREATE INDEX idx_attachments_entity
    ON attachments (organization_id, entity_type, entity_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS attachments;
