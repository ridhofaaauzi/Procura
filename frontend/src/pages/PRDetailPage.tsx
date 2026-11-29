import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ErrorState, ListSkeleton, PageHeader, StatusBadge } from "@/components/common";
import { ReasonDialog } from "@/components/ReasonDialog";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDate, formatDateTime, formatRupiah, TIMELINE_LABEL } from "@/lib/format";
import type { Cycle, InboxItem, Page, PRDetail, TimelineEvent } from "@/lib/types";

type Action = "submit" | "cancel" | "revise" | "approve" | "reject" | null;

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-xs uppercase tracking-wide text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 text-sm">{children}</dd>
    </div>
  );
}

export function PRDetailPage() {
  const { id = "" } = useParams();
  const { me, can } = useAuth();
  const qc = useQueryClient();
  const [action, setAction] = useState<Action>(null);

  const pr = useQuery({ queryKey: ["pr", "detail", id], queryFn: () => api<PRDetail>(`/purchase-requests/${id}`) });
  const timeline = useQuery({
    queryKey: ["pr", "timeline", id],
    queryFn: () => api<{ events: TimelineEvent[] }>(`/purchase-requests/${id}/timeline`).then((r) => r.events),
  });
  const cycles = useQuery({
    queryKey: ["pr", "approvals", id],
    queryFn: () => api<{ cycles: Cycle[] }>(`/purchase-requests/${id}/approvals`).then((r) => r.cycles),
  });
  // Tugas approval milik saya untuk PR ini (inbox hanya berisi tugas yang sedang aktif).
  const inbox = useQuery({
    queryKey: ["approvals", "inbox", "mine"],
    queryFn: () => api<Page<InboxItem>>("/approvals/inbox", { query: { limit: 100 } }),
    enabled: can("pr.approve"),
  });

  const myMembership = me?.memberships.find((m) => m.organization_id === me.active_organization_id)?.membership_id;
  const done = () => {
    qc.invalidateQueries({ queryKey: ["pr"] });
    qc.invalidateQueries({ queryKey: ["approvals"] });
    qc.invalidateQueries({ queryKey: ["notifications"] });
  };
  const run = useMutation({
    mutationFn: ({ path, body }: { path: string; body?: unknown }) => api(`/purchase-requests/${id}/${path}`, { method: "POST", body: body ?? {} }),
    onSuccess: done,
  });

  if (pr.isPending) return <ListSkeleton rows={6} />;
  if (pr.isError) return <ErrorState error={pr.error} onRetry={() => pr.refetch()} />;
  const d = pr.data;
  const isOwner = d.requester_membership_id === myMembership && can("pr.create");
  const hasTask = inbox.data?.items.some((i) => i.purchase_request_id === d.id) ?? false;

  const confirm = (path: string, message: string, withReason: boolean) => async (reason: string) => {
    await run.mutateAsync({ path, body: withReason ? (path === "approve" ? { comment: reason } : { reason }) : undefined });
    toast.success(message);
  };

  return (
    <div>
      <PageHeader
        title={d.revision.title}
        description={`${d.number ?? "Draft (belum bernomor)"} · Revision ${d.current_revision_no}`}
        actions={
          <>
            {isOwner && d.status === "draft" && (
              <>
                <Button variant="outline" asChild>
                  <Link to={`/purchase-requests/${d.id}/edit`}>Ubah</Link>
                </Button>
                <Button onClick={() => setAction("submit")}>Ajukan</Button>
              </>
            )}
            {isOwner && d.status === "rejected" && <Button onClick={() => setAction("revise")}>Buat revisi</Button>}
            {isOwner && ["draft", "in_approval", "rejected"].includes(d.status) && (
              <Button variant="outline" onClick={() => setAction("cancel")}>
                Batalkan PR
              </Button>
            )}
            {hasTask && d.status === "in_approval" && (
              <>
                <Button onClick={() => setAction("approve")}>Setujui</Button>
                <Button variant="destructive" onClick={() => setAction("reject")}>
                  Tolak
                </Button>
              </>
            )}
          </>
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Card>
            <CardContent className="pt-6">
              <dl className="grid grid-cols-2 gap-4 md:grid-cols-3">
                <Field label="Status">
                  <StatusBadge status={d.status} />
                </Field>
                <Field label="Departemen">{d.department_name}</Field>
                <Field label="Pemohon">{d.requester_name}</Field>
                <Field label="Dibutuhkan">{formatDate(d.revision.needed_by)}</Field>
                <Field label="Diajukan">{formatDateTime(d.submitted_at)}</Field>
                <Field label="Total">
                  <span className="font-semibold tabular-nums">{formatRupiah(d.revision.total_amount)}</span>
                </Field>
              </dl>
              {d.revision.justification && (
                <div className="mt-4 border-t pt-4">
                  <Field label="Justifikasi">
                    <p className="whitespace-pre-wrap">{d.revision.justification}</p>
                  </Field>
                </div>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Item</CardTitle>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>#</TableHead>
                    <TableHead>Deskripsi</TableHead>
                    <TableHead className="text-right">Qty</TableHead>
                    <TableHead>Satuan</TableHead>
                    <TableHead className="text-right">Harga</TableHead>
                    <TableHead className="text-right">Jumlah</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {d.revision.items.map((it) => (
                    <TableRow key={it.id}>
                      <TableCell>{it.line_no}</TableCell>
                      <TableCell>{it.description}</TableCell>
                      <TableCell className="text-right tabular-nums">{it.quantity}</TableCell>
                      <TableCell>{it.unit}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatRupiah(it.unit_price)}</TableCell>
                      <TableCell className="text-right tabular-nums">{formatRupiah(it.line_total)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
                <TableFooter>
                  <TableRow>
                    <TableCell colSpan={5} className="text-right">
                      Total
                    </TableCell>
                    <TableCell className="text-right font-semibold tabular-nums">{formatRupiah(d.revision.total_amount)}</TableCell>
                  </TableRow>
                </TableFooter>
              </Table>
            </CardContent>
          </Card>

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
        </div>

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
      </div>

      <ReasonDialog
        open={action === "submit"}
        onOpenChange={(o) => !o && setAction(null)}
        title="Ajukan PR?"
        description="Setelah diajukan, isi PR dibekukan dan approval dimulai."
        confirmLabel="Ajukan"
        onConfirm={confirm("submit", "PR diajukan", false)}
      />
      <ReasonDialog
        open={action === "revise"}
        onOpenChange={(o) => !o && setAction(null)}
        title="Buat revisi?"
        description="Revision baru dibuat sebagai draft dari isi terakhir, lalu dapat diubah dan diajukan ulang."
        confirmLabel="Buat revisi"
        onConfirm={confirm("revise", "Revisi dibuat", false)}
      />
      <ReasonDialog
        open={action === "cancel"}
        onOpenChange={(o) => !o && setAction(null)}
        title="Batalkan PR?"
        description="PR yang dibatalkan tidak dapat dilanjutkan."
        confirmLabel="Batalkan PR"
        destructive
        reasonLabel="Alasan"
        onConfirm={confirm("cancel", "PR dibatalkan", true)}
      />
      <ReasonDialog
        open={action === "approve"}
        onOpenChange={(o) => !o && setAction(null)}
        title="Setujui PR ini?"
        description="Keputusan tidak dapat diubah setelah disimpan."
        confirmLabel="Setujui"
        reasonLabel="Komentar"
        onConfirm={confirm("approve", "PR disetujui", true)}
      />
      <ReasonDialog
        open={action === "reject"}
        onOpenChange={(o) => !o && setAction(null)}
        title="Tolak PR ini?"
        description="Pemohon dapat membuat revisi dan mengajukan ulang."
        confirmLabel="Tolak"
        destructive
        reasonLabel="Alasan penolakan"
        reasonRequired
        onConfirm={confirm("reject", "PR ditolak", true)}
      />
    </div>
  );
}
