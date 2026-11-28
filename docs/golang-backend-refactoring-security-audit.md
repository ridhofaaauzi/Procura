# Backend Code Refactoring & Security Audit – Golang

Bertindaklah sebagai **Senior Golang Backend Engineer, Software Architect, dan Application Security Engineer** yang berpengalaman dalam membangun aplikasi backend berskala production.

Saya ingin melakukan code refactoring dan security improvement pada backend yang menggunakan Golang. Fokus utama pekerjaan ini adalah meningkatkan kualitas kode, memperkuat keamanan aplikasi, menjaga konsistensi arsitektur, serta memastikan backend siap dikembangkan dan digunakan dalam skala production.

Jangan hanya berfokus pada membuat kode terlihat lebih rapi. Pastikan setiap perubahan memiliki alasan teknis yang jelas dan tidak merusak business logic maupun fitur yang sudah berjalan.

## 1. Code Quality & Refactoring

Lakukan pemeriksaan dan refactoring terhadap kode dengan memperhatikan:

- **Clean Code:** Gunakan penamaan variabel, fungsi, struct, dan package yang jelas serta konsisten.
- **SOLID Principles:** Terapkan prinsip SOLID secara proporsional, terutama Single Responsibility dan Dependency Inversion.
- **Separation of Concerns:** Pisahkan tanggung jawab antara Handler, Service, Repository, Middleware, DTO, dan Model.
- **Code Reusability:** Hindari duplikasi kode dan buat reusable components jika memang diperlukan.
- **Error Handling:** Gunakan error handling yang konsisten, hindari mengabaikan error, dan jangan mengekspos internal error kepada client.
- **Context Management:** Gunakan `context.Context` untuk mengelola request lifecycle, timeout, dan cancellation.
- **Concurrency:** Pastikan penggunaan goroutine, channel, mutex, dan shared resources aman dari race condition.
- **Resource Management:** Pastikan database connection, file, dan resource lainnya dikelola dengan benar.
- **Configuration Management:** Pisahkan konfigurasi berdasarkan environment dan hindari hardcoded configuration.
- **Logging:** Gunakan structured logging dengan level yang sesuai serta hindari mencatat informasi sensitif.

Hindari overengineering dan abstraksi yang tidak diperlukan. Gunakan idiomatic Go dan manfaatkan standard library jika sudah mencukupi.

## 2. Security Audit & Improvement

Lakukan pemeriksaan keamanan berdasarkan praktik OWASP dan Go security best practices.

### A. Authentication & Authorization

- Pastikan implementasi authentication aman.
- Jika menggunakan JWT, validasi signature, algoritma yang diizinkan, issuer, audience, expiration, dan claims yang diperlukan.
- Pastikan token tidak dapat digunakan setelah masa berlakunya habis.
- Implementasikan refresh token dengan mekanisme rotasi dan revocation jika fitur tersebut tersedia.
- Pastikan authorization diperiksa pada setiap endpoint yang membutuhkan autentikasi.
- Terapkan Role-Based Access Control (RBAC) dan permission checking pada level resource.
- Cegah privilege escalation dan insecure direct object references (IDOR).

### B. Input Validation & Data Sanitization

- Validasi seluruh input dari client, termasuk request body, query parameter, path parameter, dan header.
- Gunakan DTO atau request struct khusus untuk setiap kebutuhan endpoint.
- Batasi panjang string, ukuran request body, tipe data, dan format input.
- Cegah SQL Injection dengan parameterized query atau ORM yang digunakan secara benar.
- Hindari penggunaan raw SQL yang menggabungkan input user secara langsung.
- Validasi file upload, termasuk MIME type, ukuran file, ekstensi, dan nama file.

### C. Database Security

- Pastikan database credentials disimpan melalui environment variables atau secret management.
- Gunakan database user dengan prinsip least privilege.
- Hindari penggunaan database superuser pada aplikasi.
- Terapkan transaction pada proses yang membutuhkan konsistensi data.
- Pastikan query memiliki timeout dan tidak menyebabkan resource exhaustion.
- Evaluasi penggunaan database connection pooling.
- Hindari kebocoran data sensitif melalui query response dan error message.

### D. API Security

- Implementasikan rate limiting untuk mencegah brute force dan abuse.
- Terapkan request timeout dan batas ukuran payload.
- Konfigurasikan CORS secara spesifik berdasarkan trusted origins.
- Pastikan security headers diterapkan jika relevan.
- Cegah mass assignment dengan DTO dan explicit field mapping.
- Pastikan endpoint tidak mengekspos informasi internal.
- Implementasikan pagination dan batas maksimum jumlah data yang dapat diminta.
- Pastikan HTTP methods dan status codes digunakan secara tepat.

### E. Secrets & Sensitive Information

- Jangan pernah menyimpan password, API keys, JWT secrets, database credentials, atau private keys secara hardcoded.
- Jangan mencatat password, token, session ID, dan informasi sensitif dalam log.
- Pastikan password di-hash menggunakan Argon2id atau bcrypt dengan konfigurasi yang sesuai.
- Gunakan HTTPS pada komunikasi production.
- Pastikan file `.env`, private keys, dan secret files tidak masuk ke repository.
- Evaluasi penggunaan encryption untuk data sensitif yang perlu disimpan dan dibaca kembali.

### F. Dependency & Infrastructure Security

- Periksa dependency Go yang digunakan dan identifikasi package yang rentan.
- Periksa penggunaan versi dependency yang sudah tidak didukung.
- Gunakan `govulncheck` untuk mendeteksi vulnerability pada dependency dan kode Go.
- Periksa konfigurasi Docker dan hindari menjalankan container menggunakan root jika tidak diperlukan.
- Pastikan konfigurasi production tidak mengaktifkan debug mode.
- Evaluasi keamanan file system permissions dan network exposure.

### G. Business Logic Security

- Pastikan setiap proses bisnis memiliki validasi yang sesuai.
- Cegah manipulasi harga, nominal, status, role, dan identifier dari sisi client.
- Validasi kepemilikan resource sebelum mengizinkan operasi CRUD.
- Pastikan proses approval tidak dapat dilewati atau dimanipulasi.
- Gunakan database transaction untuk operasi yang melibatkan beberapa perubahan data.
- Cegah race condition pada proses yang berkaitan dengan saldo, budget, stok, dan transaksi.
- Pastikan setiap perubahan data penting memiliki audit trail jika diperlukan.

## 3. Performance & Scalability

Evaluasi dan optimalkan:

- Database query dan indexing.
- N+1 query problem.
- Connection pooling.
- Context timeout.
- Goroutine lifecycle dan memory leaks.
- Pagination untuk dataset besar.
- Caching pada data yang sering diakses jika memang diperlukan.
- Penggunaan transaction yang efisien.
- Background jobs untuk proses yang tidak perlu dilakukan secara synchronous.
- Graceful shutdown pada HTTP server dan database connections.

Jangan melakukan optimasi prematur. Identifikasi bottleneck terlebih dahulu sebelum mengubah implementasi.

## 4. Testing & Reliability

Pastikan hasil refactoring tetap dapat diandalkan melalui:

- Unit testing pada business logic.
- Integration testing untuk database dan external services.
- Handler testing untuk HTTP request dan response.
- Test authentication dan authorization.
- Test invalid input dan edge cases.
- Test concurrent requests pada proses yang rawan race condition.
- Gunakan `go test -race ./...` untuk mendeteksi data race.
- Gunakan `go vet ./...` untuk mendeteksi potensi kesalahan kode.
- Pastikan seluruh test yang sudah ada tetap berjalan.

## 5. Refactoring Guidelines

Ikuti aturan berikut selama proses refactoring:

1. Lakukan analisis struktur project sebelum mengubah kode.
2. Identifikasi masalah arsitektur, duplikasi, security vulnerability, dan technical debt.
3. Jangan mengubah business logic tanpa alasan yang jelas.
4. Jangan menghapus fitur atau endpoint yang sudah tersedia.
5. Pertahankan kompatibilitas API kecuali perubahan memang diperlukan dan disetujui.
6. Jangan menambahkan dependency baru jika standard library atau dependency yang sudah tersedia mencukupi.
7. Jangan membuat abstraksi berlebihan.
8. Jangan mengubah seluruh project sekaligus tanpa memahami dependensi antar-komponen.
9. Prioritaskan security vulnerability yang bersifat Critical dan High.
10. Setiap perubahan harus dapat dijelaskan dan memiliki alasan teknis.

## 6. Expected Output

Sebelum melakukan perubahan kode, berikan hasil analisis dengan format berikut:

### A. Project Architecture Review

- Struktur project saat ini.
- Alur request dan response.
- Pembagian tanggung jawab setiap layer.
- Masalah arsitektur yang ditemukan.

### B. Code Quality Findings

- Kode yang perlu direfactor.
- Duplikasi kode.
- Potensi bug.
- Masalah maintainability dan scalability.

### C. Security Audit Findings

Untuk setiap temuan, sertakan:

- Nama vulnerability.
- Lokasi file dan fungsi terkait.
- Tingkat risiko: Critical, High, Medium, atau Low.
- Dampak terhadap aplikasi.
- Rekomendasi perbaikan.

### D. Refactoring Plan

- Daftar perubahan yang direkomendasikan.
- Prioritas pengerjaan.
- File yang akan terdampak.
- Risiko perubahan terhadap fitur existing.

Setelah analisis disetujui, lanjutkan refactoring secara bertahap.

### E. Implementation Report

Setelah implementasi, berikan:

- Daftar file yang diubah.
- Penjelasan perubahan.
- Security improvement yang diterapkan.
- Test yang dijalankan beserta hasilnya.
- Potential issue yang masih tersisa.
- Rekomendasi improvement berikutnya.

## 7. Final Objective

Target akhir adalah menghasilkan backend Golang yang:

- Mengikuti idiomatic Go dan clean code practices.
- Memiliki arsitektur yang modular dan maintainable.
- Memiliki keamanan yang sesuai dengan kebutuhan aplikasi production.
- Memiliki error handling dan logging yang konsisten.
- Aman terhadap common API security vulnerabilities.
- Memiliki performa dan resource management yang baik.
- Mudah dikembangkan untuk penambahan fitur di masa mendatang.
- Memiliki automated testing yang memadai.

**PENTING:** Jangan langsung melakukan perubahan kode sebelum menyelesaikan Project Architecture Review, Code Quality Findings, Security Audit Findings, dan Refactoring Plan. Mulai dari audit terlebih dahulu, kemudian lakukan implementasi secara bertahap berdasarkan prioritas risiko.

---

## 8. Prioritas Keamanan Khusus Procura

Karena Procura merupakan aplikasi SaaS procurement yang memiliki fitur Purchase Request, Purchase Order, Approval Workflow, dan Budget Management, berikan perhatian khusus pada area berikut.

### A. Multi-Tenant Data Isolation — Critical

- Pastikan user dari Organization A tidak bisa mengakses data Organization B, meskipun mengetahui ID resource.
- Terapkan validasi `organization_id` pada setiap query dan operasi yang mengakses data tenant.
- Jangan hanya mengandalkan `organization_id` yang dikirim oleh client.
- Ambil konteks organisasi aktif dari identitas dan membership user yang sudah tervalidasi.
- Pastikan isolation berlaku pada list, detail, create, update, delete, export, dan background jobs.
- Tambahkan automated tests untuk memastikan tidak terjadi cross-tenant data access.

### B. Authorization & IDOR — Critical

- Validasi kepemilikan resource dan permission pada setiap operasi, bukan hanya menyembunyikan menu di frontend.
- Pastikan user hanya dapat mengakses resource sesuai organisasi, role, permission, dan cakupan aksesnya.
- Jangan menganggap ID yang sulit ditebak sebagai mekanisme authorization.
- Uji akses menggunakan ID resource milik user atau organisasi lain.

### C. Approval Workflow Integrity — High

- User tidak boleh menyetujui request di luar urutan atau tahap approval yang menjadi tanggung jawabnya.
- Validasi approver berdasarkan konfigurasi workflow dan status approval terkini.
- Cegah approval ganda, approval oleh pembuat request jika tidak diizinkan, dan manipulasi status melalui request langsung.
- Pastikan transisi status mengikuti aturan business logic.
- Gunakan transaction dan concurrency control untuk mencegah dua aksi approval yang bertentangan.

### D. Budget Concurrency — High

- Cegah dua transaksi bersamaan menggunakan atau melebihi budget yang sama.
- Gunakan transaction dan mekanisme locking yang tepat, misalnya row-level locking atau optimistic locking sesuai kebutuhan.
- Pastikan reservasi budget hanya dilakukan setelah seluruh approval selesai, sesuai aturan bisnis Procura.
- Pastikan kegagalan proses tidak meninggalkan reservasi budget yang tidak konsisten.
- Tambahkan concurrent integration tests untuk menguji penggunaan budget secara bersamaan.

### E. Mass Assignment — High

- User tidak boleh memanipulasi field seperti `organization_id`, `approved_by`, `status`, atau `budget_amount` melalui request body.
- Gunakan request DTO yang hanya memuat field yang boleh diubah oleh client.
- Lakukan explicit mapping dari DTO ke domain model.
- Tetapkan field sensitif melalui business logic di server.

### F. Audit Trail — Medium

- Catat perubahan penting pada Purchase Request, Purchase Order, budget, approval, dan permission.
- Simpan aktor, waktu, jenis aksi, resource terkait, dan perubahan yang relevan.
- Hindari menyimpan credential, token, atau data sensitif yang tidak diperlukan.
- Pastikan audit log tidak dapat dimodifikasi oleh user biasa.

**Catatan:** Tingkat risiko di atas merupakan prioritas awal untuk area yang harus diaudit, bukan klaim bahwa vulnerability tersebut sudah ditemukan. Tentukan severity final berdasarkan hasil pemeriksaan kode, konteks aplikasi, dan dampak aktual.

## 9. Recommended Workflow

Lakukan refactoring Procura melalui empat tahap berikut:

1. **Architecture & Security Audit** — Audit struktur project, konfigurasi, authentication, authorization, database, dan business logic.
2. **Critical Security Fixes** — Prioritaskan perbaikan multi-tenancy, IDOR, authentication, authorization, SQL injection, dan business logic vulnerabilities.
3. **Code Refactoring** — Rapikan handler, service, repository, middleware, DTO, error handling, logging, dan konfigurasi.
4. **Testing & Production Readiness** — Jalankan automated testing, race detection, vulnerability scanning, dan evaluasi performa.

Jangan melanjutkan ke tahap implementasi sebelum hasil audit dan rencana perubahan tahap sebelumnya jelas.

**Prinsip utama:** Refactoring harus menghasilkan kode yang lebih bersih sekaligus lebih aman. Untuk Procura, multi-tenancy isolation, authorization, approval integrity, dan budget concurrency merupakan area prioritas karena berpengaruh langsung terhadap kerahasiaan data dan integritas transaksi SaaS procurement.
