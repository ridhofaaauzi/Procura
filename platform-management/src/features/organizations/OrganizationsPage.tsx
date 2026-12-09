import { useState } from "react";
import { ErrorState } from "@/components/Feedback";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { formatDate } from "@/lib/format";
import type { OrgSummary } from "@/lib/types";
import { OrgStatusModal } from "./OrgStatusModal";
import { PlanOverrideModal } from "./PlanOverrideModal";
import { useOrganizations } from "./queries";

export function OrganizationsPage() {
  const [query, setQuery] = useState("");
  const [planFilter, setPlanFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [planTarget, setPlanTarget] = useState<OrgSummary | null>(null);
  const [statusTarget, setStatusTarget] = useState<OrgSummary | null>(null);

  const debouncedQuery = useDebouncedValue(query.trim(), 300);
  const orgsQ = useOrganizations({ q: debouncedQuery, plan: planFilter, status: statusFilter });
  const items = orgsQ.data?.items ?? [];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">Organisasi & Paket</h1>
        <p className="text-sm text-slate-500">Kelola seluruh tenant, aktivasi kontrak Enterprise, dan status operasional organisasi.</p>
      </div>

      <div className="flex flex-wrap gap-3">
        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Cari nama atau slug organisasi..."
          aria-label="Cari organisasi"
          className="w-64 rounded-lg border border-border bg-card px-3 py-1.5 text-sm focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/20"
        />
        <select
          value={planFilter}
          onChange={(e) => setPlanFilter(e.target.value)}
          aria-label="Filter paket"
          className="rounded-lg border border-border bg-card px-3 py-1.5 text-sm focus:border-primary focus:outline-none"
        >
          <option value="">Semua Paket</option>
          <option value="starter">Starter</option>
          <option value="growth">Growth</option>
          <option value="enterprise">Enterprise</option>
        </select>
        <select
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          aria-label="Filter status"
          className="rounded-lg border border-border bg-card px-3 py-1.5 text-sm focus:border-primary focus:outline-none"
        >
          <option value="">Semua Status</option>
          <option value="active">Aktif</option>
          <option value="suspended">Ditangguhkan</option>
        </select>
      </div>

      {orgsQ.isError ? (
        <ErrorState error={orgsQ.error} onRetry={() => void orgsQ.refetch()} />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border bg-card shadow-xs">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted/50 text-xs uppercase text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Organisasi</th>
                <th className="px-4 py-3">Status Org</th>
                <th className="px-4 py-3">Paket</th>
                <th className="px-4 py-3">Anggota</th>
                <th className="px-4 py-3">Akhir Periode</th>
                <th className="px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {orgsQ.isLoading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-6 text-center text-slate-500">
                    Memuat daftar organisasi...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-6 text-center text-slate-500">
                    Tidak ada organisasi yang cocok.
                  </td>
                </tr>
              ) : (
                items.map((org) => (
                  <tr key={org.id} className="hover:bg-slate-50/70">
                    <td className="px-4 py-3">
                      <div className="font-medium text-slate-900">{org.name}</div>
                      <div className="font-mono text-xs text-slate-400">{org.slug}</div>
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex rounded-full px-2 py-0.5 text-xs font-medium ${
                          org.status === "active" ? "bg-emerald-50 text-emerald-700" : "bg-red-50 text-red-700"
                        }`}
                      >
                        {org.status === "active" ? "Aktif" : "Ditangguhkan"}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      <div className="font-medium capitalize">{org.plan_name}</div>
                      <div className="text-xs text-slate-500">{org.subscription_status}</div>
                    </td>
                    <td className="px-4 py-3 font-mono text-xs">
                      {org.active_members} / {org.max_active_members ?? "∞"}
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-600">{formatDate(org.current_period_end)}</td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex gap-2">
                        <button
                          type="button"
                          onClick={() => setPlanTarget(org)}
                          className="rounded-lg border border-primary/25 bg-primary/8 px-2.5 py-1 text-xs font-medium text-primary transition-colors hover:bg-primary/15"
                        >
                          Ubah Paket
                        </button>
                        <button
                          type="button"
                          onClick={() => setStatusTarget(org)}
                          className={`rounded-lg border px-2.5 py-1 text-xs font-medium ${
                            org.status === "active"
                              ? "border-red-200 bg-red-50 text-red-700 hover:bg-red-100"
                              : "border-emerald-200 bg-emerald-50 text-emerald-700 hover:bg-emerald-100"
                          }`}
                        >
                          {org.status === "active" ? "Tangguhkan" : "Aktifkan"}
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      )}

      {planTarget && <PlanOverrideModal org={planTarget} onClose={() => setPlanTarget(null)} />}
      {statusTarget && <OrgStatusModal org={statusTarget} onClose={() => setStatusTarget(null)} />}
    </div>
  );
}
