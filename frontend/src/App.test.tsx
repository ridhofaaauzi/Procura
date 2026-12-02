import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App } from "./App";
import { AuthProvider } from "@/providers/auth";
import { setSession } from "@/lib/api";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = {
  id: "u1",
  email: "a@b.co",
  full_name: "Ani",
  active_organization_id: "o1",
  memberships: [{ membership_id: "m1", organization_id: "o1", organization_name: "Org Satu", role: "requester" }],
};

function mockApi(permissions: string[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: URL | string) => {
      const u = new URL(String(url), "http://localhost");
      switch (u.pathname) {
        case "/api/v1/auth/refresh":
          return json(200, { access_token: "a", access_expires_at: "", refresh_token: "r2", organization_id: "o1" });
        case "/api/v1/me":
          return json(200, me);
        case "/api/v1/me/permissions":
          return json(200, { permissions });
        case "/api/v1/notifications/unread-count":
          return json(200, { unread: 0 });
        case "/api/v1/purchase-requests":
          return json(200, { items: [] });
        default:
          return json(404, { error: { code: "not_found", message: "tidak ada" } });
      }
    }),
  );
}

function renderAt(path: string) {
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <AuthProvider>
          <App />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("routing dan navigasi berbasis permission", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("pengguna anonim diarahkan ke halaman login", async () => {
    mockApi([]);
    renderAt("/purchase-requests");
    expect(await screen.findByText("Masuk ke Procura")).toBeInTheDocument();
  });

  it("tanpa pr.approve: menu Approval Inbox tersembunyi dan rute menolak akses", async () => {
    sessionStorage.setItem("procura.refresh", "r1");
    mockApi(["pr.read", "pr.create"]);
    renderAt("/approvals");
    expect(await screen.findByText("Anda tidak memiliki akses ke halaman ini.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Approval Inbox/ })).toBeNull();
    expect(screen.getAllByRole("link", { name: /Purchase Request/ }).length).toBeGreaterThan(0);
  });

  it("dengan pr.approve: menu dan halaman inbox tersedia", async () => {
    sessionStorage.setItem("procura.refresh", "r1");
    mockApi(["pr.read", "pr.approve"]);
    renderAt("/purchase-requests");
    expect(await screen.findByRole("link", { name: /Approval Inbox/ })).toBeInTheDocument();
  });

  it("rute tak dikenal menampilkan halaman tidak ditemukan di dalam layout", async () => {
    sessionStorage.setItem("procura.refresh", "r1");
    mockApi(["pr.read"]);
    renderAt("/tidak-ada");
    expect(await screen.findByText("Halaman tidak ditemukan.")).toBeInTheDocument();
  });

  it("kelompok Administrasi hanya memuat item yang izinnya dimiliki, dan hilang bila tidak ada", async () => {
    sessionStorage.setItem("procura.refresh", "r1");
    mockApi(["pr.read", "department.read", "member.read"]);
    renderAt("/purchase-requests");
    expect(await screen.findByRole("link", { name: /Departemen/ })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Anggota/ })).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Administrasi" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Budget/ })).toBeNull();
    expect(screen.queryByRole("link", { name: /Workflow approval/ })).toBeNull();
  });

  it("tanpa izin administrasi: tidak ada kelompok Administrasi dan rutenya menolak akses", async () => {
    sessionStorage.setItem("procura.refresh", "r1");
    mockApi(["pr.read"]);
    renderAt("/workflows");
    expect(await screen.findByText("Anda tidak memiliki akses ke halaman ini.")).toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Administrasi" })).toBeNull();
    expect(screen.queryByRole("link", { name: /Workflow approval/ })).toBeNull();
  });

  it("menu geser tersedia di layar kecil melalui tombol menu", async () => {
    sessionStorage.setItem("procura.refresh", "r1");
    mockApi(["pr.read"]);
    renderAt("/purchase-requests");
    expect(await screen.findByRole("button", { name: "Buka menu navigasi" })).toBeInTheDocument();
  });
});
