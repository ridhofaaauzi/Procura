# Procura

Procurement Management Platform (B2B multi-tenant). Kebutuhan produk: [PRD_Procura.md](PRD_Procura.md).

## Stack
Go (chi, pgx, goose) · PostgreSQL 16 · React + TypeScript (Vite)

## Struktur
- `backend/` — API Go, modular monolith (`internal/modules/<domain>`), `migrations/`
- `frontend/` — React SPA
- `docker-compose.yml` — PostgreSQL lokal

## Menjalankan lokal
```powershell
docker compose up -d db
Copy-Item .env.example .env
cd backend
$env:DATABASE_URL = "postgres://procura:procura_dev@localhost:5433/procura?sslmode=disable"
go run ./cmd/migrate up
go run ./cmd/api
```
Frontend: `cd frontend; npm install; npm run dev`

## Status
Tahap Foundation selesai. Berikutnya: Identity (PRD bagian 11.1). Skema bisnis menunggu validasi Physical Database Schema; open question TBD-01 s.d. TBD-12 di PRD bagian 12.2.
