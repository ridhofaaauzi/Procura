import { useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { CardGridSkeleton, EmptyState, ErrorState, PageHeader } from "@/components/common";
import { OptionSelect } from "@/components/OptionSelect";
import { ReasonDialog } from "@/components/ReasonDialog";
import { formatDateTime } from "@/lib/format";
import type { Workflow } from "@/lib/types";
import { useDepartments } from "@/features/pr/queries";
import { useMembers } from "@/features/member/queries";
import { useDeleteDepartmentWorkflow, useWorkflows } from "./queries";
import { WorkflowEditorDialog } from "./WorkflowEditorDialog";

type Editing = { departmentId: string | null; title: string; initial?: Workflow };

function StageList({ workflow }: { workflow: Workflow }) {
  return (
    <ol className="space-y-2">
      {workflow.stages.map((s) => (
        <li key={s.stage_no} className="text-sm">
          <span className="font-medium">
            Tahap {s.stage_no}: {s.name}
          </span>
          <span className="text-muted-foreground">
            {" — "}
            {s.approvers.map((a) => (a.type === "department_manager" ? "Manajer departemen" : (a.full_name ?? "—"))).join(", ")}
          </span>
        </li>
      ))}
    </ol>
  );
}

export function WorkflowsPage() {
  const workflows = useWorkflows();
  const departments = useDepartments();
  const members = useMembers();
  const remove = useDeleteDepartmentWorkflow();
  const [editing, setEditing] = useState<Editing | null>(null);
  const [deleting, setDeleting] = useState<Workflow | null>(null);
  const [newOverride, setNewOverride] = useState("");

  const list = workflows.data ?? [];
  const def = list.find((w) => w.department_id === null);
  const overrides = list.filter((w) => w.department_id !== null);
  const usedDepartments = new Set(overrides.map((w) => w.department_id));
  const freeDepartments = (departments.data?.items ?? []).filter((d) => !usedDepartments.has(d.id));

  if (workflows.isPending) return <CardGridSkeleton cards={3} />;
  if (workflows.isError) return <ErrorState error={workflows.error} onRetry={() => workflows.refetch()} />;

  return (
    <div>
      <PageHeader
        title="Workflow approval"
        description="Alur persetujuan PR. Departemen memakai override miliknya, jika tidak ada memakai default. Perubahan hanya berlaku untuk PR yang diajukan setelahnya."
      />
      {members.isError && <ErrorState error={members.error} onRetry={() => members.refetch()} />}

      <div className="space-y-6">
        <Card>
          <CardHeader>
            <CardTitle>Default organisasi</CardTitle>
            <CardAction>
              <Button disabled={!members.data} onClick={() => setEditing({ departmentId: null, title: "Workflow default organisasi", initial: def })}>
                {def ? "Ubah" : "Buat workflow default"}
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {def ? (
              <>
                <StageList workflow={def} />
                <p className="mt-2 text-xs text-muted-foreground">
                  Versi {def.version} · diperbarui {formatDateTime(def.updated_at)}
                </p>
              </>
            ) : (
              <EmptyState title="Belum ada workflow default" hint="Tanpa workflow, PR tidak dapat diajukan (kecuali departemennya punya override)." />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Override per departemen</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            {overrides.length === 0 && <p className="text-sm text-muted-foreground">Belum ada override.</p>}
            {overrides.map((w) => (
              <div key={w.id} className="rounded-md border p-3">
                <div className="mb-2 flex items-center justify-between">
                  <span className="font-medium">{w.department_name}</span>
                  <div className="flex gap-2">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={!members.data}
                      onClick={() => setEditing({ departmentId: w.department_id, title: `Workflow ${w.department_name}`, initial: w })}
                    >
                      Ubah
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => setDeleting(w)}>
                      Hapus
                    </Button>
                  </div>
                </div>
                <StageList workflow={w} />
              </div>
            ))}
            <div className="flex items-center gap-2 border-t pt-4">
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
                disabled={!newOverride || !members.data}
                onClick={() => {
                  const d = freeDepartments.find((x) => x.id === newOverride);
                  if (d) setEditing({ departmentId: d.id, title: `Workflow ${d.name}` });
                  setNewOverride("");
                }}
              >
                Buat override
              </Button>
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
