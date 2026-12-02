import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "@/lib/api";
import { AttachmentsSection } from "./AttachmentsSection";

const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toastMock }));

function wrap(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

const sampleItem = {
  id: "att-1",
  entity_type: "purchase_request",
  entity_id: "pr-1",
  file_name: "spesifikasi.pdf",
  content_type: "application/pdf",
  size_bytes: 2048,
  sha256: "a".repeat(64),
  uploaded_by_membership_id: "m-1",
  uploader_name: "Budi",
  created_at: "2026-12-01T10:00:00Z",
};

describe("AttachmentsSection", () => {
  beforeEach(() => {
    setSession({ access_token: "tok", access_expires_at: "", refresh_token: "r", organization_id: "o" });
  });
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    toastMock.success.mockReset();
    toastMock.error.mockReset();
    setSession(null);
    sessionStorage.clear();
  });

  it("menampilkan daftar lampiran dan menyembunyikan unggah/hapus jika canEdit=false", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response(JSON.stringify({ items: [sampleItem] }), { status: 200, headers: { "Content-Type": "application/json" } })),
    );
    wrap(<AttachmentsSection entityType="purchase_request" entityId="pr-1" canEdit={false} />);
    expect(await screen.findByText("spesifikasi.pdf")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Unduh/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Unggah lampiran/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Hapus spesifikasi.pdf/ })).not.toBeInTheDocument();
  });

  it("mengunggah berkas valid lewat FormData dan menolak berkas > 10 MB di sisi klien", async () => {
    const f = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: [] }), { status: 200, headers: { "Content-Type": "application/json" } }))
      .mockResolvedValueOnce(new Response(JSON.stringify(sampleItem), { status: 201, headers: { "Content-Type": "application/json" } }))
      .mockResolvedValue(new Response(JSON.stringify({ items: [sampleItem] }), { status: 200, headers: { "Content-Type": "application/json" } }));
    vi.stubGlobal("fetch", f);

    wrap(<AttachmentsSection entityType="purchase_request" entityId="pr-1" canEdit />);
    await screen.findByText(/Belum ada lampiran/);

    const input = screen.getByLabelText("Pilih berkas lampiran");
    // Berkas > 10 MB ditolak tanpa memanggil server
    const big = new File([new Uint8Array(10 * 1024 * 1024 + 1)], "besar.pdf", { type: "application/pdf" });
    fireEvent.change(input, { target: { files: [big] } });
    expect(toastMock.error).toHaveBeenCalledWith(expect.stringContaining("10 MB"));
    expect(f).toHaveBeenCalledTimes(1);

    // Berkas valid diunggah via FormData
    const valid = new File(["%PDF-1.7"], "spesifikasi.pdf", { type: "application/pdf" });
    fireEvent.change(input, { target: { files: [valid] } });
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("spesifikasi.pdf")));
    const [, init] = f.mock.calls[1] as [URL, RequestInit];
    expect(init.body).toBeInstanceOf(FormData);
  });

  it("menghapus lampiran saat tombol hapus diklik", async () => {
    const f = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ items: [sampleItem] }), { status: 200, headers: { "Content-Type": "application/json" } }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValue(new Response(JSON.stringify({ items: [] }), { status: 200, headers: { "Content-Type": "application/json" } }));
    vi.stubGlobal("fetch", f);

    wrap(<AttachmentsSection entityType="purchase_order" entityId="po-1" canEdit />);
    const delBtn = await screen.findByRole("button", { name: "Hapus spesifikasi.pdf" });
    await userEvent.setup().click(delBtn);
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("dihapus")));
  });
});
