-- +goose Up
-- Hardening autentikasi:
-- 1. Token reset password sekali pakai (hash SHA-256, expiry singkat).
-- 2. MFA TOTP (RFC 6238) + recovery codes ter-hash untuk users dan platform_admins.

CREATE TABLE password_reset_tokens (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash text NOT NULL UNIQUE CHECK (char_length(token_hash) = 64),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  request_ip inet,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ix_password_reset_tokens_user ON password_reset_tokens (user_id, created_at DESC);

ALTER TABLE users
  ADD COLUMN totp_secret          text,
  ADD COLUMN totp_enabled         boolean NOT NULL DEFAULT false,
  ADD COLUMN totp_enabled_at      timestamptz,
  ADD COLUMN recovery_code_hashes text[] NOT NULL DEFAULT '{}'::text[];

ALTER TABLE platform_admins
  ADD COLUMN totp_secret          text,
  ADD COLUMN totp_enabled         boolean NOT NULL DEFAULT false,
  ADD COLUMN totp_enabled_at      timestamptz,
  ADD COLUMN recovery_code_hashes text[] NOT NULL DEFAULT '{}'::text[];

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_app') THEN
    REVOKE TRUNCATE ON password_reset_tokens FROM procura_app;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE platform_admins
  DROP COLUMN IF EXISTS recovery_code_hashes,
  DROP COLUMN IF EXISTS totp_enabled_at,
  DROP COLUMN IF EXISTS totp_enabled,
  DROP COLUMN IF EXISTS totp_secret;

ALTER TABLE users
  DROP COLUMN IF EXISTS recovery_code_hashes,
  DROP COLUMN IF EXISTS totp_enabled_at,
  DROP COLUMN IF EXISTS totp_enabled,
  DROP COLUMN IF EXISTS totp_secret;

DROP TABLE IF EXISTS password_reset_tokens;
