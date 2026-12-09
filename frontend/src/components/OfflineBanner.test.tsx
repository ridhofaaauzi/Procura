import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { OfflineBanner } from "./OfflineBanner";

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

function setOnline(val: boolean) {
  Object.defineProperty(window.navigator, "onLine", { value: val, configurable: true });
}

afterEach(() => {
  setOnline(true);
});

describe("OfflineBanner", () => {
  it("tersembunyi saat online dan muncul saat koneksi terputus", () => {
    setOnline(true);
    const qc = new QueryClient();
    render(
      <QueryClientProvider client={qc}>
        <OfflineBanner />
      </QueryClientProvider>,
    );

    expect(screen.queryByText(/Anda sedang offline/i)).not.toBeInTheDocument();

    act(() => {
      setOnline(false);
      window.dispatchEvent(new Event("offline"));
    });
    expect(screen.getByText(/Anda sedang offline/i)).toBeInTheDocument();

    act(() => {
      setOnline(true);
      window.dispatchEvent(new Event("online"));
    });
    expect(screen.queryByText(/Anda sedang offline/i)).not.toBeInTheDocument();
  });
});
