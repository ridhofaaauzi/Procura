import { useState } from "react";
import { ArrowDown, ArrowUp, Plus, ShieldCheck, Trash2, UserCheck, X } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { FieldError } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import type { Member, Workflow } from "@/lib/types";
import { MANAGER, MAX_APPROVERS, MAX_STAGES, fromWorkflow, moveStage, newStage, validateStages, type DraftStage } from "./draft";
import { useSaveWorkflow } from "./queries";

interface Props {
  // null = workflow default organisasi; selain itu override untuk departemen tertentu
  departmentId: string | null;
  title: string;
  initial?: Workflow;
  members: readonly Member[];
  onClose: () => void;
}

// Editor tahap bertingkat: tahap diproses berurutan, semua approver dalam satu tahap wajib menyetujui.
export function WorkflowEditorDialog({ departmentId, title, initial, members, onClose }: Props) {
  const save = useSaveWorkflow();
  const [stages, setStages] = useState<DraftStage[]>(() => fromWorkflow(initial));
  const [touched, setTouched] = useState(false);

  const errors = validateStages(stages);
  const valid = stages.length > 0 && errors.every((e) => !e);
  const label = (id: string) => (id === MANAGER ? "Manajer departemen" : (members.find((m) => m.membership_id === id)?.full_name ?? "Anggota tidak dikenal"));
  const options = [
    { value: MANAGER, label: "Manajer departemen (diresolusi otomatis saat PR diajukan)" },
    ...members.filter((m) => m.status === "active").map((m) => ({ value: m.membership_id, label: `${m.full_name} (${m.email})` })),
  ];

  const patchStage = (key: number, patch: Partial<DraftStage>) => setStages((cur) => cur.map((s) => (s.key === key ? { ...s, ...patch } : s)));

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      description="Susun tahap persetujuan dari atas ke bawah. Semua approver dalam satu tahap wajib menyetujui dan harus memiliki izin pr.approve."
      submitLabel="Simpan workflow"
      canSubmit={valid}
      onSubmit={async () => {
        await save.mutateAsync({ departmentId, stages });
        toast.success("Workflow disimpan");
      }}
    >
      <div className="max-h-[60vh] space-y-2 overflow-y-auto pr-1">
        {stages.map((s, i) => (
          <div key={s.key}>
            <div className="space-y-3 rounded-xl border bg-muted/20 p-3.5">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary text-xs font-bold text-primary-foreground">
                    {i + 1}
                  </span>
                  <span className="text-sm font-semibold">Tahap {i + 1}</span>
                  {s.approvers.length > 1 && (
                    <Badge variant="secondary" className="text-[10px]">
                      Paralel · semua wajib setuju
                    </Badge>
                  )}
                </div>
                <div className="flex items-center gap-0.5">
                  <Button type="button" variant="ghost" size="icon" className="size-7" aria-label={`Naikkan tahap ${i + 1}`} disabled={i === 0} onClick={() => setStages(moveStage(stages, i, i - 1))}>
                    <ArrowUp className="size-3.5" />
                  </Button>
                  <Button type="button" variant="ghost" size="icon" className="size-7" aria-label={`Turunkan tahap ${i + 1}`} disabled={i === stages.length - 1} onClick={() => setStages(moveStage(stages, i, i + 1))}>
                    <ArrowDown className="size-3.5" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-7 text-muted-foreground hover:text-destructive"
                    aria-label={`Hapus tahap ${i + 1}`}
                    disabled={stages.length === 1}
                    onClick={() => setStages(stages.filter((x) => x.key !== s.key))}
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
              </div>

              <Input
                aria-label={`Nama tahap ${i + 1}`}
                placeholder="Nama tahap, mis. Persetujuan Atasan"
                className="bg-background"
                value={s.name}
                maxLength={100}
                onChange={(e) => {
                  patchStage(s.key, { name: e.target.value });
                  setTouched(true);
                }}
              />

              {s.approvers.length > 0 && (
                <ul className="flex flex-wrap gap-1.5" aria-label={`Approver tahap ${i + 1}`}>
                  {s.approvers.map((a) => {
                    const isMgr = a === MANAGER;
                    return (
                      <li
                        key={a}
                        className={
                          isMgr
                            ? "inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/10 px-2.5 py-0.5 text-xs font-medium text-primary"
                            : "inline-flex items-center gap-1.5 rounded-full border bg-background px-2.5 py-0.5 text-xs font-medium"
                        }
                      >
                        {isMgr ? <ShieldCheck className="size-3 shrink-0" aria-hidden="true" /> : <UserCheck className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />}
                        {label(a)}
                        <button
                          type="button"
                          aria-label={`Hapus ${label(a)} dari tahap ${i + 1}`}
                          className="rounded-full p-0.5 hover:bg-muted"
                          onClick={() => patchStage(s.key, { approvers: s.approvers.filter((x) => x !== a) })}
                        >
                          <X className="size-3" />
                        </button>
                      </li>
                    );
                  })}
                </ul>
              )}

              <OptionSelect
                ariaLabel={`Tambah approver tahap ${i + 1}`}
                className="bg-background"
                value=""
                placeholder={s.approvers.length >= MAX_APPROVERS ? "Batas maksimal approver tercapai" : "Tambah approver..."}
                options={options.filter((o) => !s.approvers.includes(o.value))}
                disabled={s.approvers.length >= MAX_APPROVERS}
                onChange={(v) => {
                  if (v) {
                    patchStage(s.key, { approvers: [...s.approvers, v] });
                    setTouched(true);
                  }
                }}
              />
              {touched && <FieldError message={errors[i]} />}
            </div>

            {i < stages.length - 1 && (
              <div className="flex justify-center py-1 text-muted-foreground/60" aria-hidden="true">
                <ArrowDown className="size-4" />
              </div>
            )}
          </div>
        ))}
      </div>
      <Button type="button" variant="outline" size="sm" disabled={stages.length >= MAX_STAGES} onClick={() => setStages([...stages, newStage()])}>
        <Plus className="size-4" /> Tambah tahap ({stages.length}/{MAX_STAGES})
      </Button>
    </FormDialog>
  );
}
