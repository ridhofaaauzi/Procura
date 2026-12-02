import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider, useAuth } from "@/providers/auth";
import { setSession } from "@/lib/api";
import type { PRDetail } from "@/lib/types";
import { PRPurchaseOrdersSection } from "./PRPurchaseOrdersSection";
import { PODetailPage } from "./PODetailPage";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = {
  id: "u1",
  email: "a@b.co",
  full_name: "Ani",
  active_organization_id: "o1",
  memberships: [{ membership_id: "m1", organization_id: "o1", organization_name: "Org", role: "procurement" }],
};

const pr = { id: "p1", status: "approved" } as unknown as PRDetail;

const line = (id: string, no: number, qty: string, remaining: string) => ({
  pr_item_id: id,
  line_no: no,
  description: `Barang ${no}`,
  unit: "unit",
  quantity: qty,
  ordered_quantity: String(Number(qty) - Number(remaining)),
  issued_quantity: "0",
  remaining_quantity: remaining,
});

interface Env {
  permissions: string[];
  fullyOrdered?: boolean;
  poStatus?: string;
}

function mockApi(env: Env) {
  const calls: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: URL | string, init?: RequestInit) => {
      const u = new URL(String(url), "http://localhost");
      const path = u.pathname.replace("/api/v1", "");
      calls.push({ method: init?.method ?? "GET", path, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      if (path === "/auth/refresh") return json(200, { access_token: "a", access_expires_at: "", refresh_token: "r2", organization_id: "o1" });
      if (path === "/me") return json(200, me);
      if (path === "/me/permissions") return json(200, { permissions: env.permissions });
      if (path === "/purchase-requests/p1/order-status")
        return json(200, { lines: [line("i1", 1, "10", env.fullyOrdered ? "0" : "6"), line("i2", 2, "5", env.fullyOrdered ? "0" : "5")], fully_ordered: Boolean(env.fullyOrdered) });
      if (path === "/purchase-requests/p1/purchase-orders") return json(200, { items: [] });
      if (path === "/purchase-requests/p1/quotations") return json(200, { items: [] });
      if (path === "/vendors") return json(200, { items: [{ id: "v1", code: "V1", name: "Vendor Satu", status: "active" }] });
      if (path === "/purchase-orders/po1")
        return json(200, {
          id: "po1", number: env.poStatus === "draft" ? null : "PO-2026-00001", status: env.poStatus ?? "issued", purchase_request_id: "p1", pr_number: "PR-2026-00001",
          revision_no: 1, vendor_id: "v1", vendor_name: "Vendor Satu", quotation_id: null, expected_delivery: null, notes: null, total_amount: "1000.00",
          item_count: 1, issued_at: null, cancelled_at: null, cancel_reason: null, created_at: "", updated_at: "",
          items: [{ pr_item_id: "i1", line_no: 1, description: "Barang 1", unit: "unit", quantity: "4", unit_price: "250.00", line_total: "1000.00", pr_quantity: "10", pr_estimated_unit_price: "300.00", notes: null }],
        });
      if (path === "/purchase-orders/po1/cancel") return json(200, {});
      return json(404, { error: { code: "not_found", message: "tidak ada" } });
    }),
  );
  return calls;
}

function Gate({ children }: { children: React.ReactNode }) {
  const { status } = useAuth();
  return status === "authenticated" ? <>{children}</> : null;
}

function renderUi(ui: React.ReactNode, path = "/x") {
  sessionStorage.setItem("procura.refresh", "r1");
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <Gate>
            <Routes>
              <Route path="/x" element={ui} />
              <Route path="/purchase-orders/:id" element={ui} />
            </Routes>
          </Gate>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("PO di detail PR", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("menampilkan sisa kuantitas dan tombol Buat PO hanya untuk po.manage", async () => {
    mockApi({ permissions: ["po.read", "po.manage"] });
    renderUi(<PRPurchaseOrdersSection pr={pr} />);
    expect(await screen.findByRole("button", { name: /Buat PO/ })).toBeInTheDocument();
    expect(screen.getByText("Barang 1", { exact: false })).toBeInTheDocument();
  });

  it("tanpa po.manage tidak ada tombol Buat PO", async () => {
    mockApi({ permissions: ["po.read"] });
    renderUi(<PRPurchaseOrdersSection pr={pr} />);
    expect(await screen.findByText(/Belum ada PO untuk PR ini/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Buat PO/ })).toBeNull();
  });

  it("PR yang seluruh kuantitasnya sudah dipesan tidak dapat dibuatkan PO lagi", async () => {
    mockApi({ permissions: ["po.read", "po.manage"], fullyOrdered: true });
    renderUi(<PRPurchaseOrdersSection pr={pr} />);
    expect(await screen.findByText(/Seluruh kuantitas PR sudah dipesan/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Buat PO/ })).toBeNull();
  });

  it("form PO membatasi kuantitas pada sisa PR dan mengirim angka sebagai string", async () => {
    const calls = mockApi({ permissions: ["po.read", "po.manage"] });
    renderUi(<PRPurchaseOrdersSection pr={pr} />);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /Buat PO/ }));
    const dialog = await screen.findByRole("dialog");
    const submit = within(dialog).getByRole("button", { name: "Simpan draft PO" });
    expect(submit).toBeDisabled(); // belum ada vendor/item

    await user.click(within(dialog).getByLabelText("Pesan item 1"));
    expect(within(dialog).getByLabelText("Kuantitas item 1")).toHaveValue("6"); // default = sisa
    await user.type(within(dialog).getByLabelText("Harga satuan item 1"), "250");

    await user.clear(within(dialog).getByLabelText("Kuantitas item 1"));
    await user.type(within(dialog).getByLabelText("Kuantitas item 1"), "7"); // > sisa 6
    expect(await within(dialog).findByText(/Melebihi sisa/)).toBeInTheDocument();
    await user.clear(within(dialog).getByLabelText("Kuantitas item 1"));
    await user.type(within(dialog).getByLabelText("Kuantitas item 1"), "4");
    expect(within(dialog).queryByText(/Melebihi sisa/)).toBeNull();

    await user.click(within(dialog).getByRole("combobox", { name: /Vendor/ }));
    await user.click(await screen.findByRole("option", { name: /Vendor Satu/ }));
    expect(submit).toBeEnabled();
    await user.click(submit);
    await waitFor(() => expect(calls.some((c) => c.method === "POST" && c.path === "/purchase-requests/p1/purchase-orders")).toBe(true));
    const post = calls.find((c) => c.method === "POST" && c.path === "/purchase-requests/p1/purchase-orders");
    expect(post?.body).toMatchObject({ vendor_id: "v1", items: [{ pr_item_id: "i1", quantity: "4", unit_price: "250" }] });
  });
});

describe("detail PO", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("PO terbit: bisa dibatalkan dengan alasan wajib, tidak ada Terbitkan/Ubah", async () => {
    const calls = mockApi({ permissions: ["po.read", "po.manage"], poStatus: "issued" });
    renderUi(<PODetailPage />, "/purchase-orders/po1");
    const user = userEvent.setup();
    expect(await screen.findByText("PO-2026-00001", { selector: "h1" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Terbitkan" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Ubah" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "Batalkan PO" }));
    const dialog = await screen.findByRole("dialog");
    const confirm = within(dialog).getByRole("button", { name: "Batalkan PO" });
    expect(confirm).toBeDisabled(); // alasan wajib
    await user.type(within(dialog).getByLabelText(/Alasan pembatalan/), "salah vendor");
    await user.click(confirm);
    await waitFor(() => expect(calls.find((c) => c.path === "/purchase-orders/po1/cancel")?.body).toEqual({ reason: "salah vendor" }));
  });

  it("draft PO menampilkan Terbitkan dan Ubah; tanpa po.manage tidak ada aksi", async () => {
    mockApi({ permissions: ["po.read", "po.manage"], poStatus: "draft" });
    renderUi(<PODetailPage />, "/purchase-orders/po1");
    expect(await screen.findByRole("button", { name: "Terbitkan" })).toBeInTheDocument();
    cleanup();

    mockApi({ permissions: ["po.read"], poStatus: "draft" });
    renderUi(<PODetailPage />, "/purchase-orders/po1");
    expect(await screen.findByText("Draft Purchase Order", { selector: "h1" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Terbitkan" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Batalkan PO" })).toBeNull();
  });
});
