import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider, useAuth } from "@/providers/auth";
import type { ReactNode } from "react";
import { setSession } from "@/lib/api";
import { PRListPage } from "./PRListPage";
import { PRDetailPage } from "./PRDetailPage";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = {
  id: "u1",
  email: "a@b.co",
  full_name: "Ani",
  active_organization_id: "o1",
  memberships: [{ membership_id: "m1", organization_id: "o1", organization_name: "Org", role: "x" }],
};

const detail = {
  id: "p1",
  number: "PR-2026-00001",
  status: "in_approval",
  department_id: "d1",
  department_name: "IT",
  requester_membership_id: "m-lain",
  requester_name: "Budi",
  current_revision_no: 1,
  title: "Laptop",
  needed_by: null,
  total_amount: "1000000.00",
  submitted_at: null,
  created_at: "",
  updated_at: "",
  revision: { revision_no: 1, title: "Laptop", justification: null, needed_by: null, submitted_at: null, total_amount: "1000000.00", items: [] },
  revisions: [],
};

interface Env {
  permissions: string[];
  myTasks?: number;
}

function mockApi(env: Env) {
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
          return json(200, { permissions: env.permissions });
        case "/api/v1/purchase-requests":
          return json(200, { items: [] });
        case "/api/v1/purchase-requests/p1":
          return json(200, detail);
        case "/api/v1/purchase-requests/p1/timeline":
          return json(200, { events: [] });
        case "/api/v1/purchase-requests/p1/approvals":
          return json(200, { cycles: [] });
        case "/api/v1/approvals/inbox":
          return json(200, { items: Array.from({ length: env.myTasks ?? 0 }, () => ({ purchase_request_id: "p1" })) });
        default:
          return json(404, { error: { code: "not_found", message: "tidak ada" } });
      }
    }),
  );
  return calls;
}

// Meniru RequireAuth: halaman hanya dirender setelah sesi dan permission termuat.
function Gate({ children }: { children: ReactNode }) {
  const { status } = useAuth();
  return status === "authenticated" ? <>{children}</> : null;
}

function LocationProbe() {
  const loc = useLocation();
  return <div data-testid="loc">{loc.pathname + loc.search}</div>;
}

function renderAt(path: string) {
  sessionStorage.setItem("procura.refresh", "r1");
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <Gate>
            <Routes>
              <Route path="/purchase-requests" element={<PRListPage />} />
              <Route path="/purchase-requests/:id" element={<PRDetailPage />} />
            </Routes>
          </Gate>
          <LocationProbe />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

const listCalls = (calls: URL[]) => calls.filter((u) => u.pathname === "/api/v1/purchase-requests");

describe("daftar PR: filter di URL dan debounce", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("membaca filter dari URL dan meneruskannya ke API", async () => {
    const calls = mockApi({ permissions: ["pr.read_all"] });
    renderAt("/purchase-requests?status=draft&q=laptop");
    await waitFor(() => expect(listCalls(calls).length).toBeGreaterThan(0));
    const u = listCalls(calls)[0];
    expect(u.searchParams.get("status")).toBe("draft");
    expect(u.searchParams.get("q")).toBe("laptop");
    expect(u.searchParams.has("mine")).toBe(false); // pr.read_all: default semua PR
    expect(screen.getByLabelText("Cari")).toHaveValue("laptop");
  });

  it("tanpa pr.read_all, default hanya PR milik sendiri", async () => {
    const calls = mockApi({ permissions: ["pr.read"] });
    renderAt("/purchase-requests");
    await waitFor(() => expect(listCalls(calls).length).toBeGreaterThan(0));
    expect(listCalls(calls)[0].searchParams.get("mine")).toBe("true");
  });

  it("mengetik cepat hanya memicu satu request pencarian dan memperbarui URL", async () => {
    const calls = mockApi({ permissions: ["pr.read_all"] });
    renderAt("/purchase-requests");
    await waitFor(() => expect(listCalls(calls).length).toBe(1));
    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Cari"), "monitor");
    await waitFor(() => expect(screen.getByTestId("loc")).toHaveTextContent("q=monitor"), { timeout: 3000 });
    await waitFor(() => expect(listCalls(calls).some((u) => u.searchParams.get("q") === "monitor")).toBe(true));
    // 7 ketukan tidak boleh menjadi 7 request: hanya awal + hasil akhir
    expect(listCalls(calls).length).toBeLessThanOrEqual(2);
    expect(listCalls(calls).every((u) => ["", "monitor", null].includes(u.searchParams.get("q")))).toBe(true);
  });
});

describe("detail PR: tombol keputusan mengikuti tugas dari server", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("menampilkan Setujui/Tolak bila server melaporkan tugas untuk PR ini (filter per PR)", async () => {
    const calls = mockApi({ permissions: ["pr.read", "pr.approve"], myTasks: 1 });
    renderAt("/purchase-requests/p1");
    expect(await screen.findByRole("button", { name: "Setujui" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Tolak" })).toBeInTheDocument();
    const inbox = calls.find((u) => u.pathname === "/api/v1/approvals/inbox");
    expect(inbox?.searchParams.get("purchase_request_id")).toBe("p1");
  });

  it("menyembunyikan tombol bila tidak ada tugas, dan tidak bertanya tanpa pr.approve", async () => {
    const calls = mockApi({ permissions: ["pr.read"], myTasks: 0 });
    renderAt("/purchase-requests/p1");
    expect(await screen.findByText("Laptop", { selector: "h1" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Setujui" })).toBeNull();
    expect(calls.some((u) => u.pathname === "/api/v1/approvals/inbox")).toBe(false);
  });
});
