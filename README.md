# Procura

Procurement Management Platform (B2B multi-tenant). Kebutuhan produk: [PRD_Procura.md](PRD_Procura.md).

## Stack
Go (chi, pgx, goose) · PostgreSQL 16 · React + TypeScript (Vite)

## Struktur
- `backend/` — API Go, modular monolith (`internal/modules/<domain>`), `migrations/`
- `frontend/` — React SPA aplikasi tenant (deploy ke `app.procura.com`)
- `platform-management/` — React SPA console superadmin/operator (deploy ke `admin.procura.com`)
- `landing/` — Next.js App Router SSG (landing page marketing, deploy ke `procura.com`)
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

Daftar mendukung `status`, `q` (cari nama/kode, vendor juga NPWP), `limit` (maks 100), dan `cursor` (urut kode). Kode unik per organisasi tanpa membedakan huruf besar-kecil; NPWP vendor unik per organisasi bila diisi. Departemen dan vendor tidak dihapus, hanya dinonaktifkan (`inactive`; vendor juga `blocked`). Event audit: `department.create|update|member_add|member_remove`, `vendor.create|update`. Rancangan skema: [docs/design/schema-department-vendor-draft.md](docs/design/schema-department-vendor-draft.md).

## Budget (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/budgets` (filter `fiscal_year`, `department_id`; `limit`, `cursor`), `/budgets/{id}` | `budget.read` |
| GET | `/budgets/{id}/transactions` (ledger, terbaru dulu), `/budgets/{id}/transactions/export.csv` (export CSV, maks 20.000 baris) | `budget.read` |
| POST | `/budgets` (`fiscal_year`, `department_id` atau null untuk budget organisasi, `amount`) | `budget.manage` |
| PATCH | `/budgets/{id}` (`amount`; tidak boleh di bawah reserved + terpakai) | `budget.manage` |

Nominal dikirim sebagai angka atau string desimal (maks 2 desimal) dan dibalas sebagai string. Aturan (TBD-02): budget departemen adalah sumber utama tanpa fallback; budget organisasi tahun yang sama, bila ada, menjadi batas atas tambahan. Reservation tidak punya endpoint HTTP: modul PR/PO memanggil `budget.Service.Reserve` dan `ReleaseAll` di dalam transaksinya, sehingga persetujuan akhir dan reservation commit bersama. Baris budget dikunci (organisasi dulu, lalu departemen), saldo diperbarui bersama ledger append-only `budget_transactions`, dan `CHECK (reserved + used <= amount)` menjadi pagar terakhir. Pelepasan reservation (TBD-03, 1 Des 2026): PR dibatalkan melepas seluruh sisa reservation; sisa (estimasi PR dikurangi nilai PO) dilepas otomatis begitu seluruh kuantitas PR tercakup PO terbit (ledger `release`, audit `po.issue.reservation_released`); batal PO terbit mengembalikan nilainya (`restore`). Rancangan: [docs/design/schema-budget-draft.md](docs/design/schema-budget-draft.md). Event audit: `budget.create|update|reserve|release`.

## Purchase Request (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/purchase-requests` (`status`, `department_id`, `mine`, `q`, `limit`, `cursor`), `/purchase-requests/export.csv` (filter sama, maks 20.000 baris) | `pr.read` atau `pr.read_all` |
| GET | `/purchase-requests/{id}`, `/{id}/revisions/{no}`, `/{id}/timeline` | `pr.read` atau `pr.read_all` |
| POST | `/purchase-requests` (`department_id`, `title`, opsional `justification`, `needed_by`, `items`) | `pr.create` |
| PATCH | `/purchase-requests/{id}` (hanya draft) | `pr.create` |
| PUT | `/purchase-requests/{id}/items` (mengganti seluruh item, hanya draft) | `pr.create` |
| POST | `/purchase-requests/{id}/submit`, `/{id}/cancel` (body opsional `{"reason"}`) | `pr.create` |

Status: `draft`, `in_approval`, `approved`, `rejected`, `cancelled` (TBD-11). PR memiliki revision; isinya (judul, item) ada di `pr_revisions`/`pr_items`. Submit membekukan revision (trigger database melarang perubahan), memberi nomor `PR-<tahun>-<5 digit>` pada submit pertama (counter per organisasi per tahun, tanpa celah), dan memindahkan PR ke `in_approval`. Pembentukan approval cycle, approve/reject, dan pengajuan ulang (revision baru) dikerjakan di tahap Workflow. Cancel boleh dari `draft`, `in_approval`, dan `rejected`; dari `approved` juga boleh selama belum ada PO terbit (TBD-04): PO draft ikut dibatalkan (audit `po.cancel` dengan `via=pr_cancel`), reservation dilepas penuh, pemegang `po.manage` diberi notifikasi `pr.cancelled_after_approval`; jika ada PO terbit: 409 `po_issued` (batalkan PO terbit dulu).

Aturan akses: PR hanya dibuat atas departemen aktif yang pemohonnya anggotanya; hanya pemohon yang boleh mengubah PR-nya (pemegang `pr.read_all` yang bukan pemohon mendapat 403, pihak lain 404); `pr.read` hanya memperlihatkan PR sendiri, `pr.read_all` seluruh PR organisasi. Item: kuantitas maks 3 desimal (> 0), estimasi harga maks 2 desimal, maks 200 item; total dihitung dari `ROUND(qty * harga, 2)` per baris. Event audit (juga sumber timeline): `pr.create|update|items_replace|submit|cancel`. Rancangan: [docs/design/schema-pr-draft.md](docs/design/schema-pr-draft.md).

## Workflow Approval (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/workflows` | `workflow.manage` |
| PUT | `/workflows/default`, `/workflows/departments/{departmentID}` | `workflow.manage` (body: `{"stages":[{"name","approvers":[{"type":"membership","membership_id"} \| {"type":"department_manager"}]}]}`) |
| DELETE | `/workflows/departments/{departmentID}` | `workflow.manage` |
| GET | `/approvals/inbox` (`purchase_request_id` opsional untuk menyaring tugas pada satu PR, `limit`, `cursor`) | `pr.approve` |
| POST | `/purchase-requests/{id}/approve`, `/reject` | `pr.approve` (body opsional `{"comment"}`; reject wajib `{"reason"}`) |
| GET | `/purchase-requests/{id}/approvals` | akses baca PR (riwayat seluruh approval cycle) |
| POST | `/purchase-requests/{id}/revise` | `pr.create` (pemohon; hanya dari `rejected`) |

Stage berurutan (sequential); semua approver dalam satu stage wajib menyetujui (parallel, All Approvers Required). Submit memakai workflow departemen, jika tidak ada pakai default, jika tidak ada keduanya 422. Saat submit, workflow disalin sebagai snapshot ke approval cycle (perubahan workflow tidak memengaruhi cycle berjalan); `department_manager` diresolusi saat itu; pemohon tidak pernah menjadi approver PR-nya (stage kosong akibat itu di-skip, tanpa approver sama sekali submit ditolak). Keputusan tidak dapat diubah (trigger database) dan semua serial per PR lewat row lock, sehingga keputusan ganda atau di luar giliran 409. Reject mengakhiri cycle (PR `rejected`); pemohon `revise` (revision n+1 salinan, status `draft`, nomor tetap) lalu `submit` untuk cycle baru, sedangkan revision dan cycle lama tetap utuh. Approval terakhir dan reservation budget satu transaksi: jika budget departemen tidak ada/kurang, approval terakhir ditolak (409 `budget_unavailable`) dan PR tetap `in_approval`. Cancel dari `in_approval` menutup cycle. Pihak yang punya task approval boleh membaca PR terkait. Event audit/timeline: `pr.approval_start|approve|reject|approved|revise`, `workflow.save|delete`. Rancangan: [docs/design/schema-workflow-draft.md](docs/design/schema-workflow-draft.md).

## Quotation (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| POST | `/purchase-requests/{id}/quotations` (`vendor_id`, `items:[{pr_item_id, unit_price}]`, opsional `reference_no`, `valid_until`, `notes`) | `quotation.manage` |
| GET | `/purchase-requests/{id}/quotations` (`revision_no`, `status`), `/quotations` (`vendor_id`, `status`, `purchase_request_id`, `limit`, `cursor`), `/quotations/{id}` | `quotation.read` |
| PATCH | `/quotations/{id}` (metadata; `items` mengganti seluruh baris; string kosong mengosongkan field opsional) | `quotation.manage` |
| POST | `/quotations/{id}/select` (`reason` wajib), `/unselect`, `/withdraw` | `quotation.manage` |

Quotation terikat pada satu revision PR (composite FK menjamin item dan revision milik PR yang sama). Baris menawar harga satuan per item PR (boleh sebagian item); kuantitas mengikuti PR; `total_amount` dihitung dari baris. Hanya untuk PR `in_approval`/`approved` pada revision aktif; vendor harus `active`; satu quotation aktif per vendor per revision. Status `received` → `selected` (satu per revision, memilih yang lain menggantikan yang sebelumnya) / `withdrawn` (final). Quotation hanya dapat diubah saat `received` dan PR masih hidup; quotation pada revision lama tetap terbaca. Quotation tetap opsional tanpa minimum (TBD-05, diputuskan 1 Des 2026). Detail item PR sekarang menyertakan `id` (dipakai sebagai `pr_item_id`). Event audit (entity `quotation`): `quotation.create|update|select|unselect|withdraw`. Rancangan: [docs/design/schema-quotation-draft.md](docs/design/schema-quotation-draft.md).

## Purchase Order (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| POST | `/purchase-requests/{id}/purchase-orders` (`vendor_id`, `items:[{pr_item_id, quantity, unit_price}]`, opsional `quotation_id`, `expected_delivery`, `notes`) | `po.manage` |
| GET | `/purchase-requests/{id}/purchase-orders`, `/purchase-requests/{id}/order-status` (kuantitas dipesan dan sisa per item) | `po.read` |
| GET | `/purchase-orders` (`status`, `vendor_id`, `purchase_request_id`, `q`, `limit`, `cursor`), `/purchase-orders/export.csv` (filter sama, maks 20.000 baris), `/purchase-orders/{id}` | `po.read` |
| PATCH | `/purchase-orders/{id}` (hanya draft; `items` mengganti seluruh baris) | `po.manage` |
| POST | `/purchase-orders/{id}/issue`, `/purchase-orders/{id}/cancel` (`reason` wajib) | `po.manage` |

Satu PO = satu vendor dengan item dari satu PR `approved`; satu PR dapat menghasilkan banyak PO. Kuantitas kumulatif PO aktif (draft + issued) per item tidak boleh melebihi kuantitas PR (409 `quantity_exceeded`; dijaga lock baris PR dan trigger database). Status `draft` → `issued` → `cancelled`: issue memberi nomor `PO-<tahun>-<5 digit>`, membekukan PO (trigger), dan memindahkan nilainya dari reservation PR ke `used` budget; total PO aktif tidak boleh melebihi reservation PR (409 `budget_unavailable`, PO tetap draft). Cancel PO yang sudah terbit mengembalikan budget dan kuantitas. Sisa reservation dilepas otomatis saat seluruh kuantitas PR tercakup PO terbit (TBD-03). Event audit: `po.create|update|issue|cancel`, `budget.consume|restore`. Rancangan: [docs/design/schema-po-draft.md](docs/design/schema-po-draft.md).

## Lampiran Dokumen / Attachment (TBD-09, `/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET/POST | `/purchase-requests/{id}/attachments` | baca: `pr.read`/`pr.read_all`/`pr.approve` (sesuai cakupan PR); tulis: `pr.create` (pemohon, PR `draft`) |
| GET/POST | `/quotations/{id}/attachments` | baca: `quotation.read`; tulis: `quotation.manage` (quotation aktif pada PR `in_approval`/`approved`) |
| GET/POST | `/purchase-orders/{id}/attachments` | baca: `po.read`; tulis: `po.manage` (PO `draft`) |
| GET | `/attachments/{id}/download` | mengikuti hak baca dokumen induk + isolasi tenant |
| DELETE | `/attachments/{id}` | mengikuti hak tulis & status dokumen induk |

Upload menggunakan `multipart/form-data` (field `file`). Batas 10 MB per berkas dan maksimal 10 berkas per dokumen (dijaga lock baris dokumen induk); tipe diizinkan hanya PDF, JPG, dan PNG (diverifikasi dari isi berkas/magic bytes, bukan ekstensi). Disimpan di `ATTACHMENTS_DIR` (default `./data/attachments`) dengan kunci acak tanpa nama berkas pengguna; unduhan selalu memakai `Content-Disposition: attachment` dan `nosniff`. Event audit: `attachment.upload`, `attachment.delete`.

## Notifikasi (`/api/v1`, semua butuh Bearer)
| Method | Path | Permission |
|---|---|---|
| GET | `/notifications` (`unread`, `limit`, `cursor`), `/notifications/unread-count` | milik sendiri |
| POST | `/notifications/{id}/read`, `/notifications/read-all` | milik sendiri |
| GET | `/notifications/deliveries` (`status`: pending/sending/sent/failed/dead) | `audit.read` |
| POST | `/notifications/deliveries/{id}/retry` | `org.manage` |

Notifikasi in-app dibuat dalam transaksi event (approver saat tugasnya aktif, pemohon saat PR approved/rejected dan PO terbit/dibatalkan, pemegang `po.manage` saat PR siap dipesan, approver yang tugasnya ditutup). Email dikirim lewat outbox dan worker di proses API dengan retry bertahap (maks 5 percobaan, lalu `dead`; `last_error` tersimpan) dan hanya aktif bila `SMTP_HOST` dan `SMTP_FROM` diisi (lihat `.env.example`). Rancangan dan daftar event: [docs/design/notification-draft.md](docs/design/notification-draft.md).

## Hardening keamanan (audit Tahap 2)
Konfigurasi lewat environment (default dan daftar lengkap di `.env.example`):
- **Rate limiting** per IP: `RATE_LIMIT_AUTH_PER_MINUTE/BURST` untuk `/auth/*` dan `/invitations/accept` (429 + `Retry-After`), `RATE_LIMIT_API_PER_MINUTE/BURST` untuk seluruh API. Pembatas ini di memori per instance. **Di belakang reverse proxy wajib mengisi `TRUSTED_PROXY_COUNT`** (jumlah proxy; IP dibaca dari kanan `X-Forwarded-For`), jika tidak semua klien dianggap satu IP.
- **Penguncian akun** (database, berlaku lintas instance): `LOGIN_MAX_FAILURES` kegagalan berturut-turut mengunci akun `LOGIN_LOCKOUT_SECONDS`; respons tetap sama dengan kredensial salah. Password dibatasi 10–128 byte.
- **Timeout**: `REQUEST_TIMEOUT_SECONDS` (context per request), `ReadHeader/Read/Write/Idle` pada server, `statement_timeout`/`lock_timeout`/`idle_in_transaction_session_timeout` pada pool database.
- **Header keamanan** pada semua respons (`nosniff`, `X-Frame-Options`, CSP, `no-store`; HSTS di staging/production) dan **CORS** hanya untuk origin di `CORS_ALLOWED_ORIGINS` (tanpa wildcard; kosong = mati).
- **Undangan**: token tidak pernah dikembalikan ke pembuat undangan. Token dikirim ke email penerima lewat outbox (`outbound_emails`, worker dan retry yang sama dengan notifikasi) dan isinya dihapus setelah terkirim atau diterima. Tanpa SMTP, pembuatan undangan ditolak (503 `email_not_configured`), kecuali `APP_ENV=development` yang mengembalikan token agar alur lokal tetap dapat dicoba. Pemantauan: `GET /notifications/outbound-emails` (`audit.read`), antre ulang `POST /notifications/outbound-emails/{id}/retry` (`org.manage`). `APP_PUBLIC_URL` (opsional) membentuk tautan penerimaan dengan token di fragmen URL.
- ID path/body yang bukan UUID pada modul `access` kini 404 (sebelumnya 500).

## Kesiapan produksi (audit Tahap 4)
- **Role database terpisah**: migration dijalankan sebagai pemilik skema (`MIGRATE_DATABASE_URL`, jika kosong memakai `DATABASE_URL`), sedangkan aplikasi berjalan sebagai role `procura_app` (`DATABASE_URL`) yang hanya punya DML: tanpa DDL, tanpa `UPDATE/DELETE/TRUNCATE` pada `audit_logs`, tanpa akses `goose_db_version`. Role dibuat sebelum migration (`deploy/db/init-roles.sh`, otomatis lewat docker-compose pada volume baru; volume lama tetap satu role). Migration `00013` memberi hak hanya jika role itu ada.
- **CI**: `gofmt`, `go vet`, `go test -race`, `govulncheck`, `npm audit`, dan job `app-role` yang memastikan role aplikasi menolak DDL dan perubahan audit trail.
- **Image**: `HEALTHCHECK` memakai `/healthz`; `/readyz` mengecek database.
- Go dinaikkan ke 1.27.4 (perbaikan GO-2026-6859 di net/http).

Test integrasi memakai database terpisah (`TEST_DATABASE_URL`, lihat `.env.example`):
`docker exec procura-db-1 psql -U procura -d procura -c "CREATE DATABASE procura_test"`

## Dashboard (`GET /api/v1/dashboard`, `fiscal_year` opsional)
Ringkasan beranda; setiap bagian hanya ada bila pemanggil berhak: `pr` (hitung per status; cakupan `all` bagi pemegang `pr.read_all`, selain itu `mine`), `approvals.pending` (`pr.approve`; definisi sama dengan inbox), `po` (hitung per status + nilai PO terbit tahun itu; `po.read`), `budget` (total budget departemen, baris per departemen, dan budget organisasi terpisah; `budget.read`). Nominal dijumlah di database (numeric) dan dikirim sebagai string. Dashboard menjadi halaman awal setelah login.

## Subscription, Billing & Platform Management (`/api/v1`)
| Method | Path | Auth / Permission | Fungsi |
|---|---|---|---|
| GET | `/billing/plans` | Bearer | Katalog paket (`starter`, `growth`, `enterprise`) |
| GET | `/billing/subscription` | Bearer (`org.manage`) | Status paket aktif, tanggal perpanjangan, & pemakaian kuota anggota |
| POST | `/billing/checkout` | Bearer (`org.manage`) | Membuat sesi pembayaran Midtrans Snap (atau mode internal pada `development`) |
| POST | `/billing/cancel` | Bearer (`org.manage`) | Jadwalkan pembatalan perpanjangan di akhir periode |
| GET | `/billing/invoices` | Bearer (`org.manage`) | Riwayat invoice organisasi |
| POST | `/webhooks/billing/{provider}` | Publik + SHA-512 Signature | Webhook pembayaran idempoten (`billing_webhook_events`) |
| POST | `/admin/auth/login` | Publik (rate-limited) | Login khusus operator Platform Management |
| GET | `/admin/overview`, `/admin/organizations`, `/admin/invoices`, `/admin/webhooks`, `/admin/audit-logs` | Bearer (Platform JWT) | Pemantauan lintas organisasi |
| PUT | `/admin/organizations/{orgID}/subscription` | Bearer (Platform JWT) | Aktivasi paket **Enterprise** / override paket manual |
| PATCH | `/admin/organizations/{orgID}/status` | Bearer (Platform JWT) | Tangguhkan / aktifkan organisasi |
| POST | `/admin/invoices/{invoiceID}/reconcile` | Bearer (Platform JWT) | Rekonsiliasi status transaksi langsung ke Midtrans Status API |

Rancangan & audit keamanan: [docs/design/subscription-billing-draft.md](docs/design/subscription-billing-draft.md) dan [docs/audits/procura_subscription_security_review.md](docs/audits/procura_subscription_security_review.md).

## Operasional: backup, restore, & deployment produksi
Skrip di `deploy/backup/` (`backup.sh`, `restore.sh`, `verify-restore.sh`), layanan terjadwal `docker compose --profile backup up -d backup`, role hanya-baca `procura_backup`, dan latihan pemulihan yang berjalan di CI. Prosedur lengkap, insiden, dan bukti pengujian: [docs/operations/operations-runbook.md](docs/operations/operations-runbook.md). Salinan di luar host dan enkripsi dump adalah tanggung jawab operator.

## Frontend (`frontend/`)
React + TypeScript + Vite, Tailwind CSS v4 + shadcn/ui, React Router, TanStack Query. Fitur: login/registrasi/terima undangan (`/accept-invitation#token=...`, token dibaca dari fragmen lalu dihapus dari URL), daftar-buat-ubah-detail PR, submit/cancel/revisi, Approval Inbox (setujui/tolak dengan konfirmasi), pusat notifikasi,, kelompok menu **Pengadaan** (Vendor: daftar/buat/ubah; Purchase Order: daftar, detail, ubah draft, terbitkan, batalkan dengan alasan; di detail PR: **Quotation** — catat, bandingkan, pilih/batal pilih/tarik — dan **PO dari PR** dengan sisa kuantitas per item serta pengisian harga dari quotation) dan kelompok menu **Administrasi** (Departemen + anggota, Budget + riwayat ledger, Workflow approval dengan editor tahap bertingkat dan override per departemen, Anggota + undangan + ubah role; tiap item muncul sesuai permission); navigasi dan halaman mengikuti permission efektif (`/me/permissions`; hanya tampilan, otorisasi tetap di backend).
- Sesi: access token di memori, refresh token di `sessionStorage` (per tab); 401 memicu refresh otomatis satu kali (permintaan paralel berbagi satu refresh).
- Dev: `npm run dev` (proxy `/api` ke `localhost:8080`; ubah dengan `API_PROXY=http://localhost:PORT`). `npm test`, `npm run typecheck`, `npm run build`.
- Produksi: nginx menyajikan SPA (fallback `index.html`) dan meneruskan `/api/` ke host `api:8080`.
- Struktur: `src/features/<domain>/` (halaman, `keys.ts` key factory, `queries.ts` hook TanStack Query, komponen), `src/lib/` (API client, auth, permission, navigasi), `src/components/` (UI bersama + shadcn). Menu dan rute memakai satu tabel permission (`lib/permissions.ts`, `lib/navigation.ts`); halaman dimuat lazy per rute; filter daftar PR disimpan di URL dengan debounce pencarian.
- Ketahanan: error boundary per halaman, tampilan 403/404/gangguan server, timeout 30 detik dan pembatalan request (AbortSignal) pada setiap query, retry hanya untuk jaringan/5xx, tujuan redirect login divalidasi (anti open redirect), permission dimuat ulang saat tab aktif kembali, navigasi mobile lewat menu geser.
- Kualitas: `npm run lint` (ESLint 9 + typescript-eslint, react-hooks, jsx-a11y; komponen `ui/` hasil shadcn dikecualikan), `npm run typecheck`, `npm test` (122 tes: klien API, sesi/logout/cache, routing dan permission, dialog aksi, filter URL, export CSV, attachment, dashboard, quotation, PO, override anggota, pengelolaan role), semuanya di CI. ESLint ditahan di v9 karena `eslint-plugin-jsx-a11y` belum mendukung v10.
- `npx shadcn add ...` menambahkan paket `cn` dan impor `from "cn"`; setelah menambah komponen, ganti ke `@/lib/utils` dan jalankan `npm uninstall cn` agar hanya ada satu implementasi.
- Seluruh fitur administrasi dan pengadaan MVP (termasuk ubah quotation, override permission per anggota, pengelolaan role `/roles`, export CSV, dan attachment dokumen) telah tersedia di frontend.

## Status
Seluruh modul MVP backend & frontend telah selesai: Foundation, Identity, Authorization, Audit Trail, Departemen, Vendor, Budget (reservation atomik & pelepasan otomatis TBD-03), Purchase Request (termasuk batal PR approved TBD-04), Workflow Approval, Quotation, Purchase Order (multi-PO & konsumsi budget), Notifikasi (in-app + email outbox), Dashboard agregat, Hardening keamanan, Operasional backup/restore, CI, Export CSV (TBD-12), dan Lampiran Dokumen / Attachment pada PR, Quotation, dan PO (TBD-09). Seluruh open question di PRD bagian 12.2 (`TBD-01` sampai `TBD-12`) telah diputuskan dan diimplementasikan (TBD-10: RPO 24 jam, RTO 4 jam, availability 99,5%, p95 baca < 500 ms).
