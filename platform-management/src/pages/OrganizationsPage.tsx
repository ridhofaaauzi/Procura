import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { adminApi } from "@/lib/api";
import { errorMessage, formatDate } from "@/lib/format";
import type { OrgSummary, Page, PlanCode } from "@/lib/types";

export function OrganizationsPage() {
  const qc = useQueryClient();
  const [query, setQuery] = useState("");
  const [planFilter, setPlanFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("");

  const [planTarget, setPlanTarget] = useState<OrgSummary | null>(null);
  const [newPlan, setNewPlan] = useState<PlanCode>("enterprise");
  const [newSubStatus, setNewSubStatus] = useState("active");
  const [periodDays, setPeriodDays] = useState("365");
  const [planNote, setPlanNote] = useState("");

  const [statusTarget, setStatusTarget] = useState<OrgSummary | null>(null);
  const [statusReason, setStatusReason] = useState("");

  const orgsQ = useQuery({
    queryKey: ["admin", "organizations", query, planFilter, statusFilter],
    queryFn: ({ signal }) =>
      adminApi<Page<OrgSummary>>("/organizations", {
        query: { q: query, plan: planFilter, status: statusFilter, limit: 50 },
        signal,
      }),
  });

  const planMut = useMutation({
    mutationFn: (vars: { orgID: string; plan_code: PlanCode; status: string; period_days: number; note: string }) =>
      adminApi<OrgSummary>(`/organizations/${vars.orgID}/subscription`, {
        method: "PUT",
        body: {
          plan_code: vars.plan_code,
          status: vars.status,
          period_days: vars.period_days,
          note: vars.note,
        },
      }),
    onSuccess: () => {
      toast.success("Paket organisasi berhasil diperbarui.");
      setPlanTarget(null);
      void qc.invalidateQueries({ queryKey: ["admin"] });
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const statusMut = useMutation({
    mutationFn: (vars: { orgID: string; status: "active" | "suspended"; reason: string }) =>
      adminApi<OrgSummary>(`/organizations/${vars.orgID}/status`, {
        method: "PATCH",
        body: { status: vars.status, reason: vars.reason },
      }),
    onSuccess: () => {
      toast.success("Status organisasi berhasil diperbarui.");
      setStatusTarget(null);
      setStatusReason("");
      void qc.invalidateQueries({ queryKey: ["admin"] });
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  function openPlanModal(org: OrgSummary) {
    setPlanTarget(org);
    setNewPlan(org.plan_code);
    setNewSubStatus(org.subscription_status);
    setPeriodDays(org.plan_code === "enterprise" ? "365" : "30");
    setPlanNote("");
  }

  function onSubmitPlan(e: FormEvent) {
    e.preventDefault();
    if (!planTarget) return;
    planMut.mutate({
      orgID: planTarget.id,
      plan_code: newPlan,
      status: newSubStatus,
      period_days: Number(periodDays) || 0,
      note: planNote,
    });
  }

  function onSubmitStatus(e: FormEvent) {
    e.preventDefault();
    if (!statusTarget || statusReason.trim().length < 3) return;
    const nextStatus = statusTarget.status === "active" ? "suspended" : "active";
    statusMut.mutate({ orgID: statusTarget.id, status: nextStatus, reason: statusReason.trim() });
  }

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
          className="w-64 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm focus:border-indigo-500 focus:outline-none"
        />
        <select
          value={planFilter}
          onChange={(e) => setPlanFilter(e.target.value)}
          aria-label="Filter paket"
          className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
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
          className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm"
        >
          <option value="">Semua Status</option>
          <option value="active">Aktif</option>
          <option value="suspended">Ditangguhkan</option>
        </select>
      </div>

      <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white shadow-xs">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-200 bg-slate-50 text-xs uppercase text-slate-500">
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
                        org.status === "active"
                          ? "bg-emerald-50 text-emerald-700"
                          : "bg-red-50 text-red-700"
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
                        onClick={() => openPlanModal(org)}
                        className="rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-xs font-medium text-indigo-700 hover:bg-indigo-100"
                      >
                        Ubah Paket
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setStatusTarget(org);
                          setStatusReason("");
                        }}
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

      {/* Modal Ubah Paket / Enterprise */}
      {planTarget && (
        <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <form onSubmit={onSubmitPlan} className="w-full max-w-md space-y-4 rounded-xl bg-white p-6 shadow-xl">
            <div>
              <h2 className="text-base font-bold">Ubah Paket — {planTarget.name}</h2>
              <p className="text-xs text-slate-500">Perubahan tercatat di audit log platform dan organisasi.</p>
            </div>
            <div>
              <label htmlFor="plan-select" className="mb-1 block text-xs font-medium text-slate-700">
                Paket
              </label>
              <select
                id="plan-select"
                value={newPlan}
                onChange={(e) => setNewPlan(e.target.value as PlanCode)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              >
                <option value="starter">Starter</option>
                <option value="growth">Growth</option>
                <option value="enterprise">Enterprise</option>
              </select>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label htmlFor="sub-status" className="mb-1 block text-xs font-medium text-slate-700">
                  Status Langganan
                </label>
                <select
                  id="sub-status"
                  value={newSubStatus}
                  onChange={(e) => setNewSubStatus(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                >
                  <option value="active">active</option>
                  <option value="trialing">trialing</option>
                  <option value="past_due">past_due</option>
                  <option value="cancelled">cancelled</option>
                </select>
              </div>
              <div>
                <label htmlFor="period-days" className="mb-1 block text-xs font-medium text-slate-700">
                  Durasi (hari)
                </label>
                <input
                  id="period-days"
                  type="number"
                  min={0}
                  max={3650}
                  value={periodDays}
                  onChange={(e) => setPeriodDays(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
            </div>
            <div>
              <label htmlFor="plan-note" className="mb-1 block text-xs font-medium text-slate-700">
                Catatan Kontrak / Alasan
              </label>
              <input
                id="plan-note"
                type="text"
                value={planNote}
                onChange={(e) => setPlanNote(e.target.value)}
                placeholder="Mis. Kontrak Enterprise tahunan #PO-001"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setPlanTarget(null)}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-medium"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={planMut.isPending}
                className="rounded-lg bg-indigo-600 px-4 py-1.5 text-sm font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                Simpan Paket
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Modal Suspend / Aktifkan */}
      {statusTarget && (
        <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <form onSubmit={onSubmitStatus} className="w-full max-w-md space-y-4 rounded-xl bg-white p-6 shadow-xl">
            <div>
              <h2 className="text-base font-bold">
                {statusTarget.status === "active" ? "Tangguhkan" : "Aktifkan"} Organisasi — {statusTarget.name}
              </h2>
              <p className="text-xs text-slate-500">
                {statusTarget.status === "active"
                  ? "Seluruh pengguna organisasi ini akan langsung diblokir dari API sampai diaktifkan kembali."
                  : "Pengguna organisasi ini akan dapat masuk kembali."}
              </p>
            </div>
            <div>
              <label htmlFor="status-reason" className="mb-1 block text-xs font-medium text-slate-700">
                Alasan (wajib, min. 3 karakter)
              </label>
              <textarea
                id="status-reason"
                required
                minLength={3}
                rows={3}
                value={statusReason}
                onChange={(e) => setStatusReason(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setStatusTarget(null)}
                className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-medium"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={statusMut.isPending || statusReason.trim().length < 3}
                className="rounded-lg bg-red-600 px-4 py-1.5 text-sm font-semibold text-white hover:bg-red-500 disabled:opacity-50"
              >
                Konfirmasi
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
