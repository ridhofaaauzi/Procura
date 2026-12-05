import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { LoginPage } from "./LoginPage";

const loginMock = vi.fn();

vi.mock("@/providers/auth", () => ({
  useAdminAuth: () => ({
    status: "unauthenticated",
    login: loginMock,
  }),
}));

describe("LoginPage", () => {
  it("submits operator credentials and navigates to dashboard", async () => {
    loginMock.mockResolvedValueOnce(undefined);
    const user = userEvent.setup();

    render(
      <MemoryRouter initialEntries={["/login"]}>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/" element={<div>Dashboard Admin</div>} />
        </Routes>
      </MemoryRouter>,
    );

    await user.type(screen.getByLabelText(/Email Operator/i), "admin@procura.local");
    await user.type(screen.getByLabelText(/Password/i), "AdminProcura123!");
    await user.click(screen.getByRole("button", { name: /Masuk/i }));

    await waitFor(() => {
      expect(loginMock).toHaveBeenCalledWith("admin@procura.local", "AdminProcura123!");
      expect(screen.getByText("Dashboard Admin")).toBeInTheDocument();
    });
  });
});
