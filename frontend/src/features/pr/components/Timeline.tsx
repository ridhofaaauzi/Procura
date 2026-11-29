import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ErrorState, ListSkeleton } from "@/components/common";
import { formatDateTime, TIMELINE_LABEL } from "@/lib/format";
import { usePRTimeline } from "../queries";

export function Timeline({ prId }: { prId: string }) {
  const timeline = usePRTimeline(prId);
  return (
    <Card className="h-fit">
      <CardHeader>
        <CardTitle>Riwayat</CardTitle>
      </CardHeader>
      <CardContent>
        {timeline.isPending && <ListSkeleton rows={3} />}
        {timeline.isError && <ErrorState error={timeline.error} onRetry={() => timeline.refetch()} />}
        <ol className="space-y-3">
          {timeline.data?.map((e, i) => (
            <li key={i} className="border-l-2 pl-3 text-sm">
              <div className="font-medium">{TIMELINE_LABEL[e.action] ?? e.action}</div>
              <div className="text-xs text-muted-foreground">
                {e.actor_name ?? "Sistem"} · {formatDateTime(e.created_at)}
              </div>
            </li>
          ))}
        </ol>
      </CardContent>
    </Card>
  );
}
