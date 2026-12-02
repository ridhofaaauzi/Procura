import { CheckCircle2, ClipboardCheck, FileText, ShoppingCart, Wallet } from "lucide-react";

export function HeroPreview() {
  return (
    <div className="overflow-hidden rounded-2xl border border-border bg-white shadow-xl shadow-slate-900/5">
      {/* Window chrome */}
      <div className="flex items-center justify-between border-b border-border bg-slate-50 px-4 py-2.5">
        <div className="flex items-center gap-1.5">
          <span className="size-2.5 rounded-full bg-slate-300" />
          <span className="size-2.5 rounded-full bg-slate-300" />
          <span className="size-2.5 rounded-full bg-slate-300" />
        </div>
        <span className="rounded-md border border-border bg-white px-3 py-0.5 font-mono text-[11px] text-muted-foreground">
          app.procura.com/dashboard
        </span>
        <span className="text-[11px] font-medium text-emerald-700">● Live Sync</span>
      </div>

      {/* Dashboard preview */}
      <div className="space-y-4 bg-slate-50/70 p-4 sm:p-5">
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            { label: "Total PR", value: "24", sub: "3 dalam approval", icon: FileText, tone: "bg-primary/10 text-primary" },
            { label: "Menunggu Anda", value: "3", sub: "Perlu keputusan", icon: ClipboardCheck, tone: "bg-amber-100 text-amber-700" },
            { label: "PO Terbit 2026", value: "Rp 428 jt", sub: "14 PO aktif", icon: ShoppingCart, tone: "bg-emerald-100 text-emerald-700" },
            { label: "Sisa Budget", value: "Rp 572 jt", sub: "43% terpakai", icon: Wallet, tone: "bg-sky-100 text-sky-700" },
          ].map(({ label, value, sub, icon: Icon, tone }) => (
            <div key={label} className="rounded-xl border border-border bg-white p-3">
              <div className="flex items-start justify-between gap-2">
                <p className="text-[11px] font-medium text-muted-foreground">{label}</p>
                <span className={`flex size-7 shrink-0 items-center justify-center rounded-md ${tone}`}>
                  <Icon className="size-3.5" aria-hidden="true" />
                </span>
              </div>
              <p className="mt-1.5 text-lg font-bold tracking-tight tabular-nums">{value}</p>
              <p className="text-[11px] text-muted-foreground">{sub}</p>
            </div>
          ))}
        </div>

        {/* Budget bar & Approval snapshot */}
        <div className="grid gap-3 md:grid-cols-5">
          <div className="rounded-xl border border-border bg-white p-4 md:col-span-3">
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
            <div className="mt-3 space-y-3">
              {[
                { name: "Teknologi Informasi", used: 52, res: 18, avail: "Rp 150 jt tersedia" },
                { name: "Operasional & Logistik", used: 38, res: 12, avail: "Rp 225 jt tersedia" },
                { name: "Pemasaran", used: 24, res: 8, avail: "Rp 197 jt tersedia" },
              ].map((d) => (
                <div key={d.name} className="space-y-1">
                  <div className="flex justify-between text-xs">
                    <span className="font-medium">{d.name}</span>
                    <span className="tabular-nums text-muted-foreground">{d.avail}</span>
                  </div>
                  <div className="flex h-2 overflow-hidden rounded-full bg-muted">
                    <div className="bg-primary" style={{ width: `${d.used}%` }} />
                    <div className="bg-amber-400" style={{ width: `${d.res}%` }} />
                  </div>
                </div>
              ))}
            </div>
          </div>

          <div className="rounded-xl border border-border bg-white p-4 md:col-span-2">
            <p className="text-xs font-semibold">Alur Approval Aktif</p>
            <p className="mt-0.5 font-mono text-[11px] text-muted-foreground">PR-2026-00142 · Server Rack</p>
            <ol className="mt-3 space-y-2.5 text-xs">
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
    </div>
  );
}
