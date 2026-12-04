import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { errorMessage } from "@/lib/format";
import type { OrgSummary } from "@/lib/types";
import { useUpdateOrgStatus } from "./queries";

export function OrgStatusModal({ org, onClose }: { org: OrgSummary; onClose: () => void }) {
  const [reason, setReason] = useState("");
  const mut = useUpdateOrgStatus();
  const willSuspend = org.status === "active";

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (reason.trim().length < 3) return;
    try {
      await mut.mutateAsync({
        orgID: org.id,
        status: willSuspend ? "suspended" : "active",
        reason: reason.trim(),
      });
      toast.success("Status organisasi berhasil diperbarui.");
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <div role="dialog" aria-modal="true" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
      <form onSubmit={(e) => void onSubmit(e)} className="w-full max-w-md space-y-4 rounded-xl bg-white p-6 shadow-xl">
        <div>
          <h2 className="text-base font-bold">
            {willSuspend ? "Tangguhkan" : "Aktifkan"} Organisasi — {org.name}
          </h2>
          <p className="text-xs text-slate-500">
            {willSuspend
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
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <button type="button" onClick={onClose} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-medium">
            Batal
          </button>
          <button
            type="submit"
            disabled={mut.isPending || reason.trim().length < 3}
            className={`rounded-lg px-4 py-1.5 text-sm font-semibold text-white disabled:opacity-50 ${
              willSuspend ? "bg-red-600 hover:bg-red-500" : "bg-emerald-600 hover:bg-emerald-500"
            }`}
          >
            Konfirmasi
          </button>
        </div>
      </form>
    </div>
  );
}
