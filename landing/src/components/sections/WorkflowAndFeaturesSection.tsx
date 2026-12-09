import { CheckCircle2 } from "lucide-react";
import { Reveal } from "@/components/Reveal";
import { FEATURES, STEPS } from "@/data/landing";

export function WorkflowAndFeaturesSection() {
  const [workflowFeat, budgetFeat, ...restFeatures] = FEATURES;
  const WorkflowIcon = workflowFeat.icon;
  const BudgetIcon = budgetFeat.icon;

  return (
    <>
      {/* Alur Kerja dengan garis penghubung timeline */}
      <section id="alur-kerja" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-24 sm:px-6">
        <div className="max-w-2xl">
          <span className="inline-flex rounded-full bg-primary/8 px-3 py-1 text-xs font-semibold uppercase tracking-wider text-primary">
            Alur Kerja Terintegrasi
          </span>
          <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">
            Satu sumber kebenaran dari permintaan hingga barang diterima
          </h2>
          <p className="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
            Setiap tahap saling terhubung dengan validasi otomatis—tanpa input ulang data antar departemen.
          </p>
        </div>

        <div className="relative mt-12">
          {/* Garis penghubung horizontal dengan aliran shimmer (desktop) */}
          <div
            aria-hidden="true"
            className="pointer-events-none absolute left-12 right-12 top-11 hidden h-px overflow-hidden bg-slate-200/90 lg:block"
          >
            <div className="animate-timeline-flow h-full w-1/3 bg-gradient-to-r from-transparent via-sky-500 to-transparent" />
          </div>

          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            {STEPS.map(({ no, icon: Icon, title, desc }, idx) => (
              <Reveal key={no} delay={idx * 90}>
                <div className="group relative h-full rounded-2xl border border-slate-200/80 bg-white p-6 shadow-xs transition-all duration-200 hover:-translate-y-1 hover:border-primary/35 hover:shadow-lg hover:shadow-slate-900/5">
                  <div className="flex items-center justify-between">
                    <span className="relative z-10 flex size-11 items-center justify-center rounded-xl bg-gradient-to-br from-primary/15 to-sky-500/10 text-primary ring-1 ring-primary/15 transition-colors group-hover:from-primary group-hover:to-blue-700 group-hover:text-white">
                      <Icon className="size-5" aria-hidden="true" />
                    </span>
                    <span className="rounded-full bg-slate-100 px-2.5 py-0.5 font-mono text-xs font-semibold text-muted-foreground">
                      {no}
                    </span>
                  </div>
                  <h3 className="mt-5 text-base font-semibold tracking-tight">{title}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{desc}</p>
                </div>
              </Reveal>
            ))}
          </div>
        </div>
      </section>

      {/* Bento Grid Fitur Inti */}
      <section id="fitur" className="scroll-mt-20 border-y border-slate-200/80 bg-slate-50/70">
        <div className="mx-auto max-w-6xl px-4 py-24 sm:px-6">
          <div className="mx-auto max-w-2xl text-center">
            <span className="inline-flex rounded-full bg-primary/8 px-3 py-1 text-xs font-semibold uppercase tracking-wider text-primary">
              Fitur Inti
            </span>
            <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">
              Dirancang untuk disiplin operasional & keuangan
            </h2>
            <p className="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
              Bukan sekadar pencatat formulir—setiap aturan pengadaan ditegakkan hingga level transaksi database.
            </p>
          </div>

          <div className="mt-12 grid gap-5 lg:grid-cols-12">
            {/* Bento Highlight 1: Budget Control (7 cols) */}
            <Reveal className="lg:col-span-7">
              <div className="flex h-full flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-7 shadow-xs transition-all hover:border-primary/30 hover:shadow-md">
              <div>
                <span className="flex size-11 items-center justify-center rounded-xl bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200/70">
                  <BudgetIcon className="size-5" aria-hidden="true" />
                </span>
                <h3 className="mt-4 text-lg font-bold tracking-tight">{budgetFeat.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{budgetFeat.desc}</p>
              </div>

              {/* Mini Budget Ledger Visual */}
              <div className="mt-6 rounded-xl border border-slate-200/80 bg-slate-50/80 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span className="font-semibold text-foreground">Ledger Departemen IT · 2026</span>
                  <div className="flex gap-1.5 font-mono text-[10px]">
                    <span className="rounded bg-amber-100 px-2 py-0.5 font-semibold text-amber-800">reserve</span>
                    <span className="rounded bg-primary/15 px-2 py-0.5 font-semibold text-primary">consume</span>
                    <span className="rounded bg-emerald-100 px-2 py-0.5 font-semibold text-emerald-800">release</span>
                  </div>
                </div>
                <div className="mt-3 flex h-2.5 overflow-hidden rounded-full bg-slate-200">
                  <div className="animate-bar-grow bg-primary" style={{ width: "48%" }} />
                  <div className="animate-bar-grow bg-amber-400" style={{ width: "22%", animationDelay: "150ms" }} />
                </div>
                <div className="mt-2 flex justify-between text-[11px] text-muted-foreground tabular-nums">
                  <span>Terpakai: Rp 240 jt · Reservasi: Rp 110 jt</span>
                  <span className="font-semibold text-emerald-700">Sisa: Rp 150 jt</span>
                </div>
              </div>
              </div>
            </Reveal>

            {/* Bento Highlight 2: Workflow Approval (5 cols) */}
            <Reveal delay={100} className="lg:col-span-5">
              <div className="flex h-full flex-col justify-between rounded-2xl border border-slate-200/90 bg-white p-7 shadow-xs transition-all hover:border-primary/30 hover:shadow-md">
              <div>
                <span className="flex size-11 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15">
                  <WorkflowIcon className="size-5" aria-hidden="true" />
                </span>
                <h3 className="mt-4 text-lg font-bold tracking-tight">{workflowFeat.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{workflowFeat.desc}</p>
              </div>

              {/* Mini Workflow Stages Visual */}
              <div className="mt-6 space-y-2 rounded-xl border border-slate-200/80 bg-slate-50/80 p-4 text-xs">
                {[
                  { stage: "Tahap 1 · Manajer Departemen", state: "Disetujui", done: true },
                  { stage: "Tahap 2 · Finance Controller", state: "Disetujui", done: true },
                  { stage: "Tahap 3 · Direktur Operasional", state: "Snapshot Aktif", done: false },
                ].map((s) => (
                  <div key={s.stage} className="flex items-center justify-between rounded-lg bg-white px-3 py-2 shadow-2xs">
                    <span className="flex items-center gap-2 font-medium">
                      <CheckCircle2
                        className={s.done ? "size-3.5 text-emerald-600" : "size-3.5 text-amber-500"}
                        aria-hidden="true"
                      />
                      {s.stage}
                    </span>
                    <span className="text-[10px] font-medium text-muted-foreground">{s.state}</span>
                  </div>
                ))}
              </div>
              </div>
            </Reveal>

            {/* 4 kartu fitur lainnya */}
            {restFeatures.map(({ icon: Icon, title, desc }, idx) => (
              <Reveal key={title} delay={(idx % 2) * 90} className="lg:col-span-6">
                <div className="group h-full rounded-2xl border border-slate-200/90 bg-white p-6 shadow-xs transition-all duration-200 hover:-translate-y-0.5 hover:border-primary/30 hover:shadow-md">
                  <div className="flex items-start gap-4">
                    <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15 transition-colors group-hover:bg-primary group-hover:text-white">
                      <Icon className="size-5" aria-hidden="true" />
                    </span>
                    <div>
                      <h3 className="text-base font-semibold tracking-tight">{title}</h3>
                      <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{desc}</p>
                    </div>
                  </div>
                </div>
              </Reveal>
            ))}
          </div>
        </div>
      </section>
    </>
  );
}
