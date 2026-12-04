import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setAdminToken } from "@/lib/api";
import { OrganizationsPage } from "./OrganizationsPage";

const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toastMock }));

function wrap(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

const jsonRes = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("OrganizationsPage", () => {
  beforeEach(() => {
    setAdminToken("admin-jwt-token");
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    toastMock.success.mockReset();
    toastMock.error.mockReset();
    setAdminToken(null);
  });

  it("menampilkan daftar organisasi dan mengirim PUT override paket ke Enterprise", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string, init?: RequestInit) => {
        const path = typeof u === "string" ? u : u.pathname;
        const method = init?.method ?? "GET";
        calls.push({ url: path, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });

        if (path.endsWith("/admin/organizations") && method === "GET") {
          return jsonRes({
            items: [
              {
                id: "org-1",
                name: "PT Maju Jaya",
                slug: "pt-maju-jaya",
                status: "active",
                plan_code: "starter",
                plan_name: "Starter",
                subscription_status: "active",
                current_period_end: null,
                grace_period_ends_at: null,
                cancel_at_period_end: false,
                active_members: 5,
                max_active_members: 10,
                created_at: "2026-12-01T00:00:00Z",
              },
            ],
          });
        }
        if (path.endsWith("/admin/organizations/org-1/subscription") && method === "PUT") {
          return jsonRes({ id: "org-1", plan_code: "enterprise" });
        }
        return jsonRes({}, 404);
      }),
    );

    wrap(<OrganizationsPage />);

    expect(await screen.findByText("PT Maju Jaya")).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Ubah Paket" }));
    await user.selectOptions(screen.getByLabelText("Paket"), "enterprise");
    await user.click(screen.getByRole("button", { name: "Simpan Paket" }));

    await waitFor(() =>
      expect(calls).toContainEqual({
        url: "/api/v1/admin/organizations/org-1/subscription",
        method: "PUT",
        body: { plan_code: "enterprise", status: "active", period_days: 30, note: "" },
      }),
    );
    expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("Paket organisasi"));
  });
});
