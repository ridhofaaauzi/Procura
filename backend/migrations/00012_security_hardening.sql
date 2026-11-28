-- +goose Up
-- Penguncian akun sementara setelah login gagal berturut-turut (tahan lintas instance karena disimpan di database).
ALTER TABLE users
  ADD COLUMN failed_login_count integer NOT NULL DEFAULT 0 CHECK (failed_login_count >= 0),
  ADD COLUMN locked_until timestamptz;

-- Outbox email umum untuk penerima yang belum punya membership (mis. undangan). Berbagi worker dan aturan retry
-- dengan notification_deliveries. Isi (termasuk token undangan) hanya dibaca worker pengirim.
CREATE TABLE outbound_emails (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid REFERENCES organizations(id),
  purpose         text NOT NULL CHECK (char_length(purpose) BETWEEN 1 AND 50),   -- mis. invitation
  entity_type     text,
  entity_id       uuid,
  to_email        citext NOT NULL,
  subject         text NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 300),
  body            text NOT NULL CHECK (char_length(body) <= 8000),
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','sending','sent','failed','dead')),
  attempts        integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  locked_until    timestamptz,
  last_error      text,
  sent_at         timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_outbound_due ON outbound_emails (next_attempt_at) WHERE status IN ('pending','failed');
CREATE INDEX ix_outbound_stuck ON outbound_emails (locked_until) WHERE status = 'sending';
CREATE INDEX ix_outbound_entity ON outbound_emails (entity_type, entity_id);

-- +goose Down
DROP TABLE outbound_emails;
ALTER TABLE users DROP COLUMN failed_login_count, DROP COLUMN locked_until;
