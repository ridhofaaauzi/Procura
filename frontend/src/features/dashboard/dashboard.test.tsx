import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider, useAuth } from "@/providers/auth";
import { setSession } from "@/lib/api";
import { DashboardPage } from "./DashboardPage";
import { usagePct, type DashboardSummary } from "./queries";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = {
  id: "u1",
  email: "a@b.co",
  full_name: "Ani Owner",
  active_organization_id: "o1",
  memberships: [{ membership_id: "m1", organization_id: "o1", organization_name: "Org", role: "owner" }],
};

const full: DashboardSummary = {
  fiscal_year: 2026,
  pr: { scope: "all", total: 7, by_status: { draft: 2, in_approval: 3, approved: 1, rejected: 1, cancelled: 0 } },
  approvals: { pending: 2 },
  po: { total: 3, by_status: { draft: 1, issued: 2, cancelled: 0 }, issued_amount: "28000000.00" },
  budget: {
    amount: "100000000.00",
    reserved_amount: "2500000.00",
    used_amount: "28000000.00",
    available_amount: "69500000.00",
    departments: [
      { department_id: "d1", department_name: "Teknologi Informasi", amount: "100000000.00", reserved_amount: "2500000.00", used_amount: "28000000.00", available_amount: "69500000.00" },
    ],
    organization: { department_id: null, department_name: null, amount: "500000000.00", reserved_amount: "0.00", used_amount: "0.00", available_amount: "500000000.00" },
  },
};

function mockApi(summary: DashboardSummary | Response) {
  const calls: URL[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: URL | string) => {
      const u = new URL(String(url), "http://localhost");
      calls.push(u);
      switch (u.pathname) {
        case "/api/v1/auth/refresh":
          return json(200, { access_token: "a", access_expires_at: "", refresh_token: "r2", organization_id: "o1" });
        case "/api/v1/me":
          return json(200, me);
        case "/api/v1/me/permissions":
          return json(200, { permissions: [] });
        case "/api/v1/dashboard":
          return summary instanceof Response ? summary : json(200, summary);
        case "/api/v1/approvals/inbox":
          return json(200, {
            items: [
              { purchase_request_id: "p1", task_id: "t1", number: "PR-2026-00001", title: "Laptop", submitted_at: "2026-11-29T10:00:00Z" },
              { purchase_request_id: "p2", task_id: "t2", number: "PR-2026-00002", title: "Monitor", submitted_at: "2026-11-29T11:00:00Z" },
            ],
          });
        default:
          return json(404, { error: { code: "not_found", message: "tidak ada" } });
      }
    }),
  );
  return calls;
}

function Gate({ children }: { children: React.ReactNode }) {
  const { status } = useAuth();
  return status === "authenticated" ? <>{children}</> : null;
}

function renderPage() {
  sessionStorage.setItem("procura.refresh", "r1");
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <AuthProvider>
          <Gate>
            <DashboardPage />
          </Gate>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("DashboardPage", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("menampilkan semua bagian dengan angka dari backend dan tautan ke daftar terfilter", async () => {
    const calls = mockApi(full);
    renderPage();
    expect(await screen.findByText("Halo, Ani Owner")).toBeInTheDocument();
    expect(screen.getByText("Purchase Request organisasi")).toBeInTheDocument();
    const prCard = screen.getByText("Purchase Request organisasi").closest("[data-slot=card]") as HTMLElement;
    expect(within(prCard).getByRole("link", { name: /Dalam approval/ })).toHaveAttribute("href", "/purchase-requests?status=in_approval");
    expect(within(prCard).getByRole("link", { name: /Dalam approval/ })).toHaveTextContent("3");
    const poCard = screen.getByText("Purchase Order", { selector: "[data-slot=card-title]" }).closest("[data-slot=card]") as HTMLElement;
    expect(within(poCard).getByRole("link", { name: /Terbit/ })).toHaveAttribute("href", "/purchase-orders?status=issued");
    expect(within(poCard).getByText(/28\.000\.000/)).toBeInTheDocument();
    expect(screen.getByText("Teknologi Informasi")).toBeInTheDocument();
    expect(screen.getByText("Batas seluruh organisasi")).toBeInTheDocument();
    // tahun tidak dikirim: server memakai tahun berjalan
    expect(calls.find((u) => u.pathname === "/api/v1/dashboard")?.searchParams.has("fiscal_year")).toBe(false);
    // tugas teratas dimuat karena ada approval tertunda
    expect(await screen.findByText(/PR-2026-00001 · Laptop/)).toBeInTheDocument();
  });

  it("requester: hanya ringkasan PR sendiri, tanpa bagian lain dan tanpa memuat inbox", async () => {
    const calls = mockApi({ fiscal_year: 2026, pr: { scope: "mine", total: 2, by_status: { draft: 1, in_approval: 0, approved: 0, rejected: 0, cancelled: 1 } } });
    renderPage();
    expect(await screen.findByText("Purchase Request saya")).toBeInTheDocument();
    expect(screen.queryByText("Purchase Order", { selector: "[data-slot=card-title]" })).toBeNull();
    expect(screen.queryByText(/Penggunaan budget/)).toBeNull();
    expect(screen.queryByText("Approval menunggu Anda")).toBeNull();
    expect(calls.some((u) => u.pathname === "/api/v1/approvals/inbox")).toBe(false);
  });

  it("approver tanpa tugas tidak memuat daftar tugas", async () => {
    const calls = mockApi({ fiscal_year: 2026, approvals: { pending: 0 } });
    renderPage();
    expect(await screen.findByText("Approval menunggu Anda")).toBeInTheDocument();
    expect(calls.some((u) => u.pathname === "/api/v1/approvals/inbox")).toBe(false);
  });

  it("tanpa izin apa pun: pesan kosong yang jelas", async () => {
    mockApi({ fiscal_year: 2026 });
    renderPage();
    expect(await screen.findByText("Belum ada ringkasan untuk Anda")).toBeInTheDocument();
  });

  it("budget kosong untuk tahun ini mengarahkan pengguna dengan pesan yang tepat", async () => {
    mockApi({
      fiscal_year: 2026,
      budget: { amount: "0", reserved_amount: "0", used_amount: "0", available_amount: "0", departments: [], organization: null },
    });
    renderPage();
    expect(await screen.findByText("Belum ada budget tahun 2026")).toBeInTheDocument();
  });

  it("error server menampilkan pesan generik dan dapat dicoba lagi", async () => {
    mockApi(json(500, { error: { code: "internal_error", message: "pq: detail internal" } }));
    renderPage();
    expect(await screen.findByRole("alert")).toHaveTextContent("Terjadi kesalahan pada server");
    expect(screen.queryByText(/detail internal/)).toBeNull();
    await waitFor(() => expect(screen.getByRole("button", { name: "Coba lagi" })).toBeInTheDocument());
  });
});

describe("usagePct", () => {
  it("dibatasi 0..100 dan aman untuk anggaran nol", () => {
    expect(usagePct("100", "20", "30")).toBe(50);
    expect(usagePct("100", "0", "0")).toBe(0);
    expect(usagePct("0", "0", "0")).toBe(0);
    expect(usagePct("100", "80", "80")).toBe(100);
  });
});
