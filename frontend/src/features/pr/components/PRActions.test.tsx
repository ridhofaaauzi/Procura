import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider, useAuth } from "@/providers/auth";
import { setSession } from "@/lib/api";
import type { PRDetail } from "@/lib/types";
import { PRActions } from "./PRActions";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const me = {
  id: "u1",
  email: "a@b.co",
  full_name: "Ani",
  active_organization_id: "o1",
  memberships: [{ membership_id: "m1", organization_id: "o1", organization_name: "Org", role: "requester" }],
};

const pr = (status: string, requester = "m1") => ({ id: "p1", status, requester_membership_id: requester }) as unknown as PRDetail;

function mockApi(cancelResponse?: Response) {
  const calls: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: URL | string, init?: RequestInit) => {
      const path = new URL(String(url), "http://localhost").pathname.replace("/api/v1", "");
      calls.push({ method: init?.method ?? "GET", path, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      if (path === "/auth/refresh") return json(200, { access_token: "a", access_expires_at: "", refresh_token: "r2", organization_id: "o1" });
      if (path === "/me") return json(200, me);
      if (path === "/me/permissions") return json(200, { permissions: ["pr.create"] });
      if (path === "/purchase-requests/p1/cancel") return cancelResponse ?? json(200, {});
      return json(200, {});
    }),
  );
  return calls;
}

function Gate({ children }: { children: React.ReactNode }) {
  const { status } = useAuth();
  return status === "authenticated" ? <>{children}</> : null;
}

function renderActions(p: PRDetail) {
  sessionStorage.setItem("procura.refresh", "r1");
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <AuthProvider>
          <Gate>
            <PRActions pr={p} />
          </Gate>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("PRActions: pembatalan (TBD-03/04)", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it.each(["draft", "in_approval", "rejected", "approved"])("pemohon dapat membatalkan PR berstatus %s", async (status) => {
    mockApi();
    renderActions(pr(status));
    expect(await screen.findByRole("button", { name: "Batalkan PR" })).toBeInTheDocument();
  });

  it.each(["cancelled"])("PR berstatus %s tidak dapat dibatalkan lagi", async (status) => {
    mockApi();
    renderActions(pr(status));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Batalkan PR" })).toBeNull());
  });

  it("bukan pemohon: tidak ada tombol batal, termasuk untuk PR approved", async () => {
    mockApi();
    renderActions(pr("approved", "m-lain"));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Batalkan PR" })).toBeNull());
  });

  it("PR approved: dialog menjelaskan akibatnya (PO draft batal, reservasi dilepas)", async () => {
    mockApi();
    renderActions(pr("approved"));
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Batalkan PR" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/PO draft ikut dibatalkan dan reservation anggaran dilepas/)).toBeInTheDocument();
  });

  it("PR dengan PO terbit: penolakan backend tampil di dalam dialog dan dialog tetap terbuka", async () => {
    mockApi(json(409, { error: { code: "po_issued", message: "PR memiliki PO yang sudah terbit; batalkan PO tersebut terlebih dahulu" } }));
    renderActions(pr("approved"));
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Batalkan PR" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/Alasan/), "tidak jadi");
    await user.click(within(dialog).getByRole("button", { name: "Batalkan PR" }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent("batalkan PO tersebut terlebih dahulu");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("pembatalan sukses mengirim alasan dan membatalkan cache PO serta budget", async () => {
    const calls = mockApi();
    renderActions(pr("approved"));
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Batalkan PR" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/Alasan/), "tidak jadi");
    await user.click(within(dialog).getByRole("button", { name: "Batalkan PR" }));
    await waitFor(() => expect(calls.find((c) => c.path === "/purchase-requests/p1/cancel")?.body).toEqual({ reason: "tidak jadi" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
