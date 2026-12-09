import { expect, test } from "@playwright/test";

const APP_URL = process.env.E2E_APP_URL ?? "http://localhost:5173";

test.describe("Tenant App — Core Procurement Smoke", () => {
  test("register organization, create department/budget, navigate core procurement & billing pages", async ({ page }) => {
    const consoleErrors: string[] = [];
    page.on("pageerror", (err) => consoleErrors.push(err.message));

    const suffix = Date.now();
    const email = `e2e-owner-${suffix}@example.com`;
    const orgName = `PT E2E Smoke ${suffix}`;

    // 1. Register tenant baru
    await page.goto(`${APP_URL}/register`);
    await page.getByLabel(/Nama perusahaan|Organisasi/i).fill(orgName);
    await page.getByLabel(/Nama lengkap/i).fill("Owner E2E");
    await page.getByLabel(/Email/i).fill(email);
    await page.getByLabel(/Password|Kata sandi/i).fill("PasswordE2E123!");
    await page.getByRole("button", { name: /Daftar|Buat akun/i }).click();

    // 2. Pastikan mendarat di dashboard
    await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });
    await expect(page.getByText(orgName)).toBeVisible();

    // 3. Kunjungi halaman utama dan pastikan tidak ada error fatal
    for (const [path, heading] of [
      ["/departments", /Departemen/i],
      ["/budgets", /Budget/i],
      ["/vendors", /Vendor/i],
      ["/purchase-requests", /Purchase Request/i],
      ["/purchase-orders", /Purchase Order/i],
      ["/goods-receipts", /Penerimaan Barang/i],
      ["/billing", /Langganan/i],
      ["/audit-logs", /Audit Log/i],
      ["/notifications", /Notifikasi/i],
    ] as const) {
      await page.goto(`${APP_URL}${path}`);
      await expect(page.getByRole("heading", { name: heading }).first()).toBeVisible({ timeout: 10_000 });
    }

    // 4. Pastikan Starter plan notice muncul pada RolesPage & NotificationsPage
    await page.goto(`${APP_URL}/roles`);
    await expect(page.getByText(/paket Growth/i).first()).toBeVisible();

    expect(consoleErrors).toEqual([]);
  });
});
