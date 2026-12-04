import { FEATURES, STEPS } from "@/data/landing";

export function WorkflowAndFeaturesSection() {
  return (
    <>
      <section id="alur-kerja" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-20 sm:px-6">
        <div className="max-w-2xl">
          <p className="text-xs font-semibold uppercase tracking-wider text-primary">Alur Kerja Terintegrasi</p>
          <h2 className="mt-2 text-3xl font-bold tracking-tight">Satu sumber kebenaran dari permintaan hingga pembelian</h2>
          <p className="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
            Setiap tahap saling terhubung dengan validasi otomatis—tanpa input ulang data antar departemen.
          </p>
        </div>
        <div className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
          {STEPS.map(({ no, icon: Icon, title, desc }) => (
            <div key={no} className="relative rounded-2xl border border-border bg-white p-6 shadow-xs">
              <div className="flex items-center justify-between">
                <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Icon className="size-5" aria-hidden="true" />
                </span>
                <span className="font-mono text-xs font-semibold text-muted-foreground">{no}</span>
              </div>
              <h3 className="mt-4 text-base font-semibold">{title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{desc}</p>
            </div>
          ))}
        </div>
      </section>

      <section id="fitur" className="scroll-mt-20 border-y border-border bg-slate-50/70">
        <div className="mx-auto max-w-6xl px-4 py-20 sm:px-6">
          <div className="mx-auto max-w-2xl text-center">
            <p className="text-xs font-semibold uppercase tracking-wider text-primary">Fitur Inti</p>
            <h2 className="mt-2 text-3xl font-bold tracking-tight">Dirancang untuk disiplin operasional & keuangan</h2>
            <p className="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
              Bukan sekadar pencatat formulir—setiap aturan pengadaan ditegakkan hingga level transaksi database.
            </p>
          </div>
          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {FEATURES.map(({ icon: Icon, title, desc }) => (
              <div key={title} className="rounded-2xl border border-border bg-white p-6 shadow-xs">
                <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Icon className="size-5" aria-hidden="true" />
                </span>
                <h3 className="mt-4 text-base font-semibold">{title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{desc}</p>
              </div>
            ))}
          </div>
        </div>
      </section>
    </>
  );
}
