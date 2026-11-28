# Draft Skema Budget (migration 00006)

Sumber: PRD FR-BUD-01..07, AC-08, AC-09, NFR-03/04, 6.4, TBD-02. Keputusan 28 Nov 2026 (disetujui pengguna):

| # | Keputusan | Alasan |
|---|---|---|
| B1 | Budget tahunan (`fiscal_year`), satu baris per (organisasi, tahun, departemen). `department_id` NULL = budget organization-wide | FR-BUD-01..03 |
| B2 | Budget departemen adalah sumber utama tanpa fallback (TBD-02). Budget organisasi, bila ada untuk tahun itu, menjadi **batas atas tambahan**: reservation harus lolos keduanya | Konsisten dengan TBD-02 dan FR-BUD-01 |
| B3 | Saldo: `amount`, `reserved_amount`, `used_amount` di tabel `budgets` + ledger append-only `budget_transactions`. Saldo diperbarui dalam transaksi yang sama dengan baris ledger di bawah row lock | Dapat direkonsiliasi (PRD 7.2), atomik (FR-BUD-06) |
| B4 | `CHECK (reserved_amount + used_amount <= amount)` sebagai pagar terakhir di database | AC-09 tetap terjaga meski ada bug aplikasi |
| B5 | Reservation hanya lewat fungsi service yang menerima transaksi pemanggil (`Reserve`, `ReleaseAll`); belum ada endpoint HTTP-nya. Dipakai modul PR/PO | PR belum ada; kapan release dipanggil menunggu TBD-03 |
| B6 | Satu reservation per (budget, `reference_type`, `reference_id`); `reference_id` sebaiknya revision/approval cycle yang disetujui. Memanggil ulang dengan referensi sama ditolak (409) | Mencegah double reservation |
| B7 | Nominal `numeric(18,2)`, dikirim dan dibalas sebagai string desimal; satu mata uang per organisasi (mata uang belum dimodelkan) | Hindari galat float; mata uang tidak ada di PRD |
| B8 | Tipe ledger: `reserve`, `release`, `consume`. `consume` (reserved menjadi terpakai saat PO) disiapkan di skema tetapi belum diimplementasi | Menunggu TBD-03/07 |

## Skema
Lihat `backend/migrations/00006_budget.sql` (tabel `budgets`, `budget_transactions` dengan trigger append-only).

## API (`/api/v1`, Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/budgets` (filter `fiscal_year`, `department_id`; `limit`, `cursor`) | `budget.read` |
| GET | `/budgets/{id}` | `budget.read` |
| POST | `/budgets` | `budget.manage` |
| PATCH | `/budgets/{id}` (`amount`; tidak boleh di bawah reserved + terpakai) | `budget.manage` |
| GET | `/budgets/{id}/transactions` | `budget.read` |

Audit: `budget.create`, `budget.update`, `budget.reserve`, `budget.release`.

## Belum ditetapkan
- Kapan reservation dilepas (TBD-03) dan perubahan nilai PO terhadap PR (TBD-07); `consume` belum diimplementasi.
- Mata uang, penutupan tahun anggaran, dan realokasi antar-departemen.
