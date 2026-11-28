# Procura

Procurement Management Platform (B2B multi-tenant). Kebutuhan produk: [PRD_Procura.md](PRD_Procura.md).

## Stack
Go (chi, pgx, goose) · PostgreSQL 16 · React + TypeScript (Vite)

## Struktur
- `backend/` — API Go, modular monolith (`internal/modules/<domain>`), `migrations/`
- `frontend/` — React SPA
- `docker-compose.yml` — PostgreSQL lokal

## Menjalankan lokal
```powershell
docker compose up -d db
Copy-Item .env.example .env
cd backend
$env:DATABASE_URL = "postgres://procura:procura_dev@localhost:5433/procura?sslmode=disable"
go run ./cmd/migrate up
go run ./cmd/api
```
Frontend: `cd frontend; npm install; npm run dev`

## API Identity (`/api/v1`)
| Method | Path | Auth | Fungsi |
|---|---|---|---|
| POST | `/auth/register` | - | Buat user + organisasi (role owner) |
| POST | `/auth/login` | - | Login; `organization_id` opsional |
| POST | `/auth/refresh` | - | Rotasi refresh token |
| POST | `/auth/switch-org` | - | Pindah organisasi aktif (butuh `refresh_token`) |
| POST | `/auth/logout` | - | Cabut refresh token |
| GET | `/me` | Bearer | Profil dan daftar membership |
| POST | `/invitations` | Bearer (owner/admin) | Buat undangan |
| POST | `/invitations/accept` | opsional | Terima undangan |

## API Authorization (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/me/permissions` | - (permission efektif sendiri) |
| GET | `/permissions` | `member.read` |
| GET | `/roles` | `member.read` |
| PUT | `/roles/{id}/permissions` | `role.manage` |
| GET | `/members`, `/members/{id}/permissions` | `member.read` |
| PUT | `/members/{id}/role` | `member.manage` |
| PUT/DELETE | `/members/{id}/overrides/{permission}` | `member.manage` (body PUT: `{"effect":"grant"\|"deny"}`) |

Aturan: `efektif = (role ∪ grant) − deny` (deny menang, TBD-01). Owner selalu penuh dan tidak bisa diubah/di-deny.
Pemanggil hanya boleh memberi permission yang ia miliki (anti eskalasi).

## Audit Trail (`GET /api/v1/audit-logs`, permission `audit.read`)
Filter: `action`, `entity_type`, `entity_id`, `actor_user_id`, `from`, `to` (RFC3339); pagination: `limit` (maks 100) dan `cursor` (dari `next_cursor`).
Tabel `audit_logs` bersifat append-only (trigger menolak UPDATE, DELETE, TRUNCATE). Pencatatan dilakukan dalam transaksi yang sama dengan perubahan data; jika audit gagal, perubahan dibatalkan.
Event tercatat: `user.register`, `organization.create`, `auth.login`, `auth.login_failed`, `auth.logout`, `auth.switch_org`, `auth.refresh_reuse_detected`, `invitation.create`, `invitation.accept`, `membership.create`, `membership.role_change`, `role.permissions_update`, `permission.override_set`, `permission.override_remove`.
Modul baru wajib memanggil `audit.Record(ctx, tx, ...)` untuk aksi create, update, submit, approve, reject (FR-AUD-01).

## Departemen dan Vendor (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/departments`, `/departments/{id}` | `department.read` |
| POST | `/departments` | `department.manage` (body: `code`, `name`, `manager_membership_id` opsional) |
| PATCH | `/departments/{id}` | `department.manage` (`name`, `status`, `manager_membership_id`; `null` mengosongkan manajer) |
| PUT/DELETE | `/departments/{id}/members/{membershipID}` | `department.manage` |
| GET | `/vendors`, `/vendors/{id}` | `vendor.read` |
| POST | `/vendors` | `vendor.manage` (`code`, `name`; opsional `tax_id`, `contact_name`, `email`, `phone`, `address`, `notes`) |
| PATCH | `/vendors/{id}` | `vendor.manage` (string kosong mengosongkan field opsional) |

Daftar mendukung `status`, `q` (cari nama/kode, vendor juga NPWP), `limit` (maks 100), dan `cursor` (urut kode). Kode unik per organisasi tanpa membedakan huruf besar-kecil; NPWP vendor unik per organisasi bila diisi. Departemen dan vendor tidak dihapus, hanya dinonaktifkan (`inactive`; vendor juga `blocked`). Event audit: `department.create|update|member_add|member_remove`, `vendor.create|update`. Rancangan skema: [docs/schema-department-vendor-draft.md](docs/schema-department-vendor-draft.md).

Test integrasi memakai database terpisah (`TEST_DATABASE_URL`, lihat `.env.example`):
`docker exec procura-db-1 psql -U procura -d procura -c "CREATE DATABASE procura_test"`

## Status
Foundation, Identity, Authorization, Audit Trail, serta Departemen dan Vendor selesai. Berikutnya: budget dan PR (Procurement core, PRD bagian 11.1). Skema bisnis menunggu validasi Physical Database Schema; open question di PRD bagian 12.2 (TBD-01, 02, 08 sudah diputuskan, TBD-11 sebagian).
