import {
  Bell,
  Building2,
  Database,
  FileText,
  GitBranch,
  Lock,
  PackageCheck,
  Paperclip,
  Scale,
  ShieldCheck,
  ShoppingCart,
  Users,
  Wallet,
} from "lucide-react";

export const KEY_METRICS = [
  { value: "100%", label: "Isolasi Tenant di Level DB", sub: "Composite FK organization_id" },
  { value: "Atomik", label: "Kontrol Budget Real-Time", sub: "Row-lock cegah over-budget" },
  { value: "5 Tahap", label: "Siklus Pengadaan Utuh", sub: "PR → Approval → Quotation → PO → GRN" },
  { value: "Append-Only", label: "Audit Trail Siap Audit", sub: "Dilindungi trigger & export CSV" },
] as const;

export const STEPS = [
  {
    no: "01",
    icon: FileText,
    title: "Ajukan Purchase Request",
    desc: "Tim departemen mengajukan kebutuhan lengkap dengan item, estimasi harga, dan lampiran PDF/foto pendukung.",
  },
  {
    no: "02",
    icon: GitBranch,
    title: "Approval & Reservasi Budget",
    desc: "PR mengalir mengikuti workflow bertingkat. Saat disetujui penuh, anggaran langsung direservasi secara atomik.",
  },
  {
    no: "03",
    icon: Scale,
    title: "Quotation & Multi-PO",
    desc: "Bandingkan penawaran vendor, pilih pemenang dengan alasan tercatat, lalu terbitkan satu atau beberapa PO resmi.",
  },
  {
    no: "04",
    icon: PackageCheck,
    title: "Penerimaan Barang (GRN)",
    desc: "Catat penerimaan barang parsial maupun penuh beserta nomor surat jalan, kondisi fisik, dan progres kuantitas PO.",
  },
] as const;

export const FEATURES = [
  {
    icon: GitBranch,
    title: "Workflow Approval Fleksibel",
    desc: "Tahap berurutan (sequential) dengan persetujuan paralel di tiap tahap, override per departemen, serta snapshot agar PR berjalan tidak terganggu.",
  },
  {
    icon: Wallet,
    title: "Reservasi & Ledger Budget Atomik",
    desc: "Pagu departemen dan batas atas organisasi dijaga row-lock & constraint database, lengkap dengan pelepasan sisa reservasi otomatis.",
  },
  {
    icon: ShoppingCart,
    title: "Multi-PO & Goods Receipt (GRN)",
    desc: "Pecah PR ke beberapa vendor/PO, cetak PO format A4, lalu lacak penerimaan barang parsial/penuh hingga lunas tanpa selisih kuantitas.",
  },
  {
    icon: Paperclip,
    title: "Lampiran Dokumen & Export CSV",
    desc: "Unggah PDF, JPG, atau PNG (validasi magic bytes) serta unduh daftar PR, PO, GRN, ledger budget, dan audit log ke CSV.",
  },
  {
    icon: Users,
    title: "RBAC Granular & Multi-Organisasi",
    desc: "Atur permission per role maupun override grant/deny per anggota (deny menang), dengan dukungan perpindahan organisasi dalam satu akun.",
  },
  {
    icon: Bell,
    title: "Notifikasi & Audit Trail Append-Only",
    desc: "Notifikasi in-app dan outbox email otomatis untuk setiap event penting, disertai catatan audit yang dilindungi dari ubah/hapus.",
  },
] as const;

export const ROLES = [
  {
    role: "Requester",
    accent: "sky" as const,
    headline: "Pengajuan cepat & status transparan",
    points: [
      "Form PR terstruktur dengan estimasi otomatis & lampiran spesifikasi",
      "Lacak posisi approval dan riwayat revisi tanpa tanya berulang",
      "Notifikasi instan saat PR disetujui, PO terbit, atau barang diterima",
    ],
  },
  {
    role: "Manajer & Approver",
    accent: "amber" as const,
    headline: "Keputusan tepat dalam satu inbox",
    points: [
      "Approval Inbox terpusat untuk semua PR yang menunggu keputusan",
      "Lihat rincian item, lampiran, dan riwayat tahap sebelumnya",
      "Alasan penolakan wajib tercatat agar tim bisa merevisi dengan jelas",
    ],
  },
  {
    role: "Procurement",
    accent: "indigo" as const,
    headline: "Negosiasi vendor, PO & GRN terkendali",
    points: [
      "Kelola master vendor (status aktif, nonaktif, blokir) dan NPWP",
      "Bandingkan quotation antar vendor & terbitkan multi-PO cetak A4",
      "Catat penerimaan barang (GRN) parsial/penuh dengan kontrol sisa qty",
    ],
  },
  {
    role: "Finance & Owner",
    accent: "emerald" as const,
    headline: "Anggaran aman & siap diaudit",
    points: [
      "Pantau pemakaian & reservasi budget per departemen di Dashboard",
      "Ledger transaksi lengkap (reserve, consume, release, restore) + Export CSV",
      "Audit trail append-only untuk seluruh perubahan data dan unduhan",
    ],
  },
] as const;

export const SECURITY_PILLARS = [
  {
    icon: Building2,
    title: "Isolasi Multi-Tenant di Level DB",
    desc: "Relasi antar tabel memakai composite foreign key ber-organization_id sehingga data antar perusahaan terisolasi ketat.",
  },
  {
    icon: Lock,
    title: "Audit Trail Append-Only",
    desc: "Trigger database dan least-privilege role melarang UPDATE/DELETE pada audit_logs untuk menjaga integritas kepatuhan.",
  },
  {
    icon: ShieldCheck,
    title: "Hardening Keamanan Produksi",
    desc: "Rate limiting, account lockout, validasi magic bytes lampiran, proteksi CSV formula injection, dan header keamanan ketat.",
  },
  {
    icon: Database,
    title: "Backup Terverifikasi & Observability",
    desc: "Latihan backup/restore otomatis di CI (target RPO 24 jam, RTO 4 jam) serta metrik Prometheus siap pantau di produksi.",
  },
] as const;

export const PLANS = [
  {
    name: "Starter",
    price: "Gratis",
    period: "untuk tim kecil",
    desc: "Cocok untuk memulai digitalisasi PR, PO, GRN, dan approval di organisasi yang baru bertumbuh.",
    featured: false,
    cta: "Mulai Gratis",
    features: [
      "Hingga 10 anggota aktif",
      "Purchase Request, Approval, PO & GRN",
      "Budget Control & Master Vendor",
      "Export CSV & Lampiran dokumen",
    ],
  },
  {
    name: "Growth",
    price: "Rp 1.490.000",
    period: "/ bulan",
    desc: "Kontrol penuh pengadaan lintas departemen untuk perusahaan berkembang.",
    featured: true,
    cta: "Mulai Paket Growth",
    features: [
      "Hingga 75 anggota aktif",
      "Workflow override per departemen",
      "RBAC kustom & override permission",
      "Notifikasi email SMTP otomatis",
      "Quotation comparison, Multi-PO & GRN",
      "Audit trail penuh + Export CSV",
    ],
  },
  {
    name: "Enterprise",
    price: "Kustom",
    period: "sesuai skala organisasi",
    desc: "Untuk grup usaha dengan kebutuhan kepatuhan, SLA, dan integrasi khusus.",
    featured: false,
    cta: "Hubungi Tim Kami",
    features: [
      "Anggota & multi-organisasi tak terbatas",
      "Dedicated deployment / Private cloud",
      "Retensi audit & backup sesuai kebijakan",
      "Dukungan onboarding & migrasi data",
    ],
  },
] as const;

export const FAQS = [
  {
    q: "Apakah setiap perusahaan memiliki ruang data yang terpisah?",
    a: "Ya. Procura dibangun sebagai platform multi-tenant dengan isolasi data per organisasi hingga level constraint database. Satu akun pengguna juga dapat tergabung di lebih dari satu organisasi dan berpindah dengan aman.",
  },
  {
    q: "Bagaimana jika budget departemen tidak mencukupi saat PR akan disetujui?",
    a: "Reservasi budget dilakukan secara atomik pada persetujuan tahap akhir. Jika saldo budget departemen tidak mencukupi (atau melewati batas organisasi), persetujuan akhir otomatis ditolak sehingga tidak mungkin terjadi over-budget.",
  },
  {
    q: "Apakah satu Purchase Request bisa dipecah menjadi beberapa PO dan penerimaan parsial?",
    a: "Bisa. Satu PR yang sudah disetujui dapat dibuatkan banyak PO ke vendor yang berbeda, dan setiap PO yang terbit dapat dicatat penerimaan barangnya (GRN) secara parsial maupun penuh dengan validasi kuantitas kumulatif otomatis.",
  },
  {
    q: "Format lampiran dan laporan apa saja yang didukung?",
    a: "Lampiran mendukung PDF, JPG, dan PNG hingga 10 MB per berkas (maksimal 10 berkas per dokumen) pada PR, Quotation, dan PO. Untuk pelaporan, tersedia cetak A4 untuk PO/Invoice serta Export CSV untuk PR, PO, GRN, ledger budget, dan audit log.",
  },
  {
    q: "Apakah perubahan workflow memengaruhi PR yang sedang berjalan?",
    a: "Tidak. Saat PR diajukan, Procura menyimpan snapshot workflow yang aktif saat itu sehingga keputusan approval tetap konsisten meskipun konfigurasi workflow diubah kemudian.",
  },
] as const;
