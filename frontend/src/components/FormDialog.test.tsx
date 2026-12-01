import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiError } from "@/lib/api";
import { FormDialog } from "./FormDialog";

function setup(onSubmit: () => Promise<unknown>, canSubmit = true) {
  const onOpenChange = vi.fn();
  render(
    <FormDialog open onOpenChange={onOpenChange} title="Departemen baru" submitLabel="Buat" canSubmit={canSubmit} onSubmit={onSubmit}>
      <input aria-label="Nama" />
    </FormDialog>,
  );
  return { onOpenChange, user: userEvent.setup() };
}

describe("FormDialog", () => {
  afterEach(cleanup);

  it("tombol nonaktif selama form belum valid dan Enter tidak mengirim", async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    const { user } = setup(onSubmit, false);
    expect(screen.getByRole("button", { name: "Buat" })).toBeDisabled();
    await user.type(screen.getByLabelText("Nama"), "x{Enter}");
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("klik ganda hanya mengirim sekali, lalu menutup setelah server menerima", async () => {
    let resolve!: () => void;
    const onSubmit = vi.fn(() => new Promise<void>((r) => (resolve = r)));
    const { user, onOpenChange } = setup(onSubmit);
    await user.dblClick(screen.getByRole("button", { name: "Buat" }));
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onOpenChange).not.toHaveBeenCalled();
    resolve();
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it("error server (mis. kode duplikat 409) tampil di dalam dialog dan dialog tetap terbuka", async () => {
    const onSubmit = vi.fn().mockRejectedValue(new ApiError(409, "conflict", "kode sudah dipakai"));
    const { user, onOpenChange } = setup(onSubmit);
    await user.click(screen.getByRole("button", { name: "Buat" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("kode sudah dipakai");
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    expect(screen.getByRole("button", { name: "Buat" })).toBeEnabled(); // dapat dikoreksi dan dicoba lagi
  });
});
