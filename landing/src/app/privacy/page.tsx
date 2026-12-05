import type { Metadata } from "next";
import Link from "next/link";
import { BrandLogo } from "@/components/BrandLogo";

export const metadata: Metadata = {
  title: "Kebijakan Privasi",
  description: "Kebijakan privasi Procura mengenai pengumpulan, isolasi multi-tenant, penyimpanan, dan perlindungan data organisasi.",
};

export default function PrivacyPage() {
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
        <h1 className="mt-2 text-3xl font-bold tracking-tight">Kebijakan Privasi</h1>
        <p className="mt-2 text-sm text-muted-foreground">Terakhir diperbarui: 2026</p>

        <div className="mt-8 space-y-6 text-sm leading-relaxed text-muted-foreground">
          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">1. Data yang Kami Kumpulkan</h2>
            <p>
              Procura mengumpulkan data yang diperlukan untuk mengoperasikan layanan manajemen pengadaan B2B, meliputi informasi akun
              pengguna (nama lengkap, alamat email, kata sandi terenkripsi), data organisasi (departemen, anggaran, vendor, Purchase
              Request, Quotation, Purchase Order, Goods Receipt, lampiran dokumen), serta rekam jejak audit (alamat IP, waktu akses,
              dan aktivitas perubahan dokumen).
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">2. Isolasi Data Multi-Tenant</h2>
            <p>
              Setiap organisasi di Procura dipisahkan secara ketat pada level basis data melalui identitas organisasi
              (<code className="font-mono text-xs">organization_id</code>) dan kontrol akses berbasis peran (RBAC). Pengguna dari satu
              organisasi tidak dapat membaca, mengubah, atau mengakses dokumen milik organisasi lain.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">3. Pembayaran &amp; Pihak Ketiga</h2>
            <p>
              Pemrosesan pembayaran langganan berbayar dilakukan melalui penyedia payment gateway tersertifikasi (Midtrans). Procura
              tidak menyimpan nomor kartu kredit atau kredensial perbankan secara langsung; kami hanya menyimpan status transaksi,
              nomor invoice, dan periode langganan yang diperlukan untuk pencatatan tagihan.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">4. Keamanan &amp; Retensi Audit Trail</h2>
            <p>
              Kata sandi disimpan menggunakan algoritma hashing yang kuat, sesi refresh token dirotasi dengan deteksi penyalahgunaan,
              dan log audit organisasi bersifat append-only untuk menjaga integritas pemeriksaan internal maupun eksternal.
            </p>
          </section>

          <section className="space-y-2">
            <h2 className="text-base font-semibold text-foreground">5. Hak Pengguna &amp; Kontak</h2>
            <p>
              Pemilik organisasi dapat mengekspor data transaksi (PR, PO, GRN, Ledger Budget, Audit Log) sewaktu-waktu melalui fitur
              ekspor CSV di aplikasi. Untuk permintaan penghapusan akun atau pertanyaan privasi, hubungi tim kami melalui kanal
              dukungan resmi Procura.
            </p>
          </section>
        </div>
      </main>
    </div>
  );
}
