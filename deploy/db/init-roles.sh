#!/bin/sh
# Dijalankan otomatis oleh image postgres saat volume data pertama kali dibuat.
# Membuat role runtime aplikasi tanpa hak DDL; role pemilik skema (POSTGRES_USER) dipakai hanya oleh migration.
# Opsional: role `procura_backup` (hanya baca, lewat pg_read_all_data) untuk backup terjadwal tanpa memakai superuser.
set -eu
: "${APP_DB_PASSWORD:?APP_DB_PASSWORD wajib diisi}"
psql -v ON_ERROR_STOP=1 -v pw="$APP_DB_PASSWORD" --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
SELECT format('CREATE ROLE procura_app LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION', :'pw')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_app')
\gexec
SQL

if [ -n "${BACKUP_DB_PASSWORD:-}" ]; then
  psql -v ON_ERROR_STOP=1 -v pw="$BACKUP_DB_PASSWORD" --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
SELECT format('CREATE ROLE procura_backup LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION', :'pw')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'procura_backup')
\gexec
GRANT pg_read_all_data TO procura_backup;
SQL
fi
