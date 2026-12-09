import { Check } from "lucide-react";
import { Reveal } from "@/components/Reveal";
import { ROLES, SECURITY_PILLARS } from "@/data/landing";

const ROLE_ACCENT = {
  sky: {
    badge: "bg-sky-50 text-sky-700 ring-1 ring-sky-200/80",
    bar: "from-sky-500 to-blue-600",
  },
  amber: {
    badge: "bg-amber-50 text-amber-800 ring-1 ring-amber-200/80",
    bar: "from-amber-400 to-orange-500",
  },
  indigo: {
    badge: "bg-indigo-50 text-indigo-700 ring-1 ring-indigo-200/80",
    bar: "from-indigo-500 to-primary",
  },
  emerald: {
    badge: "bg-emerald-50 text-emerald-800 ring-1 ring-emerald-200/80",
    bar: "from-emerald-500 to-teal-600",
  },
} as const;

const ARCH_BADGES = [
  "Go + PostgreSQL 16",
  "Composite Tenant FK",
  "Row-Level Budget Lock",
  "Append-Only Audit Triggers",
  "Prometheus /metrics",
];

export function RolesAndSecuritySection() {
  return (
    <>
      <section id="peran" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-24 sm:px-6">
        <div className="max-w-2xl">
          <span className="inline-flex rounded-full bg-primary/8 px-3 py-1 text-xs font-semibold uppercase tracking-wider text-primary">
            Untuk Seluruh Tim
          </span>
          <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">
            Tampilan dan hak akses sesuai tanggung jawab tiap peran
          </h2>
        </div>

        <div className="mt-10 grid gap-5 md:grid-cols-2">
          {ROLES.map((item, idx) => {
            const accent = ROLE_ACCENT[item.accent];
            return (
              <Reveal key={item.role} delay={(idx % 2) * 100}>
                <div className="group relative h-full overflow-hidden rounded-2xl border border-slate-200/90 bg-white p-6 shadow-xs transition-all duration-200 hover:-translate-y-0.5 hover:border-slate-300 hover:shadow-md">
                  <div className={`absolute inset-x-0 top-0 h-1 bg-gradient-to-r ${accent.bar}`} />
                  <span className={`inline-flex rounded-full px-3 py-1 text-xs font-semibold ${accent.badge}`}>{item.role}</span>
                  <h3 className="mt-3.5 text-lg font-bold tracking-tight">{item.headline}</h3>
                  <ul className="mt-4 space-y-2.5 text-sm text-muted-foreground">
                    {item.points.map((pt) => (
                      <li key={pt} className="flex items-start gap-2.5">
                        <Check className="mt-0.5 size-4 shrink-0 text-emerald-600" aria-hidden="true" />
                        <span>{pt}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </Reveal>
            );
          })}
        </div>
      </section>

      {/* Dark Security & Enterprise Architecture Spotlight */}
      <section id="keamanan" className="relative scroll-mt-20 overflow-hidden bg-slate-950 text-white">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-24 left-1/2 h-80 w-[680px] -translate-x-1/2"
        >
          <div className="animate-ambient-float h-full w-full rounded-full bg-sky-500/15 blur-3xl" />
        </div>
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 opacity-20"
          style={{
            backgroundImage: "radial-gradient(circle at 1px 1px, rgba(148,163,184,0.45) 1px, transparent 0)",
            backgroundSize: "32px 32px",
          }}
        />

        <div className="relative mx-auto max-w-6xl px-4 py-24 sm:px-6">
          <div className="max-w-2xl">
            <span className="inline-flex rounded-full border border-sky-400/30 bg-sky-400/10 px-3 py-1 text-xs font-semibold uppercase tracking-wider text-sky-300">
              Keamanan & Kepatuhan
            </span>
            <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">
              Siap untuk audit keuangan dan skala produksi
            </h2>
            <p className="mt-3 text-sm leading-relaxed text-slate-300 sm:text-base">
              Dibangun dengan arsitektur backend Go dan PostgreSQL yang mengutamakan integritas transaksi, isolasi tenant, dan pemulihan bencana.
            </p>
          </div>

          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            {SECURITY_PILLARS.map(({ icon: Icon, title, desc }, idx) => (
              <Reveal key={title} delay={idx * 80}>
                <div className="h-full rounded-2xl border border-white/10 bg-white/[0.04] p-6 backdrop-blur-xs transition-all duration-200 hover:-translate-y-0.5 hover:border-sky-400/40 hover:bg-white/[0.07]">
                  <span className="flex size-10 items-center justify-center rounded-xl bg-sky-400/15 text-sky-300 ring-1 ring-sky-400/25">
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <h3 className="mt-4 text-sm font-semibold text-white">{title}</h3>
                  <p className="mt-2 text-xs leading-relaxed text-slate-300">{desc}</p>
                </div>
              </Reveal>
            ))}
          </div>

          <div className="mt-10 flex flex-wrap items-center gap-2.5 border-t border-white/10 pt-8">
            {ARCH_BADGES.map((badge) => (
              <span
                key={badge}
                className="rounded-full border border-white/10 bg-white/[0.05] px-3 py-1 font-mono text-[11px] text-slate-300"
              >
                {badge}
              </span>
            ))}
          </div>
        </div>
      </section>
    </>
  );
}
