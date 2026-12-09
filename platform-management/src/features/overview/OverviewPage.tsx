import { AlertTriangle, Building2, CreditCard, Users } from "lucide-react";
import { ErrorState, PageLoader } from "@/components/Feedback";
import { formatRupiah } from "@/lib/format";
import { usePlatformOverview } from "./queries";

const PLAN_STYLE = {
  starter: { label: "Starter", bar: "bg-slate-400", badge: "bg-slate-100 text-slate-700" },
  growth: { label: "Growth", bar: "bg-primary", badge: "bg-primary/10 text-primary" },
  enterprise: { label: "Enterprise", bar: "bg-sky-500", badge: "bg-sky-100 text-sky-800" },
} as const;

export function OverviewPage() {
  const { data, isLoading, isError, error, refetch } = usePlatformOverview();

  if (isLoading) return <PageLoader />;
  if (isError || !data) {
    return <ErrorState error={error} onRetry={() => void refetch()} />;
  }

  const totalOrgs = Math.max(data.total_organizations, 1);

  const cards = [
    {
      label: "Total Organisasi",
      value: String(data.total_organizations),
      sub: `${data.active_organizations} aktif · ${data.suspended_organizations} ditangguhkan`,
      icon: Building2,
      tone: "bg-primary/10 text-primary",
    },
    {
      label: "MRR Aktif",
      value: formatRupiah(data.mrr_idr),
      sub: `Pendapatan 30 hari: ${formatRupiah(data.revenue_30d_idr)} (${data.paid_invoices_30d} invoice)`,
      icon: CreditCard,
      tone: "bg-emerald-100 text-emerald-700",
    },
    {
      label: "Pengguna Aktif",
      value: String(data.total_active_users),
      sub: `${data.open_invoices} invoice menunggu pembayaran`,
      icon: Users,
      tone: "bg-sky-100 text-sky-700",
    },
    {
      label: "Status Tertunggak",
      value: String(data.past_due_organizations),
      sub: "Organisasi dalam grace period 7 hari",
      icon: AlertTriangle,
      tone: data.past_due_organizations > 0 ? "bg-amber-100 text-amber-700" : "bg-muted text-muted-foreground",
      warn: data.past_due_organizations > 0,
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">Ringkasan Platform</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Kesehatan tenant, distribusi paket, dan pendapatan Procura lintas organisasi.
        </p>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {cards.map((c) => {
          const Icon = c.icon;
          return (
            <div
              key={c.label}
              className={`rounded-xl border bg-card p-5 shadow-xs transition-shadow hover:shadow-sm ${
                c.warn ? "border-amber-300" : "border-border"
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <span className="text-xs font-medium text-muted-foreground">{c.label}</span>
                <span className={`flex size-8 shrink-0 items-center justify-center rounded-lg ${c.tone}`}>
                  <Icon className="size-4" aria-hidden="true" />
                </span>
              </div>
              <div className="mt-2 font-mono text-2xl font-bold tracking-tight tabular-nums">{c.value}</div>
              <div className="mt-1 text-xs text-muted-foreground">{c.sub}</div>
            </div>
          );
        })}
      </div>

      <div className="rounded-xl border border-border bg-card p-6 shadow-xs">
        <div className="flex items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-foreground">Distribusi Paket Organisasi</h2>
            <p className="text-xs text-muted-foreground">Proporsi tenant aktif berdasarkan paket langganan.</p>
          </div>
          <span className="font-mono text-xs text-muted-foreground">{data.total_organizations} total</span>
        </div>

        <div className="mt-5 grid gap-4 sm:grid-cols-3">
          {(["starter", "growth", "enterprise"] as const).map((plan) => {
            const count = data.plans_breakdown[plan] ?? 0;
            const pct = Math.round((count / totalOrgs) * 100);
            const meta = PLAN_STYLE[plan];
            return (
              <div key={plan} className="rounded-xl border border-border bg-muted/35 p-4">
                <div className="flex items-center justify-between">
                  <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${meta.badge}`}>{meta.label}</span>
                  <span className="font-mono text-xs text-muted-foreground">{pct}%</span>
                </div>
                <div className="mt-3 flex items-baseline gap-1.5">
                  <span className="font-mono text-2xl font-bold tabular-nums">{count}</span>
                  <span className="text-xs text-muted-foreground">organisasi</span>
                </div>
                <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-muted">
                  <div className={`h-full rounded-full ${meta.bar}`} style={{ width: `${pct}%` }} />
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
