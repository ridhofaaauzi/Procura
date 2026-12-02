import { useEffect } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider, useAuth } from "./auth";
import { api, hasAccessToken, setSession } from "@/lib/api";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = (org: string) => ({
  id: "u1",
  email: "a@b.co",
  full_name: "Ani",
  active_organization_id: org,
  memberships: [{ membership_id: "m-" + org, organization_id: org, organization_name: "Org " + org, role: "requester" }],
});

interface Server {
  calls: { path: string; body: unknown }[];
  org: string;
  perms: string[];
  failMe?: boolean;
  refreshOk?: boolean;
}

function mockServer(s: Server) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: URL | string, init?: RequestInit) => {
      const path = new URL(String(url), "http://localhost").pathname.replace("/api/v1", "");
      s.calls.push({ path, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      switch (path) {
        case "/auth/login":
          return json(200, { access_token: "acc", access_expires_at: "", refresh_token: "ref-login", organization_id: s.org });
        case "/auth/refresh":
          return s.refreshOk === false
            ? json(401, { error: { code: "unauthenticated", message: "sesi berakhir" } })
            : json(200, { access_token: "acc2", access_expires_at: "", refresh_token: "ref-2", organization_id: s.org });
        case "/auth/logout":
          return new Response(null, { status: 204 });
        case "/me":
          return s.failMe ? json(401, { error: { code: "unauthenticated", message: "x" } }) : json(200, me(s.org));
        case "/me/permissions":
          return json(200, { permissions: s.perms });
        default:
          return json(404, { error: { code: "not_found", message: "tidak ada" } });
      }
    }),
  );
}

let auth!: ReturnType<typeof useAuth>;
function Probe() {
  const value = useAuth();
  useEffect(() => {
    auth = value; // diekspos ke tes setelah commit (bukan saat render)
  });
  return <div data-testid="status">{value.status}</div>;
}

function mount(qc = new QueryClient()) {
  render(
    <QueryClientProvider client={qc}>
      <AuthProvider>
        <Probe />
      </AuthProvider>
    </QueryClientProvider>,
  );
  return qc;
}

describe("sesi: login, logout, kedaluwarsa", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("logout mencabut refresh token di server, membersihkan token dan seluruh cache", async () => {
    const s: Server = { calls: [], org: "o1", perms: ["pr.read"] };
    mockServer(s);
    sessionStorage.setItem("procura.refresh", "ref-0");
    const qc = mount();
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("authenticated"));
    qc.setQueryData(["pr", "list"], { items: [{ id: "rahasia" }] }); // data sensitif di cache

    await act(() => auth.logout());

    expect(screen.getByTestId("status")).toHaveTextContent("anonymous");
    const logout = s.calls.find((c) => c.path === "/auth/logout");
    expect(logout?.body).toEqual({ refresh_token: "ref-2" }); // token hasil rotasi, bukan yang lama
    expect(sessionStorage.getItem("procura.refresh")).toBeNull();
    expect(hasAccessToken()).toBe(false);
    expect(qc.getQueryCache().getAll()).toHaveLength(0);
    expect(auth.me).toBeNull();
    expect(auth.can("pr.read")).toBe(false);
  });

  it("logout tetap membersihkan sisi klien walau server tidak terjangkau", async () => {
    const s: Server = { calls: [], org: "o1", perms: ["pr.read"] };
    mockServer(s);
    sessionStorage.setItem("procura.refresh", "ref-0");
    mount();
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("authenticated"));
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("offline")));
    await act(() => auth.logout());
    expect(screen.getByTestId("status")).toHaveTextContent("anonymous");
    expect(sessionStorage.getItem("procura.refresh")).toBeNull();
  });

  it("berganti akun: cache akun sebelumnya dibuang dan permission dimuat ulang", async () => {
    const s: Server = { calls: [], org: "o1", perms: ["pr.approve"] };
    mockServer(s);
    const qc = mount();
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("anonymous"));
    qc.setQueryData(["pr", "list"], { items: [{ id: "milik-akun-lama" }] });

    s.org = "o2";
    s.perms = ["pr.read"];
    await act(() => auth.login("b@c.co", "password-panjang-1"));

    expect(qc.getQueryData(["pr", "list"])).toBeUndefined();
    expect(auth.me?.active_organization_id).toBe("o2");
    expect(auth.can("pr.read")).toBe(true);
    expect(auth.can("pr.approve")).toBe(false);
  });

  it("refresh token ditolak saat memulihkan sesi: pengguna menjadi anonim dan token dihapus", async () => {
    const s: Server = { calls: [], org: "o1", perms: [], refreshOk: false };
    mockServer(s);
    sessionStorage.setItem("procura.refresh", "kedaluwarsa");
    mount();
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("anonymous"));
    expect(sessionStorage.getItem("procura.refresh")).toBeNull();
  });

  it("sesi berakhir di tengah penggunaan (401 lalu refresh gagal) mengeluarkan pengguna dan mengosongkan cache", async () => {
    const s: Server = { calls: [], org: "o1", perms: ["pr.read"] };
    mockServer(s);
    sessionStorage.setItem("procura.refresh", "ref-0");
    const qc = mount();
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("authenticated"));
    qc.setQueryData(["pr", "list"], { items: [] });

    s.refreshOk = false;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: URL | string) =>
        String(url).includes("/auth/refresh")
          ? json(401, { error: { code: "unauthenticated", message: "x" } })
          : json(401, { error: { code: "unauthenticated", message: "token kedaluwarsa" } }),
      ),
    );
    await expect(api("/purchase-requests")).rejects.toMatchObject({ status: 401 });

    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("anonymous"));
    expect(qc.getQueryCache().getAll()).toHaveLength(0);
    expect(sessionStorage.getItem("procura.refresh")).toBeNull();
  });

  it("gagal memuat profil setelah refresh: tidak tersisa sesi setengah jadi", async () => {
    const s: Server = { calls: [], org: "o1", perms: [], failMe: true };
    mockServer(s);
    sessionStorage.setItem("procura.refresh", "ref-0");
    mount();
    await waitFor(() => expect(screen.getByTestId("status")).toHaveTextContent("anonymous"));
    expect(hasAccessToken()).toBe(false);
  });
});
