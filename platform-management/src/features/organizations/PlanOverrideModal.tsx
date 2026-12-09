import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { errorMessage } from "@/lib/format";
import type { OrgSummary, PlanCode } from "@/lib/types";
import { useOverrideOrgPlan } from "./queries";

export function PlanOverrideModal({ org, onClose }: { org: OrgSummary; onClose: () => void }) {
  const [planCode, setPlanCode] = useState<PlanCode>(org.plan_code);
  const [subStatus, setSubStatus] = useState<string>(org.subscription_status);
  const [periodDays, setPeriodDays] = useState(org.plan_code === "enterprise" ? "365" : "30");
  const [note, setNote] = useState("");
  const mut = useOverrideOrgPlan();

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    try {
      await mut.mutateAsync({
        orgID: org.id,
        plan_code: planCode,
        status: subStatus,
        period_days: Number(periodDays) || 0,
        note: note.trim(),
      });
      toast.success("Paket organisasi berhasil diperbarui.");
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
      <form onSubmit={(e) => void onSubmit(e)} className="w-full max-w-md space-y-4 rounded-xl bg-white p-6 shadow-xl">
        <div>
          <h2 className="text-base font-bold">Ubah Paket — {org.name}</h2>
          <p className="text-xs text-slate-500">Perubahan tercatat di audit log platform dan organisasi.</p>
        </div>

        <div>
          <label htmlFor="plan-select" className="mb-1 block text-xs font-medium text-slate-700">
            Paket
          </label>
          <select
            id="plan-select"
            value={planCode}
            onChange={(e) => setPlanCode(e.target.value as PlanCode)}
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
              value={subStatus}
              onChange={(e) => setSubStatus(e.target.value)}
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
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="Mis. Kontrak Enterprise tahunan #PO-001"
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
        </div>

        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-medium">
            Batal
          </button>
          <button
            type="submit"
            disabled={mut.isPending}
            className="rounded-lg bg-primary px-4 py-1.5 text-sm font-semibold text-primary-foreground transition-opacity hover:opacity-95 disabled:opacity-50"
          >
            Simpan Paket
          </button>
        </div>
      </form>
    </div>
  );
}
