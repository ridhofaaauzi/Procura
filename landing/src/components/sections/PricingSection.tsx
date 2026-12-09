import { ArrowRight, Check, Sparkles } from "lucide-react";
import { Reveal } from "@/components/Reveal";
import { PLANS } from "@/data/landing";
import { APP_LINKS } from "@/lib/site";

export function PricingSection() {
  return (
    <section id="harga" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-24 sm:px-6">
      <div className="mx-auto max-w-2xl text-center">
        <span className="inline-flex rounded-full bg-primary/8 px-3 py-1 text-xs font-semibold uppercase tracking-wider text-primary">
          Harga Transparan
        </span>
        <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">
          Mulai gratis, tingkatkan seiring pertumbuhan tim
        </h2>
        <p className="mt-3 text-sm text-muted-foreground sm:text-base">
          Tanpa biaya implementasi tersembunyi. Semua paket mencakup isolasi tenant, kontrol budget, dan audit trail.
        </p>
      </div>

      <div className="mt-14 grid items-stretch gap-6 lg:grid-cols-3">
        {PLANS.map((plan, idx) => (
          <Reveal key={plan.name} delay={idx * 100} className="flex">
            <div
              className={
                plan.featured
                  ? "relative flex w-full flex-col rounded-2xl border-2 border-primary bg-gradient-to-b from-primary/[0.03] via-white to-white p-8 shadow-xl shadow-primary/15 ring-4 ring-primary/5 lg:-translate-y-2"
                  : "flex w-full flex-col rounded-2xl border border-slate-200/90 bg-white p-8 shadow-xs transition-all hover:border-slate-300 hover:shadow-md"
              }
            >
              {plan.featured && (
                <span className="absolute -top-3.5 right-6 inline-flex items-center gap-1 rounded-full bg-gradient-to-r from-primary to-blue-700 px-3.5 py-1 text-xs font-semibold text-white shadow-sm">
                  <Sparkles className="size-3" aria-hidden="true" />
                  Paling Populer
                </span>
              )}
              <h3 className="text-lg font-bold tracking-tight">{plan.name}</h3>
              <p className="mt-1.5 text-sm text-muted-foreground">{plan.desc}</p>
              <div className="mt-6 flex items-baseline gap-1.5 border-b border-slate-100 pb-6">
                <span className="text-3xl font-bold tracking-tight tabular-nums">{plan.price}</span>
                <span className="text-xs text-muted-foreground">{plan.period}</span>
              </div>
              <ul className="mt-6 flex-1 space-y-3 text-sm">
                {plan.features.map((f) => (
                  <li key={f} className="flex items-start gap-2.5">
                    <span className="mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full bg-emerald-50 text-emerald-600">
                      <Check className="size-3" aria-hidden="true" />
                    </span>
                    <span>{f}</span>
                  </li>
                ))}
              </ul>
              <a
                href={APP_LINKS.register}
                className={
                  plan.featured
                    ? "btn-shine group mt-8 inline-flex items-center justify-center gap-2 rounded-xl bg-primary px-4 py-3 text-sm font-semibold text-primary-foreground shadow-md shadow-primary/25 transition-all hover:-translate-y-0.5 hover:shadow-lg"
                    : "group mt-8 inline-flex items-center justify-center gap-2 rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm font-semibold text-foreground transition-all hover:border-slate-300 hover:bg-slate-50"
                }
              >
                {plan.cta}
                <ArrowRight className="size-4 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
              </a>
            </div>
          </Reveal>
        ))}
      </div>
    </section>
  );
}
