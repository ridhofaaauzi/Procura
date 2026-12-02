import {
  ArrowRight,
  Bell,
  Building2,
  Check,
  CheckCircle2,
  ChevronDown,
  Database,
  FileSpreadsheet,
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
import { BrandLogo } from "@/components/BrandLogo";
import { HeroPreview } from "@/components/HeroPreview";
import { Navbar } from "@/components/Navbar";
import { APP_LINKS } from "@/lib/site";

const STEPS = [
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

const FEATURES = [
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

const ROLES = [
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

const SECURITY_PILLARS = [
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

const PLANS = [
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

const FAQS = [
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

export default function LandingPage() {
  return (
    <div className="min-h-screen bg-background text-foreground">
      <Navbar />

      <main>
        {/* Hero */}
        <section className="relative overflow-hidden border-b border-border bg-gradient-to-b from-slate-50 via-white to-white">
          <div
            className="pointer-events-none absolute inset-0 opacity-40"
            style={{
              backgroundImage: "radial-gradient(circle at 1px 1px, oklch(0.86 0.02 258) 1px, transparent 0)",
              backgroundSize: "28px 28px",
            }}
          />
          <div className="relative mx-auto max-w-6xl px-4 pb-20 pt-16 sm:px-6 sm:pt-24">
            <div className="mx-auto max-w-3xl text-center">
              <span className="inline-flex items-center gap-2 rounded-full border border-primary/20 bg-primary/5 px-3.5 py-1 text-xs font-semibold text-primary">
                <FileSpreadsheet className="size-3.5" aria-hidden="true" />
                Platform Procurement B2B Multi-Organisasi
              </span>
              <h1 className="mt-5 text-4xl font-bold tracking-tight text-foreground sm:text-5xl sm:leading-[1.12]">
                Kendalikan pengadaan perusahaan dari{" "}
                <span className="text-primary">PR hingga PO</span> dalam satu alur transparan.
              </h1>
              <p className="mt-5 text-base leading-relaxed text-muted-foreground sm:text-lg">
                Hentikan persetujuan lewat chat dan spreadsheet yang rawan selisih. Procura menyatukan pengajuan, workflow
                approval bertingkat, perbandingan quotation, penerbitan PO, dan kontrol budget real-time.
              </p>
              <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
                <a
                  href={APP_LINKS.register}
                  className="inline-flex items-center gap-2 rounded-xl bg-primary px-6 py-3 text-sm font-semibold text-primary-foreground shadow-sm transition-opacity hover:opacity-95"
                >
                  Buat Organisasi Gratis
                  <ArrowRight className="size-4" aria-hidden="true" />
                </a>
                <a
                  href="#alur-kerja"
                  className="inline-flex items-center gap-2 rounded-xl border border-border bg-white px-6 py-3 text-sm font-semibold text-foreground transition-colors hover:bg-muted"
                >
                  Lihat Alur Kerja
                </a>
              </div>
              <div className="mt-6 flex flex-wrap items-center justify-center gap-x-6 gap-y-2 text-xs text-muted-foreground">
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="size-3.5 text-emerald-600" aria-hidden="true" /> Tanpa kartu kredit
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="size-3.5 text-emerald-600" aria-hidden="true" /> Siap pakai dalam 2 menit
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="size-3.5 text-emerald-600" aria-hidden="true" /> Audit trail & RBAC bawaan
                </span>
              </div>
            </div>

            <div className="mx-auto mt-14 max-w-5xl">
              <HeroPreview />
            </div>
          </div>
        </section>

        {/* Alur Kerja */}
        <section id="alur-kerja" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-20 sm:px-6">
          <div className="max-w-2xl">
            <p className="text-xs font-semibold uppercase tracking-wider text-primary">Alur Kerja Terintegrasi</p>
            <h2 className="mt-2 text-3xl font-bold tracking-tight">Satu sumber kebenaran dari permintaan hingga pembelian</h2>
            <p className="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
              Setiap tahap saling terhubung dengan validasi otomatis—tanpa input ulang data antar departemen.
            </p>
          </div>
          <div className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            {STEPS.map(({ no, icon: Icon, title, desc }) => (
              <div key={no} className="relative rounded-2xl border border-border bg-white p-6 shadow-xs">
                <div className="flex items-center justify-between">
                  <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
                    <Icon className="size-5" aria-hidden="true" />
                  </span>
                  <span className="font-mono text-xs font-semibold text-muted-foreground">{no}</span>
                </div>
                <h3 className="mt-4 text-base font-semibold">{title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{desc}</p>
              </div>
            ))}
          </div>
        </section>

        {/* Fitur Utama */}
        <section id="fitur" className="scroll-mt-20 border-y border-border bg-slate-50/70">
          <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6">
            <div className="mx-auto max-w-2xl text-center">
              <p className="text-xs font-semibold uppercase tracking-wider text-primary">Fitur Inti</p>
              <h2 className="mt-2 text-3xl font-bold tracking-tight">Dirancang untuk disiplin operasional & keuangan</h2>
              <p className="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
                Bukan sekadar pencatat formulir—setiap aturan pengadaan ditegakkan hingga level transaksi database.
              </p>
            </div>
            <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {FEATURES.map(({ icon: Icon, title, desc }) => (
                <div key={title} className="rounded-2xl border border-border bg-white p-6 shadow-xs">
                  <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
                    <Icon className="size-5" aria-hidden="true" />
                  </span>
                  <h3 className="mt-4 text-base font-semibold">{title}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{desc}</p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* Manfaat per Peran */}
        <section id="peran" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-20 sm:px-6">
          <div className="max-w-2xl">
            <p className="text-xs font-semibold uppercase tracking-wider text-primary">Untuk Seluruh Tim</p>
            <h2 className="mt-2 text-3xl font-bold tracking-tight">Tampilan dan hak akses sesuai tanggung jawab tiap peran</h2>
          </div>
          <div className="mt-10 grid gap-5 md:grid-cols-2">
            {ROLES.map((item) => (
              <div key={item.role} className="rounded-2xl border border-border bg-white p-6 shadow-xs">
                <span className="inline-flex rounded-full bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">{item.role}</span>
                <h3 className="mt-3 text-lg font-semibold">{item.headline}</h3>
                <ul className="mt-4 space-y-2.5 text-sm text-muted-foreground">
                  {item.points.map((pt) => (
                    <li key={pt} className="flex items-start gap-2.5">
                      <Check className="mt-0.5 size-4 shrink-0 text-emerald-600" aria-hidden="true" />
                      <span>{pt}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </section>

        {/* Keamanan */}
        <section id="keamanan" className="scroll-mt-20 bg-gradient-to-br from-primary via-primary to-slate-900 text-white">
          <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6">
            <div className="max-w-2xl">
              <p className="text-xs font-semibold uppercase tracking-wider text-sky-300">Keamanan & Kepatuhan</p>
              <h2 className="mt-2 text-3xl font-bold tracking-tight">Siap untuk audit keuangan dan skala produksi</h2>
              <p className="mt-3 text-sm leading-relaxed text-white/75 sm:text-base">
                Dibangun dengan arsitektur backend Go dan PostgreSQL yang mengutamakan integritas transaksi, isolasi tenant, dan pemulihan bencana.
              </p>
            </div>
            <div className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
              {SECURITY_PILLARS.map(({ icon: Icon, title, desc }) => (
                <div key={title} className="rounded-2xl border border-white/15 bg-white/5 p-5 backdrop-blur-xs">
                  <span className="flex size-9 items-center justify-center rounded-lg bg-white/10 text-sky-300">
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <h3 className="mt-4 text-sm font-semibold text-white">{title}</h3>
                  <p className="mt-2 text-xs leading-relaxed text-white/75">{desc}</p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* Harga */}
        <section id="harga" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-20 sm:px-6">
          <div className="mx-auto max-w-2xl text-center">
            <p className="text-xs font-semibold uppercase tracking-wider text-primary">Harga Transparan</p>
            <h2 className="mt-2 text-3xl font-bold tracking-tight">Mulai gratis, tingkatkan seiring pertumbuhan tim</h2>
            <p className="mt-3 text-sm text-muted-foreground sm:text-base">
              Tanpa biaya implementasi tersembunyi. Semua paket mencakup isolasi tenant dan audit trail.
            </p>
          </div>
          <div className="mt-12 grid gap-6 lg:grid-cols-3">
            {PLANS.map((plan) => (
              <div
                key={plan.name}
                className={
                  plan.featured
                    ? "relative flex flex-col rounded-2xl border-2 border-primary bg-white p-7 shadow-lg shadow-primary/10"
                    : "flex flex-col rounded-2xl border border-border bg-white p-7 shadow-xs"
                }
              >
                {plan.featured && (
                  <span className="absolute -top-3 right-6 rounded-full bg-primary px-3 py-0.5 text-xs font-semibold text-primary-foreground">
                    Paling Populer
                  </span>
                )}
                <h3 className="text-lg font-bold">{plan.name}</h3>
                <p className="mt-1.5 text-sm text-muted-foreground">{plan.desc}</p>
                <div className="mt-5 flex items-baseline gap-1.5">
                  <span className="text-3xl font-bold tracking-tight tabular-nums">{plan.price}</span>
                  <span className="text-xs text-muted-foreground">{plan.period}</span>
                </div>
                <ul className="mt-6 flex-1 space-y-2.5 text-sm">
                  {plan.features.map((f) => (
                    <li key={f} className="flex items-start gap-2.5">
                      <Check className="mt-0.5 size-4 shrink-0 text-emerald-600" aria-hidden="true" />
                      <span>{f}</span>
                    </li>
                  ))}
                </ul>
                <a
                  href={APP_LINKS.register}
                  className={
                    plan.featured
                      ? "mt-7 inline-flex items-center justify-center gap-2 rounded-xl bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground transition-opacity hover:opacity-95"
                      : "mt-7 inline-flex items-center justify-center gap-2 rounded-xl border border-border bg-white px-4 py-2.5 text-sm font-semibold text-foreground transition-colors hover:bg-muted"
                  }
                >
                  {plan.cta}
                  <ArrowRight className="size-4" aria-hidden="true" />
                </a>
              </div>
            ))}
          </div>
        </section>

        {/* FAQ */}
        <section id="faq" className="scroll-mt-20 border-t border-border bg-slate-50/70">
          <div className="mx-auto max-w-3xl px-4 py-20 sm:px-6">
            <div className="text-center">
              <p className="text-xs font-semibold uppercase tracking-wider text-primary">FAQ</p>
              <h2 className="mt-2 text-3xl font-bold tracking-tight">Pertanyaan yang sering diajukan</h2>
            </div>
            <div className="mt-10 space-y-3">
              {FAQS.map((item) => (
                <details
                  key={item.q}
                  className="group rounded-xl border border-border bg-white px-5 py-4 shadow-xs"
                >
                  <summary className="flex cursor-pointer list-none items-center justify-between gap-4 text-sm font-semibold text-foreground">
                    <span>{item.q}</span>
                    <ChevronDown className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180" aria-hidden="true" />
                  </summary>
                  <p className="mt-3 text-sm leading-relaxed text-muted-foreground">{item.a}</p>
                </details>
              ))}
            </div>
          </div>
        </section>

        {/* CTA Final */}
        <section className="mx-auto max-w-6xl px-4 py-20 sm:px-6">
          <div className="rounded-3xl bg-primary px-6 py-14 text-center text-primary-foreground sm:px-12">
            <h2 className="text-3xl font-bold tracking-tight">Siap menertibkan pengadaan perusahaan Anda?</h2>
            <p className="mx-auto mt-3 max-w-xl text-sm leading-relaxed text-white/80 sm:text-base">
              Buat organisasi Procura pertama Anda sekarang, atur departemen dan budget, lalu jalankan PR pertama dalam hitungan menit.
            </p>
            <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
              <a
                href={APP_LINKS.register}
                className="inline-flex items-center gap-2 rounded-xl bg-white px-6 py-3 text-sm font-semibold text-primary shadow-sm transition-opacity hover:opacity-95"
              >
                Buat Organisasi Sekarang
                <ArrowRight className="size-4" aria-hidden="true" />
              </a>
              <a
                href={APP_LINKS.login}
                className="inline-flex items-center gap-2 rounded-xl border border-white/25 bg-white/10 px-6 py-3 text-sm font-semibold text-white transition-colors hover:bg-white/15"
              >
                Masuk ke Akun
              </a>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-border bg-white">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 py-8 text-sm text-muted-foreground sm:flex-row sm:px-6">
          <BrandLogo size="sm" />
          <p className="text-xs">© {new Date().getFullYear()} Procura · B2B Procurement Management Platform.</p>
          <div className="flex items-center gap-5 text-xs">
            <a href="#fitur" className="hover:text-foreground">
              Fitur
            </a>
            <a href="#keamanan" className="hover:text-foreground">
              Keamanan
            </a>
            <a href="#harga" className="hover:text-foreground">
              Harga
            </a>
            <a href={APP_LINKS.login} className="font-medium text-foreground hover:underline">
              Masuk
            </a>
          </div>
        </div>
      </footer>
    </div>
  );
}
