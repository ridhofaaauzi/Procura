# Draft Notifikasi (migration 00011)

Sumber: PRD FR-NOT-01/02, AC-14, NFR-07, 5.9. Keputusan 28 Nov 2026 (disetujui pengguna):

| # | Keputusan | Alasan |
|---|---|---|
| N1 | Dua kanal: in-app (tabel `notifications`, per membership) dan email (outbox `notification_deliveries` + worker). Notifikasi in-app dibuat **dalam transaksi event** sehingga ada jika dan hanya jika event commit | Konsisten; tidak ada notifikasi untuk event yang di-rollback |
| N2 | Email aktif hanya bila `SMTP_HOST` dan `SMTP_FROM` terisi. Tanpa itu tidak ada baris outbox (hanya in-app) | Tidak menumpuk pekerjaan yang tidak akan diproses |
| N3 | Worker latar belakang berjalan di proses API dan berhenti bersama sinyal shutdown. Klaim `FOR UPDATE SKIP LOCKED` (aman pada beberapa instance); `sending` memiliki `locked_until` agar pengiriman yang tergantung karena crash diklaim ulang | NFR-07 |
| N4 | Retry bertahap (backoff 1, 2, 4, 8 menit … maks 1 jam), maksimal 5 percobaan lalu status `dead`. Setiap kegagalan menyimpan `last_error`; panic pengirim diperlakukan sebagai kegagalan | AC-14: kegagalan dapat ditelusuri |
| N5 | Pemantauan: `GET /notifications/deliveries` (permission `audit.read`, tanpa alamat email); antre ulang `failed`/`dead` lewat `POST .../retry` (permission `org.manage`, tercatat di audit) | Operasional |
| N6 | Isi notifikasi tidak dapat diubah dan tidak dihapus (trigger); hanya `read_at` yang boleh diisi sekali | Jejak yang dapat dipercaya |
| N7 | Penerima hanya membership `active` milik organisasi yang sama dengan user `active`; penerima ganda dibuang | FR-NOT-02 |
| N8 | Notifikasi milik sendiri hanya butuh autentikasi; cakupannya membership pemanggil pada organisasi aktif | Tidak ada akses lintas orang/organisasi |

## Event dan penerima
| Tipe | Pemicu | Penerima |
|---|---|---|
| `approval.task_assigned` | Stage menjadi aktif (submit dan pindah stage) | Approver stage tersebut |
| `approval.task_cancelled` | PR dibatalkan, atau ditolak approver lain pada stage paralel | Approver yang tugasnya ditutup |
| `pr.approved` | Approval terakhir | Pemohon |
| `pr.ready_for_po` | Approval terakhir | Pemegang efektif `po.manage` (role atau grant, dikurangi deny; owner selalu) |
| `pr.rejected` | Penolakan (berisi alasan) | Pemohon |
| `po.issued` | PO terbit | Pemohon PR |
| `po.cancelled` | PO yang sudah terbit dibatalkan (draft tidak) | Pemohon PR |

## API (`/api/v1`, Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/notifications` (`unread`, `limit`, `cursor`), `/notifications/unread-count` | — (milik sendiri) |
| POST | `/notifications/{id}/read`, `/notifications/read-all` | — (milik sendiri) |
| GET | `/notifications/deliveries` (`status`, `limit`, `cursor`) | `audit.read` |
| POST | `/notifications/deliveries/{id}/retry` | `org.manage` |

## Konfigurasi
`SMTP_HOST`, `SMTP_PORT` (default 587), `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM` (lihat `.env.example`). STARTTLS dipakai bila server menawarkan; TLS implisit (port 465) belum didukung.

## Belum ditetapkan
- Preferensi notifikasi per pengguna (matikan/atur kanal), ringkasan harian, kanal lain (push, webhook).
- Retensi notifikasi dan bersih-bersih outbox (retensi data TBD-09/10).
- Notifikasi untuk quotation, perubahan workflow, dan event non-kritis lainnya.
- Notifikasi real-time (WebSocket/SSE); saat ini klien melakukan polling pada `unread-count`.
