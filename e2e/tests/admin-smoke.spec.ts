import { expect, test } from "@playwright/test";

const ADMIN_URL = process.env.E2E_ADMIN_URL ?? "http://localhost:5174";
const ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? "";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? "";

test.describe("Platform Management — Smoke", () => {
  test("login page renders and rejects invalid credentials", async ({ page }) => {
    await page.goto(`${ADMIN_URL}/login`);
    await expect(page.getByRole("heading", { name: /Procura Platform Management/i })).toBeVisible();

    await page.getByLabel(/Email Operator/i).fill("invalid@procura.local");
    await page.getByLabel(/Password/i).fill("WrongPassword123!");
    await page.getByRole("button", { name: /Masuk/i }).click();

    await expect(page).toHaveURL(/\/login/);
  });

  test("authenticated operator can view overview, organizations, and billing", async ({ page }) => {
    test.skip(!ADMIN_EMAIL || !ADMIN_PASSWORD, "Set E2E_ADMIN_EMAIL dan E2E_ADMIN_PASSWORD untuk tes login operator.");

    await page.goto(`${ADMIN_URL}/login`);
    await page.getByLabel(/Email Operator/i).fill(ADMIN_EMAIL);
    await page.getByLabel(/Password/i).fill(ADMIN_PASSWORD);
    await page.getByRole("button", { name: /Masuk/i }).click();

    await expect(page).toHaveURL(new RegExp(`^${ADMIN_URL.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/?$`));
    await page.goto(`${ADMIN_URL}/organizations`);
    await expect(page.getByRole("heading", { name: /Organisasi/i })).toBeVisible();
    await page.goto(`${ADMIN_URL}/billing`);
    await expect(page.getByRole("heading", { name: /Tagihan/i })).toBeVisible();
  });
});
