import { ArrowRight, ChevronDown } from "lucide-react";
import { BrandLogo } from "@/components/BrandLogo";
import { Reveal } from "@/components/Reveal";
import { FAQS } from "@/data/landing";
import { APP_LINKS } from "@/lib/site";

export function FaqAndFooterSection() {
  return (
    <>
      <section id="faq" className="scroll-mt-20 border-t border-slate-200/80 bg-slate-50/70">
        <div className="mx-auto max-w-3xl px-4 py-24 sm:px-6">
          <div className="text-center">
            <span className="inline-flex rounded-full bg-primary/8 px-3 py-1 text-xs font-semibold uppercase tracking-wider text-primary">
              FAQ
            </span>
            <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">Pertanyaan yang sering diajukan</h2>
          </div>

          <div className="mt-10 space-y-3">
            {FAQS.map((item) => (
              <details
                key={item.q}
                className="group rounded-2xl border border-slate-200/90 bg-white px-6 py-4 shadow-2xs transition-all open:border-primary/35 open:shadow-sm"
              >
                <summary className="flex cursor-pointer list-none items-center justify-between gap-4 text-sm font-semibold text-foreground">
                  <span>{item.q}</span>
                  <ChevronDown
                    className="size-4 shrink-0 text-muted-foreground transition-transform duration-200 group-open:rotate-180 group-open:text-primary"
                    aria-hidden="true"
                  />
                </summary>
                <p className="mt-3 border-t border-slate-100 pt-3 text-sm leading-relaxed text-muted-foreground">{item.a}</p>
              </details>
            ))}
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-4 py-24 sm:px-6">
        <Reveal>
          <div className="relative overflow-hidden rounded-3xl bg-gradient-to-br from-slate-950 via-primary to-blue-900 px-6 py-16 text-center text-white shadow-2xl shadow-primary/20 sm:px-12">
            <div
              aria-hidden="true"
              className="animate-ambient-float pointer-events-none absolute -right-20 -top-20 size-72 rounded-full bg-sky-400/20 blur-3xl"
            />
            <div
              aria-hidden="true"
              className="animate-ambient-float-reverse pointer-events-none absolute -bottom-24 -left-20 size-72 rounded-full bg-indigo-400/20 blur-3xl"
            />

            <div className="relative">
              <h2 className="text-3xl font-bold tracking-tight sm:text-4xl">
                Siap menertibkan pengadaan perusahaan Anda?
              </h2>
              <p className="mx-auto mt-3 max-w-xl text-sm leading-relaxed text-slate-200 sm:text-base">
                Buat organisasi Procura pertama Anda sekarang, atur departemen dan budget, lalu jalankan PR hingga GRN dalam hitungan menit.
              </p>
              <div className="mt-8 flex flex-wrap items-center justify-center gap-3">
                <a
                  href={APP_LINKS.register}
                  className="btn-shine group inline-flex items-center gap-2 rounded-xl bg-white px-6 py-3.5 text-sm font-semibold text-slate-950 shadow-lg transition-all hover:-translate-y-0.5 hover:bg-slate-50"
                >
                  Buat Organisasi Sekarang
                  <ArrowRight className="size-4 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
                </a>
                <a
                  href={APP_LINKS.login}
                  className="inline-flex items-center gap-2 rounded-xl border border-white/25 bg-white/10 px-6 py-3.5 text-sm font-semibold text-white backdrop-blur-xs transition-all hover:bg-white/15"
                >
                  Masuk ke Akun
                </a>
              </div>
            </div>
          </div>
        </Reveal>
      </section>

      <footer className="border-t border-slate-200/80 bg-white">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 py-8 text-sm text-muted-foreground sm:flex-row sm:px-6">
          <BrandLogo size="sm" />
          <p className="text-xs">© {new Date().getFullYear()} Procura · B2B Procurement Management Platform.</p>
          <div className="flex flex-wrap items-center justify-center gap-5 text-xs">
            <a href="#fitur" className="hover:text-foreground">
              Fitur
            </a>
            <a href="#keamanan" className="hover:text-foreground">
              Keamanan
            </a>
            <a href="#harga" className="hover:text-foreground">
              Harga
            </a>
            <a href="/privacy" className="hover:text-foreground">
              Privasi
            </a>
            <a href="/terms" className="hover:text-foreground">
              Ketentuan
            </a>
            <a href={APP_LINKS.login} className="font-medium text-foreground hover:underline">
              Masuk
            </a>
          </div>
        </div>
      </footer>
    </>
  );
}
