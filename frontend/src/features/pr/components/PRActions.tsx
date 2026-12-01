import { useState } from "react";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { ReasonDialog } from "@/components/ReasonDialog";
import { useAuth } from "@/lib/auth";
import { ACCESS, canAny } from "@/lib/permissions";
import type { PRDetail } from "@/lib/types";
import { useMyApprovalTask } from "@/features/approval/queries";
import { usePRAction, type PRAction } from "../queries";

interface DialogSpec {
  title: string;
  description: string;
  confirmLabel: string;
  success: string;
  destructive?: boolean;
  reasonLabel?: string;
  reasonRequired?: boolean;
  // nama field alasan pada body; approve memakai "comment", selainnya "reason"
  field?: "comment" | "reason";
}

const DIALOGS: Record<PRAction, DialogSpec> = {
  submit: {
    title: "Ajukan PR?",
    description: "Setelah diajukan, isi PR dibekukan dan approval dimulai.",
    confirmLabel: "Ajukan",
    success: "PR diajukan",
  },
  revise: {
    title: "Buat revisi?",
    description: "Revision baru dibuat sebagai draft dari isi terakhir, lalu dapat diubah dan diajukan ulang.",
    confirmLabel: "Buat revisi",
    success: "Revisi dibuat",
  },
  cancel: {
    title: "Batalkan PR?",
    description: "PR yang dibatalkan tidak dapat dilanjutkan.",
    confirmLabel: "Batalkan PR",
    success: "PR dibatalkan",
    destructive: true,
    reasonLabel: "Alasan",
    field: "reason",
  },
  approve: {
    title: "Setujui PR ini?",
    description: "Keputusan tidak dapat diubah setelah disimpan.",
    confirmLabel: "Setujui",
    success: "PR disetujui",
    reasonLabel: "Komentar",
    field: "comment",
  },
  reject: {
    title: "Tolak PR ini?",
    description: "Pemohon dapat membuat revisi dan mengajukan ulang.",
    confirmLabel: "Tolak",
    success: "PR ditolak",
    destructive: true,
    reasonLabel: "Alasan penolakan",
    reasonRequired: true,
    field: "reason",
  },
};

// Status yang dapat dibatalkan pemohon. approved hanya bila belum ada PO terbit (backend menolak dengan po_issued).
export const CANCELLABLE: readonly string[] = ["draft", "in_approval", "rejected", "approved"];

const APPROVED_CANCEL_DESCRIPTION =
  "PR yang sudah disetujui dibatalkan: PO draft ikut dibatalkan dan reservation anggaran dilepas. Jika sudah ada PO terbit, batalkan PO tersebut terlebih dahulu.";

// Tombol aksi ditentukan oleh status dari server + peran pemanggil. Menyembunyikan tombol bukan kontrol
// keamanan: backend tetap menolak aksi yang tidak sah (dan UI menampilkan penolakannya di dalam dialog).
export function PRActions({ pr }: { pr: PRDetail }) {
  const { me, can } = useAuth();
  const [action, setAction] = useState<PRAction | null>(null);
  const run = usePRAction(pr.id);

  const myMembership = me?.memberships.find((m) => m.organization_id === me.active_organization_id)?.membership_id;
  const isOwner = pr.requester_membership_id === myMembership && canAny(can, ACCESS.prCreate);
  const task = useMyApprovalTask(pr.id, canAny(can, ACCESS.approve) && pr.status === "in_approval");
  const canDecide = task.data === true;

  // Pembatalan PR approved punya akibat tambahan (TBD-03/04): PO draft ikut batal dan reservation dilepas.
  const spec: DialogSpec | null = action
    ? action === "cancel" && pr.status === "approved"
      ? { ...DIALOGS.cancel, description: APPROVED_CANCEL_DESCRIPTION }
      : DIALOGS[action]
    : null;

  return (
    <>
      {isOwner && pr.status === "draft" && (
        <>
          <Button variant="outline" asChild>
            <Link to={`/purchase-requests/${pr.id}/edit`}>Ubah</Link>
          </Button>
          <Button onClick={() => setAction("submit")}>Ajukan</Button>
        </>
      )}
      {isOwner && pr.status === "rejected" && <Button onClick={() => setAction("revise")}>Buat revisi</Button>}
      {isOwner && CANCELLABLE.includes(pr.status) && (
        <Button variant="outline" onClick={() => setAction("cancel")}>
          Batalkan PR
        </Button>
      )}
      {canDecide && (
        <>
          <Button onClick={() => setAction("approve")}>Setujui</Button>
          <Button variant="destructive" onClick={() => setAction("reject")}>
            Tolak
          </Button>
        </>
      )}

      {spec && action && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setAction(null)}
          title={spec.title}
          description={spec.description}
          confirmLabel={spec.confirmLabel}
          destructive={spec.destructive}
          reasonLabel={spec.reasonLabel}
          reasonRequired={spec.reasonRequired}
          onConfirm={async (reason) => {
            await run.mutateAsync({ action, body: spec.field ? { [spec.field]: reason } : undefined });
            toast.success(spec.success);
          }}
        />
      )}
    </>
  );
}
