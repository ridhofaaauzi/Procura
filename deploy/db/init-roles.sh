#!/bin/sh
# Dijalankan otomatis oleh image postgres saat volume data pertama kali dibuat.
# Membuat role runtime aplikasi tanpa hak DDL; role pemilik skema (POSTGRES_USER) dipakai hanya oleh migration.
set -eu
: "${APP_DB_PASSWORD:?APP_DB_PASSWORD wajib diisi}"
psql -v ON_ERROR_STOP=1 -v pw="$APP_DB_PASSWORD" --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
SELECT format('CREATE ROLE procura_app LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION', :'pw')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_app')
\gexec
SQL
