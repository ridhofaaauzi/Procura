import { describe, expect, it } from "vitest";
import { MANAGER, fromWorkflow, moveStage, newStage, toPayload, validateStages } from "./draft";
import type { Workflow } from "@/lib/types";

const wf: Workflow = {
  id: "w",
  department_id: null,
  department_name: null,
  version: 3,
  updated_at: "",
  stages: [
    { stage_no: 1, name: "Atasan", approvers: [{ type: "department_manager", membership_id: null, full_name: null }] },
    { stage_no: 2, name: "Finance", approvers: [{ type: "membership", membership_id: "m1", full_name: "Ani" }] },
  ],
};

describe("draft workflow", () => {
  it("round-trip: workflow dari server menjadi draft lalu payload yang sama", () => {
    const payload = toPayload(fromWorkflow(wf));
    expect(payload).toEqual({
      stages: [
        { name: "Atasan", approvers: [{ type: "department_manager" }] },
        { name: "Finance", approvers: [{ type: "membership", membership_id: "m1" }] },
      ],
    });
  });

  it("tanpa workflow awal editor dimulai dengan satu tahap kosong", () => {
    const d = fromWorkflow(undefined);
    expect(d).toHaveLength(1);
    expect(d[0].approvers).toEqual([]);
  });

  it("validasi per tahap", () => {
    const ok = { ...newStage(), name: "A", approvers: ["m1", MANAGER] };
    const errs = validateStages([ok, { ...ok, name: " " }, { ...ok, approvers: [] }, { ...ok, approvers: ["m1", "m1"] }]);
    expect(errs[0]).toBe("");
    expect(errs[1]).toMatch(/Nama/);
    expect(errs[2]).toMatch(/minimal satu/);
    expect(errs[3]).toMatch(/ganda/);
  });

  it("memindahkan tahap menjaga urutan dan mengabaikan indeks di luar batas", () => {
    const [a, b, c] = [newStage(), newStage(), newStage()];
    expect(moveStage([a, b, c], 2, 0).map((s) => s.key)).toEqual([c.key, a.key, b.key]);
    expect(moveStage([a, b, c], 0, 1).map((s) => s.key)).toEqual([b.key, a.key, c.key]);
    expect(moveStage([a, b, c], 0, -1)).toEqual([a, b, c]);
    expect(moveStage([a, b, c], 1, 3)).toEqual([a, b, c]);
  });
});
