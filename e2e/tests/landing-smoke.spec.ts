import { expect, test } from "@playwright/test";

const LANDING_URL = process.env.E2E_LANDING_URL ?? "";

test.describe("Landing Page — Smoke", () => {
  test.skip(!LANDING_URL, "Set E2E_LANDING_URL (mis. http://localhost:3000) untuk menjalankan smoke test landing page.");

  test("homepage, privacy, and terms render cleanly", async ({ page }) => {
    await page.goto(LANDING_URL);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();

    await page.goto(`${LANDING_URL}/privacy`);
    await expect(page.getByRole("heading", { name: /Kebijakan Privasi/i })).toBeVisible();

    await page.goto(`${LANDING_URL}/terms`);
    await expect(page.getByRole("heading", { name: /Syarat & Ketentuan Layanan/i })).toBeVisible();
  });
});
