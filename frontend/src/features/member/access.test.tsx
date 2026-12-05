import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "@/lib/api";
import { MemberOverridesDialog } from "./MemberOverridesDialog";
import { RolesPage } from "./RolesPage";

const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toastMock }));

const authState = vi.hoisted(() => ({ perms: new Set<string>(["member.read", "member.manage", "role.manage", "pr.read", "pr.create", "po.read"]) }));
vi.mock("@/providers/auth", () => ({
  useAuth: () => ({
    can: (p: string) => authState.perms.has(p),
    me: { active_organization_id: "org-1", memberships: [{ organization_id: "org-1", membership_id: "m-owner", role: "owner" }] },
  }),
}));

function wrap(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <MemoryRouter>
      <QueryClientProvider client={qc}>{ui}</QueryClientProvider>
    </MemoryRouter>,
  );
}

const growthEntitlements = {
  plan_code: "growth",
  plan_name: "Growth",
  status: "active",
  features: { custom_rbac: true, workflow_override: true, email_notifications: true },
  usage: { active_members: 3, pending_invitations: 0, max_active_members: 75 },
};

const jsonRes = (body: unknown, status = 200) =>
  new Response(status === 204 ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const catalog = [
  { code: "pr.read", description: "Membaca PR sendiri" },
  { code: "pr.create", description: "Membuat PR" },
  { code: "po.read", description: "Membaca PO" },
];

describe("MemberOverridesDialog", () => {
  beforeEach(() => {
    setSession({ access_token: "tok", access_expires_at: "", refresh_token: "r", organization_id: "org-1" });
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

  it("menampilkan permission efektif dan mengirim PUT saat mengubah override", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string, init?: RequestInit) => {
        const path = typeof u === "string" ? u : u.pathname;
        const method = init?.method ?? "GET";
        calls.push({ url: path, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
        if (path.endsWith("/billing/entitlements")) return jsonRes(growthEntitlements);
        if (path.endsWith("/permissions") && !path.includes("/members/")) return jsonRes(catalog);
        if (path.endsWith("/members/m-2/permissions")) {
          return jsonRes({ role: "requester", effective: ["pr.read", "pr.create"], overrides: [] });
        }
        return jsonRes(null, 204);
      }),
    );

    wrap(
      <MemberOverridesDialog
        member={{ membership_id: "m-2", user_id: "u-2", email: "budi@test.id", full_name: "Budi", role: "requester", status: "active" }}
        canManage
        onClose={vi.fn()}
      />,
    );

    expect(await screen.findByText("po.read")).toBeInTheDocument();
    const select = screen.getByLabelText("Override po.read");
    await userEvent.setup().click(select);
    await userEvent.setup().click(await screen.findByRole("option", { name: "Grant (izinkan)" }));

    await waitFor(() =>
      expect(calls).toContainEqual({
        url: "/api/v1/members/m-2/overrides/po.read",
        method: "PUT",
        body: { effect: "grant" },
      }),
    );
    expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("po.read"));
  });

  it("owner hanya-baca dan tidak menampilkan dropdown override", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string) => {
        const path = typeof u === "string" ? u : u.pathname;
        if (path.endsWith("/billing/entitlements")) return jsonRes(growthEntitlements);
        if (path.endsWith("/permissions") && !path.includes("/members/")) return jsonRes(catalog);
        return jsonRes({ role: "owner", effective: ["pr.read", "pr.create", "po.read"], overrides: [] });
      }),
    );

    wrap(
      <MemberOverridesDialog
        member={{ membership_id: "m-1", user_id: "u-1", email: "own@test.id", full_name: "Pemilik", role: "owner", status: "active" }}
        canManage
        onClose={vi.fn()}
      />,
    );

    expect(await screen.findByText("pr.read")).toBeInTheDocument();
    expect(screen.queryByLabelText("Override pr.read")).not.toBeInTheDocument();
  });
});

describe("RolesPage", () => {
  beforeEach(() => {
    setSession({ access_token: "tok", access_expires_at: "", refresh_token: "r", organization_id: "org-1" });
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

  it("menampilkan daftar role, mengunci owner, dan menyimpan perubahan permission role via PUT", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string, init?: RequestInit) => {
        const path = typeof u === "string" ? u : u.pathname;
        const method = init?.method ?? "GET";
        calls.push({ url: path, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
        if (path.endsWith("/billing/entitlements")) return jsonRes(growthEntitlements);
        if (path.endsWith("/roles")) {
          return jsonRes([
            { id: "r-own", code: "owner", name: "Owner", is_system: true, permissions: ["pr.read", "pr.create", "po.read"] },
            { id: "r-req", code: "requester", name: "Requester", is_system: true, permissions: ["pr.read"] },
          ]);
        }
        if (path.endsWith("/permissions")) return jsonRes(catalog);
        return jsonRes(null, 204);
      }),
    );

    wrap(<RolesPage />);
    expect(await screen.findByText("Requester")).toBeInTheDocument();
    // Hanya Requester yang punya tombol Ubah permission (Owner terkunci)
    const editBtns = screen.getAllByRole("button", { name: "Ubah permission" });
    expect(editBtns).toHaveLength(1);

    const user = userEvent.setup();
    await user.click(editBtns[0]);
    const dialog = await screen.findByRole("dialog");
    const poCheckbox = within(dialog).getByLabelText(/po\.read/);
    await user.click(poCheckbox);
    await user.click(within(dialog).getByRole("button", { name: "Simpan permission" }));

    await waitFor(() =>
      expect(calls).toContainEqual({
        url: "/api/v1/roles/r-req/permissions",
        method: "PUT",
        body: { permissions: ["po.read", "pr.read"] },
      }),
    );
    expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("Requester"));
  });

  it("mengunci tombol ubah permission dan menampilkan ajakan upgrade pada paket Starter", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string) => {
        const path = typeof u === "string" ? u : u.pathname;
        if (path.endsWith("/billing/entitlements")) {
          return jsonRes({ ...growthEntitlements, plan_code: "starter", plan_name: "Starter", features: { custom_rbac: false } });
        }
        if (path.endsWith("/roles")) {
          return jsonRes([{ id: "r-req", code: "requester", name: "Requester", is_system: true, permissions: ["pr.read"] }]);
        }
        if (path.endsWith("/permissions")) return jsonRes(catalog);
        return jsonRes({}, 404);
      }),
    );

    wrap(<RolesPage />);
    expect(await screen.findByText("Kustomisasi permission role terkunci")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Ubah permission" })).toBeDisabled();
  });
});
