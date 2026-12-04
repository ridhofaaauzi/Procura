import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { setSession } from "@/lib/api";
import { AuditLogsPage } from "./AuditLogsPage";

function wrap(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

const jsonRes = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("AuditLogsPage", () => {
  beforeEach(() => {
    setSession({ access_token: "tok", access_expires_at: "", refresh_token: "r", organization_id: "org-1" });
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    setSession(null);
    sessionStorage.clear();
  });

  it("menampilkan daftar audit log dan mengirim parameter filter ke API", async () => {
    const urls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: URL | string) => {
        const str = typeof u === "string" ? u : u.toString();
        urls.push(str);
        return jsonRes({
          items: [
            {
              id: "log-1",
              action: "po.issue",
              entity_type: "purchase_order",
              entity_id: "11111111-2222-3333-4444-555555555555",
              actor_user_id: "u-1",
              actor_name: "Budi Santoso",
              metadata: { number: "PO-2026-00001" },
              ip: "127.0.0.1",
              request_id: "req-1",
              created_at: "2026-12-04T10:00:00Z",
            },
          ],
        });
      }),
    );

    wrap(<AuditLogsPage />);

    expect(await screen.findByText("po.issue")).toBeInTheDocument();
    expect(screen.getByText("Budi Santoso")).toBeInTheDocument();
    expect(screen.getByText(/PO-2026-00001/)).toBeInTheDocument();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Kode Aksi"), "pr.approve");

    await waitFor(() => expect(urls.some((u) => u.includes("action=pr.approve"))).toBe(true));
  });
});
