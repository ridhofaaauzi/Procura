import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { OrganizationsPage } from "./OrganizationsPage";

function renderWithQuery(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("OrganizationsPage", () => {
  it("renders organization list and plan badges from admin API", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          items: [
            {
              id: "org-1",
              name: "PT Nusantara",
              slug: "pt-nusantara",
              status: "active",
              plan_code: "growth",
              plan_name: "Growth",
              subscription_status: "active",
              active_members: 12,
              max_active_members: 75,
              created_at: "2026-01-10T00:00:00Z",
            },
          ],
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );

    renderWithQuery(<OrganizationsPage />);

    await waitFor(() => {
      expect(screen.getByText("PT Nusantara")).toBeInTheDocument();
    });
    expect(screen.getByText("pt-nusantara")).toBeInTheDocument();
    expect(screen.getByText(/12\s*\/\s*75/)).toBeInTheDocument();
  });
});
