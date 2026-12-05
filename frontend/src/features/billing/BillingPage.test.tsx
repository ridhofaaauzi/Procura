import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "@/lib/api";
import { BillingPage } from "./BillingPage";
import type { Plan, Subscription, SubscriptionInvoice } from "./types";

const toastMock = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toastMock }));
vi.mock("@/providers/auth", () => ({
  useAuth: () => ({ activeMembership: { organization_name: "PT Uji Billing" } }),
}));

function wrap(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <MemoryRouter>
      <QueryClientProvider client={qc}>{ui}</QueryClientProvider>
    </MemoryRouter>,
  );
}

const jsonRes = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const mockPlans: Plan[] = [
  {
    code: "starter",
    name: "Starter",
    price_idr: 0,
    billing_interval: "month",
    max_active_members: 10,
    features: { workflow_override: false, custom_rbac: false, email_notifications: false, budget_control: true, quotation_multi_po: true },
    sort_order: 1,
  },
  {
    code: "growth",
    name: "Growth",
    price_idr: 1490000,
    billing_interval: "month",
    max_active_members: 75,
    features: { workflow_override: true, custom_rbac: true, email_notifications: true, budget_control: true, quotation_multi_po: true },
    sort_order: 2,
  },
  {
    code: "enterprise",
    name: "Enterprise",
    price_idr: 0,
    billing_interval: "custom",
    max_active_members: null,
    features: { workflow_override: true, custom_rbac: true, email_notifications: true, budget_control: true, quotation_multi_po: true },
    sort_order: 3,
  },
];

const starterSub: Subscription = {
  organization_id: "org-1",
  plan_code: "starter",
  plan_name: "Starter",
  price_idr: 0,
  billing_interval: "month",
  status: "active",
  current_period_start: "2026-12-01T00:00:00Z",
  current_period_end: null,
  trial_ends_at: null,
  grace_period_ends_at: null,
  cancel_at_period_end: false,
  features: mockPlans[0].features,
  usage: { active_members: 7, pending_invitations: 1, max_active_members: 10 },
};

const sampleInvoices: SubscriptionInvoice[] = [
  {
    id: "inv-1",
    plan_code: "growth",
    invoice_number: "INV-202612-ABC123",
    amount_idr: 1490000,
    currency: "IDR",
    status: "paid",
    period_start: "2026-12-01T00:00:00Z",
    period_end: "2027-01-01T00:00:00Z",
    payment_url: null,
    paid_at: "2026-12-01T00:00:00Z",
    provider: "manual",
    created_at: "2026-12-01T00:00:00Z",
  },
];

describe("BillingPage", () => {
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

  it("menampilkan paket aktif, progress kuota anggota, perbandingan paket, dan upgrade ke Growth", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    let currentSub = starterSub;

    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string, init?: RequestInit) => {
        const path = typeof u === "string" ? u : u.pathname;
        const method = init?.method ?? "GET";
        calls.push({ url: path, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });

        if (path.endsWith("/billing/plans")) return jsonRes({ plans: mockPlans });
        if (path.endsWith("/billing/subscription")) return jsonRes(currentSub);
        if (path.endsWith("/billing/invoices")) return jsonRes({ items: [] });
        if (path.endsWith("/billing/checkout") && method === "POST") {
          currentSub = {
            ...starterSub,
            plan_code: "growth",
            plan_name: "Growth",
            price_idr: 1490000,
            current_period_end: "2027-01-01T00:00:00Z",
            features: mockPlans[1].features,
            usage: { active_members: 7, pending_invitations: 1, max_active_members: 75 },
          };
          return jsonRes({ subscription: currentSub, mode: "internal" });
        }
        return jsonRes({}, 404);
      }),
    );

    wrap(<BillingPage />);

    expect(await screen.findByText("Paket Starter")).toBeInTheDocument();
    const bar = screen.getByRole("progressbar", { name: "Pemakaian kuota anggota" });
    expect(bar).toHaveAttribute("aria-valuenow", "8");
    expect(bar).toHaveAttribute("aria-valuemax", "10");
    expect(screen.getByText(/7 anggota aktif \+ 1 undangan menunggu/)).toBeInTheDocument();
    expect(screen.getByText("Belum ada tagihan")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Upgrade ke Growth" }));
    expect(await screen.findByText("Upgrade ke Paket Growth?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Upgrade Sekarang" }));

    await waitFor(() =>
      expect(calls).toContainEqual({
        url: "/api/v1/billing/checkout",
        method: "POST",
        body: { plan_code: "growth" },
      }),
    );
    expect(toastMock.success).toHaveBeenCalledWith(expect.stringContaining("Growth"));
    expect(await screen.findByText("Paket Growth")).toBeInTheDocument();
  });

  it("menampilkan riwayat invoice dan mendukung pembatalan perpanjangan pada Growth", async () => {
    const calls: { url: string; method: string }[] = [];
    let currentSub: Subscription = {
      ...starterSub,
      plan_code: "growth",
      plan_name: "Growth",
      price_idr: 1490000,
      current_period_end: "2027-01-01T00:00:00Z",
      features: mockPlans[1].features,
      usage: { active_members: 12, pending_invitations: 0, max_active_members: 75 },
    };

    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string, init?: RequestInit) => {
        const path = typeof u === "string" ? u : u.pathname;
        const method = init?.method ?? "GET";
        calls.push({ url: path, method });

        if (path.endsWith("/billing/plans")) return jsonRes({ plans: mockPlans });
        if (path.endsWith("/billing/subscription")) return jsonRes(currentSub);
        if (path.endsWith("/billing/invoices")) return jsonRes({ items: sampleInvoices });
        if (path.endsWith("/billing/cancel") && method === "POST") {
          currentSub = { ...currentSub, cancel_at_period_end: true };
          return jsonRes(currentSub);
        }
        return jsonRes({}, 404);
      }),
    );

    wrap(<BillingPage />);

    expect(await screen.findByText("INV-202612-ABC123")).toBeInTheDocument();
    expect(screen.getByText("Lunas")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Batalkan perpanjangan" }));
    expect(await screen.findByText("Batalkan perpanjangan langganan?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Ya, batalkan perpanjangan" }));

    await waitFor(() =>
      expect(calls).toContainEqual({
        url: "/api/v1/billing/cancel",
        method: "POST",
      }),
    );
    expect(await screen.findByText("Berakhir di akhir periode")).toBeInTheDocument();
  });

  it("menampilkan banner tautan pembayaran saat checkout mengembalikan payment_url Midtrans", async () => {
    const openSpy = vi.spyOn(window, "open").mockImplementation(() => null);
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string, init?: RequestInit) => {
        const path = typeof u === "string" ? u : u.pathname;
        const method = init?.method ?? "GET";
        if (path.endsWith("/billing/plans")) return jsonRes({ plans: mockPlans });
        if (path.endsWith("/billing/subscription")) return jsonRes(starterSub);
        if (path.endsWith("/billing/invoices")) return jsonRes({ items: [] });
        if (path.endsWith("/billing/checkout") && method === "POST") {
          return jsonRes({
            subscription: starterSub,
            mode: "midtrans",
            payment_url: "https://app.sandbox.midtrans.com/snap/v2/vtweb/INV-1",
          });
        }
        return jsonRes({}, 404);
      }),
    );

    wrap(<BillingPage />);
    expect(await screen.findByText("Paket Starter")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Upgrade ke Growth" }));
    await user.click(screen.getByRole("button", { name: "Upgrade Sekarang" }));

    const payLink = await screen.findByRole("link", { name: /Lanjutkan Pembayaran/i });
    expect(payLink).toHaveAttribute("href", "https://app.sandbox.midtrans.com/snap/v2/vtweb/INV-1");
    expect(openSpy).toHaveBeenCalledWith("https://app.sandbox.midtrans.com/snap/v2/vtweb/INV-1", "_blank", "noopener,noreferrer");
  });
});
