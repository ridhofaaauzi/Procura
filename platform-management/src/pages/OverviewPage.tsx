import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Building2, CreditCard, Users } from "lucide-react";
import { adminApi } from "@/lib/api";
import { formatRupiah } from "@/lib/format";
import type { PlatformOverview } from "@/lib/types";

export function OverviewPage() {
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["admin", "overview"],
    queryFn: ({ signal }) => adminApi<PlatformOverview>("/overview", { signal }),
  });

  if (isLoading) return <p className="text-sm text-slate-500">Memuat ringkasan platform...</p>;
  if (isError || !data) {
    return (
      <div className="rounded-xl border border-red-200 bg-red-50 p-6 text-sm text-red-700">
        Gagal memuat ringkasan platform.{" "}
        <button type="button" className="underline" onClick={() => void refetch()}>
          Coba lagi
        </button>
      </div>
    );
  }

  const cards = [
    {
      label: "Total Organisasi",
      value: String(data.total_organizations),
      sub: `${data.active_organizations} aktif · ${data.suspended_organizations} ditangguhkan`,
      icon: Building2,
    },
    {
      label: "MRR Aktif",
      value: formatRupiah(data.mrr_idr),
      sub: `Pendapatan 30 hari: ${formatRupiah(data.revenue_30d_idr)} (${data.paid_invoices_30d} invoice)`,
      icon: CreditCard,
    },
    {
      label: "Pengguna Aktif",
      value: String(data.total_active_users),
      sub: `${data.open_invoices} invoice menunggu pembayaran`,
      icon: Users,
    },
    {
      label: "Status Tertunggak",
      value: String(data.past_due_organizations),
      sub: "Organisasi dalam grace period 7 hari",
      icon: AlertTriangle,
      warn: data.past_due_organizations > 0,
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Ringkasan Platform</h1>
        <p className="text-sm text-slate-500">Kesehatan tenant, distribusi paket, dan pendapatan Procura lintas organisasi.</p>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {cards.map((c) => {
          const Icon = c.icon;
          return (
            <div
              key={c.label}
              className={`rounded-xl border bg-white p-5 shadow-xs ${c.warn ? "border-amber-300" : "border-slate-200"}`}
            >
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-slate-500">{c.label}</span>
                <Icon className={`size-4 ${c.warn ? "text-amber-600" : "text-slate-400"}`} />
              </div>
              <div className="mt-2 font-mono text-2xl font-bold tracking-tight">{c.value}</div>
              <div className="mt-1 text-xs text-slate-500">{c.sub}</div>
            </div>
          );
        })}
      </div>

      <div className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
        <h2 className="text-sm font-semibold">Distribusi Paket Organisasi</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-3">
          {(["starter", "growth", "enterprise"] as const).map((plan) => (
            <div key={plan} className="rounded-lg border border-slate-200 bg-slate-50 p-4">
              <div className="text-xs font-semibold uppercase tracking-wider text-slate-500">{plan}</div>
              <div className="mt-1 font-mono text-2xl font-bold">{data.plans_breakdown[plan] ?? 0}</div>
              <div className="text-xs text-slate-500">organisasi</div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
