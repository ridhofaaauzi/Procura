import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider, useTheme } from "./theme";

function Probe() {
  const { theme, toggle } = useTheme();
  return (
    <button type="button" onClick={toggle}>
      tema:{theme}
    </button>
  );
}

describe("ThemeProvider", () => {
  afterEach(() => {
    cleanup();
    localStorage.clear();
    document.documentElement.classList.remove("dark");
  });

  it("beralih antara light dan dark serta menyimpan preferensi ke localStorage", async () => {
    render(
      <ThemeProvider>
        <Probe />
      </ThemeProvider>,
    );
    const btn = screen.getByRole("button", { name: "tema:light" });
    expect(document.documentElement.classList.contains("dark")).toBe(false);

    await userEvent.setup().click(btn);
    expect(screen.getByRole("button", { name: "tema:dark" })).toBeInTheDocument();
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(localStorage.getItem("procura.theme")).toBe("dark");
  });
});
