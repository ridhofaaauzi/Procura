-- +goose Up
-- Notifikasi in-app per membership (FR-NOT-01/02) dan pengiriman eksternal lewat outbox (AC-14, NFR-07).
CREATE TABLE notifications (
  id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id         uuid NOT NULL,
  recipient_membership_id uuid NOT NULL,
  type                    text NOT NULL CHECK (char_length(type) BETWEEN 1 AND 100),   -- mis. approval.task_assigned
  title                   text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 300),
  body                    text NOT NULL DEFAULT '' CHECK (char_length(body) <= 4000),
  entity_type             text,
  entity_id               uuid,
  read_at                 timestamptz,
  created_at              timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, id),
  FOREIGN KEY (organization_id, recipient_membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_notifications_recipient ON notifications (organization_id, recipient_membership_id, created_at DESC, id DESC);
CREATE INDEX ix_notifications_unread ON notifications (recipient_membership_id) WHERE read_at IS NULL;

-- Isi notifikasi tidak berubah; hanya read_at yang boleh diisi (sekali) dan tidak boleh dihapus.
-- +goose StatementBegin
CREATE FUNCTION notifications_guard() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'notifications tidak boleh dihapus';
  END IF;
  IF NEW.organization_id <> OLD.organization_id OR NEW.recipient_membership_id <> OLD.recipient_membership_id
     OR NEW.type <> OLD.type OR NEW.title <> OLD.title OR NEW.body <> OLD.body
     OR NEW.entity_type IS DISTINCT FROM OLD.entity_type OR NEW.entity_id IS DISTINCT FROM OLD.entity_id
     OR NEW.created_at <> OLD.created_at THEN
    RAISE EXCEPTION 'isi notifications bersifat immutable';
  END IF;
  IF OLD.read_at IS NOT NULL AND NEW.read_at IS DISTINCT FROM OLD.read_at THEN
    RAISE EXCEPTION 'read_at tidak dapat diubah lagi';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER notifications_guard BEFORE UPDATE OR DELETE ON notifications
  FOR EACH ROW EXECUTE FUNCTION notifications_guard();

-- Outbox pengiriman. pending/failed menunggu next_attempt_at; sending dikunci worker (locked_until untuk pemulihan crash);
-- sent selesai; dead = melebihi batas percobaan (dapat dicoba ulang manual). last_error menyimpan jejak kegagalan.
CREATE TABLE notification_deliveries (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  notification_id uuid NOT NULL,
  channel         text NOT NULL CHECK (channel IN ('email')),
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','sending','sent','failed','dead')),
  attempts        integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  locked_until    timestamptz,
  last_error      text,
  sent_at         timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, id),
  UNIQUE (notification_id, channel),
  FOREIGN KEY (organization_id, notification_id) REFERENCES notifications (organization_id, id)
);
CREATE INDEX ix_deliveries_due ON notification_deliveries (next_attempt_at) WHERE status IN ('pending','failed');
CREATE INDEX ix_deliveries_stuck ON notification_deliveries (locked_until) WHERE status = 'sending';
CREATE INDEX ix_deliveries_org_status ON notification_deliveries (organization_id, status, created_at DESC);

-- +goose Down
DROP TABLE notification_deliveries;
DROP TABLE notifications;
DROP FUNCTION notifications_guard();
