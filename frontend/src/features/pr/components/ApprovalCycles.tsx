import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ErrorState, ListSkeleton, StatusBadge } from "@/components/common";
import { usePRApprovals } from "../queries";

export function ApprovalCycles({ prId }: { prId: string }) {
  const cycles = usePRApprovals(prId);
  return (
    <Card>
      <CardHeader>
        <CardTitle>Approval</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        {cycles.isPending && <ListSkeleton rows={2} />}
        {cycles.isError && <ErrorState error={cycles.error} onRetry={() => cycles.refetch()} />}
        {cycles.data?.length === 0 && <p className="text-sm text-muted-foreground">Belum ada proses approval.</p>}
        {cycles.data?.map((c) => (
          <div key={c.id} className="rounded-md border p-3">
            <div className="mb-2 flex items-center justify-between text-sm">
              <span className="font-medium">
                Siklus {c.cycle_no} (revision {c.revision_no})
              </span>
              <StatusBadge status={c.status} label={c.status} />
            </div>
            <ol className="space-y-2">
              {c.stages.map((s) => (
                <li key={s.stage_no} className="text-sm">
                  <div className="flex items-center gap-2">
                    <span className="font-medium">
                      Tahap {s.stage_no}: {s.name}
                    </span>
                    <StatusBadge status={s.status} label={s.status} />
                  </div>
                  <ul className="ml-4 mt-1 space-y-0.5 text-muted-foreground">
                    {s.approvers.map((a) => (
                      <li key={a.membership_id}>
                        {a.full_name} — {a.status}
                        {a.comment ? ` — “${a.comment}”` : ""}
                      </li>
                    ))}
                  </ul>
                </li>
              ))}
            </ol>
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
