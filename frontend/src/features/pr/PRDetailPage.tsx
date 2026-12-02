import { useParams } from "react-router-dom";
import { ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { ApprovalCycles } from "./components/ApprovalCycles";
import { ItemsTable } from "./components/ItemsTable";
import { AttachmentsSection } from "@/features/attachment/AttachmentsSection";
import { QuotationsSection } from "@/features/quotation/QuotationsSection";
import { PRPurchaseOrdersSection } from "@/features/po/PRPurchaseOrdersSection";
import { useAuth } from "@/lib/auth";
import { ACCESS, canAny } from "@/lib/permissions";
import { PRActions } from "./components/PRActions";
import { PRStatusStepper } from "./components/PRStatusStepper";
import { PRSummary } from "./components/PRSummary";
import { Timeline } from "./components/Timeline";
import { usePRDetail } from "./queries";

export function PRDetailPage() {
  const { id = "" } = useParams();
  const { me, can } = useAuth();
  const pr = usePRDetail(id);

  if (pr.isPending) return <ListSkeleton rows={6} />;
  if (pr.isError) return <ErrorState error={pr.error} onRetry={() => pr.refetch()} />;
  const d = pr.data;
  const myMembership = me?.memberships.find((m) => m.organization_id === me.active_organization_id)?.membership_id;
  const canEditAttachments = d.status === "draft" && d.requester_membership_id === myMembership && canAny(can, ACCESS.prCreate);

  return (
    <div>
      <PageHeader
        breadcrumbs={[
          { label: "Purchase Request", to: "/purchase-requests" },
          { label: d.number ?? "Draft" },
        ]}
        title={d.revision.title}
        description={`${d.number ?? "Draft (belum bernomor)"} · Revision ${d.current_revision_no}`}
        actions={<PRActions pr={d} />}
      />
      <PRStatusStepper status={d.status} />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <PRSummary pr={d} />
          <ItemsTable revision={d.revision} />
          <AttachmentsSection entityType="purchase_request" entityId={d.id} canEdit={canEditAttachments} />
          <ApprovalCycles prId={d.id} />
        </div>
        <Timeline prId={d.id} />
      </div>
      {/* Tabel quotation dan PO lebar (banyak kolom + aksi): ditempatkan selebar halaman agar kolom Status dan aksi tidak terpotong. */}
      <div className="mt-6 space-y-6">
        {canAny(can, ACCESS.quotationRead) && ["in_approval", "approved"].includes(d.status) && <QuotationsSection pr={d} />}
        {canAny(can, ACCESS.poRead) && d.status === "approved" && <PRPurchaseOrdersSection pr={d} />}
      </div>
    </div>
  );
}
