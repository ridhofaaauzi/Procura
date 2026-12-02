import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider, useAuth } from "@/providers/auth";
import { setSession } from "@/lib/api";
import type { PRDetail } from "@/lib/types";
import { QuotationsSection } from "./QuotationsSection";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = {
  id: "u1",
  email: "a@b.co",
  full_name: "Ani",
  active_organization_id: "o1",
  memberships: [{ membership_id: "m1", organization_id: "o1", organization_name: "Org", role: "procurement" }],
};

const pr = {
  id: "p1",
  status: "in_approval",
  revision: {
    revision_no: 1,
    items: [
      { id: "i1", line_no: 1, description: "Laptop", quantity: "2", unit: "unit", unit_price: "15000000" },
      { id: "i2", line_no: 2, description: "Mouse", quantity: "5", unit: "unit", unit_price: "100000" },
    ],
  },
} as unknown as PRDetail;

const quotation = (id: string, vendor: string, status: string) => ({
  id, purchase_request_id: "p1", pr_number: "PR-1", revision_no: 1, vendor_id: "v" + id, vendor_name: vendor, reference_no: "REF-" + id,
  valid_until: null, notes: null, status, selection_reason: null, selected_at: null, total_amount: "30000000.00", item_count: 1, pr_item_count: 2,
  created_at: "", updated_at: "",
});

function mockApi(permissions: string[]) {
  const calls: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: URL | string, init?: RequestInit) => {
      const path = new URL(String(url), "http://localhost").pathname.replace("/api/v1", "");
      calls.push({ method: init?.method ?? "GET", path, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      if (path === "/auth/refresh") return json(200, { access_token: "a", access_expires_at: "", refresh_token: "r2", organization_id: "o1" });
      if (path === "/me") return json(200, me);
      if (path === "/me/permissions") return json(200, { permissions });
      if (path === "/purchase-requests/p1/quotations" && (init?.method ?? "GET") === "GET")
        return json(200, { items: [quotation("q1", "Vendor A", "received"), quotation("q2", "Vendor B", "selected"), quotation("q3", "Vendor C", "withdrawn")] });
      if (path === "/purchase-requests/p1/quotations") return json(201, {});
      if (path === "/vendors") return json(200, { items: [{ id: "va", code: "VA", name: "Vendor A", status: "active" }] });
      if (path.endsWith("/attachments")) return json(200, { items: [] });
      if (path.startsWith("/quotations/") && (init?.method ?? "GET") === "GET")
        return json(200, { ...quotation("q1", "Vendor A", "received"), items: [{ pr_item_id: "i1", line_no: 1, description: "Laptop", quantity: "2", unit: "unit", estimated_unit_price: "15000000", unit_price: "14000000", line_total: "28000000", notes: null }] });
      return json(200, {});
    }),
  );
  return calls;
}

function Gate({ children }: { children: React.ReactNode }) {
  const { status } = useAuth();
  return status === "authenticated" ? <>{children}</> : null;
}

function renderUi() {
  sessionStorage.setItem("procura.refresh", "r1");
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <AuthProvider>
          <Gate>
            <QuotationsSection pr={pr} />
          </Gate>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("quotation di detail PR", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("aksi mengikuti status quotation: diterima bisa dipilih, terpilih bisa dibatalkan, ditarik tanpa aksi", async () => {
    mockApi(["quotation.read", "quotation.manage"]);
    renderUi();
    const rowA = (await screen.findByText("Vendor A")).closest("tr") as HTMLElement;
    const rowB = screen.getByText("Vendor B").closest("tr") as HTMLElement;
    const rowC = screen.getByText("Vendor C").closest("tr") as HTMLElement;
    expect(within(rowA).getByRole("button", { name: "Pilih" })).toBeInTheDocument();
    expect(within(rowB).getByRole("button", { name: "Batalkan pilihan" })).toBeInTheDocument();
    expect(within(rowC).queryByRole("button", { name: "Pilih" })).toBeNull();
    expect(within(rowC).queryByRole("button", { name: "Tarik" })).toBeNull(); // ditarik = final, tanpa aksi
    expect(within(rowC).queryByRole("button", { name: "Batalkan pilihan" })).toBeNull();
  });

  it("memilih quotation mewajibkan alasan dan mengirimnya", async () => {
    const calls = mockApi(["quotation.read", "quotation.manage"]);
    renderUi();
    const user = userEvent.setup();
    const rowA = (await screen.findByText("Vendor A")).closest("tr") as HTMLElement;
    await user.click(within(rowA).getByRole("button", { name: "Pilih" }));
    const dialog = await screen.findByRole("dialog");
    const confirm = within(dialog).getByRole("button", { name: "Pilih" });
    expect(confirm).toBeDisabled();
    await user.type(within(dialog).getByLabelText(/Alasan memilih/), "harga terbaik");
    await user.click(confirm);
    await waitFor(() => expect(calls.find((c) => c.path === "/quotations/q1/select")?.body).toEqual({ reason: "harga terbaik" }));
  });

  it("rincian harga per item dimuat hanya saat baris dibuka", async () => {
    const calls = mockApi(["quotation.read"]);
    renderUi();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Vendor A" }));
    expect(await screen.findByText(/Laptop — 2 unit/)).toBeInTheDocument();
    expect(calls.filter((c) => c.path === "/quotations/q1")).toHaveLength(1);
    expect(calls.some((c) => c.path === "/quotations/q2")).toBe(false);
  });

  it("hanya quotation.read: tidak ada tombol catat atau aksi", async () => {
    mockApi(["quotation.read"]);
    renderUi();
    await screen.findByText("Vendor A");
    expect(screen.queryByRole("button", { name: /Catat quotation/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Pilih" })).toBeNull();
  });

  it("mencatat quotation: hanya item berharga yang dikirim (penawaran sebagian)", async () => {
    const calls = mockApi(["quotation.read", "quotation.manage"]);
    renderUi();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /Catat quotation/ }));
    const dialog = await screen.findByRole("dialog");
    const submit = within(dialog).getByRole("button", { name: "Simpan quotation" });
    expect(submit).toBeDisabled();
    await user.click(within(dialog).getByRole("combobox", { name: /Vendor/ }));
    await user.click(await screen.findByRole("option", { name: /Vendor A/ }));
    await user.type(within(dialog).getByLabelText(/Laptop/), "14000000");
    expect(submit).toBeEnabled();
    await user.click(submit);
    await waitFor(() => expect(calls.some((c) => c.method === "POST" && c.path === "/purchase-requests/p1/quotations")).toBe(true));
    const post = calls.find((c) => c.method === "POST" && c.path === "/purchase-requests/p1/quotations");
    expect(post?.body).toEqual({ vendor_id: "va", items: [{ pr_item_id: "i1", unit_price: "14000000" }] });
  });

  it("mengubah quotation berstatus diterima mengirim PATCH dengan harga baru", async () => {
    const calls = mockApi(["quotation.read", "quotation.manage"]);
    renderUi();
    const user = userEvent.setup();
    const rowA = (await screen.findByText("Vendor A")).closest("tr") as HTMLElement;
    await user.click(within(rowA).getByRole("button", { name: "Ubah" }));
    const dialog = await screen.findByRole("dialog");
    const laptopInput = within(dialog).getByLabelText(/Laptop/);
    await user.clear(laptopInput);
    await user.type(laptopInput, "13500000");
    await user.click(within(dialog).getByRole("button", { name: "Simpan perubahan" }));
    await waitFor(() => expect(calls.some((c) => c.method === "PATCH" && c.path === "/quotations/q1")).toBe(true));
    const patch = calls.find((c) => c.method === "PATCH" && c.path === "/quotations/q1");
    expect(patch?.body).toEqual({
      reference_no: "REF-q1",
      valid_until: "",
      notes: "",
      items: [{ pr_item_id: "i1", unit_price: "13500000" }],
    });
  });
});
