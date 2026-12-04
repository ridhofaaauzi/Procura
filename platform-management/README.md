# Procura Platform Management (`platform-management/`)

Panel Superadmin / Operator internal untuk mengelola seluruh organisasi tenant Procura (terpisah dari aplikasi tenant `frontend/` dan situs pemasaran `landing/`).

## Menjalankan Secara Lokal

1. Pastikan migrasi backend sudah dijalankan (termasuk `00017_platform_admins.sql`) dan API berjalan di `http://localhost:8080`.
2. Buat akun platform admin pertama melalui CLI:
   ```bash
   cd backend
   go run ./cmd/platform-admin --email admin@procura.id --name "Super Admin" --password "password-minimal-12-karakter"
   ```
3. Jalankan dev server (port `5174`, proxy `/api` ke `http://localhost:8080`):
   ```bash
   cd platform-management
   npm install
   npm run dev
   ```
4. Buka `http://localhost:5174/login`.

## Pemeriksaan Kualitas
```bash
npm run lint
npm run typecheck
npm run test
npm run build
```
