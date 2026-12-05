import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BillingPage } from "./BillingPage";

function renderWithQuery(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("BillingPage (Platform Management)", () => {
  it("renders Midtrans open invoice and triggers reconciliation", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.includes("/admin/invoices/inv-1/reconcile") && init?.method === "POST") {
        return new Response(
          JSON.stringify({
            invoice_id: "inv-1",
            invoice_number: "INV-2026-0001",
            previous_status: "open",
            current_status: "paid",
            gateway_status: "settlement",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.includes("/admin/invoices")) {
        return new Response(
          JSON.stringify({
            items: [
              {
                id: "inv-1",
                organization_id: "org-1",
                organization_name: "PT Maju Bersama",
                plan_code: "growth",
                invoice_number: "INV-2026-0001",
                amount_idr: 1490000,
                currency: "IDR",
                status: "open",
                provider: "midtrans",
                paid_at: null,
                created_at: "2026-04-01T00:00:00Z",
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });

    const user = userEvent.setup();
    renderWithQuery(<BillingPage />);

    await waitFor(() => {
      expect(screen.getByText("INV-2026-0001")).toBeInTheDocument();
    });
    expect(screen.getByText("PT Maju Bersama")).toBeInTheDocument();

    const syncBtn = screen.getByRole("button", { name: /Sinkronkan Status/i });
    await user.click(syncBtn);

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(
          ([input, init]) => String(input).includes("/admin/invoices/inv-1/reconcile") && init?.method === "POST",
        ),
      ).toBe(true);
    });
  });
});
