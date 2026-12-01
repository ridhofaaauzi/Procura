import { useState } from "react";
import { ArrowDown, ArrowUp, Plus, Trash2, X } from "lucide-react";
import { toast } from "sonner";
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
    { value: MANAGER, label: "Manajer departemen (diresolusi saat PR diajukan)" },
    ...members.filter((m) => m.status === "active").map((m) => ({ value: m.membership_id, label: `${m.full_name} (${m.email})` })),
  ];

  const patchStage = (key: number, patch: Partial<DraftStage>) => setStages((cur) => cur.map((s) => (s.key === key ? { ...s, ...patch } : s)));

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={title}
      description="Tahap berjalan berurutan. Semua approver dalam satu tahap wajib menyetujui. Approver harus memegang izin pr.approve; pemohon tidak pernah menjadi approver PR-nya sendiri."
      submitLabel="Simpan workflow"
      canSubmit={valid}
      onSubmit={async () => {
        await save.mutateAsync({ departmentId, stages });
        toast.success("Workflow disimpan");
      }}
    >
      <div className="max-h-[60vh] space-y-3 overflow-y-auto pr-1">
        {stages.map((s, i) => (
          <fieldset key={s.key} className="space-y-2 rounded-md border p-3">
            <legend className="px-1 text-sm font-medium">Tahap {i + 1}</legend>
            <div className="flex items-center gap-1">
              <Input
                aria-label={`Nama tahap ${i + 1}`}
                placeholder="Nama tahap, mis. Persetujuan Atasan"
                value={s.name}
                maxLength={100}
                onChange={(e) => {
                  patchStage(s.key, { name: e.target.value });
                  setTouched(true);
                }}
              />
              <Button type="button" variant="ghost" size="icon" aria-label={`Naikkan tahap ${i + 1}`} disabled={i === 0} onClick={() => setStages(moveStage(stages, i, i - 1))}>
                <ArrowUp className="size-4" />
              </Button>
              <Button type="button" variant="ghost" size="icon" aria-label={`Turunkan tahap ${i + 1}`} disabled={i === stages.length - 1} onClick={() => setStages(moveStage(stages, i, i + 1))}>
                <ArrowDown className="size-4" />
              </Button>
              <Button type="button" variant="ghost" size="icon" aria-label={`Hapus tahap ${i + 1}`} disabled={stages.length === 1} onClick={() => setStages(stages.filter((x) => x.key !== s.key))}>
                <Trash2 className="size-4" />
              </Button>
            </div>

            <ul className="flex flex-wrap gap-1" aria-label={`Approver tahap ${i + 1}`}>
              {s.approvers.map((a) => (
                <li key={a} className="flex items-center gap-1 rounded-full border bg-muted px-2 py-0.5 text-sm">
                  {label(a)}
                  <button
                    type="button"
                    aria-label={`Hapus ${label(a)} dari tahap ${i + 1}`}
                    className="rounded-full hover:bg-background"
                    onClick={() => patchStage(s.key, { approvers: s.approvers.filter((x) => x !== a) })}
                  >
                    <X className="size-3" />
                  </button>
                </li>
              ))}
            </ul>
            <OptionSelect
              ariaLabel={`Tambah approver tahap ${i + 1}`}
              value=""
              placeholder="Tambah approver..."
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
          </fieldset>
        ))}
      </div>
      <Button type="button" variant="outline" size="sm" disabled={stages.length >= MAX_STAGES} onClick={() => setStages([...stages, newStage()])}>
        <Plus className="size-4" /> Tambah tahap
      </Button>
    </FormDialog>
  );
}
