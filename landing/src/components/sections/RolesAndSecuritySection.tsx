import { Check } from "lucide-react";
import { ROLES, SECURITY_PILLARS } from "@/data/landing";

export function RolesAndSecuritySection() {
  return (
    <>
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
    </>
  );
}
