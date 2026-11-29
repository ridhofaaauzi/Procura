import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ErrorBoundary } from "./ErrorBoundary";
import { ErrorState } from "./common";
import { ApiError } from "@/lib/api";

function Bomb(): never {
  throw new Error("rahasia-internal-detail");
}

describe("ErrorBoundary", () => {
  afterEach(cleanup);

  it("menampilkan fallback tanpa membocorkan detail error", () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    render(
      <MemoryRouter>
        <ErrorBoundary>
          <Bomb />
        </ErrorBoundary>
      </MemoryRouter>,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Terjadi kesalahan tak terduga");
    expect(screen.queryByText(/rahasia-internal-detail/)).toBeNull();
    vi.restoreAllMocks();
  });

  it("anak yang sehat dirender normal", () => {
    render(
      <MemoryRouter>
        <ErrorBoundary>
          <p>aman</p>
        </ErrorBoundary>
      </MemoryRouter>,
    );
    expect(screen.getByText("aman")).toBeInTheDocument();
  });
});

describe("ErrorState", () => {
  afterEach(cleanup);

  it("membedakan 403, 404, dan gangguan server; 4xx tidak menawarkan Coba lagi", () => {
    const retry = vi.fn();
    const { rerender } = render(<ErrorState error={new ApiError(403, "forbidden", "ditolak")} onRetry={retry} />);
    expect(screen.getByText("Anda tidak memiliki akses")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Coba lagi" })).toBeNull();

    rerender(<ErrorState error={new ApiError(404, "not_found", "data tidak ditemukan")} onRetry={retry} />);
    expect(screen.getByText("Data tidak ditemukan", { selector: "p.font-medium" })).toBeInTheDocument();

    rerender(<ErrorState error={new ApiError(0, "network", "Tidak dapat terhubung")} onRetry={retry} />);
    expect(screen.getByText("Gagal memuat data")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Coba lagi" })).toBeInTheDocument();
  });
});
