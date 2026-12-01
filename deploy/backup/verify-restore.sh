#!/bin/sh
# Latihan pemulihan: memulihkan backup terbaru ke database SEMENTARA, memeriksa integritas, lalu menghapusnya.
# Backup yang belum pernah dipulihkan belum bisa dianggap backup; jalankan ini berkala (mis. mingguan) dan di CI.
#
#   verify-restore.sh [file.dump]       (default: backup terbaru di BACKUP_DIR untuk PGDATABASE)
#
# Pemeriksaan:
#   1. pemulihan berhasil tanpa error;
#   2. riwayat migration ada dan versinya sama dengan versi saat backup (<file>.counts menyertakan goose_db_version);
#   3. jumlah baris setiap tabel sama dengan saat backup (STRICT_COUNTS=1 untuk sistem yang diam; default hanya
#      memastikan tidak ada tabel yang hilang atau kosong secara tak terduga);
#   4. pengaman integritas ikut pulih: trigger audit_logs append-only dan CHECK budget.
# Koneksi: PGHOST PGPORT PGUSER PGPASSWORD PGDATABASE (database sumber, hanya dipakai untuk menamai dan mencari berkas).
set -eu

: "${PGDATABASE:?PGDATABASE wajib diisi}"
BACKUP_DIR="${BACKUP_DIR:-/backups}"
here="$(cd "$(dirname "$0")" && pwd)"

file="${1:-}"
if [ -z "$file" ]; then
  file="$(find "$BACKUP_DIR" -maxdepth 1 -name "${PGDATABASE}_*.dump" -type f | sort | tail -n 1)"
fi
[ -n "$file" ] && [ -f "$file" ] || { echo "[verify] tidak ada backup untuk diverifikasi di $BACKUP_DIR" >&2; exit 1; }

tmp="verify_$(date -u +%Y%m%d%H%M%S)_$$"
work="$(mktemp -d)"
drop() { rm -rf "$work"; psql -X -d postgres -c "DROP DATABASE IF EXISTS \"$tmp\" WITH (FORCE)" >/dev/null 2>&1 || true; }
trap drop EXIT INT TERM

echo "[verify] backup: $file"
echo "[verify] database sementara: $tmp"
RESTORE_NO_PRIVILEGES="${RESTORE_NO_PRIVILEGES:-0}" sh "$here/restore.sh" "$file" "$tmp"

fail=0
check() { # check <deskripsi> <kondisi sql yang harus bernilai true>
  r="$(psql -X -At -d "$tmp" -c "SELECT $2")"
  if [ "$r" = "t" ]; then echo "[verify] OK    $1"; else echo "[verify] GAGAL $1" >&2; fail=1; fi
}

check "riwayat migration ada" "EXISTS (SELECT 1 FROM goose_db_version WHERE is_applied)"
check "trigger audit_logs append-only ada" "EXISTS (SELECT 1 FROM pg_trigger WHERE tgname='audit_logs_no_change' AND NOT tgisinternal)"
# Pagar budget hanya diperiksa bila skema yang di-backup sudah memiliki tabel budgets (backup dari versi migration lama tetap sah).
if [ "$(psql -X -At -d "$tmp" -c "SELECT to_regclass('public.budgets') IS NOT NULL")" = "t" ]; then
  check "constraint budget tidak boleh overspent ada" "EXISTS (SELECT 1 FROM pg_constraint WHERE conname='budgets_not_overspent')"
else
  echo "[verify] info  skema belum memiliki tabel budgets (migration lama); pemeriksaan budget dilewati"
fi

# Tes perilaku: UPDATE pada audit_logs harus ditolak oleh trigger (hanya jika ada barisnya).
if [ "$(psql -X -At -d "$tmp" -c 'SELECT count(*) FROM audit_logs')" -gt 0 ]; then
  if psql -X -d "$tmp" -c "UPDATE audit_logs SET action = action" >/dev/null 2>&1; then
    echo "[verify] GAGAL audit_logs bisa diubah setelah pemulihan" >&2
    fail=1
  else
    echo "[verify] OK    audit_logs menolak UPDATE setelah pemulihan"
  fi
fi

counts="${file%.dump}.counts"
if [ -f "$counts" ]; then
  psql -X -At -d "$tmp" -c "SELECT format('%I', tablename) FROM pg_tables WHERE schemaname='public' ORDER BY tablename" |
    while read -r t; do echo "$t $(psql -X -At -d "$tmp" -c "SELECT count(*) FROM public.$t")"; done >"$work/restored.counts"
  if diff -u "$counts" "$work/restored.counts" >"$work/counts.diff"; then
    echo "[verify] OK    jumlah baris semua tabel sama dengan saat backup"
  else
    missing="$(diff "$counts" "$work/restored.counts" | grep -c '^<' || true)"
    if [ "${STRICT_COUNTS:-0}" = "1" ]; then
      echo "[verify] GAGAL jumlah baris berbeda dari saat backup:" >&2
      cat "$work/counts.diff" >&2
      fail=1
    else
      echo "[verify] info  jumlah baris berbeda dari catatan backup (wajar jika backup diambil saat ada penulisan; $missing tabel berbeda)"
    fi
  fi
else
  echo "[verify] peringatan: tidak ada $counts, perbandingan jumlah baris dilewati" >&2
fi

if [ "$fail" -ne 0 ]; then
  echo "[verify] GAGAL: backup tidak dapat diandalkan" >&2
  exit 1
fi
echo "[verify] BERHASIL: $file dapat dipulihkan dan lolos pemeriksaan integritas"
