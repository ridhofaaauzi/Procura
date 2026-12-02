# Draft Skema Identity (untuk ditinjau, belum menjadi migration)

Sumber: PRD_Procura.md bagian 3, 5.1, 5.2, 7.2. Cakupan: tahap Identity. Tabel permission, role_permissions, dan override grant/deny dikerjakan di tahap Authorization.

## Keputusan desain (mohon dikonfirmasi)
| # | Keputusan | Alasan |
|---|---|---|
| D1 | Primary key `uuid` (`gen_random_uuid()`) | Aman untuk ID di URL, sulit ditebak (AC-03) |
| D2 | Email `citext`, unik global | Satu akun bisa punya banyak membership (FR-ORG-03) |
| D3 | Password: argon2id, disimpan di `users.password_hash` | Standar hashing (PRD 8.2) |
| D4 | Refresh token disimpan **ter-hash** (SHA-256), bisa dicabut | Logout dan invalidasi sesi (FR-AUTH-02) |
| D5 | `memberships` punya `UNIQUE (organization_id, id)` | Target composite FK untuk tabel tenant lain (PRD 7.2) |
| D6 | Role bersifat per organisasi (`roles.organization_id`), role sistem di-seed saat organisasi dibuat | Role berlaku dalam konteks organisasi (PRD 3.2) |
| D7 | Status memakai `text` + `CHECK`, bukan enum Postgres | Status final masih TBD-11, CHECK mudah diubah lewat migration |
| D8 | Hard delete tidak dipakai; pakai `status` | Jejak audit dan histori |
| D9 | Platform Super Admin: kolom `users.is_platform_admin` | Akses lintas tenant terbatas, di luar membership |

## Tabel

```sql
CREATE TABLE users (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email          citext NOT NULL UNIQUE,
  password_hash  text   NOT NULL,
  full_name      text   NOT NULL,
  status         text   NOT NULL DEFAULT 'active'
                 CHECK (status IN ('active','suspended')),
  is_platform_admin boolean NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE organizations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name        text NOT NULL,
  slug        citext NOT NULL UNIQUE,
  status      text NOT NULL DEFAULT 'active'
              CHECK (status IN ('active','suspended')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE roles (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  code            text NOT NULL,   -- owner, admin, requester, dept_manager, procurement, finance
  name            text NOT NULL,
  is_system       boolean NOT NULL DEFAULT false,
  UNIQUE (organization_id, code),
  UNIQUE (organization_id, id)
);

CREATE TABLE memberships (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  user_id         uuid NOT NULL REFERENCES users(id),
  role_id         uuid NOT NULL,
  status          text NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active','suspended','removed')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, user_id),
  UNIQUE (organization_id, id),                       -- D5
  FOREIGN KEY (organization_id, role_id)              -- tenant-safe
    REFERENCES roles (organization_id, id)
);

CREATE TABLE invitations (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  email           citext NOT NULL,
  role_id         uuid NOT NULL,
  token_hash      text NOT NULL UNIQUE,               -- token asli hanya dikirim via email
  status          text NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending','accepted','revoked','expired')),
  invited_by      uuid NOT NULL,                      -- membership id
  expires_at      timestamptz NOT NULL,               -- masa berlaku: TBD, usulan 7 hari
  created_at      timestamptz NOT NULL DEFAULT now(),
  accepted_at     timestamptz,
  FOREIGN KEY (organization_id, role_id)    REFERENCES roles (organization_id, id),
  FOREIGN KEY (organization_id, invited_by) REFERENCES memberships (organization_id, id)
);
-- Satu undangan pending per email per organisasi
CREATE UNIQUE INDEX uq_invitations_pending
  ON invitations (organization_id, email) WHERE status = 'pending';

CREATE TABLE refresh_tokens (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users(id),
  token_hash  text NOT NULL UNIQUE,
  expires_at  timestamptz NOT NULL,
  revoked_at  timestamptz,
  replaced_by uuid REFERENCES refresh_tokens(id),     -- rotasi token
  created_at  timestamptz NOT NULL DEFAULT now(),
  user_agent  text,
  ip          inet
);
CREATE INDEX ix_refresh_tokens_user ON refresh_tokens (user_id) WHERE revoked_at IS NULL;
```

## Alur penting
- **Register + buat organisasi (FR-ORG-01):** satu transaksi: insert user, organization, seed 6 role sistem, membership dengan role `owner`.
- **Login:** verifikasi password, lalu keluarkan access token (JWT, usulan 15 menit) dan refresh token (usulan 30 hari, rotasi tiap dipakai).
- **Organisasi aktif (FR-AUTH-05):** klaim `org_id` di access token. Ganti organisasi menerbitkan token baru setelah backend memvalidasi membership berstatus `active`.
- **Accept invitation:** akun yang sudah ada mendapat membership baru tanpa akun duplikat (PRD 3.3).

## Belum ditetapkan (ditandai TBD di PRD)
- Masa berlaku invitation dan status lengkapnya (usulan di atas: 7 hari, 4 status).
- Kebijakan password (panjang minimum, reset password, verifikasi email) tidak ada di PRD. Usulan MVP: minimal 10 karakter, reset dan verifikasi email ditunda.
- Kolom profil organisasi (FR-ORG-05) selain `name`/`slug`.
