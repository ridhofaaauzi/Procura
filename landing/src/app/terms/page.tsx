import type { Metadata } from "next";
import Link from "next/link";
import { BrandLogo } from "@/components/BrandLogo";

export const metadata: Metadata = {
  title: "Syarat & Ketentuan Layanan",
  description: "Syarat dan ketentuan penggunaan platform Procura B2B Procurement Management SaaS.",
};

export default function TermsPage() {
  return (
    <div className="min-h-screen bg-white text-foreground">
      <header className="border-b border-border bg-white/90 backdrop-blur">
        <div className="mx-auto flex max-w-4xl items-center justify-between px-4 py-4 sm:px-6">
          <Link href="/" aria-label="Kembali ke beranda Procura">
            <BrandLogo size="sm" />
          </Link>
          <Link href="/" className="text-xs font-medium text-muted-foreground hover:text-foreground">
            ← Kembali ke Beranda
          </Link>
        </div>
      </header>

      <main className="mx-auto max-w-4xl px-4 py-12 sm:px-6">
        <p className="text-xs font-medium uppercase tracking-wider text-primary">Dokumen Legal</p>
        <h1 className="mt-2 text-3xl font-bold tracking-tight">Syarat &amp; Ketentuan Layanan</h1>
        <p className="mt-2 text-sm text-muted-foreground">Terakhir diperbarui: 2026</p>

        <div className="mt-8 space-y-6 text-sm leading-relaxed text-muted-foreground">
          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">1. Ruang Lingkup Layanan</h2>
            <p>
              Procura menyediakan perangkat lunak manajemen pengadaan B2B berbasis cloud (SaaS) yang mencakup pengelolaan Purchase
              Request, Approval Workflow, Quotation, Purchase Order, Goods Receipt, Budget Departemen, serta Audit Trail.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">2. Akun &amp; Tanggung Jawab Organisasi</h2>
            <p>
              Pemilik organisasi (Owner) bertanggung jawab atas pengelolaan anggota, penetapan peran dan izin akses (RBAC), serta
              kerahasiaan kredensial login masing-masing pengguna di dalam organisasi.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">3. Paket Langganan, Pembayaran &amp; Masa Tenggang</h2>
            <p>
              Procura menyediakan paket Starter (gratis hingga 10 anggota aktif), Growth (berbayar bulanan hingga 75 anggota aktif
              dengan fitur workflow override, RBAC kustom, dan notifikasi email SMTP), serta Enterprise (kustom). Apabila pembayaran
              perpanjangan tertunggak, organisasi memperoleh masa tenggang 7 hari sebelum sistem secara otomatis menurunkan paket ke
              Starter tanpa menghapus data historis.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">4. Pembatalan &amp; Perubahan Paket</h2>
            <p>
              Pengguna dapat membatalkan perpanjangan langganan kapan saja melalui halaman Langganan. Akses paket berbayar tetap aktif
              hingga akhir periode penagihan berjalan. Apabila terjadi pengembalian dana (refund/chargeback), invoice terkait akan
              dibatalkan dan paket kembali ke Starter.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">5. Penggunaan yang Dilarang</h2>
            <p>
              Pengguna dilarang melakukan upaya akses tidak sah lintas tenant, eksploitasi celah keamanan, penyalahgunaan API di luar
              batas wajar, atau mengunggah berkas berbahaya ke layanan Procura.
            </p>
          </section>
        </div>
      </main>
    </div>
  );
}
