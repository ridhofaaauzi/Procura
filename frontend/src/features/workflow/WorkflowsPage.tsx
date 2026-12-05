import { useState } from "react";
import { ArrowRight, Building2, CheckCircle2, FileText, GitBranch, Info, Plus, ShieldCheck, Trash2, UserCheck, Users } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { CardGridSkeleton, EmptyState, ErrorState, PageHeader } from "@/components/common";
import { OptionSelect } from "@/components/OptionSelect";
import { ReasonDialog } from "@/components/ReasonDialog";
import { formatDateTime } from "@/lib/format";
import type { Workflow } from "@/lib/types";
import { PlanUpgradeNotice } from "@/features/billing/PlanUpgradeNotice";
import { useEntitlements } from "@/features/billing/queries";
import { useDepartments } from "@/features/pr/queries";
import { useMembers } from "@/features/member/queries";
import { useDeleteDepartmentWorkflow, useWorkflows } from "./queries";
import { WorkflowEditorDialog } from "./WorkflowEditorDialog";

type Editing = { departmentId: string | null; title: string; initial?: Workflow };

function ApprovalFlowPipeline({ workflow }: { workflow: Workflow }) {
  return (
    <div className="overflow-x-auto pb-1">
      <ol className="flex flex-col items-stretch gap-2.5 sm:flex-row sm:flex-wrap sm:items-center" aria-label="Alur tahap persetujuan">
        <li className="inline-flex items-center gap-1.5 rounded-lg border border-dashed bg-muted/40 px-3 py-2 text-xs font-medium text-muted-foreground">
          <FileText className="size-3.5 shrink-0" aria-hidden="true" />
          PR Diajukan
        </li>

        {workflow.stages.map((s) => (
          <li key={s.stage_no} className="flex flex-col items-stretch gap-2.5 sm:flex-row sm:items-center">
            <ArrowRight className="hidden size-4 shrink-0 text-muted-foreground/60 sm:block" aria-hidden="true" />
            <div className="min-w-48 rounded-xl border bg-background p-3 shadow-xs">
              <div className="mb-2 flex items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-primary/10 text-[11px] font-bold text-primary">
                    {s.stage_no}
                  </span>
                  <span className="text-sm font-semibold leading-tight">{s.name}</span>
                </div>
                {s.approvers.length > 1 && (
                  <Badge variant="secondary" className="text-[10px] font-medium">
                    Semua setuju
                  </Badge>
                )}
              </div>
              <div className="flex flex-wrap gap-1.5">
                {s.approvers.map((a, idx) =>
                  a.type === "department_manager" ? (
                    <span
                      key={`mgr-${idx}`}
                      className="inline-flex items-center gap-1 rounded-full border border-primary/25 bg-primary/10 px-2.5 py-0.5 text-xs font-medium text-primary"
                    >
                      <ShieldCheck className="size-3 shrink-0" aria-hidden="true" />
                      Manajer departemen
                    </span>
                  ) : (
                    <span
                      key={a.membership_id ?? idx}
                      className="inline-flex items-center gap-1 rounded-full border bg-muted/60 px-2.5 py-0.5 text-xs font-medium text-foreground"
                    >
                      <UserCheck className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                      {a.full_name ?? "—"}
                    </span>
                  ),
                )}
              </div>
            </div>
          </li>
        ))}

        <li className="flex items-center gap-2.5">
          <ArrowRight className="hidden size-4 shrink-0 text-muted-foreground/60 sm:block" aria-hidden="true" />
          <span className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs font-medium text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/50 dark:text-emerald-300">
            <CheckCircle2 className="size-3.5 shrink-0" aria-hidden="true" />
            PR Disetujui
          </span>
        </li>
      </ol>
    </div>
  );
}

export function WorkflowsPage() {
  const workflows = useWorkflows();
  const departments = useDepartments();
  const members = useMembers();
  const entitlements = useEntitlements();
  const remove = useDeleteDepartmentWorkflow();
  const [editing, setEditing] = useState<Editing | null>(null);
  const [deleting, setDeleting] = useState<Workflow | null>(null);
  const [newOverride, setNewOverride] = useState("");

  const canOverrideWorkflow = entitlements.data?.features ? Boolean(entitlements.data.features.workflow_override) : true;

  const list = workflows.data ?? [];
  const def = list.find((w) => w.department_id === null);
  const overrides = list.filter((w) => w.department_id !== null);
  const allDepartments = departments.data?.items ?? [];
  const usedDepartments = new Set(overrides.map((w) => w.department_id));
  const freeDepartments = allDepartments.filter((d) => !usedDepartments.has(d.id));

  if (workflows.isPending) return <CardGridSkeleton cards={3} />;
  if (workflows.isError) return <ErrorState error={workflows.error} onRetry={() => workflows.refetch()} />;

  return (
    <div>
      <PageHeader
        title="Workflow approval"
        description="Atur urutan persetujuan Purchase Request untuk seluruh organisasi maupun khusus per departemen."
      />

      {/* Ringkasan aturan main agar langsung dipahami user */}
      <div className="mb-6 grid gap-3 rounded-xl border bg-card p-4 text-xs text-muted-foreground shadow-xs sm:grid-cols-3">
        <div className="flex items-start gap-2.5">
          <GitBranch className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
          <div>
            <p className="font-semibold text-foreground">Berurutan antar tahap</p>
            <p className="mt-0.5">Tahap berikutnya baru aktif setelah tahap sebelumnya disetujui penuh.</p>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          <Users className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
          <div>
            <p className="font-semibold text-foreground">Paralel dalam satu tahap</p>
            <p className="mt-0.5">Jika ada lebih dari satu approver, semuanya wajib menyetujui (pemohon otomatis dilewati).</p>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          <Info className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
          <div>
            <p className="font-semibold text-foreground">Berlaku untuk PR baru</p>
            <p className="mt-0.5">PR yang sedang berjalan tetap mengikuti snapshot workflow saat diajukan.</p>
          </div>
        </div>
      </div>

      {members.isError && <ErrorState error={members.error} onRetry={() => members.refetch()} />}

      <div className="space-y-6">
        <Card className="shadow-xs">
          <CardHeader>
            <CardTitle className="flex flex-wrap items-center gap-2 text-base">
              <GitBranch className="size-4 text-primary" aria-hidden="true" />
              Default organisasi
              {def ? (
                <Badge variant="secondary" className="font-mono text-xs">
                  v{def.version} · {def.stages.length} tahap
                </Badge>
              ) : (
                <Badge variant="outline" className="text-xs text-amber-700 dark:text-amber-300">
                  Belum diatur
                </Badge>
              )}
            </CardTitle>
            <CardDescription>
              {allDepartments.length > 0
                ? `Berlaku untuk ${freeDepartments.length} dari ${allDepartments.length} departemen aktif (sisanya memakai override khusus).`
                : "Dipakai oleh semua departemen yang tidak memiliki override khusus."}
            </CardDescription>
            <CardAction>
              <Button disabled={!members.data} onClick={() => setEditing({ departmentId: null, title: "Workflow default organisasi", initial: def })}>
                {def ? "Ubah workflow" : "Buat workflow default"}
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {def ? (
              <div className="space-y-3">
                <ApprovalFlowPipeline workflow={def} />
                <p className="text-xs text-muted-foreground">Terakhir diperbarui {formatDateTime(def.updated_at)}</p>
              </div>
            ) : (
              <EmptyState title="Belum ada workflow default" hint="Tanpa workflow, PR tidak dapat diajukan (kecuali departemennya punya override)." />
            )}
          </CardContent>
        </Card>

        <Card className="shadow-xs">
          <CardHeader>
            <CardTitle className="flex flex-wrap items-center gap-2 text-base">
              <Building2 className="size-4 text-primary" aria-hidden="true" />
              Override per departemen
              <Badge variant="secondary" className="text-xs">
                {overrides.length} departemen
              </Badge>
            </CardTitle>
            <CardDescription>Gunakan override bila departemen tertentu memerlukan alur atau approver berbeda dari default organisasi.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {!canOverrideWorkflow && (
              <PlanUpgradeNotice
                title="Override workflow per departemen terkunci"
                description="Paket Starter menggunakan workflow default organisasi. Upgrade ke Growth untuk mengatur alur persetujuan khusus per departemen."
              />
            )}
            {overrides.length === 0 ? (
              <p className="rounded-lg border border-dashed p-6 text-center text-sm text-muted-foreground">
                Belum ada override departemen. Seluruh departemen saat ini mengikuti workflow default organisasi.
              </p>
            ) : (
              <div className="space-y-4">
                {overrides.map((w) => (
                  <div key={w.id} className="space-y-3 rounded-xl border bg-muted/20 p-4">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-semibold">{w.department_name}</span>
                          <Badge variant="outline" className="font-mono text-xs">
                            v{w.version} · {w.stages.length} tahap
                          </Badge>
                        </div>
                        <p className="mt-0.5 text-xs text-muted-foreground">Diperbarui {formatDateTime(w.updated_at)}</p>
                      </div>
                      <div className="flex gap-2">
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={!members.data || !canOverrideWorkflow}
                          onClick={() => setEditing({ departmentId: w.department_id, title: `Workflow ${w.department_name}`, initial: w })}
                        >
                          Ubah
                        </Button>
                        <Button size="sm" variant="ghost" className="text-destructive hover:text-destructive" onClick={() => setDeleting(w)}>
                          <Trash2 className="size-3.5" /> Hapus
                        </Button>
                      </div>
                    </div>
                    <ApprovalFlowPipeline workflow={w} />
                  </div>
                ))}
              </div>
            )}

            <div className="flex flex-wrap items-center gap-2 border-t pt-4">
              {freeDepartments.length === 0 ? (
                <p className="text-xs text-muted-foreground">
                  {allDepartments.length === 0
                    ? "Belum ada departemen aktif."
                    : "Semua departemen aktif sudah memiliki override masing-masing."}
                </p>
              ) : (
                <>
                  <OptionSelect
                    ariaLabel="Departemen untuk override baru"
                    className="w-64"
                    value={newOverride}
                    onChange={setNewOverride}
                    placeholder="Pilih departemen..."
                    options={freeDepartments.map((d) => ({ value: d.id, label: `${d.code} — ${d.name}` }))}
                  />
                  <Button
                    variant="outline"
                    disabled={!newOverride || !members.data || !canOverrideWorkflow}
                    onClick={() => {
                      const d = freeDepartments.find((x) => x.id === newOverride);
                      if (d) setEditing({ departmentId: d.id, title: `Workflow ${d.name}` });
                      setNewOverride("");
                    }}
                  >
                    <Plus className="size-4" /> Buat override
                  </Button>
                </>
              )}
            </div>
          </CardContent>
        </Card>
      </div>

      {editing && members.data && (
        <WorkflowEditorDialog
          departmentId={editing.departmentId}
          title={editing.title}
          initial={editing.initial}
          members={members.data}
          onClose={() => setEditing(null)}
        />
      )}
      {deleting && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setDeleting(null)}
          title={`Hapus override ${deleting.department_name}?`}
          description="Departemen ini kembali memakai workflow default. PR yang sedang berjalan tidak terpengaruh."
          confirmLabel="Hapus override"
          destructive
          onConfirm={async () => {
            await remove.mutateAsync(deleting.department_id as string);
            toast.success("Override dihapus");
          }}
        />
      )}
    </div>
  );
}
