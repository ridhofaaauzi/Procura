import { ArrowRight, CheckCircle2, Sparkles } from "lucide-react";
import { HeroPreview } from "@/components/HeroPreview";
import { Reveal } from "@/components/Reveal";
import { KEY_METRICS } from "@/data/landing";
import { APP_LINKS } from "@/lib/site";

export function HeroSection() {
  return (
    <section className="relative overflow-hidden border-b border-slate-200/80 bg-gradient-to-b from-slate-50 via-white to-white">
      {/* Ambient mesh orbs */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-28 left-1/2 -z-0 h-[420px] w-[760px] -translate-x-1/2"
      >
        <div className="animate-ambient-float h-full w-full rounded-full bg-gradient-to-r from-primary/15 via-sky-300/20 to-indigo-400/15 blur-3xl" />
      </div>
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 opacity-35"
        style={{
          backgroundImage: "radial-gradient(circle at 1px 1px, oklch(0.84 0.025 258) 1px, transparent 0)",
          backgroundSize: "28px 28px",
          maskImage: "linear-gradient(to bottom, black 50%, transparent 100%)",
        }}
      />

      <div className="relative mx-auto max-w-6xl px-4 pb-20 pt-16 sm:px-6 sm:pt-24">
        <div className="animate-fade-in-up mx-auto max-w-3xl text-center">
          <span className="inline-flex items-center gap-2 rounded-full border border-primary/20 bg-white/90 px-3.5 py-1.5 text-xs font-semibold text-primary shadow-2xs backdrop-blur-xs">
            <Sparkles className="size-3.5 text-sky-500" aria-hidden="true" />
            Platform Procurement B2B Multi-Organisasi
          </span>

          <h1 className="mt-6 text-4xl font-bold tracking-tight text-foreground sm:text-5xl lg:text-[3.4rem] lg:leading-[1.1]">
            Kendalikan pengadaan perusahaan dari{" "}
            <span className="bg-gradient-to-r from-primary via-blue-700 to-sky-600 bg-clip-text text-transparent">
              PR hingga GRN
            </span>{" "}
            dalam satu alur transparan.
          </h1>

          <p className="mx-auto mt-5 max-w-2xl text-base leading-relaxed text-muted-foreground sm:text-lg">
            Hentikan persetujuan lewat chat dan spreadsheet yang rawan selisih. Procura menyatukan pengajuan, approval
            bertingkat, perbandingan quotation, penerbitan PO, penerimaan barang, dan kontrol budget real-time.
          </p>

          <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
            <a
              href={APP_LINKS.register}
              className="btn-shine group inline-flex items-center gap-2 rounded-xl bg-primary px-6 py-3.5 text-sm font-semibold text-primary-foreground shadow-md shadow-primary/25 transition-all hover:-translate-y-0.5 hover:shadow-lg hover:shadow-primary/30"
            >
              Buat Organisasi Gratis
              <ArrowRight className="size-4 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
            </a>
            <a
              href="#alur-kerja"
              className="inline-flex items-center gap-2 rounded-xl border border-slate-200 bg-white px-6 py-3.5 text-sm font-semibold text-foreground shadow-2xs transition-all hover:-translate-y-0.5 hover:border-slate-300 hover:bg-slate-50"
            >
              Lihat Alur Kerja
            </a>
          </div>

          <div className="mt-7 flex flex-wrap items-center justify-center gap-x-6 gap-y-2 text-xs text-muted-foreground">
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

        <Reveal className="mx-auto mt-14 max-w-5xl" delay={120}>
          <HeroPreview />
        </Reveal>

        {/* Architectural proof metrics strip */}
        <Reveal delay={200} className="mx-auto mt-14 max-w-5xl">
          <div className="grid grid-cols-2 gap-4 rounded-2xl border border-slate-200/80 bg-white/80 p-5 shadow-xs backdrop-blur-xs lg:grid-cols-4">
            {KEY_METRICS.map((m) => (
              <div key={m.label} className="space-y-1 px-2">
                <p className="font-mono text-xl font-bold tracking-tight text-primary sm:text-2xl">{m.value}</p>
                <p className="text-xs font-semibold text-foreground">{m.label}</p>
                <p className="text-[11px] text-muted-foreground">{m.sub}</p>
              </div>
            ))}
          </div>
        </Reveal>
      </div>
    </section>
  );
}
