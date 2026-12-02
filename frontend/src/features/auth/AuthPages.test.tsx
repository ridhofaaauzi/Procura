import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthProvider } from "@/providers/auth";
import { LoginPage } from "./AuthPages";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

function setup() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={["/login"]}>
        <AuthProvider>
          <LoginPage />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("LoginPage", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    sessionStorage.clear();
  });

  it("menampilkan pesan error dari server dan tidak menyimpan sesi", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(401, { error: { code: "unauthenticated", message: "email atau password salah" } })));
    setup();
    const user = userEvent.setup();
    const submit = await screen.findByRole("button", { name: "Masuk" });
    expect(submit).toBeDisabled();
    await user.type(screen.getByLabelText("Email"), "a@b.co");
    await user.type(screen.getByLabelText("Password"), "salah-salah");
    await user.click(submit);
    expect(await screen.findByRole("alert")).toHaveTextContent("email atau password salah");
    await waitFor(() => expect(sessionStorage.getItem("procura.refresh")).toBeNull());
  });
});
