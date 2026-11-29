import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiError } from "@/lib/api";
import { ReasonDialog } from "./ReasonDialog";

function setup(onConfirm: (reason: string) => Promise<unknown>, extra: Partial<Parameters<typeof ReasonDialog>[0]> = {}) {
  const onOpenChange = vi.fn();
  render(
    <ReasonDialog
      open
      onOpenChange={onOpenChange}
      title="Tolak PR ini?"
      description="Keputusan tidak dapat diubah."
      confirmLabel="Tolak"
      onConfirm={onConfirm}
      {...extra}
    />,
  );
  return { onOpenChange, user: userEvent.setup() };
}

describe("ReasonDialog", () => {
  afterEach(cleanup);

  it("klik ganda hanya mengirim satu permintaan (anti double-submit)", async () => {
    let resolve!: () => void;
    const onConfirm = vi.fn(() => new Promise<void>((r) => (resolve = r)));
    const { user, onOpenChange } = setup(onConfirm);
    const btn = screen.getByRole("button", { name: "Tolak" });
    await user.dblClick(btn);
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Memproses..." })).toBeDisabled();
    resolve();
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it("alasan wajib: tombol nonaktif sampai diisi, lalu alasan dikirim apa adanya (dipangkas)", async () => {
    const onConfirm = vi.fn().mockResolvedValue(undefined);
    const { user } = setup(onConfirm, { reasonLabel: "Alasan penolakan", reasonRequired: true });
    const btn = screen.getByRole("button", { name: "Tolak" });
    expect(btn).toBeDisabled();
    await user.type(screen.getByLabelText("Alasan penolakan"), "   ");
    expect(btn).toBeDisabled(); // spasi saja tidak dihitung
    await user.type(screen.getByLabelText("Alasan penolakan"), "  anggaran tidak sesuai ");
    expect(btn).toBeEnabled();
    await user.click(btn);
    expect(onConfirm).toHaveBeenCalledWith("anggaran tidak sesuai");
  });

  it("error dari server tampil di dalam dialog, dialog tetap terbuka, dan bisa dicoba lagi", async () => {
    const onConfirm = vi
      .fn()
      .mockRejectedValueOnce(new ApiError(409, "budget_unavailable", "budget tidak dapat direservasi"))
      .mockResolvedValueOnce(undefined);
    const { user, onOpenChange } = setup(onConfirm, { confirmLabel: "Setujui" });
    await user.click(screen.getByRole("button", { name: "Setujui" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("budget tidak dapat direservasi");
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    await user.click(screen.getByRole("button", { name: "Setujui" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(onConfirm).toHaveBeenCalledTimes(2);
  });

  it("tidak dapat ditutup selagi permintaan berjalan", async () => {
    let resolve!: () => void;
    const onConfirm = vi.fn(() => new Promise<void>((r) => (resolve = r)));
    const { user, onOpenChange } = setup(onConfirm);
    await user.click(screen.getByRole("button", { name: "Tolak" }));
    await user.keyboard("{Escape}");
    expect(onOpenChange).not.toHaveBeenCalled();
    resolve();
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });
});
