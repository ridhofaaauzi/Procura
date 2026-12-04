import {
  Bell,
  Building2,
  Database,
  FileText,
  GitBranch,
  Lock,
  Paperclip,
  Scale,
  ShieldCheck,
  ShoppingCart,
  Users,
  Wallet,
} from "lucide-react";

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
    title: "Approval Bertingkat",
    desc: "PR mengalir otomatis mengikuti workflow departemen atau default organisasi. Revisi lama dan keputusan terkunci rapi.",
  },
  {
    no: "03",
    icon: Scale,
    title: "Bandingkan Quotation & Buat PO",
    desc: "Catat penawaran beberapa vendor, pilih pemenang dengan alasan tercatat, lalu terbitkan satu atau beberapa PO.",
  },
  {
    no: "04",
    icon: Wallet,
    title: "Kontrol Budget Real-Time",
    desc: "Reservasi anggaran terjadi atomik saat approval akhir dan berpindah ke pemakaian saat PO diterbitkan—bebas over-budget.",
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
    title: "Multi-PO & Pelacakan Kuantitas",
    desc: "Satu PR yang disetujui dapat dipecah ke beberapa vendor/PO sambil menjaga kuantitas kumulatif tidak melebihi PR.",
  },
  {
    icon: Paperclip,
    title: "Lampiran Dokumen & Export CSV",
    desc: "Unggah PDF, JPG, atau PNG (validasi isi biner) pada PR, Quotation, dan PO serta unduh daftar PR, PO, dan ledger budget ke CSV.",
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
    headline: "Pengajuan cepat & status transparan",
    points: [
      "Form PR terstruktur dengan estimasi otomatis & lampiran spesifikasi",
      "Lacak posisi approval dan riwayat revisi tanpa tanya berulang",
      "Notifikasi instan saat PR disetujui, ditolak, atau PO diterbitkan",
    ],
  },
  {
    role: "Manajer & Approver",
    headline: "Keputusan tepat dalam satu inbox",
    points: [
      "Approval Inbox terpusat untuk semua PR yang menunggu keputusan",
      "Lihat rincian item, lampiran, dan riwayat tahap sebelumnya",
      "Alasan penolakan wajib tercatat agar tim bisa merevisi dengan jelas",
    ],
  },
  {
    role: "Procurement",
    headline: "Negosiasi vendor & PO terkendali",
    points: [
      "Kelola master vendor (status aktif, nonaktif, blokir) dan NPWP",
      "Bandingkan quotation antar vendor pada revision PR aktif",
      "Terbitkan multi-PO dengan kontrol sisa kuantitas & batas reservasi",
    ],
  },
  {
    role: "Finance & Owner",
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
    title: "Backup Terverifikasi & SLA Jelas",
    desc: "Backup terenkripsi mencakup database & berkas lampiran dengan latihan pemulihan otomatis di CI (target RPO 24 jam, RTO 4 jam).",
  },
] as const;

export const PLANS = [
  {
    name: "Starter",
    price: "Gratis",
    period: "untuk tim kecil",
    desc: "Cocok untuk memulai digitalisasi PR dan approval di organisasi yang baru bertumbuh.",
    featured: false,
    cta: "Mulai Gratis",
    features: [
      "Hingga 10 anggota aktif",
      "Purchase Request & Approval Workflow",
      "Master Departemen & Vendor",
      "Export CSV & Lampiran dokumen",
    ],
  },
  {
    name: "Growth",
    price: "Rp 1.490.000",
    period: "/ bulan",
    desc: "Kontrol penuh pengadaan lintas departemen untuk perusahaan berkembang.",
    featured: true,
    cta: "Coba Growth",
    features: [
      "Hingga 75 anggota aktif",
      "Workflow override per departemen",
      "Budget Control & Ledger atomik",
      "Quotation comparison & Multi-PO",
      "RBAC kustom & override permission",
      "Notifikasi email SMTP & Audit trail penuh",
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
    q: "Apakah satu Purchase Request bisa dipecah menjadi beberapa Purchase Order?",
    a: "Bisa. Satu PR yang sudah disetujui dapat dibuatkan banyak PO ke vendor yang berbeda, dan sistem menjaga agar kuantitas kumulatif tiap item tidak pernah melebihi kuantitas PR.",
  },
  {
    q: "Format lampiran dan laporan apa saja yang didukung?",
    a: "Lampiran mendukung PDF, JPG, dan PNG hingga 10 MB per berkas (maksimal 10 berkas per dokumen) pada PR, Quotation, dan PO. Untuk pelaporan, tersedia Export CSV untuk daftar PR, daftar PO, dan ledger transaksi budget.",
  },
  {
    q: "Apakah perubahan workflow memengaruhi PR yang sedang berjalan?",
    a: "Tidak. Saat PR diajukan, Procura menyimpan snapshot workflow yang aktif saat itu sehingga keputusan approval tetap konsisten meskipun konfigurasi workflow diubah kemudian.",
  },
] as const;
