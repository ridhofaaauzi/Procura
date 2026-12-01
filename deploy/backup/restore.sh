#!/bin/sh
# Memulihkan backup ke sebuah database.
#
#   restore.sh <file.dump> <database_target> [--overwrite]
#
# Perilaku aman secara default:
#   - memverifikasi checksum (jika <file>.sha256 ada);
#   - menolak jika database target sudah ada, kecuali --overwrite (yang menghapus lalu membuat ulang target);
#   - TIDAK pernah menyentuh database lain.
# Koneksi: PGHOST PGPORT PGUSER PGPASSWORD (role dengan hak CREATEDB). RESTORE_NO_PRIVILEGES=1 melewati GRANT
# bila role aplikasi (mis. procura_app) belum ada di server target.
set -eu

file="${1:?pemakaian: restore.sh <file.dump> <database_target> [--overwrite]}"
target="${2:?database target wajib diisi}"
overwrite="${3:-}"

[ -f "$file" ] || { echo "[restore] file tidak ditemukan: $file" >&2; exit 1; }
case "$target" in
  *[!A-Za-z0-9_]*|"") echo "[restore] nama database hanya boleh huruf, angka, underscore" >&2; exit 1 ;;
esac

if [ -f "$file.sha256" ]; then
  # file .sha256 berisi nama berkas relatif; periksa dari foldernya
  (cd "$(dirname "$file")" && sha256sum -c "$(basename "$file").sha256") || { echo "[restore] checksum TIDAK cocok, dibatalkan" >&2; exit 1; }
else
  echo "[restore] peringatan: tidak ada $file.sha256, integritas tidak diverifikasi" >&2
fi

exists="$(psql -X -At -d postgres -c "SELECT 1 FROM pg_database WHERE datname='$target'")"
if [ "$exists" = "1" ]; then
  if [ "$overwrite" != "--overwrite" ]; then
    echo "[restore] database '$target' sudah ada; gunakan --overwrite untuk menimpa (data di dalamnya akan HILANG)" >&2
    exit 2
  fi
  echo "[restore] --overwrite: menghapus '$target'"
  psql -X -d postgres -c "DROP DATABASE \"$target\" WITH (FORCE)"
fi
psql -X -d postgres -c "CREATE DATABASE \"$target\""

opts="--exit-on-error --no-owner"
[ "${RESTORE_NO_PRIVILEGES:-0}" = "1" ] && opts="$opts --no-privileges"
echo "[restore] memulihkan $file -> $target"
# shellcheck disable=SC2086
pg_restore $opts --dbname="$target" "$file"
echo "[restore] selesai: $target"
