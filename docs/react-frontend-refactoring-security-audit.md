Bertindaklah sebagai **Senior React Engineer, Frontend Architect, dan Application Security Engineer** yang berpengalaman membangun aplikasi SaaS berskala production.

Saya mengembangkan frontend Procura menggunakan stack:

- **React** sebagai UI library.
- **React Router** untuk routing dan navigasi.
- **TanStack Query** untuk server-state management, data fetching, caching, dan mutation.
- **Tailwind CSS** untuk styling.
- **shadcn/ui** sebagai fondasi komponen UI.
- **TypeScript** jika project telah menggunakannya; pertahankan konsistensi tipe dan jangan mengubah konfigurasi bahasa tanpa alasan serta persetujuan.

Lakukan audit dan refactoring secara bertahap agar frontend memiliki arsitektur yang maintainable, aman, konsisten, responsif, dan siap digunakan dalam production.

Jangan langsung mengubah seluruh kode. Pahami struktur dan implementasi yang sudah ada terlebih dahulu. Pertahankan business flow, perilaku UI, integrasi API, dan fitur yang sudah berjalan kecuali perubahan memang diperlukan dan disetujui.

---

## 1. Architecture Review & Code Quality

Periksa struktur project dan tanggung jawab setiap bagian.

Perhatikan:

- **Component Architecture:** Pisahkan komponen berdasarkan tanggung jawab dan tingkat penggunaan. Hindari komponen terlalu besar yang menangani banyak hal sekaligus.
- **Separation of Concerns:** Pisahkan UI, business logic, API communication, hooks, utilities, types, dan konfigurasi.
- **Reusability:** Buat reusable components hanya jika terdapat kebutuhan dan pola penggunaan yang jelas.
- **Single Responsibility:** Setiap komponen, hook, dan utility sebaiknya memiliki tanggung jawab yang terdefinisi.
- **Naming Convention:** Gunakan penamaan file, folder, komponen, hooks, functions, dan variables yang konsisten.
- **Type Safety:** Hindari `any` dan type assertion yang tidak diperlukan. Gunakan tipe yang jelas untuk API response, request payload, form, dan domain model.
- **Error Handling:** Tangani error secara konsisten, termasuk API error, network error, validation error, dan unexpected error.
- **Code Duplication:** Identifikasi logic atau UI yang berulang dan tentukan apakah layak diabstraksikan.
- **Dependency Management:** Hindari dependency berlebihan dan periksa package yang tidak digunakan.
- **Maintainability:** Pastikan struktur mudah dipahami dan dikembangkan oleh developer lain.

Gunakan idiomatic React dan praktik React modern yang sesuai dengan versi dependency project. Hindari overengineering, premature abstraction, dan refactoring hanya demi mengubah struktur folder.

## 2. React Router & Routing Architecture

Audit implementasi routing dengan memperhatikan:

- Gunakan konfigurasi route yang terorganisasi dan konsisten.
- Kelompokkan route berdasarkan domain atau fitur jika sesuai dengan struktur aplikasi.
- Pastikan nested routes dan layout routes digunakan secara tepat.
- Implementasikan route-level error handling atau error boundary jika didukung oleh konfigurasi React Router yang digunakan.
- Pastikan halaman 404 dan halaman error tersedia.
- Hindari duplikasi konfigurasi route.
- Pastikan navigasi, redirect, dan parameter route memiliki perilaku yang konsisten.
- Gunakan lazy loading dan code splitting untuk route yang memang membutuhkan pemisahan bundle.
- Pastikan route yang memerlukan autentikasi memiliki pemeriksaan session atau authentication state.
- Pastikan route dengan hak akses tertentu memiliki pemeriksaan permission di sisi frontend.
- Hindari redirect loop ketika session berakhir atau user tidak memiliki akses.

### Authentication & Protected Routes

- Buat mekanisme protected route yang konsisten.
- Bedakan kondisi loading authentication, unauthenticated, dan authenticated.
- Pastikan user yang belum login diarahkan ke halaman login sesuai kebutuhan aplikasi.
- Pastikan user yang sudah login tidak dapat mengakses halaman guest-only jika memang tidak diperbolehkan.
- Pastikan return URL atau redirect destination divalidasi agar tidak menjadi open redirect.
- Jangan menganggap protected route sebagai pengganti authorization backend.

### Authorization & Permission-based UI

- Gunakan permission yang berasal dari sumber terpercaya, seperti response backend setelah user terautentikasi.
- Sembunyikan atau nonaktifkan menu, tombol, dan action sesuai permission.
- Pastikan pemeriksaan permission konsisten antara sidebar, navigation, page, dan component action.
- Hindari hardcoded role checks yang tersebar di banyak komponen.
- Buat helper atau hook permission jika pola penggunaannya memang berulang.
- Jangan mengandalkan frontend untuk mencegah akses data. Backend tetap harus memvalidasi setiap request.

## 3. TanStack Query – Server State Management

Lakukan audit menyeluruh pada penggunaan TanStack Query.

### Query Management

- Gunakan query keys yang konsisten dan terstruktur.
- Hindari query key yang tidak stabil atau dibuat secara tidak konsisten.
- Pisahkan query options atau query hooks berdasarkan domain jika sesuai kebutuhan.
- Pastikan query memiliki parameter yang tepat dan tidak melakukan fetch ketika prasyarat belum terpenuhi.
- Gunakan `enabled` secara tepat untuk conditional fetching.
- Hindari duplicate fetching yang tidak diperlukan.
- Hindari memanggil API yang sama dari beberapa komponen tanpa strategi cache yang jelas.
- Evaluasi `staleTime`, `gcTime`, retry, refetch behavior, dan cache policy berdasarkan karakteristik data.
- Jangan menggunakan konfigurasi cache global yang sama untuk seluruh jenis data tanpa pertimbangan.
- Pastikan data sensitif tidak bertahan di cache setelah logout atau pergantian akun.

### Mutation Management

- Gunakan mutation untuk operasi create, update, delete, approve, reject, dan proses perubahan data lainnya.
- Pastikan invalidation query dilakukan pada query key yang relevan.
- Hindari invalidation seluruh cache jika hanya sebagian data yang berubah.
- Gunakan optimistic update hanya ketika aman dan memiliki rollback yang benar.
- Pastikan tombol aksi memiliki loading state dan mencegah pengiriman request berulang.
- Tangani mutation error dan tampilkan feedback yang dapat dipahami user.
- Pastikan perubahan status penting mengikuti response backend, bukan hanya asumsi frontend.

### Loading, Error & Empty States

Pastikan setiap halaman atau komponen yang mengambil data memiliki state yang sesuai:

- Initial loading.
- Background fetching jika relevan.
- Error state.
- Empty state.
- Success state.
- Mutation pending state.

Gunakan skeleton loading yang konsisten dengan struktur konten. Hindari loading indicator yang menyebabkan layout bergeser secara berlebihan.

### Pagination & Filtering

- Gunakan server-side pagination untuk dataset besar.
- Sinkronkan filter, sorting, dan pagination dengan URL jika sesuai kebutuhan halaman.
- Reset page ketika filter berubah jika diperlukan.
- Batasi ukuran page yang dapat diminta.
- Hindari mengambil seluruh dataset hanya untuk melakukan filtering di browser.
- Pertahankan filter state ketika navigasi jika memang diharapkan oleh alur pengguna.

## 4. Frontend Security Audit

Lakukan pemeriksaan berdasarkan OWASP guidance dan praktik keamanan aplikasi React.

### A. Authentication & Session Handling

- Periksa cara access token, refresh token, atau session dikelola.
- Jika menggunakan cookie untuk session atau token, pastikan konfigurasi `HttpOnly`, `Secure`, dan `SameSite` sesuai kebutuhan deployment.
- Hindari menyimpan token jangka panjang di `localStorage` atau `sessionStorage` jika tersedia pendekatan cookie yang lebih aman.
- Jangan pernah menaruh credential, secret key, atau private key di source code frontend.
- Pastikan proses logout membersihkan authentication state dan cache data sensitif.
- Tangani session expiration dan refresh token failure secara konsisten.
- Hindari refresh token request berulang atau race condition saat banyak request menerima status 401 secara bersamaan.
- Pastikan redirect setelah logout tidak membawa informasi sensitif.

Catatan: pilihan penyimpanan token harus disesuaikan dengan arsitektur authentication backend. Jika menggunakan cookie, evaluasi juga perlindungan CSRF.

### B. XSS (Cross-Site Scripting)

- Hindari penggunaan `dangerouslySetInnerHTML` kecuali benar-benar diperlukan.
- Jika HTML dari sumber eksternal harus dirender, lakukan sanitasi menggunakan library yang terpelihara.
- Jangan memasukkan input user secara langsung ke HTML.
- Hindari penggunaan `eval` atau dynamic code execution.
- Validasi dan sanitasi data sebelum menampilkannya sesuai konteks.
- Evaluasi Content Security Policy (CSP) pada konfigurasi server atau deployment.
- Jangan menganggap React escaping sebagai perlindungan untuk semua konteks, terutama URL, HTML mentah, dan script.

### C. CSRF (Cross-Site Request Forgery)

Jika authentication menggunakan cookie:

- Evaluasi kebutuhan CSRF protection pada endpoint yang mengubah data.
- Pastikan konfigurasi `SameSite` sesuai dengan arsitektur deployment.
- Gunakan mekanisme CSRF token jika diperlukan oleh backend.
- Pastikan frontend mengirim CSRF token sesuai kontrak API.
- Jangan mengandalkan CORS sebagai satu-satunya perlindungan CSRF.

### D. API Communication & Network Security

- Gunakan HTTPS untuk komunikasi production.
- Gunakan satu konfigurasi API client yang konsisten.
- Hindari hardcoded API URL dan pisahkan konfigurasi berdasarkan environment.
- Pastikan error response tidak menampilkan stack trace atau informasi internal kepada user.
- Atur timeout dan cancellation request jika relevan.
- Gunakan `AbortSignal` atau mekanisme cancellation yang didukung oleh library HTTP dan TanStack Query.
- Hindari mengirim data sensitif yang tidak diperlukan.
- Pastikan API client tidak secara otomatis mengirim credential ke origin yang tidak dipercaya.
- Tangani status 401, 403, 404, 409, 422, dan 5xx secara konsisten.

### E. Input Validation & Forms

- Validasi input di frontend untuk meningkatkan user experience.
- Jangan menganggap validasi frontend sebagai pengganti validasi backend.
- Validasi tipe, format, panjang, dan batas nilai input.
- Pastikan field sensitif atau field yang tidak boleh diedit tidak dapat dimanipulasi hanya dengan mengubah UI.
- Hindari mempercayai nilai harga, nominal, budget, role, status, atau identifier yang berasal dari browser.
- Pastikan form mencegah double submission.
- Tampilkan validation error dari backend dengan jelas dan aman.
- Pastikan file upload memiliki batas ukuran dan validasi tipe file di frontend, sementara validasi final tetap dilakukan backend.

### F. Sensitive Data Exposure

- Jangan menyimpan password, token, API secret, atau private key di source code.
- Jangan mencatat token, password, session identifier, atau data sensitif pada console log.
- Hindari menampilkan informasi internal pada error message.
- Pastikan data sensitif tidak ikut dimasukkan ke URL, query string, analytics, atau browser logs.
- Evaluasi apakah data yang ditampilkan memang boleh diakses oleh user tersebut.
- Bersihkan cache dan state sensitif ketika user logout atau berganti akun.

### G. Dependency & Supply Chain Security

- Audit dependency yang digunakan.
- Identifikasi package yang rentan, tidak terpelihara, atau tidak lagi diperlukan.
- Gunakan package manager dan lockfile secara konsisten.
- Evaluasi hasil `npm audit` atau audit tool yang sesuai dengan package manager project.
- Jangan melakukan upgrade major dependency secara otomatis tanpa memeriksa breaking changes.
- Hindari dependency yang tidak jelas sumber dan pemeliharaannya.
- Pastikan secret dan konfigurasi private tidak masuk ke repository.

## 5. Procura Business Logic & SaaS Security

Berikan perhatian khusus pada fitur procurement dan multi-tenant Procura.

### A. Organization & Tenant Context

- Pastikan UI selalu menggunakan organization context yang sedang aktif.
- Pastikan pergantian organization memperbarui data yang relevan.
- Jangan mencampur cache data antar-organization.
- Sertakan organization identifier pada query key jika diperlukan untuk membedakan cache.
- Bersihkan atau invalidate cache yang relevan ketika user berganti organization.
- Jangan menganggap organization ID dari browser sebagai bukti authorization.
- Backend tetap harus memvalidasi membership dan akses organisasi pada setiap request.

### B. Purchase Request & Purchase Order

- Pastikan form hanya mengirim field yang memang boleh diubah user.
- Tampilkan status berdasarkan response backend.
- Hindari perubahan status hanya melalui manipulasi state frontend.
- Pastikan detail resource ditampilkan sesuai akses user.
- Tangani kondisi resource tidak ditemukan, tidak dapat diakses, atau sudah berubah.

### C. Approval Workflow

- Tampilkan action approval berdasarkan permission dan status workflow dari backend.
- Pastikan UI tidak mengizinkan aksi yang tidak sesuai dengan tahap approval.
- Tangani status request yang berubah ketika halaman sedang dibuka.
- Cegah double click dan double submission.
- Setelah approve atau reject, sinkronkan data melalui response dan query invalidation yang tepat.
- Pastikan rejection reason dikirim dan ditampilkan sesuai aturan bisnis.
- Jangan menganggap tombol yang disembunyikan sebagai mekanisme keamanan.

### D. Budget Management

- Format nominal dan mata uang secara konsisten.
- Jangan menggunakan nilai hasil perhitungan frontend sebagai sumber kebenaran transaksi.
- Tampilkan budget berdasarkan response backend.
- Tangani perubahan budget akibat transaksi bersamaan.
- Hindari optimistic update yang dapat menampilkan angka budget keliru.
- Tampilkan error ketika budget tidak mencukupi berdasarkan hasil validasi backend.

### E. Permission Management

- Tampilkan permission berdasarkan data yang diberikan backend.
- Hindari memberikan akses hanya dengan mengubah state atau payload frontend.
- Pastikan UI membedakan role, permission, dan resource scope jika ketiganya digunakan.
- Setelah permission berubah, refresh atau invalidate data yang relevan.
- Jangan menyimpan permission sensitif sebagai satu-satunya sumber kebenaran di browser.

## 6. Tailwind CSS & shadcn/ui

Audit konsistensi implementasi styling dan komponen.

### Tailwind CSS

- Gunakan utility class secara konsisten.
- Hindari class yang terlalu panjang dan sulit dipahami jika layak dipisahkan menjadi component.
- Hindari duplikasi styling yang dapat ditangani oleh reusable component atau variant.
- Pastikan responsive design berjalan pada ukuran layar yang relevan.
- Gunakan design token atau CSS variables secara konsisten.
- Hindari arbitrary values jika sudah tersedia token yang sesuai.
- Pastikan dark mode konsisten jika fitur tersebut digunakan.
- Jangan menggunakan styling yang menyebabkan layout shift atau overflow yang tidak diinginkan.

### shadcn/ui

- Gunakan komponen shadcn/ui sebagai fondasi, bukan alasan untuk membuat abstraksi berlebihan.
- Pertahankan konsistensi penggunaan Button, Input, Select, Dialog, Sheet, Dropdown Menu, Table, Tabs, Tooltip, dan komponen lainnya.
- Buat wrapper atau reusable component hanya jika ada pola penggunaan berulang yang jelas.
- Pastikan variant dan ukuran komponen konsisten.
- Jangan mengubah komponen dasar secara global jika perubahan dapat merusak banyak halaman.
- Periksa accessibility pada komponen interaktif.
- Pastikan Dialog, Dropdown, Popover, dan Sheet dapat digunakan dengan keyboard dan screen reader.
- Gunakan semantic HTML dan label yang sesuai.

## 7. UI/UX, Accessibility & Responsiveness

Pastikan kualitas pengalaman pengguna konsisten.

- Gunakan hierarchy visual yang jelas.
- Pastikan typography, spacing, sizing, dan warna konsisten.
- Pastikan setiap action memiliki feedback yang sesuai.
- Gunakan toast atau inline feedback secara proporsional.
- Pastikan destructive action memiliki confirmation jika diperlukan.
- Pastikan form memiliki label, helper text, dan validation message.
- Pastikan focus state terlihat.
- Pastikan navigasi keyboard berfungsi.
- Gunakan semantic HTML dan ARIA attributes hanya ketika diperlukan.
- Pastikan kontras warna memenuhi kebutuhan accessibility.
- Pastikan tabel, form, dialog, sidebar, dan navigation tetap usable pada layar kecil.
- Hindari penggunaan warna sebagai satu-satunya penanda status.

## 8. Performance Optimization

Evaluasi performa berdasarkan masalah yang ditemukan, bukan optimasi prematur.

Perhatikan:

- Route-level lazy loading dan code splitting.
- Ukuran bundle dan dependency yang tidak diperlukan.
- React re-render yang tidak perlu.
- State lokal dan global yang tidak terorganisasi.
- Memoization (`useMemo`, `useCallback`, `memo`) hanya ketika memberikan manfaat terukur atau jelas.
- TanStack Query cache dan refetch behavior.
- Duplicate API requests.
- Pagination dan server-side filtering untuk data besar.
- Rendering tabel dengan dataset besar.
- Image optimization dan lazy loading.
- Penggunaan virtualization jika jumlah item memang besar.
- Hindari waterfall fetching yang tidak diperlukan.
- Hindari penggunaan effect untuk state derivation yang dapat dihitung saat render.
- Evaluasi penggunaan React DevTools Profiler atau browser performance tools ketika diperlukan.

Jangan menambahkan memoization atau abstraction secara membabi buta. Pastikan perubahan tidak membuat kode lebih rumit tanpa manfaat yang jelas.

## 9. Testing & Reliability

Pastikan perubahan memiliki pengujian yang sesuai dengan stack project.

- Unit testing untuk utility, hooks, dan business logic frontend.
- Component testing untuk komponen penting.
- Integration testing untuk alur form dan interaksi antar-komponen.
- Routing testing untuk protected route dan permission-based navigation.
- Query testing untuk loading, success, error, dan mutation states.
- Authentication testing untuk login, logout, dan session expiration.
- Authorization UI testing untuk role dan permission yang berbeda.
- Test pergantian organization dan pemisahan cache.
- Test double submission dan concurrent UI actions.
- Test error response dari API.
- Test responsive layout dan accessibility pada komponen penting.
- Gunakan tool testing yang sudah tersedia di project. Jika belum ada, rekomendasikan pilihan yang sesuai sebelum menambahkan dependency.

Pastikan test existing tetap berjalan setelah refactoring.

## 10. Refactoring Guidelines

Ikuti aturan berikut:

1. Audit struktur project dan dependency sebelum mengubah kode.
2. Pahami alur routing, authentication, API client, TanStack Query, dan komponen UI yang sudah ada.
3. Jangan mengubah business flow tanpa alasan yang jelas.
4. Jangan menghapus fitur atau route yang sudah tersedia.
5. Pertahankan kontrak API dengan backend Golang.
6. Jangan menambahkan dependency baru tanpa kebutuhan yang jelas.
7. Hindari penggunaan `any` dan non-null assertion secara sembarangan.
8. Jangan memindahkan seluruh file sekaligus tanpa memahami dependency antar-komponen.
9. Jangan membuat global state untuk data yang sebenarnya merupakan server state.
10. Gunakan TanStack Query untuk server state dan state lokal React untuk kebutuhan UI yang sesuai.
11. Jangan menggunakan `useEffect` untuk menggantikan mekanisme fetching yang sudah ditangani TanStack Query.
12. Jangan menyimpan data sensitif lebih lama dari yang diperlukan.
13. Jangan menganggap proteksi frontend sebagai pengganti keamanan backend.
14. Prioritaskan temuan security dengan risiko Critical dan High.
15. Setiap perubahan harus memiliki alasan teknis dan dapat diuji.

## 11. Expected Output

Sebelum melakukan perubahan kode, berikan hasil analisis dengan format berikut.

### A. Frontend Architecture Review

- Struktur folder dan file saat ini.
- Routing architecture.
- Authentication dan authorization flow.
- API client dan integrasi backend.
- Penggunaan TanStack Query.
- Component architecture dan design system.
- Masalah arsitektur yang ditemukan.

### B. Code Quality Findings

Untuk setiap temuan, sertakan:

- Lokasi file dan komponen atau fungsi.
- Masalah yang ditemukan.
- Dampak terhadap maintainability atau reliability.
- Rekomendasi refactoring.

### C. Security Audit Findings

Untuk setiap temuan, sertakan:

- Nama vulnerability atau security concern.
- Lokasi file dan komponen atau fungsi.
- Tingkat risiko: Critical, High, Medium, atau Low.
- Dampak terhadap aplikasi.
- Rekomendasi perbaikan.
- Apakah perbaikan harus dilakukan di frontend, backend, atau keduanya.

Jangan menyatakan suatu vulnerability telah ditemukan jika belum ada bukti dari kode yang diperiksa. Bedakan antara confirmed finding, potential risk, dan recommended hardening.

### D. Performance Findings

- Masalah rendering.
- Duplicate fetching.
- Cache dan invalidation yang tidak tepat.
- Bundle atau dependency yang berlebihan.
- Bottleneck UI.
- Rekomendasi optimasi.

### E. Refactoring Plan

- Daftar perubahan yang direkomendasikan.
- Prioritas pengerjaan.
- File atau domain yang terdampak.
- Risiko perubahan.
- Urutan implementasi.
- Test yang diperlukan.

Jangan mulai mengubah kode sebelum analisis dan rencana refactoring disampaikan. Lanjutkan implementasi setelah rencana disetujui.

### F. Implementation Report

Setelah implementasi, berikan:

- Daftar file yang diubah.
- Penjelasan perubahan.
- Security improvement yang diterapkan.
- Performance improvement yang dilakukan.
- Test yang dijalankan dan hasilnya.
- Masalah yang belum terselesaikan.
- Rekomendasi pekerjaan berikutnya.

## 12. Final Objective

Target akhir adalah menghasilkan frontend Procura yang:

- Memiliki struktur React yang modular dan maintainable.
- Menggunakan React Router secara konsisten.
- Mengelola server state dengan TanStack Query secara tepat.
- Menggunakan Tailwind CSS dan shadcn/ui dengan design system yang konsisten.
- Memiliki authentication dan permission-based UI yang terorganisasi.
- Tidak mengekspos data sensitif secara tidak perlu.
- Memiliki error handling, loading state, dan feedback yang konsisten.
- Responsif dan accessible.
- Memiliki performa rendering dan fetching yang baik.
- Memiliki automated testing yang memadai.
- Tetap kompatibel dengan backend Golang dan kontrak API Procura.
- Siap dikembangkan untuk kebutuhan SaaS production.

**PENTING:** Jangan langsung melakukan perubahan kode. Mulai dengan Frontend Architecture Review, Code Quality Findings, Security Audit Findings, Performance Findings, dan Refactoring Plan. Setelah analisis selesai dan rencana disetujui, lakukan refactoring secara bertahap berdasarkan prioritas risiko.

---

## 13. Recommended Workflow

Lakukan pekerjaan dalam lima tahap:

1. **Architecture & Code Audit** — Audit struktur React, routing, API client, TanStack Query, komponen, dan styling.
2. **Critical Security Review** — Periksa authentication/session handling, XSS, CSRF jika relevan, data exposure, permission UI, dan tenant context.
3. **Core Refactoring** — Rapikan routing, hooks, API layer, query/mutation, form, dan component architecture.
4. **UI/UX & Performance Improvement** — Tingkatkan konsistensi shadcn/ui, responsive design, accessibility, loading state, dan performa.
5. **Testing & Production Readiness** — Jalankan test, build, lint, type checking, dan evaluasi integrasi dengan backend.

**Prinsip utama:** Jangan mengorbankan keamanan, kestabilan, atau kemudahan pemeliharaan hanya demi kode yang lebih singkat. Setiap refactoring harus mempertahankan perilaku aplikasi yang benar, memperjelas tanggung jawab kode, dan dapat diverifikasi melalui pengujian.
"""
