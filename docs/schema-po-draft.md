# Draft Purchase Order (migration 00010)

Sumber: PRD FR-PO-01..06, FR-BUD-05, 5.8, 6.5, 7.1, 7.2, TBD-06, 07, 08, 11. Keputusan 28 Nov 2026 (disetujui pengguna):

| # | Keputusan | Alasan |
|---|---|---|
| O1 | Satu PO = satu vendor dengan item dari **satu** PR berstatus `approved` pada revision aktif. Menggabung beberapa PR dalam satu PO ditunda (TBD-06) | FR-PO-01/03, relasi sumber jelas |
| O2 | Vendor dan harga satuan diisi eksplisit (vendor harus `active`). `quotation_id` opsional sebagai rujukan; bila ada, harus milik vendor dan revision yang sama dan tidak `withdrawn` (composite FK + validasi). Quotation tidak diwajibkan (TBD-05 terbuka) | Mendukung banyak PO ke vendor berbeda dari satu PR |
| O3 | Kuantitas kumulatif PO non-cancelled (draft + issued) per item PR tidak boleh melebihi kuantitas PR (FR-PO-04): validasi aplikasi di bawah lock baris PR, ditambah trigger database sebagai pagar kedua. Draft menahan kuantitas; cancel mengembalikannya | FR-PO-02/04 |
| O4 | Status: `draft`, `issued`, `cancelled` (TBD-11 PO). `closed` ditunda (penerimaan barang di luar MVP) | Aturan penutupan belum ada |
| O5 | Draft dapat diedit (vendor, quotation, catatan, tanggal kirim, ganti seluruh item). `issued` dibekukan oleh trigger dan hanya dapat berubah menjadi `cancelled`; `cancelled` final; PO tidak pernah dihapus | Histori tidak ditimpa |
| O6 | Nomor `PO-<tahun>-<5 digit>` diberikan saat issue (counter bersama `docnum`, per organisasi per tahun, tanpa celah; issue yang gagal tidak memakai nomor) | TBD-08 |
| O7 | **Budget:** issue memindahkan nilai PO dari `reserved_amount` ke `used_amount` pada budget yang direservasi PR (departemen dan, bila ada, organisasi) lewat ledger `consume` yang menunjuk dokumen PO. Total PO aktif per PR tidak boleh melebihi total reservation PR; melebihi = 409 `budget_unavailable` dan PO tetap draft | Reservation PR adalah plafon pesanan |
| O8 | Cancel PO `issued` mengembalikan budget (`used` → `reserved`) lewat ledger `restore`; cancel `draft` tidak menyentuh budget. Alasan wajib | Kapasitas pesanan kembali |
| O9 | Sisa reservation yang tidak terpakai PO **tidak** dilepas otomatis; pelepasan menunggu TBD-03 | Kebijakan belum diputuskan |
| O10 | Ledger budget: tipe `restore` ditambahkan, kolom `document_type`/`document_id` menunjuk dokumen penggerak saldo. Sisa reservation referensi = reserve + restore − release − consume | Rekonsiliasi tetap bisa dilakukan dari ledger |
| O11 | PO dibaca dengan `po.read` dan diubah dengan `po.manage` (tingkat organisasi). Operasi tulis mengunci PR → PO → budget dengan urutan tetap | Konsisten dengan flow lain |

## API (`/api/v1`, Bearer)
| Method | Path | Permission |
|---|---|---|
| POST | `/purchase-requests/{id}/purchase-orders` | `po.manage` |
| GET | `/purchase-requests/{id}/purchase-orders`, `/purchase-requests/{id}/order-status` | `po.read` |
| GET | `/purchase-orders` (`status`, `vendor_id`, `purchase_request_id`, `q`, `limit`, `cursor`), `/purchase-orders/{id}` | `po.read` |
| PATCH | `/purchase-orders/{id}` (hanya draft) | `po.manage` |
| POST | `/purchase-orders/{id}/issue`, `/purchase-orders/{id}/cancel` (`reason` wajib) | `po.manage` |

Audit (entity `purchase_order`): `po.create`, `po.update`, `po.issue`, `po.cancel`; budget: `budget.consume`, `budget.restore`.

## Belum ditetapkan
- Menggabung item dari beberapa PR dalam satu PO (TBD-06), perubahan harga/kuantitas PO terhadap PR di luar plafon reservation (TBD-07), penutupan PO dan penerimaan barang (FR-PO-06).
- Pelepasan sisa reservation setelah PR seluruhnya dipesan (TBD-03).
- Notifikasi ke vendor/approver dan dokumen PO yang dapat dicetak.
