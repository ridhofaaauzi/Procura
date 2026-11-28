# Draft Skema Departemen dan Vendor (untuk ditinjau, belum menjadi migration)

Sumber: PRD_Procura.md bagian 3, 5.2 (FR-ORG-06), 5.7 (FR-VEN-01/02), 7.2. Mengikuti konvensi migration 00002 s.d. 00004: uuid PK, `UNIQUE (organization_id, id)` sebagai target composite FK, status `text` + `CHECK`, tanpa hard delete, dan `audit.Record` di transaksi yang sama.

Permission sudah tersedia di migration 00003 dan tidak perlu diubah: `department.read`, `department.manage`, `vendor.read`, `vendor.manage`.

## Keputusan desain (mohon dikonfirmasi)
| # | Keputusan | Alasan |
|---|---|---|
| E1 | Departemen **datar** (tanpa parent/hierarki) | PRD hanya menyebut "departemen"; budget per departemen (FR-BUD-02) tidak butuh pohon. Hierarki bisa ditambah lewat kolom `parent_id` nanti |
| E2 | Keanggotaan departemen lewat tabel `department_members` (many-to-many) | PR menyimpan departemen pemilik (FR-PR-02); user bisa berada di lebih dari satu departemen. Alternatif: kolom `memberships.department_id` (satu departemen per anggota, lebih sederhana) |
| E3 | Manajer departemen = `departments.manager_membership_id` (satu orang, opsional) | Dipakai sebagai approver bila workflow menunjuknya; approver assignment sendiri dirancang di tahap Workflow |
| E4 | `code` unik per organisasi (`citext`), dipakai untuk impor dan tampilan | Nama bisa berubah, kode stabil |
| E5 | Status departemen: `active`, `inactive`. Status vendor: `active`, `inactive`, `blocked` | Status vendor lengkap masih TBD-11; CHECK mudah diubah. `blocked` mencegah vendor dipilih di quotation/PO tanpa menghapus histori |
| E6 | Vendor: `tax_id` (NPWP) opsional, unik per organisasi bila diisi | Mencegah vendor ganda tanpa memaksa data yang belum tentu ada |
| E7 | Kontak vendor disimpan sebagai kolom di `vendors` (satu kontak utama) | Cukup untuk MVP; tabel `vendor_contacts` ditunda |
| E8 | Nonaktif, bukan hapus | Departemen dan vendor akan dirujuk PR, budget, quotation, PO |

## Tabel

```sql
CREATE TABLE departments (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id       uuid NOT NULL REFERENCES organizations(id),
  code                  citext NOT NULL,
  name                  text   NOT NULL,
  manager_membership_id uuid,                                  -- E3
  status                text   NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, code),
  UNIQUE (organization_id, id),                                -- target composite FK (budget, PR)
  FOREIGN KEY (organization_id, manager_membership_id)
    REFERENCES memberships (organization_id, id)
);

CREATE TABLE department_members (                              -- E2
  organization_id uuid NOT NULL,
  department_id   uuid NOT NULL,
  membership_id   uuid NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (department_id, membership_id),
  FOREIGN KEY (organization_id, department_id) REFERENCES departments (organization_id, id),
  FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_department_members_membership ON department_members (membership_id);

CREATE TABLE vendors (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  code            citext NOT NULL,
  name            text   NOT NULL,
  tax_id          text,                                        -- E6
  contact_name    text,
  email           citext,
  phone           text,
  address         text,
  notes           text,
  status          text   NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive','blocked')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, code),
  UNIQUE (organization_id, id)                                 -- target composite FK (quotation, PO)
);
CREATE UNIQUE INDEX uq_vendors_tax_id ON vendors (organization_id, tax_id) WHERE tax_id IS NOT NULL;
```

Catatan integritas:
- Semua FK tenant-sensitive memakai pasangan `(organization_id, ...)`, sehingga departemen, manajer, dan anggota tidak bisa menyilang organisasi (PRD 7.2, AC-03).
- Tidak ada `ON DELETE CASCADE`; penghapusan tidak dipakai (E8).
- `updated_at` diperbarui di kode aplikasi, sama seperti tabel yang sudah ada.

## API (usulan, `/api/v1`, Bearer, organisasi aktif dari token)
| Method | Path | Permission | Fungsi |
|---|---|---|---|
| GET | `/departments` | `department.read` | Daftar; filter `status`, `q`; pagination cursor |
| POST | `/departments` | `department.manage` | Buat |
| GET | `/departments/{id}` | `department.read` | Detail beserta anggota |
| PATCH | `/departments/{id}` | `department.manage` | Ubah nama, manajer, status |
| PUT/DELETE | `/departments/{id}/members/{membership_id}` | `department.manage` | Tambah/keluarkan anggota |
| GET | `/vendors` | `vendor.read` | Daftar; filter `status`, `q`; pagination cursor |
| POST | `/vendors` | `vendor.manage` | Buat |
| GET | `/vendors/{id}` | `vendor.read` | Detail |
| PATCH | `/vendors/{id}` | `vendor.manage` | Ubah data atau status |

Audit (FR-AUD-01): `department.create`, `department.update`, `department.member_add`, `department.member_remove`, `vendor.create`, `vendor.update`.

## Validasi dan aturan
- `manager_membership_id` dan anggota harus membership `active` di organisasi yang sama.
- Departemen `inactive` tidak bisa dipilih untuk PR atau budget baru (ditegakkan di tahap tersebut); data lama tetap terbaca.
- Vendor `blocked` tidak bisa dipakai untuk quotation atau PO baru (ditegakkan di tahap Ordering).
- Kode dan nama di-trim; kode wajib, panjang maks 32; nama maks 200.

## Belum ditetapkan
- Status final vendor (bagian dari TBD-11) dan proses evaluasi/onboarding vendor (TBD-05).
- Apakah departemen perlu hierarki (E1) dan apakah satu user boleh di banyak departemen (E2).
- Atribut vendor tambahan (rekening bank, termin pembayaran, kategori) tidak ada di PRD; sengaja ditunda.
- Lampiran vendor (TBD-09).
