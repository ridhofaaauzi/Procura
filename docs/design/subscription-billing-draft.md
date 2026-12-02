# Rancangan Subscription & Billing Procura (Fase 2)

Dokumen ini menjadi spesifikasi teknis dan bisnis untuk penerapan **Subscription, Plan Enforcement, dan Billing** pada Procura (di luar scope MVP pada [PRD_Procura.md](../../PRD_Procura.md)). Seluruh keputusan terbuka di Bagian 9 perlu disepakati sebelum menulis migration dan kode.

---

## 1. Tujuan & Prinsip Desain

1. **Selaras dengan Landing Page:** Paket yang diterapkan di aplikasi mengikuti struktur paket di `landing/` (`starter`, `growth`, `enterprise`).
2. **Server-Authoritative:** Seluruh pembatasan kuota dan *feature gating* ditegakkan di backend Go (transaksi database & row lock), bukan hanya disembunyikan di UI.
3. **Aman terhadap Data Bisnis:** Downgrade atau keterlambatan pembayaran **tidak pernah menghapus** PR, PO, Quotation, Budget, Lampiran, maupun Audit Trail.
4. **Idempoten & Terekam di Audit Trail:** Seluruh perubahan paket, pembayaran, dan webhook payment gateway dicatat pada `audit_logs` dan tahan terhadap pengiriman ulang (replay/retry).
5. **Tenant-Safe:** Mengikuti konvensi Procura (isolasi `organization_id`, role runtime `procura_app` hanya DML).

---

## 2. Matriks Paket & Entitlements

| Kapabilitas / Batas | `starter` (Gratis) | `growth` (Rp 1.490.000/bln) | `enterprise` (Kustom) |
|---|---|---|---|
| **Batas anggota aktif** (`max_active_members`) | 10 | 75 | Tidak terbatas (`NULL`) |
| **Purchase Request & Approval default** | Ya | Ya | Ya |
| **Master Departemen & Vendor** | Ya | Ya | Ya |
| **Lampiran dokumen & Export CSV** | Ya | Ya | Ya |
| **Workflow override per departemen** (`workflow_override`) | Tidak | Ya | Ya |
| **Budget Control & Ledger atomik** (`budget_control`) | Ya | Ya | Ya |
| **Quotation & Multi-PO** (`quotation_multi_po`) | Ya | Ya | Ya |
| **RBAC kustom & override permission** (`custom_rbac`) | Tidak | Ya | Ya |
| **Notifikasi email SMTP** (`email_notifications`) | Tidak | Ya | Ya |
| **Audit Trail append-only** | Ya | Ya | Ya |

> **Catatan:** Pembatasan disimpan sebagai data pada tabel `plans` (bukan hardcode `if plan == "growth"` tersebar di banyak file), sehingga penyesuaian harga atau kuota paket di masa depan tidak memerlukan perubahan kode besar.

---

## 3. Aturan Bisnis & Edge Cases

1. **Saat Organisasi Baru Mendaftar (`POST /auth/register`):**
   - Otomatis dibuatkan 1 baris `organization_subscriptions` dengan `plan_code = 'starter'` dan `status = 'active'` dalam transaksi registrasi yang sama.
   - Organisasi lama (hasil migrasi) di-backfill ke `starter` atau `growth` (lihat OQ-04) agar tidak ada organisasi tanpa subscription.
2. **Perhitungan Kuota Anggota:**
   - Kuota menghitung `anggota berstatus active` + `undangan berstatus pending yang belum kedaluwarsa` (mencegah celah mengirim 50 undangan sekaligus saat batas 10).
   - Pengecekan dilakukan dengan `FOR UPDATE` pada baris `organization_subscriptions` saat `POST /invitations` dan `POST /invitations/accept`.
3. **Aturan Downgrade (Aman Tanpa Kehilangan Data):**
   - Jika organisasi memiliki 25 anggota aktif lalu turun ke `starter` (batas 10):
     - Seluruh 25 anggota **tetap dapat masuk** dan membaca data lama.
     - Organisasi **tidak dapat mengirim undangan baru** sampai jumlah anggota aktif < 10.
   - Jika fitur yang tidak termasuk paket baru sudah terpakai sebelumnya (mis. override workflow departemen):
     - Data lama tetap terbaca dan PR berjalan tetap selesai; pembuatan/perubahan baru ditolak dengan `403 plan_feature_unavailable`.
4. **Status Langganan & Grace Period:**
   - `trialing`: masa uji coba penuh (opsional, mis. 14 hari).
   - `active`: langganan aktif penuh.
   - `past_due`: pembayaran gagal/terlambat; masuk **grace period 7 hari** dengan banner peringatan di aplikasi.
   - `suspended` (setelah grace period lewat) / `cancelled`: organisasi turun otomatis ke `starter` (atau mode *read-only* — lihat OQ-02).
5. **Hak Akses Billing:**
   - Melihat paket & pemakaian (`GET /billing/subscription`, `GET /billing/plans`): semua anggota berizin `org.manage` (Owner/Admin) — atau `owner` saja untuk aksi upgrade/batal (lihat OQ-03).

---

## 4. Rancangan Skema Database (`00016_subscriptions.sql`)

```sql
-- Katalog paket berlangganan
CREATE TABLE plans (
    code TEXT PRIMARY KEY CHECK (code IN ('starter', 'growth', 'enterprise')),
    name TEXT NOT NULL,
    price_idr BIGINT NOT NULL CHECK (price_idr >= 0),
    billing_interval TEXT NOT NULL DEFAULT 'month' CHECK (billing_interval IN ('month', 'year', 'custom')),
    max_active_members INT CHECK (max_active_members IS NULL OR max_active_members > 0),
    features JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_public BOOLEAN NOT NULL DEFAULT true,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Langganan aktif per organisasi (tepat 1 baris per organisasi)
CREATE TABLE organization_subscriptions (
    organization_id UUID PRIMARY KEY REFERENCES organizations(id),
    plan_code TEXT NOT NULL REFERENCES plans(code),
    status TEXT NOT NULL CHECK (status IN ('trialing', 'active', 'past_due', 'cancelled')),
    current_period_start TIMESTAMPTZ NOT NULL DEFAULT now(),
    current_period_end TIMESTAMPTZ,
    trial_ends_at TIMESTAMPTZ,
    grace_period_ends_at TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT false,
    provider TEXT, -- null (manual/free) | xendit | midtrans | stripe
    provider_customer_id TEXT,
    provider_subscription_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Riwayat tagihan / invoice per organisasi
CREATE TABLE subscription_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    plan_code TEXT NOT NULL REFERENCES plans(code),
    invoice_number TEXT NOT NULL UNIQUE,
    amount_idr BIGINT NOT NULL CHECK (amount_idr >= 0),
    currency TEXT NOT NULL DEFAULT 'IDR',
    status TEXT NOT NULL CHECK (status IN ('open', 'paid', 'failed', 'void')),
    period_start TIMESTAMPTZ NOT NULL,
    period_end TIMESTAMPTZ NOT NULL,
    payment_url TEXT,
    paid_at TIMESTAMPTZ,
    provider TEXT,
    provider_invoice_id TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ix_sub_invoices_org_created
    ON subscription_invoices (organization_id, created_at DESC, id DESC);

-- Idempotensi webhook payment gateway (mencegah pemrosesan ganda saat retry)
CREATE TABLE billing_webhook_events (
    provider TEXT NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, event_id)
);
```

---

## 5. Kontrak API Backend (`/api/v1`)

| Method | Path | Auth / Permission | Fungsi |
|---|---|---|---|
| GET | `/billing/plans` | Bearer | Daftar paket publik beserta harga, batas kuota, dan fitur |
| GET | `/billing/subscription` | Bearer (`org.manage`) | Status paket aktif organisasi, sisa hari periode, dan pemakaian kuota saat ini (`active_members`, `pending_invitations`, `max_active_members`) |
| POST | `/billing/checkout` | Bearer (`org.manage`) | Membuat sesi upgrade / invoice ke payment gateway (Tahap 2) atau ganti paket internal (Tahap 1) |
| POST | `/billing/cancel` | Bearer (`org.manage`) | Menjadwalkan pembatalan di akhir periode (`cancel_at_period_end = true`) |
| GET | `/billing/invoices` | Bearer (`org.manage`) | Riwayat invoice organisasi (keyset pagination) |
| POST | `/webhooks/billing/{provider}` | Publik + Verifikasi Signature HMAC | Menerima callback pembayaran sukses/gagal secara idempoten (di luar auth Bearer, wajib verifikasi signature) |

**Event Audit Trail Baru:**
- `subscription.plan_change`, `subscription.cancel_scheduled`, `subscription.invoice_paid`, `subscription.invoice_failed`, `subscription.past_due`.

---

## 6. Titik Penegakan (*Enforcement Points*) di Backend

Semua pengecekan dipusatkan melalui satu helper service `subscription.Service`:
- `RequireFeature(ctx, orgID, featureKey) error` → mengembalikan `403 plan_feature_unavailable` jika paket tidak mendukung fitur tersebut.
- `CheckMemberQuota(ctx, tx, orgID) error` → mengunci baris `organization_subscriptions`, menghitung anggota aktif + undangan pending, mengembalikan `409 plan_limit_exceeded` bila penuh.

**Lokasi pemanggilan:**
1. `identity.Service.Invite` & `AcceptInvitation` → `CheckMemberQuota`.
2. `approval.Service.SaveDepartmentWorkflow` → `RequireFeature("workflow_override")`.
3. `access.Service.SetRolePermissions` & `SetOverride` → `RequireFeature("custom_rbac")`.
4. `notification.Service` (outbox email) → cek `HasFeature("email_notifications")` sebelum membuat baris `notification_deliveries` email.
5. *(Opsional sesuai OQ-01)* `budget.Service.Create` & `quotation.Service.Create` → `RequireFeature(...)`.

---

## 7. Rancangan UI Frontend

- **Menu baru di grup Administrasi:** `Langganan` (`/billing`, ikon `CreditCard`, hanya tampil untuk pemegang `org.manage`).
- **Halaman `BillingPage.tsx`:**
  1. **Kartu Paket Aktif:** nama paket, status badge (`Aktif` / `Masa Percobaan` / `Tertunggak`), tanggal perpanjangan, serta **progress bar pemakaian anggota** (mis. `7 / 10 anggota aktif`).
  2. **Perbandingan Paket:** 3 kartu (`Starter`, `Growth`, `Enterprise`) dengan tombol *Upgrade* / *Paket Aktif* / *Hubungi Sales*.
  3. **Riwayat Invoice:** tabel nomor invoice, tanggal, paket, nominal IDR, status, dan tautan bayar/unduh.
- **Banner Global di `Layout.tsx`:** muncul otomatis jika `status === "past_due"` dengan tautan langsung ke `/billing`.
- **Pesan Error Ramah:** saat backend membalas `plan_limit_exceeded` atau `plan_feature_unavailable`, tampilkan pesan jelas disertai ajakan upgrade ke `/billing`.

---

## 8. Tahapan Implementasi Bertahap

1. **Tahap 1 — Fondasi Plan, Quota, & UI Billing (Tanpa Payment Gateway):**
   - Migration `00016_subscriptions.sql` + seed 3 paket + backfill organisasi eksisting.
   - Modul `backend/internal/modules/subscription/` (`service.go`, `handler.go`, `subscription_test.go`).
   - Integrasi `CheckMemberQuota` & `RequireFeature` ke modul terkait.
   - Halaman `/billing` di frontend + tes unit.
2. **Tahap 2 — Integrasi Payment Gateway & Webhook:**
   - Adaptor provider (Xendit / Midtrans / Stripe) di `subscription/gateway.go`.
   - Endpoint `POST /billing/checkout` & `POST /webhooks/billing/{provider}` (verifikasi signature + idempotensi `billing_webhook_events`).
   - Tes integrasi webhook sukses, gagal, duplikat (idempoten), dan signature tidak valid.
3. **Tahap 3 — Siklus Tagihan & Notifikasi:**
   - Background job pengecekan periode berakhir / grace period habis -> downgrade otomatis atau `past_due`.
   - Notifikasi in-app & email untuk tagihan berhasil, gagal, dan pengingat sebelum masa aktif habis.

---

## 9. Keputusan Desain (Diputuskan 2 Des 2026)

| ID | Topik | Keputusan Final |
|---|---|---|
| **OQ-01** | Batasan paket `starter` | Dibatasi **10 anggota aktif** (+ pending invitation) serta fitur lanjutan (`workflow_override`, `custom_rbac`, `email_notifications`). Alur inti PR → Approval default → Quotation → PO → Budget tetap dapat digunakan pada `starter`. |
| **OQ-02** | Akhir *grace period* (`past_due`) | **Turun otomatis ke `starter`** setelah grace period 7 hari habis (data lama tetap aman dan dapat diakses). |
| **OQ-03** | Hak akses pengelolaan billing | Pemegang permission **`org.manage`** (default dimiliki `owner` dan `admin`). |
| **OQ-04** | Status awal organisasi baru | Langsung masuk **`starter`** (trial Growth 14 hari dapat diaktifkan kemudian via env bila diperlukan). |
| **OQ-05** | Payment gateway Tahap 2 | **Midtrans** sebagai provider pertama (verifikasi signature SHA-512 & idempotensi `billing_webhook_events`). |
