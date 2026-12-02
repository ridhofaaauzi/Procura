import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession, filenameFrom } from "@/lib/api";
import { ExportButton } from "./ExportButton";

const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toastMock }));

const csvResponse = (name = "purchase-requests-2026-12-01.csv") =>
  new Response("﻿Nomor,Judul\nPR-1,Kursi\n", {
    status: 200,
    headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": `attachment; filename="${name}"` },
  });

describe("ExportButton", () => {
  let clicked: { href: string; download: string }[];

  beforeEach(() => {
    setSession({ access_token: "tok", access_expires_at: "", refresh_token: "r", organization_id: "o" });
    clicked = [];
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: vi.fn(() => "blob:fake"), revokeObjectURL: vi.fn() }));
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ href: this.href, download: this.download });
    });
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

  it("mengunduh dengan token, filter aktif, dan nama berkas dari server", async () => {
    const f = vi.fn().mockResolvedValue(csvResponse());
    vi.stubGlobal("fetch", f);
    render(<ExportButton path="/purchase-requests/export.csv" query={{ status: "draft", q: "kursi", mine: true, kosong: "" }} fallbackName="x.csv" />);
    await userEvent.setup().click(screen.getByRole("button", { name: /Export CSV/ }));

    await waitFor(() => expect(clicked).toHaveLength(1));
    const [url, init] = f.mock.calls[0] as [URL, RequestInit];
    expect(url.pathname).toBe("/api/v1/purchase-requests/export.csv");
    expect(url.searchParams.get("status")).toBe("draft");
    expect(url.searchParams.get("q")).toBe("kursi");
    expect(url.searchParams.get("mine")).toBe("true");
    expect(url.searchParams.has("kosong")).toBe(false); // filter kosong tidak dikirim
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer tok");
    expect(clicked[0].download).toBe("purchase-requests-2026-12-01.csv");
    expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("purchase-requests-2026-12-01.csv"));
  });

  it("export terlalu besar (422) menampilkan pesan server yang dapat ditindaklanjuti dan tidak mengunduh", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { code: "export_too_large", message: "hasil melebihi batas export (20.000 baris); persempit filter lalu coba lagi" } }), {
          status: 422,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    render(<ExportButton path="/purchase-orders/export.csv" fallbackName="x.csv" />);
    await userEvent.setup().click(screen.getByRole("button", { name: /Export CSV/ }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(expect.stringContaining("persempit filter")));
    expect(clicked).toHaveLength(0);
    expect(screen.getByRole("button", { name: /Export CSV/ })).toBeEnabled(); // dapat dicoba lagi
  });

  it("klik ganda hanya memulai satu unduhan selama berjalan", async () => {
    let resolve!: (r: Response) => void;
    const f = vi.fn(() => new Promise<Response>((r) => (resolve = r)));
    vi.stubGlobal("fetch", f);
    render(<ExportButton path="/purchase-requests/export.csv" fallbackName="x.csv" />);
    const user = userEvent.setup();
    await user.dblClick(screen.getByRole("button", { name: /Export CSV/ }));
    expect(f).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: /Menyiapkan/ })).toBeDisabled();
    resolve(csvResponse());
    await waitFor(() => expect(clicked).toHaveLength(1));
  });

  it("tanpa hak (403) menampilkan pesan error dan tidak mengunduh", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: { code: "forbidden", message: "akses ditolak" } }), { status: 403 })));
    render(<ExportButton path="/purchase-orders/export.csv" fallbackName="x.csv" />);
    await userEvent.setup().click(screen.getByRole("button", { name: /Export CSV/ }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith("akses ditolak"));
    expect(clicked).toHaveLength(0);
  });
});

describe("filenameFrom", () => {
  it("memakai nama dari server, membersihkan karakter berbahaya, dan jatuh ke nama cadangan", () => {
    const res = (cd?: string) => new Response("", { headers: cd ? { "Content-Disposition": cd } : {} });
    expect(filenameFrom(res('attachment; filename="po-2026.csv"'), "x.csv")).toBe("po-2026.csv");
    expect(filenameFrom(res('attachment; filename="../../etc/passwd"'), "x.csv")).toBe(".._.._etc_passwd");
    expect(filenameFrom(res(), "cadangan.csv")).toBe("cadangan.csv");
  });
});
