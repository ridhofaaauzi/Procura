# Draft Workflow Approval (migration 00008)

Sumber: PRD FR-APR-01..07, FR-PR-05/06, FR-BUD-05, AC-05..10, 6.1..6.4, 12.1 (snapshot workflow per cycle). Keputusan 28 Nov 2026 (disetujui pengguna):

| # | Keputusan | Alasan |
|---|---|---|
| W1 | Konfigurasi: satu workflow default organisasi + override opsional per departemen. Submit memakai workflow departemen, jika tidak ada pakai default, jika tidak ada keduanya ditolak (422) | Fleksibel tanpa threshold nilai (tidak ada di PRD) |
| W2 | Workflow = daftar stage berurutan (sequential, FR-APR-01/04). Dalam satu stage semua approver wajib menyetujui (parallel, All Approvers Required, FR-APR-02/03/05). Stage dengan satu approver = langkah sequential biasa | Satu model untuk kedua kebijakan |
| W3 | Approver: `membership` tertentu atau `department_manager` (diresolusi saat submit dari `departments.manager_membership_id`) | Manajer departemen berubah-ubah; approver eksplisit membuat "semua wajib" tidak ambigu |
| W4 | Saat submit, workflow disalin sebagai snapshot ke `approval_cycles`/`approval_cycle_stages`/`approval_tasks`; perubahan workflow tidak memengaruhi cycle berjalan (PRD 12.1) | Keputusan tetap konsisten |
| W5 | Pemohon tidak pernah menjadi approver PR-nya sendiri: dikeluarkan dari snapshot; stage yang kosong karena itu di-`skipped`; jika tidak ada approver sama sekali, submit ditolak | Mencegah self-approval tanpa membuat PR macet |
| W6 | Approver harus membership aktif yang memegang `pr.approve`; divalidasi saat workflow disimpan dan saat submit (aktif) | Hindari task yang tidak bisa dikerjakan |
| W7 | Keputusan disimpan pada `approval_tasks` (aktor, waktu, komentar) dan tidak bisa diubah (trigger). Setiap keputusan juga masuk audit trail | FR-APR-06, FR-APR-07 |
| W8 | Semua keputusan satu PR diserialisasi dengan `SELECT ... FOR UPDATE` pada baris PR; keputusan ganda/di luar giliran ditolak 409 | NFR-04 |
| W9 | Reject: alasan wajib; stage dan cycle berstatus rejected, task lain menjadi cancelled, PR menjadi `rejected` | FR-APR-07 |
| W10 | Approval terakhir dan reservation budget satu transaksi (`budget.Reserve`, referensi `pr_revision` = id revision). Jika budget gagal (tidak ada/tidak cukup), approval terakhir dibatalkan (409 `budget_unavailable`) dan PR tetap `in_approval` | AC-08, AC-09. PR bernilai total 0 tidak direservasi |
| W11 | Tahun fiskal reservation = tahun saat submit (disimpan di cycle, UTC) | Stabil walau approval melewati pergantian tahun |
| W12 | Pengajuan ulang: `POST /purchase-requests/{id}/revise` (hanya dari `rejected`) membuat revision n+1 sebagai salinan, status kembali `draft`, nomor tetap; setelah diedit, `submit` memulai cycle baru. Revision lama tetap utuh | FR-PR-05/06, TBD-11 |
| W13 | Cancel dari `in_approval` menutup cycle aktif (task pending menjadi cancelled) | Menutup catatan di draft PR (P9) |
| W14 | Pihak yang punya task approval pada sebuah PR boleh membaca PR itu (detail, revision, timeline, riwayat approval) walau hanya memegang `pr.read` | Approver perlu melihat yang ia setujui |

## Skema
Lihat `backend/migrations/00008_workflow.sql`: `workflows`, `workflow_stages`, `workflow_stage_approvers` (konfigurasi), `approval_cycles`, `approval_cycle_stages`, `approval_tasks` (snapshot dan keputusan), permission baru `workflow.manage` (owner dan admin).

## API (`/api/v1`, Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/workflows` | `workflow.manage` |
| PUT | `/workflows/default`, `/workflows/departments/{departmentID}` | `workflow.manage` |
| DELETE | `/workflows/departments/{departmentID}` | `workflow.manage` |
| GET | `/approvals/inbox` | `pr.approve` |
| POST | `/purchase-requests/{id}/approve`, `/purchase-requests/{id}/reject` | `pr.approve` |
| GET | `/purchase-requests/{id}/approvals` | akses baca PR |
| POST | `/purchase-requests/{id}/revise` | `pr.create` (pemohon) |

Audit (timeline PR): `pr.approval_start`, `pr.approve`, `pr.reject`, `pr.approved`, `pr.revise`; konfigurasi: `workflow.save`, `workflow.delete`.

## Belum ditetapkan
- Notifikasi approver (FR-NOT), delegasi (di luar MVP), eskalasi/SLA, workflow berdasarkan nilai PR.
- Pembatalan setelah `approved` dan pelepasan reservation (TBD-03/04).
- Pembaruan approver yang sedang berjalan jika membership-nya dinonaktifkan di tengah cycle (saat ini task tetap; perlu kebijakan).
