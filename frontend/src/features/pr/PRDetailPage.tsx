import { useParams } from "react-router-dom";
import { ErrorState, ListSkeleton, PageHeader } from "@/components/common";
import { ApprovalCycles } from "./components/ApprovalCycles";
import { ItemsTable } from "./components/ItemsTable";
import { PRActions } from "./components/PRActions";
import { PRSummary } from "./components/PRSummary";
import { Timeline } from "./components/Timeline";
import { usePRDetail } from "./queries";

export function PRDetailPage() {
  const { id = "" } = useParams();
  const pr = usePRDetail(id);

  if (pr.isPending) return <ListSkeleton rows={6} />;
  if (pr.isError) return <ErrorState error={pr.error} onRetry={() => pr.refetch()} />;
  const d = pr.data;

  return (
    <div>
      <PageHeader
        title={d.revision.title}
        description={`${d.number ?? "Draft (belum bernomor)"} · Revision ${d.current_revision_no}`}
        actions={<PRActions pr={d} />}
      />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <PRSummary pr={d} />
          <ItemsTable revision={d.revision} />
          <ApprovalCycles prId={d.id} />
        </div>
        <Timeline prId={d.id} />
      </div>
    </div>
  );
}
