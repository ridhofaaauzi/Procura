import type { Workflow } from "@/lib/types";

export const MANAGER = "department_manager";

// Satu approver di editor: "department_manager" atau id membership.
export interface DraftStage {
  key: number; // kunci render stabil saat tahap dipindah/dihapus
  name: string;
  approvers: string[];
}

export const MAX_STAGES = 10;
export const MAX_APPROVERS = 20;

let counter = 0;
export const newStage = (): DraftStage => ({ key: ++counter, name: "", approvers: [] });

export function fromWorkflow(w: Workflow | undefined): DraftStage[] {
  if (!w || w.stages.length === 0) return [newStage()];
  return w.stages.map((s) => ({
    key: ++counter,
    name: s.name,
    approvers: s.approvers.map((a) => (a.type === "department_manager" ? MANAGER : (a.membership_id ?? ""))).filter(Boolean),
  }));
}

export function toPayload(stages: DraftStage[]) {
  return {
    stages: stages.map((s) => ({
      name: s.name.trim(),
      approvers: s.approvers.map((a) => (a === MANAGER ? { type: "department_manager" } : { type: "membership", membership_id: a })),
    })),
  };
}

// Validasi UX; backend tetap menegakkan aturan (termasuk approver harus memegang pr.approve).
export function validateStages(stages: DraftStage[]): string[] {
  return stages.map((s) => {
    if (!s.name.trim()) return "Nama tahap wajib diisi";
    if (s.approvers.length === 0) return "Tambahkan minimal satu approver";
    if (new Set(s.approvers).size !== s.approvers.length) return "Approver tidak boleh ganda dalam satu tahap";
    return "";
  });
}

export function moveStage(stages: DraftStage[], from: number, to: number): DraftStage[] {
  if (to < 0 || to >= stages.length || from === to) return stages;
  const next = [...stages];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}
