import { ArrowRight, ChevronDown } from "lucide-react";
import { BrandLogo } from "@/components/BrandLogo";
import { FAQS } from "@/data/landing";
import { APP_LINKS } from "@/lib/site";

export function FaqAndFooterSection() {
  return (
    <>
      <section id="faq" className="scroll-mt-20 border-t border-border bg-slate-50/70">
        <div className="mx-auto max-w-3xl px-4 py-20 sm:px-6">
          <div className="text-center">
            <p className="text-xs font-semibold uppercase tracking-wider text-primary">FAQ</p>
            <h2 className="mt-2 text-3xl font-bold tracking-tight">Pertanyaan yang sering diajukan</h2>
          </div>
          <div className="mt-10 space-y-3">
            {FAQS.map((item) => (
              <details key={item.q} className="group rounded-xl border border-border bg-white px-5 py-4 shadow-xs">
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

      <footer className="border-t border-border bg-white">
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
