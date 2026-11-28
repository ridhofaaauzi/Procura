# Draft Skema Purchase Request (migration 00007)

Sumber: PRD FR-PR-01..08, FR-AUD-03, 6.1, 6.3, 7.2, TBD-08, TBD-11. Keputusan 28 Nov 2026 (disetujui pengguna):

| # | Keputusan | Alasan |
|---|---|---|
| P1 | `purchase_requests` (identitas, nomor, pemohon, departemen, status) + `pr_revisions` + `pr_items` per revision | Quotation, approval cycle, dan PO nanti merujuk revision yang tepat (PRD 6.3, 12.1) |
| P2 | Status PR: `draft`, `in_approval`, `approved`, `rejected`, `cancelled` (TBD-11) | Pengajuan ulang = revision baru, bukan status |
| P3 | Revision draft boleh diedit; setelah submit dibekukan oleh trigger database (`pr_revisions`, `pr_items`) | Histori tidak boleh ditimpa (FR-AUD-03) |
| P4 | Nomor `PR-<tahun>-<5 digit>` diberikan pada submit pertama dan tidak berubah saat diajukan ulang. Counter `document_counters` per (organisasi, jenis, tahun), `INSERT ... ON CONFLICT DO UPDATE` sehingga aman concurrent dan tanpa celah dari draft yang ditinggalkan | TBD-08. Tahun dihitung dari waktu server (UTC); organisasi dengan zona waktu lain bisa berbeda di sekitar 1 Januari |
| P5 | PR hanya bisa dibuat atas departemen `active` yang pemohonnya tercatat di `department_members` | FR-PR-02 |
| P6 | Visibilitas: `pr.read` = PR milik sendiri, `pr.read_all` = seluruh PR organisasi. PR orang lain tanpa `pr.read_all` dijawab 404 | Tidak membocorkan keberadaan data |
| P7 | Hanya pemohon yang boleh mengubah, mengganti item, submit, dan cancel (dengan `pr.create`) | Tanggung jawab pemohon (PRD 3.1) |
| P8 | Item diganti sekaligus (`PUT .../items`), bukan CRUD per baris | Atomik dan sederhana untuk draft |
| P9 | Cancel boleh dari `draft`, `in_approval`, `rejected`. Dari `approved` belum (TBD-04). Tahap Workflow wajib menutup approval cycle aktif saat cancel dari `in_approval` | Hindari PR menggantung |
| P10 | Submit dari `rejected` (pengajuan ulang) tidak ada di tahap ini; dibuat bersama Workflow | Perlu approval cycle |
| P11 | Item: deskripsi, kuantitas `numeric(18,3)` > 0, satuan, estimasi harga satuan `numeric(18,2)`, catatan. Total = jumlah `ROUND(qty * harga, 2)` dihitung saat dibaca, tidak disimpan | Tidak ada drift |
| P12 | Timeline PR dibaca dari `audit_logs` (entity `purchase_request`) | Satu sumber kebenaran |

## Skema
Lihat `backend/migrations/00007_purchase_request.sql`.

## API (`/api/v1`, Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/purchase-requests` (`status`, `department_id`, `mine`, `q`, `limit`, `cursor`) | `pr.read` atau `pr.read_all` |
| GET | `/purchase-requests/{id}`, `/purchase-requests/{id}/revisions/{no}`, `/purchase-requests/{id}/timeline` | `pr.read` atau `pr.read_all` |
| POST | `/purchase-requests` | `pr.create` |
| PATCH | `/purchase-requests/{id}` (judul, justifikasi, `needed_by`, `department_id`; hanya draft) | `pr.create` |
| PUT | `/purchase-requests/{id}/items` (hanya draft) | `pr.create` |
| POST | `/purchase-requests/{id}/submit`, `/purchase-requests/{id}/cancel` | `pr.create` |

Audit: `pr.create`, `pr.update`, `pr.items_replace`, `pr.submit`, `pr.cancel`.

## Belum ditetapkan
- Pembatalan setelah `approved` atau setelah PO (TBD-04), field yang boleh berubah setelah submit (FR-PR-08).
- Aturan quotation wajib (TBD-05) dan validasi ketersediaan budget saat submit (PRD hanya mewajibkan saat reservation).
- Lampiran PR (TBD-09).
