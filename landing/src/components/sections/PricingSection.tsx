import { ArrowRight, Check } from "lucide-react";
import { PLANS } from "@/data/landing";
import { APP_LINKS } from "@/lib/site";

export function PricingSection() {
  return (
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
  );
}
