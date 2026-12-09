"use client";

import { useState } from "react";
import { CheckCircle2, ClipboardCheck, FileText, PackageCheck, Scale, ShoppingCart, Wallet } from "lucide-react";

type TabId = "dashboard" | "quotation" | "grn";

const TABS: { id: TabId; label: string; url: string; icon: typeof Wallet }[] = [
  { id: "dashboard", label: "Dashboard & Budget", url: "app.procura.com/dashboard", icon: Wallet },
  { id: "quotation", label: "Quotation & Approval", url: "app.procura.com/purchase-requests/PR-2026-00142", icon: Scale },
  { id: "grn", label: "PO & Goods Receipt", url: "app.procura.com/purchase-orders/PO-2026-00089", icon: PackageCheck },
];

export function HeroPreview() {
  const [activeTab, setActiveTab] = useState<TabId>("dashboard");
  const current = TABS.find((t) => t.id === activeTab) ?? TABS[0];

  return (
    <div className="relative isolate">
      {/* Ambient glow behind preview window */}
      <div
        aria-hidden="true"
        className="animate-ambient-float pointer-events-none absolute -inset-x-6 -inset-y-4 -z-10 rounded-[2rem] bg-gradient-to-r from-primary/15 via-sky-400/20 to-indigo-500/15 blur-2xl"
      />

      <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-2xl shadow-slate-900/10 ring-1 ring-slate-900/5">
        {/* Browser window chrome */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200/80 bg-slate-50/90 px-4 py-2.5">
          <div className="flex items-center gap-1.5">
            <span className="size-2.5 rounded-full bg-rose-400/80" />
            <span className="size-2.5 rounded-full bg-amber-400/80" />
            <span className="size-2.5 rounded-full bg-emerald-400/80" />
          </div>

          <span className="hidden rounded-md border border-slate-200 bg-white px-3 py-0.5 font-mono text-[11px] text-muted-foreground sm:inline-block">
            {current.url}
          </span>

          <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700 ring-1 ring-emerald-200/70">
            <span className="relative flex size-2">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
            </span>
            Live Sync
          </span>
        </div>

        {/* Interactive switcher bar */}
        <div className="flex flex-wrap items-center gap-1.5 border-b border-slate-200/70 bg-white px-4 py-2" role="tablist" aria-label="Pratinjau modul Procura">
          {TABS.map(({ id, label, icon: Icon }) => {
            const active = id === activeTab;
            return (
              <button
                key={id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setActiveTab(id)}
                className={
                  active
                    ? "inline-flex items-center gap-1.5 rounded-lg bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground shadow-xs transition-all"
                    : "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-slate-100 hover:text-foreground"
                }
              >
                <Icon className="size-3.5" aria-hidden="true" />
                {label}
              </button>
            );
          })}
        </div>

        {/* Tab content */}
        <div key={activeTab} className="animate-tab-enter bg-slate-50/60 p-4 sm:p-5">
          {activeTab === "dashboard" && (
            <div className="space-y-4">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                {[
                  { label: "Total PR", value: "24", sub: "3 dalam approval", icon: FileText, tone: "bg-primary/10 text-primary" },
                  { label: "Menunggu Anda", value: "3", sub: "Perlu keputusan", icon: ClipboardCheck, tone: "bg-amber-100 text-amber-700" },
                  { label: "PO Terbit 2026", value: "Rp 428 jt", sub: "14 PO aktif", icon: ShoppingCart, tone: "bg-emerald-100 text-emerald-700" },
                  { label: "Sisa Budget", value: "Rp 572 jt", sub: "43% terpakai", icon: Wallet, tone: "bg-sky-100 text-sky-700" },
                ].map(({ label, value, sub, icon: Icon, tone }) => (
                  <div key={label} className="rounded-xl border border-slate-200/80 bg-white p-3.5 shadow-2xs">
                    <div className="flex items-start justify-between gap-2">
                      <p className="text-[11px] font-medium text-muted-foreground">{label}</p>
                      <span className={`flex size-7 shrink-0 items-center justify-center rounded-lg ${tone}`}>
                        <Icon className="size-3.5" aria-hidden="true" />
                      </span>
                    </div>
                    <p className="mt-2 text-lg font-bold tracking-tight tabular-nums">{value}</p>
                    <p className="text-[11px] text-muted-foreground">{sub}</p>
                  </div>
                ))}
              </div>

              <div className="grid gap-3 md:grid-cols-5">
                <div className="rounded-xl border border-slate-200/80 bg-white p-4 shadow-2xs md:col-span-3">
                  <div className="flex items-center justify-between">
                    <p className="text-xs font-semibold">Penggunaan Budget Departemen</p>
                    <div className="flex items-center gap-3 text-[10px] text-muted-foreground">
                      <span className="inline-flex items-center gap-1">
                        <span className="size-2 rounded-full bg-primary" /> Terpakai
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <span className="size-2 rounded-full bg-amber-400" /> Direservasi
                      </span>
                    </div>
                  </div>
                  <div className="mt-3.5 space-y-3">
                    {[
                      { name: "Teknologi Informasi", used: 52, res: 18, avail: "Rp 150 jt tersedia" },
                      { name: "Operasional & Logistik", used: 38, res: 12, avail: "Rp 225 jt tersedia" },
                      { name: "Pemasaran", used: 24, res: 8, avail: "Rp 197 jt tersedia" },
                    ].map((d) => (
                      <div key={d.name} className="space-y-1.5">
                        <div className="flex justify-between text-xs">
                          <span className="font-medium">{d.name}</span>
                          <span className="tabular-nums text-muted-foreground">{d.avail}</span>
                        </div>
                        <div className="flex h-2 overflow-hidden rounded-full bg-slate-100">
                          <div className="animate-bar-grow bg-primary" style={{ width: `${d.used}%` }} />
                          <div className="animate-bar-grow bg-amber-400" style={{ width: `${d.res}%`, animationDelay: "120ms" }} />
                        </div>
                      </div>
                    ))}
                  </div>
                </div>

                <div className="rounded-xl border border-slate-200/80 bg-white p-4 shadow-2xs md:col-span-2">
                  <p className="text-xs font-semibold">Alur Approval Aktif</p>
                  <p className="mt-0.5 font-mono text-[11px] text-muted-foreground">PR-2026-00142 · Server Rack</p>
                  <ol className="mt-3.5 space-y-2.5 text-xs">
                    <li className="flex items-center gap-2">
                      <CheckCircle2 className="size-4 shrink-0 text-emerald-600" aria-hidden="true" />
                      <span className="font-medium">Tahap 1 · Manajer IT</span>
                      <span className="ml-auto rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-medium text-emerald-700">Setuju</span>
                    </li>
                    <li className="flex items-center gap-2">
                      <span className="flex size-4 shrink-0 items-center justify-center rounded-full border border-amber-400 bg-amber-50 text-[10px] font-bold text-amber-700">
                        2
                      </span>
                      <span className="font-medium">Tahap 2 · Finance Lead</span>
                      <span className="ml-auto rounded-full bg-amber-50 px-2 py-0.5 text-[10px] font-medium text-amber-700">Menunggu</span>
                    </li>
                    <li className="flex items-center gap-2 text-muted-foreground">
                      <span className="flex size-4 shrink-0 items-center justify-center rounded-full border border-border bg-muted text-[10px] font-semibold">
                        3
                      </span>
                      <span>Reservasi Budget & PO</span>
                    </li>
                  </ol>
                </div>
              </div>
            </div>
          )}

          {activeTab === "quotation" && (
            <div className="grid gap-3 md:grid-cols-3">
              {[
                {
                  vendor: "PT Solusi Infrastruktur",
                  total: "Rp 46.500.000",
                  lead: "5 hari kerja",
                  selected: true,
                  note: "Garansi 3 tahun on-site · Harga terbaik",
                },
                {
                  vendor: "CV Mega Komputindo",
                  total: "Rp 49.200.000",
                  lead: "7 hari kerja",
                  selected: false,
                  note: "Garansi distributor 2 tahun",
                },
                {
                  vendor: "PT Nusantara Tekno",
                  total: "Rp 51.800.000",
                  lead: "3 hari kerja",
                  selected: false,
                  note: "Ready stock, pengiriman ekspres",
                },
              ].map((q) => (
                <div
                  key={q.vendor}
                  className={
                    q.selected
                      ? "rounded-xl border-2 border-primary bg-white p-4 shadow-sm"
                      : "rounded-xl border border-slate-200/80 bg-white p-4"
                  }
                >
                  <div className="flex items-center justify-between gap-2">
                    <p className="text-xs font-semibold">{q.vendor}</p>
                    {q.selected && (
                      <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-700 ring-1 ring-emerald-200">
                        Terpilih
                      </span>
                    )}
                  </div>
                  <p className="mt-2 font-mono text-base font-bold tabular-nums text-foreground">{q.total}</p>
                  <p className="mt-1 text-[11px] text-muted-foreground">Estimasi kirim: {q.lead}</p>
                  <p className="mt-2.5 border-t border-slate-100 pt-2 text-[11px] text-muted-foreground">{q.note}</p>
                </div>
              ))}
            </div>
          )}

          {activeTab === "grn" && (
            <div className="grid gap-3 md:grid-cols-5">
              <div className="rounded-xl border border-slate-200/80 bg-white p-4 md:col-span-3">
                <div className="flex items-center justify-between">
                  <div>
                    <p className="text-xs font-semibold">Progres Penerimaan Fisik · PO-2026-00089</p>
                    <p className="text-[11px] text-muted-foreground">PT Solusi Infrastruktur</p>
                  </div>
                  <span className="rounded-full bg-sky-50 px-2.5 py-0.5 text-[10px] font-semibold text-sky-700 ring-1 ring-sky-200">
                    Diterima Sebagian
                  </span>
                </div>
                <div className="mt-3.5 space-y-3 text-xs">
                  {[
                    { name: "Server Rack 42U", rec: 2, ord: 2, pct: 100 },
                    { name: "Switch Managed 24-Port", rec: 6, ord: 10, pct: 60 },
                  ].map((it) => (
                    <div key={it.name} className="space-y-1.5">
                      <div className="flex justify-between">
                        <span className="font-medium">{it.name}</span>
                        <span className="font-mono text-[11px] text-muted-foreground">
                          {it.rec} / {it.ord} unit
                        </span>
                      </div>
                      <div className="h-2 overflow-hidden rounded-full bg-slate-100">
                        <div
                          className={it.pct === 100 ? "animate-bar-grow h-full bg-emerald-500" : "animate-bar-grow h-full bg-sky-500"}
                          style={{ width: `${it.pct}%` }}
                        />
                      </div>
                    </div>
                  ))}
                </div>
              </div>
              <div className="rounded-xl border border-slate-200/80 bg-white p-4 md:col-span-2">
                <p className="text-xs font-semibold">Riwayat Dokumen GRN</p>
                <div className="mt-3 space-y-2 text-xs">
                  <div className="flex items-center justify-between rounded-lg bg-slate-50 px-3 py-2">
                    <div>
                      <p className="font-mono text-[11px] font-semibold">GRN-2026-00031</p>
                      <p className="text-[10px] text-muted-foreground">SJ-8841 · Kondisi Baik</p>
                    </div>
                    <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-medium text-emerald-700">Tercatat</span>
                  </div>
                  <div className="flex items-center justify-between rounded-lg bg-slate-50 px-3 py-2">
                    <div>
                      <p className="font-mono text-[11px] font-semibold">GRN-2026-00035</p>
                      <p className="text-[10px] text-muted-foreground">SJ-8902 · Parsial 6 unit</p>
                    </div>
                    <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[10px] font-medium text-emerald-700">Tercatat</span>
                  </div>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
