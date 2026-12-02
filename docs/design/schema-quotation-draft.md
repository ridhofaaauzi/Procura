# Draft Quotation (migration 00009)

Sumber: PRD FR-QUO-01..04, 5.7, 6.3, 7.1, 7.2, TBD-05, TBD-09. Keputusan 28 Nov 2026 (disetujui pengguna):

| # | Keputusan | Alasan |
|---|---|---|
| Q1 | Quotation = header (vendor, nomor referensi vendor, masa berlaku, catatan) + baris `quotation_items` yang merujuk `pr_items` revision yang sama dengan harga satuan penawaran. Kuantitas mengikuti PR; total = jumlah `ROUND(qty * harga, 2)` dihitung saat dibaca | Dasar PO yang membawa harga vendor per item (PRD 7.1) |
| Q2 | Satu quotation boleh hanya menawar sebagian item PR (minimal satu); respons memuat `item_count` dan `pr_item_count` untuk melihat cakupan | Vendor sering hanya memasok sebagian |
| Q3 | Quotation terikat pada satu revision PR yang sudah dibekukan, ditegakkan composite FK (`organization_id, purchase_request_id, revision_id`) dan `(organization_id, revision_id, pr_item_id)` | PRD 6.3, 7.2: tidak ada relasi lintas revision atau tenant |
| Q4 | Quotation baru hanya untuk PR berstatus `in_approval` atau `approved` pada revision aktifnya. PR draft, rejected, cancelled tidak menerima quotation baru; quotation lama tetap pada revision-nya | FR-QUO-03 |
| Q5 | Vendor harus `active` (bukan `inactive`/`blocked`) saat quotation dicatat dan saat dipilih | Aturan vendor (draft vendor E5) |
| Q6 | Satu quotation hidup (bukan `withdrawn`) per vendor per revision; revisi penawaran dilakukan dengan mengubahnya | Mencegah penawaran ganda yang ambigu |
| Q7 | Status: `received`, `selected`, `withdrawn`. Hanya satu `selected` per revision (partial unique index); memilih yang lain otomatis melepas yang sebelumnya. Alasan pemilihan wajib. Tidak ada aturan jumlah minimum quotation (TBD-05 terbuka) | Evaluasi sederhana tanpa menghalangi PO |
| Q8 | Quotation hanya dapat diubah saat `received` dan PR masih hidup pada revision aktif; `selected` harus dilepas dulu; `withdrawn` final. Tidak ada hard delete | Keputusan pemilihan tidak berubah diam-diam |
| Q9 | Lampiran dokumen tidak dibuat (TBD-09); hanya nomor referensi dan catatan | Batas file belum diputuskan |
| Q10 | Quotation dibaca dengan `quotation.read` (data pengadaan, tingkat organisasi) dan diubah dengan `quotation.manage`; semua operasi mengunci baris PR agar tidak berbenturan dengan transisi status | Konsisten dengan flow lain |

## API (`/api/v1`, Bearer)
| Method | Path | Permission |
|---|---|---|
| POST | `/purchase-requests/{id}/quotations` | `quotation.manage` |
| GET | `/purchase-requests/{id}/quotations` (`revision_no`, `status`) | `quotation.read` |
| GET | `/quotations` (`vendor_id`, `status`, `purchase_request_id`, `limit`, `cursor`) | `quotation.read` |
| GET | `/quotations/{id}` | `quotation.read` |
| PATCH | `/quotations/{id}` (metadata, dan `items` untuk mengganti seluruh baris) | `quotation.manage` |
| POST | `/quotations/{id}/select` (`reason` wajib), `/unselect`, `/withdraw` | `quotation.manage` |

Audit (entity `quotation`): `quotation.create`, `quotation.update`, `quotation.select`, `quotation.unselect`, `quotation.withdraw`.

## Belum ditetapkan
- Jumlah minimum quotation dan kapan wajib (TBD-05), evaluasi vendor yang lebih rinci, lampiran (TBD-09).
- Mata uang selain mata uang tunggal organisasi.
- Keterkaitan quotation terpilih dengan PO (dikerjakan bersama modul PO).
