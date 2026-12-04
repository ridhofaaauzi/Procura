# Security Review & Hardening Modul Subscription Procura

## 1. Tujuan

Dokumen ini berisi checklist keamanan dan panduan audit untuk modul
Subscription Procura. Fokus utamanya adalah melindungi data
antarorganisasi, mencegah manipulasi subscription, menjaga integritas
pembayaran, dan memastikan pembatasan fitur diterapkan di backend.

Prinsip utama:

-   **Secure by default:** akses ditolak secara default kecuali secara
    eksplisit diizinkan.
-   **Least privilege:** setiap user hanya memperoleh hak akses minimum
    yang diperlukan.
-   **Server-side enforcement:** frontend tidak boleh menjadi
    satu-satunya lapisan pengamanan.
-   **Tenant isolation:** data dan operasi satu organisasi tidak boleh
    diakses organisasi lain.
-   **Defense in depth:** gunakan beberapa lapisan validasi dan kontrol
    keamanan.

------------------------------------------------------------------------

## 2. Authentication & Authorization

Pastikan seluruh endpoint subscription menerapkan autentikasi dan
otorisasi yang sesuai.

### Hal yang harus diperiksa

-   Hanya Organization Owner atau Billing Admin (sesuai kebijakan
    produk) yang dapat melakukan upgrade, downgrade, pembatalan, atau
    perubahan metode pembayaran.
-   User biasa hanya dapat melihat informasi yang memang diizinkan.
-   Setiap request memvalidasi hubungan user dengan `organization_id`.
-   Backend tidak mempercayai `organization_id` yang dikirim dari
    frontend tanpa memverifikasi keanggotaan dan hak akses.
-   Terapkan RBAC dan organization-level authorization secara konsisten.
-   Periksa seluruh endpoint untuk mencegah IDOR (Insecure Direct Object
    Reference).
-   Pastikan invoice dan transaksi hanya dapat diakses oleh organisasi
    pemiliknya.

### Contoh skenario pengujian

User dari Organization A mencoba membaca subscription Organization B
dengan mengganti ID pada URL atau request API. Backend harus menolak
permintaan tersebut meskipun user telah terautentikasi.

------------------------------------------------------------------------

## 3. Subscription Integrity & Manipulation

Data penting subscription harus dikendalikan oleh backend dan tidak
boleh dapat diubah secara bebas melalui request user.

### Field sensitif

-   `status`
-   `plan_id`
-   `price`
-   `currency`
-   `starts_at`
-   `expires_at`
-   `trial_ends_at`
-   `canceled_at`
-   `is_active`
-   batas penggunaan dan entitlement

### Rekomendasi

-   Gunakan DTO/request schema dengan field allowlist.
-   Hindari mass assignment atau binding langsung seluruh payload ke
    model/database entity.
-   Ambil harga dan konfigurasi paket dari sumber data backend yang
    tepercaya.
-   Terapkan business rules untuk setiap perubahan paket.
-   Catat perubahan penting ke audit log.
-   Pisahkan operasi yang boleh dilakukan user dari operasi internal
    yang hanya boleh dilakukan sistem.
-   Jangan mengizinkan client mengirim status `active` sebagai bukti
    pembayaran.

------------------------------------------------------------------------

## 4. Payment Security

Jika Procura menggunakan payment gateway, proses aktivasi subscription
harus berdasarkan konfirmasi pembayaran yang telah diverifikasi oleh
backend.

### Alur pembayaran yang disarankan

1.  User memilih paket.
2.  Frontend meminta backend membuat checkout.
3.  Backend mengambil harga dan detail paket dari database.
4.  Backend membuat transaksi dengan payment gateway.
5.  User menyelesaikan pembayaran melalui payment gateway.
6.  Payment gateway mengirim webhook ke backend.
7.  Backend memverifikasi signature dan memvalidasi detail transaksi.
8.  Backend memproses event secara idempotent.
9.  Subscription diaktifkan atau diperpanjang setelah pembayaran valid.

### Kontrol keamanan

-   Verifikasi signature webhook sesuai dokumentasi resmi payment
    gateway.
-   Validasi transaction reference, nominal, mata uang, dan status
    pembayaran.
-   Jangan mengaktifkan subscription berdasarkan redirect atau callback
    frontend.
-   Terapkan idempotency agar webhook berulang tidak memproses
    pembayaran berkali-kali.
-   Cegah replay atau pemrosesan event lama yang tidak lagi relevan.
-   Simpan ID transaksi dari payment gateway sebagai referensi.
-   Jangan menyimpan CVV atau data kartu pembayaran sensitif.
-   Simpan secret key di secret manager atau environment yang aman,
    bukan di repository.
-   Terapkan HTTPS dan validasi request webhook.
-   Sediakan mekanisme rekonsiliasi transaksi jika webhook terlambat
    atau gagal diproses.

> Detail implementasi signature, timestamp, dan replay protection harus
> mengikuti mekanisme yang benar-benar didukung oleh payment gateway
> yang digunakan.

------------------------------------------------------------------------

## 5. Subscription Lifecycle

Tentukan state machine subscription secara eksplisit agar transisi
status tidak terjadi secara sembarangan.

Contoh status yang dapat dipertimbangkan:

  -----------------------------------------------------------------------
  Status                  Makna                   Kebijakan akses
  ----------------------- ----------------------- -----------------------
  `trial`                 Masa percobaan          Sesuai entitlement
                                                  trial

  `active`                Subscription aktif      Sesuai paket

  `past_due`              Pembayaran jatuh        Sesuai kebijakan grace
                          tempo/gagal             period

  `canceled`              Pembatalan telah        Sesuai tanggal efektif
                          dijadwalkan atau        pembatalan
                          berlaku                 

  `expired`               Masa subscription       Akses berbayar
                          berakhir                dihentikan atau
                                                  dibatasi

  `suspended`             Subscription            Akses dibatasi sesuai
                          ditangguhkan            kebijakan
  -----------------------------------------------------------------------

### Hal yang harus diperhatikan

-   Definisikan transisi status yang valid.
-   Gunakan waktu server dalam UTC untuk penyimpanan waktu.
-   Tentukan aturan zona waktu untuk tampilan dan penagihan.
-   Jangan hanya mengandalkan scheduler untuk menentukan hak akses.
-   Periksa status dan entitlement saat backend memproses request ke
    fitur berbayar.
-   Tentukan kebijakan grace period, pembatalan, renewal, dan downgrade.
-   Pastikan pembatalan tidak langsung menghilangkan akses jika
    kebijakan menyatakan akses berlaku sampai akhir periode.
-   Tangani pembayaran terlambat, gagal, refund, chargeback, dan webhook
    yang datang tidak berurutan.

------------------------------------------------------------------------

## 6. Feature & Usage Limit Enforcement

Batas paket harus diterapkan di backend, bukan hanya dengan
menyembunyikan menu atau tombol di frontend.

Contoh batas paket:

  Fitur                 Starter   Professional       Enterprise
  ------------------- --------- -------------- ----------------
  Members                     5             25   Sesuai kontrak
  Purchase Requests          50            500   Sesuai kontrak
  Departments                 2             10   Sesuai kontrak
  Storage                  1 GB          10 GB   Sesuai kontrak

Angka di atas hanya contoh dan harus disesuaikan dengan definisi paket
Procura.

### Rekomendasi teknis

-   Buat satu sumber kebenaran untuk definisi feature entitlement dan
    usage limit.
-   Validasi limit pada setiap operasi yang menambah penggunaan
    resource.
-   Pastikan perhitungan usage menggunakan data backend yang tepercaya.
-   Tangani concurrent request agar dua request tidak sama-sama melewati
    sisa kuota.
-   Gunakan database transaction, locking, atau atomic update sesuai
    kebutuhan.
-   Definisikan cara menghitung resource yang dihapus, diarsipkan, atau
    dibatalkan.
-   Definisikan perilaku ketika paket diturunkan tetapi penggunaan saat
    ini melebihi limit baru.
-   Jangan mempercayai nilai limit dari frontend.

------------------------------------------------------------------------

## 7. Database Security & Data Integrity

Struktur tabel perlu mendukung integritas relasi, auditability, dan
pemisahan data antarorganisasi.

Contoh domain data:

``` text
organizations
subscription_plans
subscriptions
subscription_items
subscription_invoices
payment_transactions
subscription_histories
feature_entitlements
usage_records
```

### Kontrol yang disarankan

-   Gunakan foreign key dan unique constraint yang sesuai.
-   Terapkan constraint untuk mencegah transaksi eksternal diproses
    lebih dari sekali.
-   Tentukan aturan apakah satu organisasi hanya boleh memiliki satu
    subscription aktif.
-   Gunakan database transaction untuk perubahan yang melibatkan
    beberapa tabel.
-   Hindari hard delete pada invoice, transaksi, dan riwayat pembayaran.
-   Batasi hak akses database berdasarkan kebutuhan service.
-   Pastikan query selalu menerapkan organization scope.
-   Evaluasi index berdasarkan pola query aktual.
-   Jangan menyimpan payment secret atau credential di database tanpa
    kebutuhan dan perlindungan yang tepat.

------------------------------------------------------------------------

## 8. API Security

Audit seluruh endpoint subscription, billing, invoice, dan webhook.

Contoh endpoint:

``` http
GET  /api/v1/subscription
POST /api/v1/subscription/checkout
POST /api/v1/subscription/cancel
POST /api/v1/subscription/change-plan

GET  /api/v1/subscription/invoices
GET  /api/v1/subscription/invoices/{id}

POST /api/v1/webhooks/payment
```

Endpoint di atas hanya contoh. Sesuaikan dengan routing Procura yang
sebenarnya.

  Ancaman                  Mitigasi
  ------------------------ -------------------------------------------------------
  IDOR                     Authorization dan tenant scoping pada setiap resource
  Mass assignment          DTO dan field allowlist
  Brute force              Rate limiting
  Replay attack            Idempotency dan validasi event
  Parameter tampering      Validasi server-side
  Privilege escalation     RBAC dan pemeriksaan permission
  Webhook spoofing         Signature verification
  Information disclosure   Response filtering dan error handling aman

### Hal tambahan

-   Terapkan rate limit pada endpoint checkout, perubahan subscription,
    dan endpoint sensitif.
-   Validasi ukuran dan format payload.
-   Jangan mengembalikan stack trace atau detail internal database
    kepada client.
-   Pastikan CORS dikonfigurasi secara ketat sesuai kebutuhan.
-   Jangan mencatat access token, secret, atau data pembayaran sensitif
    ke log.

------------------------------------------------------------------------

## 9. Audit Logging & Monitoring

Catat aktivitas penting agar perubahan subscription dapat ditelusuri.

Aktivitas yang perlu dicatat:

-   Subscription dibuat atau diaktifkan.
-   Upgrade dan downgrade paket.
-   Pembatalan dan renewal.
-   Pembayaran berhasil, gagal, refund, atau chargeback.
-   Perubahan status subscription.
-   Perubahan konfigurasi entitlement.
-   Percobaan akses lintas organisasi.
-   Percobaan penggunaan fitur yang tidak diizinkan.

Informasi log yang dapat disimpan:

-   `organization_id`
-   `actor_id` atau identitas sistem
-   `action`
-   referensi resource terkait
-   ringkasan perubahan sebelum dan sesudah
-   timestamp
-   correlation/request ID
-   IP address dan user agent jika sesuai kebijakan privasi

Audit log harus memiliki kontrol akses yang ketat dan tidak dapat diubah
oleh user biasa. Hindari menyimpan password, token, secret key, CVV,
atau data sensitif lainnya.

------------------------------------------------------------------------

## 10. Prioritas Implementasi

  -----------------------------------------------------------------------
  Prioritas               Area                    Keterangan
  ----------------------- ----------------------- -----------------------
  P0 - Critical           Organization-level      Mencegah akses
                          authorization           subscription lintas
                                                  organisasi

  P0 - Critical           Backend subscription    Mencegah manipulasi
                          validation              status dan paket

  P0 - Critical           Payment verification    Memastikan aktivasi
                                                  berdasarkan pembayaran
                                                  valid

  P0 - Critical           Feature limit           Mencegah bypass batas
                          enforcement             paket

  P0 - Critical           Transaction &           Mencegah pemrosesan
                          idempotency             ganda dan inkonsistensi

  P1 - High               Audit logging           Menyediakan jejak
                                                  perubahan

  P1 - High               Rate limiting           Mengurangi
                                                  penyalahgunaan endpoint

  P1 - High               Lifecycle handling      Menangani renewal,
                                                  expiry, cancellation,
                                                  dan grace period

  P1 - High               Usage monitoring        Memantau penggunaan
                                                  resource

  P2 - Medium             Security alerting       Memberi peringatan atas
                                                  aktivitas mencurigakan

  P2 - Medium             Anomaly detection       Mengidentifikasi pola
                                                  penggunaan tidak normal
  -----------------------------------------------------------------------

------------------------------------------------------------------------

# 11. Prompt Security Audit untuk AI Coding Assistant

## Role

Bertindak sebagai Senior Backend Engineer, Application Security
Engineer, dan SaaS Security Auditor yang berpengalaman membangun sistem
subscription berbasis multi-tenant menggunakan Golang.

## Objective

Lakukan audit menyeluruh terhadap modul Subscription Procura untuk
mengidentifikasi potensi kerentanan keamanan, celah authorization,
manipulasi subscription, penyalahgunaan payment flow, serta
inkonsistensi data.

Jangan langsung melakukan perubahan kode sebelum audit dan analisis awal
selesai.

## Scope of Review

### A. Authentication & Authorization

-   Audit RBAC dan organization-level authorization.
-   Identifikasi potensi IDOR dan privilege escalation.
-   Pastikan hanya user dengan permission yang sesuai dapat mengelola
    subscription.
-   Pastikan data subscription, invoice, dan transaksi tidak dapat
    diakses lintas organisasi.
-   Periksa apakah backend mempercayai `organization_id` dari request
    tanpa validasi kepemilikan atau keanggotaan.

### B. Subscription Integrity

-   Pastikan status subscription tidak dapat dimanipulasi melalui
    frontend atau request API.
-   Validasi perubahan plan, status, price, dan expiration.
-   Periksa kemungkinan mass assignment.
-   Pastikan perubahan subscription mengikuti business rules dan
    transisi status yang valid.
-   Pastikan harga dan konfigurasi paket bersumber dari backend.

### C. Payment Security

-   Audit integrasi payment gateway dan webhook verification jika sudah
    tersedia.
-   Pastikan signature webhook diverifikasi sesuai dokumentasi provider.
-   Implementasikan idempotency untuk mencegah pemrosesan event
    berulang.
-   Periksa risiko replay attack dan duplicate payment processing.
-   Validasi nominal, mata uang, transaction reference, dan status
    pembayaran.
-   Pastikan subscription hanya aktif setelah pembayaran terverifikasi.
-   Periksa penanganan refund, chargeback, dan webhook yang datang tidak
    berurutan.

### D. Feature & Usage Limit

-   Pastikan seluruh limit ditegakkan di backend.
-   Audit kemungkinan bypass feature restrictions.
-   Periksa race condition pada penggunaan resource.
-   Pastikan usage calculation konsisten dan tidak dapat dimanipulasi.
-   Periksa perilaku sistem ketika usage melebihi limit setelah
    downgrade.

### E. Database Security

-   Audit foreign key, unique constraint, dan database transaction.
-   Periksa kemungkinan duplicate active subscriptions.
-   Pastikan riwayat pembayaran tidak dapat dimanipulasi.
-   Evaluasi indexing dan query yang digunakan.
-   Periksa konsistensi data ketika terjadi kegagalan di tengah proses.

### F. API Security

-   Audit seluruh endpoint subscription, billing, invoice, dan webhook.
-   Periksa IDOR, mass assignment, rate limiting, dan information
    disclosure.
-   Pastikan error response tidak membocorkan informasi internal.
-   Periksa validasi input dan kontrol akses pada setiap endpoint.

### G. Audit Logging & Monitoring

-   Pastikan perubahan subscription tercatat.
-   Pastikan audit log tidak dapat dimodifikasi oleh user biasa.
-   Hindari menyimpan secret atau informasi pembayaran sensitif.
-   Pastikan aktivitas mencurigakan dapat ditelusuri melalui log.

## Security Testing Requirements

Lakukan pengujian terhadap skenario berikut:

1.  User Organization A mencoba mengakses subscription Organization B.
2.  Employee mencoba melakukan upgrade atau downgrade subscription tanpa
    permission.
3.  User mencoba mengubah harga subscription melalui request API.
4.  User mencoba mengaktifkan subscription tanpa pembayaran
    terverifikasi.
5.  Webhook yang sama dikirim berulang kali.
6.  Webhook dengan signature tidak valid dikirimkan.
7.  Dua request checkout diproses secara bersamaan.
8.  Subscription expired tetapi user mencoba mengakses fitur premium.
9.  User mencoba melewati batas penggunaan paket.
10. User mencoba mengakses invoice milik organisasi lain.
11. User mencoba mengubah subscription melalui mass assignment.
12. Concurrent requests mencoba menggunakan resource yang tersisa.
13. Webhook pembayaran lama datang setelah status transaksi berubah.
14. User mencoba melakukan pembatalan atau perubahan paket tanpa hak
    akses.
15. Terjadi kegagalan database ketika proses aktivasi subscription
    berlangsung.

Gunakan automated tests dan integration tests jika infrastruktur proyek
mendukungnya. Jangan melakukan pengujian destruktif terhadap environment
production.

## Implementation Rules

-   Ikuti arsitektur, coding conventions, dan pola desain yang sudah
    digunakan Procura.
-   Jangan melakukan refactor besar tanpa alasan teknis yang jelas.
-   Terapkan prinsip least privilege dan secure-by-default.
-   Pastikan perubahan kompatibel dengan struktur database yang ada.
-   Hindari hardcoded subscription rules.
-   Jangan mempercayai data sensitif dari frontend.
-   Gunakan database transaction untuk operasi kritis.
-   Terapkan idempotency pada proses yang dapat dipanggil berulang.
-   Tambahkan automated security tests untuk setiap perbaikan.
-   Jangan menambahkan dependency baru sebelum mengevaluasi kebutuhan
    dan risikonya.
-   Jangan mengubah business rules yang sudah ditetapkan tanpa
    menjelaskan dampaknya.

## Expected Output

### Tahap 1 - Audit

Sebelum mengubah kode, berikan laporan yang mencakup:

1.  Ringkasan hasil security audit.
2.  Daftar vulnerability yang ditemukan.
3.  Tingkat risiko: Critical, High, Medium, atau Low.
4.  Lokasi vulnerability: file, function, endpoint, dan alur terkait.
5.  Bukti atau skenario yang menunjukkan masalah.
6.  Dampak terhadap keamanan dan integritas data.
7.  Rekomendasi perbaikan.
8.  Implementation plan berdasarkan prioritas.

Bedakan antara: - Vulnerability yang terbukti ditemukan. - Potensi
risiko yang perlu diverifikasi. - Kontrol keamanan yang belum
tersedia. - Area yang tidak dapat diaudit karena implementasinya belum
ada.

### Tahap 2 - Implementation

Setelah hasil audit disampaikan, lakukan perbaikan secara bertahap
berdasarkan prioritas.

Untuk setiap perbaikan: - Jelaskan perubahan yang dilakukan. - Sebutkan
file yang diubah. - Jelaskan alasan teknis dan dampak perubahan. -
Tambahkan atau perbarui automated tests. - Jalankan test yang relevan. -
Laporkan hasil test secara jujur.

### Tahap 3 - Final Verification

Berikan laporan akhir yang mencakup:

1.  Vulnerability yang berhasil diperbaiki.
2.  Vulnerability yang belum dapat diperbaiki dan alasannya.
3.  Daftar file yang berubah.
4.  Hasil automated tests.
5.  Risiko yang masih tersisa.
6.  Rekomendasi tindak lanjut sebelum production deployment.

## Important Rules

-   Jangan mengklaim vulnerability sudah diperbaiki sebelum implementasi
    dan pengujian berhasil dilakukan.
-   Jangan menganggap frontend validation sebagai kontrol keamanan.
-   Jangan mengasumsikan payment gateway sudah aman tanpa memeriksa
    implementasinya.
-   Jangan mengarang file, endpoint, function, atau struktur database
    yang tidak ditemukan di repository.
-   Jika payment gateway belum diintegrasikan, dokumentasikan kebutuhan
    keamanannya sebagai rekomendasi, bukan sebagai vulnerability yang
    sudah terbukti.
-   Prioritaskan keamanan data antarorganisasi dan integritas transaksi.
