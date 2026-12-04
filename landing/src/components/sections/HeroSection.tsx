import { ArrowRight, CheckCircle2, FileSpreadsheet } from "lucide-react";
import { HeroPreview } from "@/components/HeroPreview";
import { APP_LINKS } from "@/lib/site";

export function HeroSection() {
  return (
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
  );
}
