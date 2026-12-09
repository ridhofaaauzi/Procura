# Procura E2E Smoke Tests (Playwright)

Suite pengujian end-to-end berbasis Playwright untuk memverifikasi alur kritis lintas backend, frontend tenant, platform management, dan landing page.

## Prasyarat

1. Jalankan PostgreSQL, backend API (`:8080`), frontend tenant (`:5173`), dan opsional platform management (`:5174`) serta landing (`:3000`).
2. Pasang dependency dan browser Chromium:

```bash
cd e2e
npm install
npx playwright install chromium
```

## Menjalankan Tes

```bash
# Tenant app + Platform Management login smoke
npm test

# Sertakan login operator Platform Management dan Landing page
E2E_ADMIN_EMAIL=admin@procura.local \
E2E_ADMIN_PASSWORD=AdminProcura123! \
E2E_LANDING_URL=http://localhost:3000 \
npm test
```
