#!/bin/sh
# Backup logis database Procura (pg_dump format custom) + checksum + metadata, dengan retensi.
#
# Variabel (semua opsional kecuali koneksi):
#   PGHOST PGPORT PGUSER PGPASSWORD PGDATABASE   koneksi ke database yang di-backup (role dengan hak baca penuh)
#   BACKUP_DIR              folder tujuan (default /backups)
#   ATTACHMENTS_DIR         folder lampiran dokumen (opsional; jika ada, ikut diarsipkan ke *.attachments.tar.gz + sha256)
#   BACKUP_RETENTION_DAYS   hapus backup lebih tua dari N hari (default 14; 0 = jangan hapus)
#
# Hasil: <db>_<UTC>.dump, <db>_<UTC>.dump.sha256, <db>_<UTC>.counts (jumlah baris per tabel saat backup).
# File ditulis sebagai *.partial lalu di-rename setelah lolos verifikasi sehingga backup setengah jadi tidak pernah terlihat valid.
set -eu

: "${PGDATABASE:?PGDATABASE wajib diisi}"
BACKUP_DIR="${BACKUP_DIR:-/backups}"
RETENTION="${BACKUP_RETENTION_DAYS:-14}"
ts="$(date -u +%Y%m%dT%H%M%SZ)"
base="$BACKUP_DIR/${PGDATABASE}_${ts}"

mkdir -p "$BACKUP_DIR"
umask 077   # backup berisi data bisnis dan hash password: hanya pemilik yang boleh membaca

cleanup() { rm -f "$base.dump.partial" "$base.counts.partial" "$base.dump.sha256.partial" "$base.attachments.tar.gz.partial" "$base.attachments.tar.gz.sha256.partial"; }
trap cleanup EXIT INT TERM

echo "[backup] mulai $PGDATABASE -> $base.dump"
# --no-owner agar dapat dipulihkan ke server/role lain; hak akses (GRANT) tetap ikut agar role aplikasi berfungsi.
pg_dump --format=custom --compress=6 --no-owner --file="$base.dump.partial" "$PGDATABASE"

# Verifikasi dasar: arsip dapat dibaca dan memuat data (bukan arsip kosong/rusak).
pg_restore --list "$base.dump.partial" >/dev/null
entries="$(pg_restore --list "$base.dump.partial" | grep -c 'TABLE DATA' || true)"
if [ "$entries" -lt 1 ]; then
  echo "[backup] GAGAL: arsip tidak memuat data tabel (database kosong atau migration belum dijalankan?)" >&2
  exit 1
fi

# Jumlah baris per tabel (dipakai verify-restore untuk membandingkan hasil pemulihan pada sistem yang diam).
psql -X -At -d "$PGDATABASE" -c "SELECT format('%I', tablename) FROM pg_tables WHERE schemaname='public' ORDER BY tablename" |
  while read -r t; do
    n="$(psql -X -At -d "$PGDATABASE" -c "SELECT count(*) FROM public.$t")"
    echo "$t $n"
  done >"$base.counts.partial"

(cd "$BACKUP_DIR" && sha256sum "$(basename "$base").dump.partial" | sed "s/\.partial\$//" >"$(basename "$base").dump.sha256.partial")
mv "$base.counts.partial" "$base.counts"
mv "$base.dump.sha256.partial" "$base.dump.sha256"
mv "$base.dump.partial" "$base.dump"

# Arsipkan berkas lampiran jika ATTACHMENTS_DIR diset dan ada (TBD-09).
if [ -n "${ATTACHMENTS_DIR:-}" ] && [ -d "$ATTACHMENTS_DIR" ]; then
  tar -czf "$base.attachments.tar.gz.partial" -C "$ATTACHMENTS_DIR" .
  (cd "$BACKUP_DIR" && sha256sum "$(basename "$base").attachments.tar.gz.partial" | sed "s/\.partial\$//" >"$(basename "$base").attachments.tar.gz.sha256.partial")
  mv "$base.attachments.tar.gz.sha256.partial" "$base.attachments.tar.gz.sha256"
  mv "$base.attachments.tar.gz.partial" "$base.attachments.tar.gz"
  echo "[backup] lampiran diarsipkan: $base.attachments.tar.gz"
fi
trap - EXIT INT TERM

size="$(wc -c <"$base.dump" | tr -d ' ')"
echo "[backup] selesai: $base.dump ($size byte, $entries tabel berisi data)"

if [ "$RETENTION" -gt 0 ] 2>/dev/null; then
  find "$BACKUP_DIR" -maxdepth 1 -name "${PGDATABASE}_*" -type f -mtime "+$RETENTION" -print -delete |
    sed 's/^/[backup] retensi menghapus: /'
fi
