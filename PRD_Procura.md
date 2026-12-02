

## PRODUCT REQUIREMENTS
## DOCUMENT
## PROCURA
## Procurement Management Platform
Dokumen: Product Requirements Document (PRD)
Versi: Draft implementasi — baseline kebutuhan produk
## Tanggal: 27 November 2026
Status: Siap menjadi acuan implementasi, dengan butir TBD yang perlu divalidasi
Ringkasan produk
Procura adalah platform procurement B2B multi-tenant untuk membantu organisasi mengelola kebutuhan
pengadaan, anggaran, vendor, proses persetujuan, dan Purchase Order secara terstruktur, transparan, serta
dapat diaudit.
Disusun sebagai dokumen kebutuhan produk untuk pengembangan Procura.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 2
## Informasi Dokumen
AtributKeterangan
Nama ProdukProcura
Jenis DokumenProduct Requirements Document
Versi DokumenDraft implementasi
## Tanggal Penyusunan27 November 2026
BahasaIndonesia
TujuanMenjadi acuan product scope, requirement, acceptance criteria, dan validasi implementasi.
Riwayat dan status keputusan
Dokumen ini mengonsolidasikan keputusan Procura yang telah ditetapkan pada tahap perencanaan
sebelumnya. Dokumen tidak mengubah keputusan final tersebut. Detail yang belum memiliki
keputusan eksplisit ditandai TBD (To Be Defined) agar tidak dianggap sebagai keputusan produk.
## Daftar Isi
## 1. Product Overview
## 2. Problem Statement & Product Goals
## 3. Target Users & Roles
## 4. Product Scope
## 5. Functional Requirements
## 6. Business Rules & Workflow
## 7. Data & Domain Requirements
- Non-Functional Requirements
- UX & Product Experience
## 10. Acceptance Criteria
- MVP Priorities & Release Scope
## 12. Risks, Dependencies & Open Questions
## 13. Glossary

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 3
## 1. Product Overview
## 1.1 Deskripsi Produk
Procura merupakan aplikasi procurement management berbasis SaaS B2B yang digunakan organisasi
untuk mengelola siklus pengadaan barang dan jasa. Sistem menghubungkan proses pengajuan
kebutuhan (Purchase Request/PR), persetujuan, pengelolaan anggaran, vendor dan quotation, hingga
penerbitan Purchase Order (PO).
Procura menggunakan model multi-tenant: satu platform melayani banyak organisasi, sementara data,
keanggotaan, konfigurasi, serta hak akses dipisahkan berdasarkan organisasi.
## 1.2 Product Vision
Menyediakan platform pengadaan yang terstruktur, transparan, aman, dan mudah diaudit sehingga
organisasi dapat mengendalikan pengeluaran serta mempercepat proses procurement.
## 1.3 Product Value
- Control: proses pengadaan mengikuti alur persetujuan dan batas anggaran organisasi.
- Visibility: pemohon, approver, procurement, dan finance dapat melihat status serta riwayat proses
sesuai hak akses.
- Accountability: perubahan data dan keputusan penting tercatat dalam audit trail.
- Efficiency: proses PR hingga PO dikelola dalam satu platform.
- Flexibility: organisasi dapat mengatur struktur organisasi, membership, role, permission, dan approval
workflow.
## 1.4 Prinsip Produk
- Tenant isolation sebagai prinsip dasar seluruh akses data organisasi.
- Backend menjadi sumber kebenaran untuk authorization, status workflow, dan perhitungan anggaran.
- Setiap keputusan approval harus dapat ditelusuri.
- Perubahan atau pengajuan ulang tidak boleh menghapus histori sebelumnya.
- Transaksi anggaran harus aman terhadap request bersamaan.
## 2. Problem Statement & Product Goals
2.1 Permasalahan yang Ingin Diselesaikan
- Pengajuan kebutuhan barang/jasa sering tersebar pada dokumen, spreadsheet, email, atau komunikasi
manual.
- Organisasi kesulitan memantau status PR dan pihak yang sedang bertanggung jawab melakukan
approval.
- Pengendalian anggaran dapat tidak konsisten apabila permintaan diproses tanpa validasi ketersediaan
budget.
- Informasi vendor, quotation, dan PO dapat terpisah sehingga sulit ditelusuri.
- Riwayat perubahan dan keputusan procurement membutuhkan jejak audit yang konsisten.
- Organisasi dengan beberapa departemen membutuhkan kontrol anggaran dan kewenangan yang
berbeda.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 4
## 2.2 Product Goals
IDGoalIndikator keberhasilan (target ditetapkan saat validasi)
G-01Digitalisasi proses PR hingga POAlur PR, approval, vendor/quotation, dan PO tersedia dalam satu sistem.
G-02Kontrol anggaranBudget tersedia, terpakai, dan reserved dapat ditampilkan secara konsisten.
G-03Approval transparanStatus, approver, keputusan, dan histori dapat ditelusuri.
G-04Keamanan multi-tenantUser tidak dapat membaca atau mengubah data organisasi lain.
G-05AuditabilityAktivitas dan perubahan penting tercatat dengan identitas pelaku dan
waktu.
G-06Kemudahan operasionalPengguna dapat menyelesaikan tugas sesuai peran tanpa proses manual
yang tidak perlu.
2.3 Non-Goals
- Procura bukan sistem akuntansi atau general ledger penuh.
- Procura bukan sistem inventory/warehouse penuh.
- Procura tidak mencakup pembayaran vendor atau settlement bank pada MVP.
- Procura tidak mencakup approval delegation pada MVP.
- Procura tidak ditujukan untuk menggantikan ERP organisasi secara keseluruhan.
## 3. Target Users & Roles
## 3.1 Tipe Pengguna
RoleTanggung Jawab Utama
OwnerPemilik organisasi/workspace; mengelola organisasi dan kontrol utama sesuai kebijakan produk.
AdminMengelola pengaturan organisasi, anggota, role, permission, dan konfigurasi yang diizinkan.
Employee / RequesterMembuat PR, melengkapi informasi, memantau status, dan merevisi PR yang
dikembalikan/ditolak sesuai aturan.
Department ManagerMeninjau kebutuhan departemen dan bertindak sebagai approver jika ditetapkan dalam
workflow.
ProcurementMengelola proses pengadaan, vendor, quotation, serta pembuatan PO sesuai kewenangan.
FinanceMemantau dan mengelola informasi anggaran serta melakukan tindakan finance yang diberikan
oleh permission.
Platform Super AdminMengelola aspek operasional platform lintas tenant dengan akses terbatas dan terkontrol.
Catatan: role merupakan baseline role produk. Matriks izin final per role dan daftar permission granular perlu ditetapkan
dalam dokumen authorization matrix.
3.2 Identitas dan Keanggotaan
- Satu akun user dapat menjadi anggota dari lebih dari satu organisasi.
- Akses organisasi dilakukan melalui membership yang menghubungkan user dengan organisasi.
- User dapat bergabung melalui self-service organization registration atau invitation.
- Role dan custom permission berlaku dalam konteks membership organisasi, bukan otomatis berlaku
global.
- Sistem harus menyediakan konteks organisasi aktif agar setiap request diproses pada tenant yang
benar.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 5
## 3.3 Registration & Invitation
AlurRequirement
Self-servicePengguna dapat membuat organisasi melalui alur registrasi mandiri sesuai validasi platform.
InvitationAnggota baru dapat diundang ke organisasi dan menerima undangan untuk bergabung.
Existing accountAkun yang sudah ada dapat menerima membership baru tanpa membuat akun duplikat.
Membership lifecycleStatus invitation dan membership harus dapat dikelola; detail status dan masa berlaku
invitation: TBD.
## 4. Product Scope
4.1 In-Scope MVP
ModulCakupan
AuthenticationRegistration, login, logout, access token, refresh token, dan pengelolaan sesi.
## Organization &
## Membership
Self-service registration, invitation, multi-organization membership, dan pemilihan organisasi
aktif.
Access ControlRBAC serta custom permission grant/deny pada tingkat user membership.
Organization StructureDepartemen dan data organisasi yang dibutuhkan untuk procurement.
Vendor ManagementData vendor sebagai pihak penyedia barang/jasa.
QuotationPencatatan quotation yang berkaitan dengan kebutuhan pengadaan/PR.
Purchase RequestPembuatan, pengubahan sesuai status, pengajuan, revisi, penolakan, dan pengajuan ulang.
Approval WorkflowSequential dan parallel approval dengan kebijakan All Approvers Required.
Budget ManagementBudget organisasi dan departemen dengan periode tahunan serta reservation.
Purchase OrderPembuatan beberapa PO dari satu PR yang telah disetujui.
NotificationNotifikasi peristiwa penting dan tugas approval.
Audit TrailPencatatan aktivitas penting dan histori keputusan.
4.2 Out of Scope MVP
- Approval delegation.
- Pembayaran vendor dan integrasi payment gateway.
- General ledger, jurnal akuntansi, dan financial closing.
- Inventory receiving, stock movement, dan warehouse management penuh.
- Integrasi ERP eksternal, e-signature, dan e-procurement marketplace.
- Aplikasi mobile native.
## 4.3 Konteks Alur Produk
Alur tingkat tinggi:
Organization setup → Membership & access setup → Budget setup → Purchase Request → Approval workflow
→ Vendor/Quotation process → Purchase Order → Audit & reporting.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 6
Alur vendor dan quotation dapat memiliki variasi berdasarkan kebijakan organisasi. Detail pemilihan
vendor, jumlah quotation minimum, dan kapan quotation wajib dilampirkan masih perlu divalidasi
## (TBD).
## 5. Functional Requirements
## 5.1 Authentication & Session
IDRequirementPriority
FR-AUTH-01Sistem menyediakan registrasi dan login user.Must
FR-AUTH-02Sistem menyediakan logout dan invalidasi sesi/token sesuai desain keamanan.Must
FR-AUTH-03Sistem mendukung access token dan refresh token.Must
FR-AUTH-04Sistem memvalidasi status user dan membership sebelum memberikan akses organisasi.Must
FR-AUTH-05Sistem menyediakan pemilihan organisasi aktif untuk user multi-organisasi.Must
## 5.2 Organization & Membership
IDRequirementPriority
FR-ORG-01User dapat membuat organisasi melalui self-service registration.Must
FR-ORG-02Admin/role berwenang dapat mengundang user ke organisasi.Must
FR-ORG-03Satu user dapat memiliki membership pada beberapa organisasi.Must
FR-ORG-04Sistem memisahkan data dan permission berdasarkan organisasi aktif.Must
FR-ORG-05Sistem menyediakan pengelolaan profil dan informasi organisasi.Must
FR-ORG-06Sistem menyediakan pengelolaan departemen organisasi.Must
## 5.3 Role & Permission
IDRequirementPriority
FR-IAM-01Sistem menyediakan role-based access control (RBAC).Must
FR-IAM-02Permission dapat diberikan melalui role pada membership.Must
FR-IAM-03Sistem mendukung custom permission grant dan deny per user membership.Must
FR-IAM-04Backend memeriksa permission pada setiap endpoint dan aksi yang dilindungi.Must
FR-IAM-05Sistem menyediakan pengelolaan role dan permission sesuai kewenangan.Must
FR-IAM-06Aturan resolusi grant/deny dan prioritas permission harus konsisten serta terdokumentasi.Must
Aturan precedence custom grant/deny (TBD-01, diputuskan 28 Nov 2026): deny menang atas grant; permission efektif =
(role ∪ grant) − deny.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 7
5.4 Purchase Request (PR)
IDRequirementPriority
FR-PR-01Requester dapat membuat PR berisi informasi kebutuhan dan item barang/jasa.Must
FR-PR-02PR menyimpan organisasi dan departemen pemilik request.Must
FR-PR-03Requester dapat menyimpan draft sebelum submit.Must
FR-PR-04PR yang disubmit masuk ke workflow approval sesuai konfigurasi.Must
FR-PR-05PR yang ditolak dapat direvisi dan diajukan kembali.Must
FR-PR-06Sistem mempertahankan revision history dan approval cycle sebelumnya.Must
FR-PR-07Sistem menampilkan status dan timeline PR.Must
FR-PR-08Perubahan PR setelah submit mengikuti aturan status dan revisi; field yang dapat diubah:
## TBD.
## Must
## 5.5 Approval Workflow
IDRequirementPriority
FR-APR-01Workflow mendukung sequential approval.Must
FR-APR-02Workflow mendukung parallel approval.Must
FR-APR-03Parallel approval menggunakan kebijakan All Approvers Required.Must
FR-APR-04Pada sequential approval, tahap berikutnya aktif setelah tahap sebelumnya disetujui.Must
FR-APR-05Pada parallel approval, seluruh approver pada tahap tersebut wajib menyetujui agar tahap
selesai.
## Must
FR-APR-06Sistem menyimpan keputusan, aktor, timestamp, dan komentar/reason yang relevan.Must
FR-APR-07Sistem mencegah keputusan ganda atau perubahan status yang tidak valid.Must
FR-APR-08Approval delegation tidak tersedia pada MVP.Out
## 5.6 Budget Management
IDRequirementPriority
FR-BUD-01Sistem mendukung budget organization-wide.Must
FR-BUD-02Sistem mendukung budget per department.Must
FR-BUD-03Periode budget menggunakan periode tahunan.Must
FR-BUD-04Sistem menampilkan nilai budget, nilai terpakai, dan nilai reserved.Must
FR-BUD-05Budget di-reserve setelah seluruh approval PR selesai.Must
FR-BUD-06Proses reservation harus atomik dan aman dari concurrent spending.Must
FR-BUD-07Pemilihan budget: budget departemen saja, tanpa fallback ke budget organisasi (TBD-02, diputuskan 28 Nov 2026).Must

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 8
## 5.7 Vendor & Quotation
IDRequirementPriority
FR-VEN-01Pengguna berwenang dapat membuat dan mengelola data vendor.Must
FR-VEN-02Data vendor terikat pada organisasi.Must
FR-QUO-01Pengguna dapat mencatat quotation yang relevan dengan PR.Must
FR-QUO-02Quotation menyimpan informasi vendor dan nilai penawaran.Must
FR-QUO-03Sistem dapat mengaitkan quotation dengan revision PR yang relevan.Must
FR-QUO-04Aturan minimum quotation dan proses evaluasi vendor: TBD.Should
5.8 Purchase Order (PO)
IDRequirementPriority
FR-PO-01PO hanya dapat dibuat berdasarkan PR yang telah memenuhi syarat persetujuan.Must
FR-PO-02Satu PR dapat menghasilkan lebih dari satu PO.Must
FR-PO-03PO menyimpan relasi ke PR dan item sumbernya.Must
FR-PO-04Kuantitas PO tidak boleh melebihi kuantitas PR yang disetujui secara kumulatif.Must
FR-PO-05Sistem menyimpan status dan histori PO.Must
FR-PO-06Aturan perubahan, pembatalan, dan penutupan PO: TBD.Should
## 5.9 Notification & Audit
IDRequirementPriority
FR-NOT-01Sistem memberi notifikasi atas tugas approval dan perubahan status penting.Must
FR-NOT-02Notifikasi ditampilkan sesuai organisasi dan hak akses user.Must
FR-AUD-01Sistem mencatat aktivitas penting seperti create, update, submit, approve, reject, dan
perubahan permission.
## Must
FR-AUD-02Audit record mencakup actor, action, entity, timestamp, dan konteks perubahan yang
relevan.
## Must
FR-AUD-03Histori approval dan revision tidak dihapus saat PR diajukan ulang.Must
## 6. Business Rules & Workflow

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 9
## 6.1 Purchase Request Lifecycle
TahapDeskripsi
DraftPR sedang disusun dan belum masuk proses approval.
SubmittedPR telah diajukan dan menunggu proses approval.
In ApprovalSatu atau lebih tahap approval sedang berjalan.
ApprovedSeluruh tahap approval selesai dan seluruh approver yang diwajibkan menyetujui.
RejectedPR ditolak; requester dapat melakukan revisi dan mengajukan ulang.
Revised / ResubmittedPR telah diperbarui dan masuk approval cycle baru.
Daftar status di atas merupakan status konseptual. Keputusan 28 Nov 2026 (TBD-11): status PR final adalah Draft,
In Approval, Approved, Rejected, dan Cancelled. Submitted dan Revised/Resubmitted bukan status tersendiri; pengajuan
ulang membentuk revision dan approval cycle baru yang kembali ke In Approval. Aturan pembatalan dan pelepasan
reservation ditetapkan pada 1 Des 2026 (TBD-03, TBD-04; lihat bagian 12.2): PR Approved dapat dibatalkan selama belum ada
PO terbit.
## 6.2 Approval Policy
- Sequential: approver diproses berurutan. Tahap selanjutnya tidak aktif sebelum tahap sebelumnya
selesai sesuai aturan.
- Parallel: beberapa approver dalam satu tahap dapat memproses secara paralel.
- All Approvers Required: seluruh approver pada tahap parallel wajib memberikan persetujuan agar tahap
tersebut dinyatakan selesai.
- Keputusan approval harus terikat pada revision dan approval cycle yang tepat.
- Approval delegation tidak termasuk MVP.
## 6.3 Rejection & Resubmission
- PR yang ditolak tidak dihapus.
- Requester dapat memperbaiki PR dan mengajukan kembali.
- Pengajuan ulang membentuk revision/approval cycle baru.
- Histori keputusan pada cycle sebelumnya tetap dapat ditelusuri.
- Quotation dan PO harus tetap merujuk pada revision PR yang relevan agar konteks persetujuan tidak
ambigu.
## 6.4 Budget Reservation
- Budget dapat berada pada level organisasi atau departemen.
- Periode anggaran adalah tahunan.
- Reservation dilakukan setelah seluruh approval selesai, bukan ketika PR pertama kali dibuat atau
disubmit.
- Sistem harus memvalidasi ketersediaan anggaran pada saat reservation.
- Reservation harus dilakukan secara atomik untuk mencegah dua transaksi menggunakan sisa budget
yang sama.
- Kebijakan pelepasan reservation saat PR/PO dibatalkan atau diubah masih perlu difinalisasi.
6.5 PR to Multiple PO
- Satu PR dapat menghasilkan banyak PO.
- PO dapat dibuat untuk memenuhi sebagian atau seluruh item PR yang disetujui.
- Sistem harus melacak kuantitas yang sudah dialokasikan ke PO.
- Total kuantitas PO untuk item sumber tidak boleh melampaui kuantitas PR yang disetujui.
- Aturan perubahan kuantitas, harga, dan nilai PO terhadap nilai PR: TBD.
## 7. Data & Domain Requirements

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 10
## 7.1 Entitas Domain Utama
DomainEntitas / Konsep
IdentityUser, Organization, Membership, Invitation, Session/Token
Access ControlRole, Permission, Membership Role, User Permission Override
OrganizationDepartment, Organization Settings
ProcurementPurchase Request, PR Item, PR Revision
ApprovalApproval Workflow, Workflow Stage, Approver Assignment, Approval Cycle, Approval Decision
BudgetBudget, Budget Allocation, Budget Reservation / Usage
SupplierVendor, Quotation, Quotation Item / Attachment
OrderingPurchase Order, PO Item
Platform OperationsNotification, Audit Log, Attachment
## 7.2 Prinsip Integritas Data
- Entitas bisnis milik organisasi harus memiliki keterikatan tenant yang jelas.
- Relasi antarentitas tenant harus divalidasi agar tidak menghubungkan data lintas organisasi.
- Gunakan composite foreign key atau mekanisme integritas setara untuk relasi tenant-sensitive.
- PR revision, approval cycle, quotation, dan PO harus memiliki relasi yang dapat ditelusuri.
- Riwayat approval dan audit tidak boleh ditimpa ketika terjadi resubmission.
- Nilai budget dan reservation harus memiliki sumber data yang konsisten dan dapat direkonsiliasi.
## 7.3 Database & Schema Baseline
Physical Database Schema Procura sebelumnya telah difinalisasi sebagai baseline perencanaan.
Sebelum migration dibuat, schema tetap perlu divalidasi terhadap kebutuhan implementasi, terutama
constraint tenant-safe, relasi revision, approval cycle, alokasi PO, dan mekanisme budget reservation.
Catatan implementasi: PRD menjelaskan kebutuhan produk. Detail tipe data, index, constraint, naming,
enum, dan strategi migration tetap menjadi tanggung jawab Physical Database Schema dan technical
design.
- Non-Functional Requirements
IDKategoriRequirement
NFR-01SecuritySeluruh endpoint privat harus melakukan autentikasi dan otorisasi di backend.
NFR-02Tenant IsolationQuery dan operasi data harus dibatasi pada organization context yang tervalidasi.
NFR-03Data IntegrityOperasi yang memengaruhi budget, approval, dan PO harus menjaga konsistensi
transaksi.
NFR-04ConcurrencySistem harus mencegah double processing dan race condition pada operasi kritis.
NFR-05PerformanceEndpoint list mendukung pagination, filtering, sorting, dan query yang efisien.
NFR-06ScalabilityDesain modular memungkinkan modul dikembangkan tanpa harus memecah sistem
menjadi microservices.
NFR-07ReliabilityBackground job mendukung retry dan pencatatan kegagalan.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 11
IDKategoriRequirement
NFR-08ObservabilityAplikasi memiliki structured logs dan informasi error yang dapat ditelusuri.
NFR-09MaintainabilityKode dipisahkan berdasarkan domain/module dengan batas tanggung jawab yang jelas.
NFR-10TestabilityBusiness-critical rules memiliki unit dan integration tests.
NFR-11Backup &
## Recovery
Database memiliki prosedur backup dan restore yang diuji.
NFR-12UsabilityAntarmuka konsisten, responsif, dan menyediakan loading, empty, success, serta error
states.
8.1 Target Operasional yang Belum Ditetapkan
Target numerik seperti response time p95, availability, jumlah concurrent users, RPO/RTO, retensi audit
log, ukuran file maksimum, dan target throughput belum ditetapkan. Nilai tersebut perlu disepakati
sebelum production readiness review.
## 8.2 Security Baseline
- Password disimpan menggunakan password hashing yang sesuai standar.
- Secret dan credential tidak disimpan di repository.
- Validasi input dilakukan di backend.
- Rate limiting diterapkan pada endpoint yang berisiko disalahgunakan.
- Akses file attachment harus mengikuti authorization dan tenant scope.
- Audit log tidak boleh dapat dimodifikasi oleh pengguna biasa.
- UX & Product Experience
9.1 Prinsip UX
- Navigasi berbasis organisasi aktif dan role/permission user.
- Pengguna dapat memahami status PR, approval, dan PO tanpa membuka banyak halaman.
- Form menampilkan validasi yang jelas dan pesan error yang dapat ditindaklanjuti.
- Aksi penting seperti submit, approve, reject, dan cancel harus memiliki konfirmasi yang sesuai.
- Tabel data mendukung pencarian, filter, sorting, dan pagination.
- Tampilan menyediakan loading skeleton, empty state, dan error state.
## 9.2 Area Antarmuka Utama
AreaKonten Utama
Organization WorkspaceInformasi organisasi aktif, membership, departemen, dan pengaturan.
DashboardRingkasan PR, PO, approval tertunda, dan penggunaan anggaran.
Purchase RequestsDaftar PR, form pengajuan, detail, revision, dan timeline.
Approval InboxDaftar tugas approval dan detail keputusan.
Vendor & QuotationsData vendor dan quotation yang terkait dengan pengadaan.
Purchase OrdersDaftar PO, detail PO, dan relasi ke PR sumber.
BudgetAnggaran tahunan organisasi/departemen, penggunaan, dan reservation.
AdministrationUser, membership, role, permission, dan konfigurasi.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 12
## 10. Acceptance Criteria
## 10.1 Acceptance Criteria Utama
IDKriteria Penerimaan
AC-01User dapat membuat organisasi dan menjadi anggota organisasi tersebut.
AC-02User yang sama dapat menjadi anggota dua organisasi atau lebih dan berpindah konteks organisasi.
AC-03User tidak dapat mengakses data organisasi lain dengan memanipulasi ID atau parameter request.
AC-04Permission endpoint diverifikasi di backend, termasuk custom grant/deny pada membership.
AC-05PR dapat dibuat, disimpan sebagai draft, disubmit, dan diproses sesuai workflow.
AC-06Sequential approval berjalan berurutan dan tidak melewati tahap yang belum selesai.
AC-07Parallel approval baru selesai ketika seluruh approver yang diwajibkan menyetujui.
AC-08Budget tidak di-reserve sebelum seluruh approval selesai.
AC-09Budget reservation tidak dapat membuat total reserved/committed melampaui batas yang diizinkan oleh
kebijakan budget.
AC-10PR yang ditolak dapat direvisi dan diajukan ulang tanpa menghilangkan histori sebelumnya.
AC-11Satu PR dapat menghasilkan beberapa PO.
AC-12Kuantitas PO kumulatif tidak melebihi kuantitas PR yang disetujui.
AC-13Aktivitas penting dan keputusan approval memiliki audit trail.
AC-14Notifikasi untuk event penting diproses dan kegagalannya dapat ditelusuri.
## 10.2 Kriteria Siap Production
- Semua acceptance criteria Must telah lulus pengujian.
- Unit test dan integration test tersedia untuk business-critical logic.
- Tenant isolation diuji dengan skenario akses lintas organisasi.
- Concurrency test dilakukan untuk approval dan budget reservation.
- Backup dan restore database berhasil diuji.
- CI/CD dan deployment terdokumentasi.
- Monitoring, logging, dan penanganan error tersedia.
- Tidak ada isu keamanan kritis yang belum ditangani.
- MVP Priorities & Release Scope
PrioritasFiturCatatan
P0 — MustAuthentication, organization, membership, tenant
isolation
Fondasi seluruh modul.
P0 — MustRBAC dan custom permission grant/denyAkses harus aman sebelum modul bisnis dibuka.
P0 — MustPR, revision, approval sequential/parallelInti workflow procurement.
P0 — MustBudget tahunan dan reservationTermasuk kontrol concurrency.
P0 — MustVendor, quotation, multi-POMendukung proses pengadaan sampai PO.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 13
PrioritasFiturCatatan
P0 — MustNotification dan audit trailKeterlacakan aktivitas.
P1 — ShouldDashboard ringkasan dan reporting dasarDapat disempurnakan setelah workflow inti
stabil.
P1 — ShouldExport data dan filter lanjutanDetail format dan cakupan: TBD.
Out of MVPApproval delegation, payment, full accounting,
inventory
Tidak masuk rilis awal.
## 11.1 Rekomendasi Urutan Implementasi
- Foundation: repository, konfigurasi, migration, logging, error handling, dan CI.
- Identity: authentication, organization, membership, invitation.
- Authorization: RBAC, permission override, tenant isolation.
- Procurement core: department, vendor, budget, PR, dan item.
- Workflow: approval cycle, revision, sequential/parallel approval.
- Financial control: budget reservation dan concurrency safety.
- Ordering: quotation dan multi-PO.
- Experience: frontend dashboard, inbox, management screens, dan notification center.
- Hardening: testing, optimization, security review, backup, dan deployment.
## 12. Risks, Dependencies & Open Questions
## 12.1 Risiko Produk & Teknis
RisikoDampakMitigasi
Tenant context salahKebocoran data lintas
organisasi.
Centralized tenant middleware, scoped repository, dan
integration tests.
Permission precedence
ambigu
Akses user tidak sesuai
ekspektasi.
Tetapkan aturan grant/deny dan uji kombinasi
role/override.
Budget race conditionOver-allocation atau saldo tidak
konsisten.
Transaction, row lock/optimistic concurrency, dan
concurrent tests.
PR revision tidak konsistenApproval/quotation/PO mengacu
ke versi yang salah.
Relasi eksplisit ke revision dan approval cycle.
Workflow berubah saat
berjalan
Keputusan approval tidak
konsisten.
Simpan snapshot/version workflow untuk setiap cycle.
Scope melebarMVP terlambat selesai.Jaga batas MVP dan catat kebutuhan lanjutan sebagai
backlog.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 14
## 12.2 Open Questions — Perlu Diputuskan
IDPertanyaanArea
TBD-01 [DIPUTUSKAN 28 Nov 2026] Apa aturan precedence antara custom grant dan custom deny? Keputusan: deny menang; efektif = (role ∪ grant) − deny. Authorization
TBD-02 [DIPUTUSKAN 28 Nov 2026] Apakah budget department selalu menjadi sumber utama atau dapat fallback ke
organization-wide budget? Keputusan: budget departemen saja, tanpa fallback; reservation ditolak jika budget departemen tidak ada atau tidak cukup.
## Budget
TBD-03 [DIPUTUSKAN 1 Des 2026] Bagaimana reservation dilepas ketika PR dibatalkan, direvisi setelah approved,
atau PO dibatalkan? Keputusan: (a) PR dibatalkan: seluruh reservation yang tersisa dilepas; (b) PO terbit dibatalkan:
nilainya kembali dari "terpakai" ke reservation PR dan kuantitasnya kembali tersedia; (c) sisa reservation (estimasi PR
dikurangi nilai PO terbit) dilepas OTOMATIS begitu seluruh kuantitas item PR sudah tercakup PO terbit, dan tercatat di
ledger; (d) PR approved tidak direvisi (revisi hanya dari status Rejected).
Budget lifecycle
TBD-04 [DIPUTUSKAN 1 Des 2026] Apakah PR dapat dibatalkan setelah approval selesai atau setelah PO dibuat? Keputusan:
PR Approved boleh dibatalkan selama belum ada PO terbit; PO draft ikut dibatalkan dan reservation dilepas penuh. Jika sudah
ada PO terbit, PO tersebut harus dibatalkan lebih dulu oleh pemegang po.manage. PR lifecycle
TBD-05 [DIPUTUSKAN 1 Des 2026] Berapa jumlah quotation minimum dan kapan quotation wajib? Keputusan: quotation tetap
opsional pada MVP (tanpa jumlah minimum); dapat diperketat kemudian (ambang per organisasi) tanpa mengubah skema. Vendor/Quotation
TBD-06 [DIPUTUSKAN 1 Des 2026] Apakah satu PO boleh menggabungkan item dari beberapa PR? Keputusan: tidak. Satu PO = satu
vendor dan item dari satu PR; satu PR dapat menghasilkan banyak PO (kuantitas kumulatif dijaga). PO
TBD-07 [DIPUTUSKAN 1 Des 2026] Bagaimana penanganan perubahan harga/kuantitas PO terhadap PR yang disetujui? Keputusan:
kuantitas kumulatif PO aktif per item tidak boleh melebihi kuantitas PR; harga PO bebas per item selama total PO aktif tidak
melebihi reservation PR (tanpa toleransi persentase per item); PO terbit tidak dapat diubah, koreksi dengan membatalkan lalu
membuat PO baru. PO
## PO
TBD-08 [DIPUTUSKAN 28 Nov 2026] Apa aturan penomoran PR dan PO per organisasi/tahun? Keputusan: format PR-2026-00001 dan PO-2026-00001, urutan per organisasi per tahun, dengan counter ber-row-lock agar aman dari request bersamaan. Document numbering
TBD-09 [DIPUTUSKAN 1 Des 2026] Apa batas ukuran file, tipe attachment, dan retensi dokumen? Keputusan: attachment masuk MVP pada
Purchase Request, Quotation, dan Purchase Order. Batas 10 MB per file dan maksimal 10 file per dokumen; tipe PDF, JPG, dan PNG
(diperiksa dari isi file, bukan hanya ekstensi; Office tidak diizinkan pada tahap awal). Akses mengikuti hak baca dokumen induk
dan isolasi tenant. Retensi mengikuti dokumen induk dan tidak ada penghapusan otomatis. Backup wajib mencakup file. Attachment

TBD-10 [DIPUTUSKAN 1 Des 2026] Apa target SLA performa, availability, RPO, dan RTO? Keputusan (target awal, dapat diperketat saat
infrastruktur berkembang): RPO 24 jam, RTO 4 jam, availability 99,5% per bulan, p95 waktu respons API < 500 ms untuk endpoint baca.
RPO yang lebih kecil memerlukan WAL archiving/PITR dan lebih dari satu instance API. Operations
TBD-11 [DIPUTUSKAN 28 Nov dan 1 Des 2026] Apa status lengkap untuk PR, PO, invitation, dan vendor? Keputusan PR: Draft, In Approval, Approved, Rejected, Cancelled; pengajuan ulang membuat revision/approval cycle baru yang kembali ke In Approval (bukan status sendiri). PO: Draft, Issued, Cancelled. Vendor: Active, Inactive, Blocked. Invitation: Pending, Accepted, Revoked, Expired. Workflow
TBD-12 [DIPUTUSKAN 1 Des 2026] Apakah laporan/export termasuk MVP dan format apa yang dibutuhkan? Keputusan: MVP menyediakan export
CSV untuk daftar PR, daftar PO, dan transaksi budget, mengikuti filter dan hak baca pengguna. Laporan ringkas per departemen/vendor
dan laporan terjadwal tidak masuk MVP. Reporting
Seluruh open question (TBD-01 sampai TBD-12) telah diputuskan per 1 Des 2026. Keputusan TBD-12 (export CSV) telah diimplementasikan;
keputusan TBD-09 (attachment) masih perlu diimplementasikan sebelum fitur terkait dinyatakan production-ready.
## 13. Glossary
IstilahDefinisi
TenantOrganisasi yang menggunakan Procura sebagai ruang data terisolasi.
OrganizationEntitas perusahaan/organisasi yang mengelola proses procurement.
MembershipRelasi user dengan organisasi beserta role dan permission dalam organisasi tersebut.
RBACRole-Based Access Control; mekanisme pemberian akses berdasarkan role.
Custom GrantPemberian permission tambahan secara spesifik kepada user membership.
Custom DenyPembatasan permission secara spesifik kepada user membership.
PR (Purchase Request)Dokumen permintaan pengadaan barang atau jasa.
PR RevisionVersi perubahan dari sebuah Purchase Request.
Approval CycleSatu rangkaian proses persetujuan untuk revision PR tertentu.
Sequential ApprovalPersetujuan yang dilakukan secara berurutan.
Parallel ApprovalPersetujuan oleh beberapa approver pada tahap yang sama.
All Approvers RequiredKebijakan bahwa seluruh approver pada tahap parallel harus menyetujui.
Budget ReservationPengalokasian sementara anggaran untuk kebutuhan yang telah disetujui.
PO (Purchase Order)Dokumen pemesanan kepada vendor yang dibuat berdasarkan PR.
Audit TrailCatatan kronologis aktivitas dan perubahan penting di sistem.

## PROCURA | PRODUCT REQUIREMENTS DOCUMENT
## Halaman 15
## Penutup
PRD ini menjadi baseline kebutuhan produk Procura untuk memandu implementasi. Perubahan
requirement setelah dokumen ini disetujui perlu dicatat sebagai perubahan scope atau revisi dokumen,
termasuk alasan, dampak terhadap proses bisnis, database, API, dan pengujian.
Prinsip pelaksanaan: bangun berdasarkan requirement yang sudah diputuskan, validasi open questions
sebelum mengimplementasikan aturan yang belum final, dan pertahankan konsistensi antara PRD, System
Design Document, ERD, serta Physical Database Schema.
## — Akhir Dokumen —