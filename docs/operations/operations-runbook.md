# Runbook Operasional Procura

Dokumen ini untuk operator. Semua prosedur backup/restore di bawah sudah dijalankan dan diuji (lihat "Bukti pengujian").
Target operasional ditetapkan pada TBD-10 (1 Des 2026): **RPO 24 jam, RTO 4 jam, availability 99,5% per bulan, p95 API < 500 ms
untuk endpoint baca**. Retensi audit log belum ditetapkan. RPO 24 jam sesuai backup harian; RPO lebih kecil perlu WAL archiving/PITR.

## 1. Komponen dan kesehatan

| Komponen | Cek | Arti |
|---|---|---|
| API | `GET /healthz` | proses hidup (dipakai `HEALTHCHECK` image) |
| API | `GET /readyz` | database dapat dijangkau (batas 2 detik) |
| Database | `pg_isready` | sudah ada di compose |
| Backup | healthcheck layanan `backup` | sehat bila ada dump berumur < 2 x interval |

Log API terstruktur (JSON di luar `APP_ENV=development`; teks key=value saat development) dengan `request_id` (header `X-Request-ID` ikut di respons dan di kolom `error.request_id`).
Untuk menelusuri keluhan pengguna, minta `request_id` dari pesan error, lalu cari di log. Token, password, dan isi body
tidak dicatat.

## 2. Peran database (least privilege)

| Role | Dipakai oleh | Hak |
|---|---|---|
| pemilik skema (`POSTGRES_USER`) | `cmd/migrate` saja (`MIGRATE_DATABASE_URL`) | DDL |
| `procura_app` | API (`DATABASE_URL`) | DML; tanpa DDL; `audit_logs` hanya INSERT/SELECT |
| `procura_backup` | layanan backup | hanya baca (`pg_read_all_data`) |

Role dibuat oleh `deploy/db/init-roles.sh` saat volume data pertama kali dibuat. Pada server yang sudah berjalan, buat
manual dengan perintah yang sama di dalam skrip.

## 3. Backup

Skrip: [backup.sh](../../deploy/backup/backup.sh). Menghasilkan `<db>_<UTC>.dump` (pg_dump format custom), `.sha256`, dan `.counts`
(jumlah baris per tabel). Bila `ATTACHMENTS_DIR` diset dan direktori ada (TBD-09), berkas lampiran juga diarsipkan sebagai
`<db>_<UTC>.attachments.tar.gz` + `.sha256` (pulihkan dengan memverifikasi checksum lalu `tar -xzf <arsip> -C "$ATTACHMENTS_DIR"`).
File ditulis sebagai `*.partial` lalu di-rename setelah arsip terbukti dapat dibaca dan berisi
data, sehingga backup setengah jadi tidak pernah terlihat valid. Izin file `0600`.

Terjadwal (compose):

```powershell
docker compose --profile backup up -d backup
```

Default: sekali per 24 jam (`BACKUP_INTERVAL_SECONDS`), simpan 14 hari (`BACKUP_RETENTION_DAYS`), ke volume `backups`.
Kegagalan satu putaran tercatat di log (`[backup] GAGAL`) dan diulang pada jadwal berikutnya; healthcheck layanan menjadi
tidak sehat bila tidak ada dump segar.

Sekali jalan (di host dengan klien PostgreSQL 16, atau di dalam container `db`):

```sh
PGHOST=... PGUSER=procura_backup PGPASSWORD=... PGDATABASE=procura BACKUP_DIR=/backups sh deploy/backup/backup.sh
```

**Wajib dilakukan operator (tidak dapat diselesaikan oleh skrip ini):**
1. **Salinan di luar host.** Volume `backups` berada di mesin yang sama dengan database; kerusakan disk atau host
   menghilangkan keduanya. Salin dump ke penyimpanan lain secara berkala (object storage, NAS, dsb.).
2. **Enkripsi.** Dump berisi data bisnis dan hash password. Enkripsi saat disalin keluar (mis. `age`/`gpg`) atau gunakan
   penyimpanan terenkripsi. Skrip tidak mengenkripsi.
3. **Peringatan.** Pantau status `unhealthy` pada layanan `backup` (atau umur dump terbaru) dan kirim peringatan.

## 4. Verifikasi pemulihan (latihan)

Backup yang belum pernah dipulihkan belum dapat dianggap backup. [verify-restore.sh](../../deploy/backup/verify-restore.sh)
memulihkan dump terbaru ke database **sementara**, memeriksa, lalu menghapusnya. Jalankan mingguan dan setelah mengubah
prosedur backup:

```powershell
docker compose --profile backup exec -e PGUSER=procura -e PGPASSWORD=<admin> -e STRICT_COUNTS=1 backup sh /opt/backup/verify-restore.sh
```

(perlu role dengan hak CREATEDB; `STRICT_COUNTS=1` hanya untuk sistem yang sedang tidak menulis.) Pemeriksaan:
pemulihan tanpa error; riwayat migration ada; trigger `audit_logs` append-only dan constraint `budgets_not_overspent`
ikut pulih; UPDATE pada `audit_logs` tetap ditolak; jumlah baris setiap tabel sama dengan saat backup.

## 5. Pemulihan bencana (restore ke produksi)

[restore.sh](../../deploy/backup/restore.sh): `restore.sh <file.dump> <database_target> [--overwrite]`. Aman secara default:
memverifikasi checksum, menolak jika target sudah ada, menolak nama database yang tidak aman, tidak menyentuh database lain.

Urutan saat insiden:
1. **Hentikan API** (agar tidak ada tulisan baru) dan catat waktu serta penyebab.
2. Pilih dump terakhir yang sehat; jalankan `verify-restore.sh <dump>` terlebih dahulu bila waktu memungkinkan.
3. Pulihkan ke database baru, mis. `procura_restored`:
   `sh restore.sh /backups/procura_<UTC>.dump procura_restored`
   (tambahkan `RESTORE_NO_PRIVILEGES=1` bila role `procura_app` belum ada di server tujuan, lalu buat role dan GRANT ulang
   dengan menjalankan `go run ./cmd/migrate up` sebagai pemilik skema: migration `00013` memberi hak jika role ada).
4. Arahkan `DATABASE_URL` ke database hasil pemulihan, jalankan `cmd/migrate up` (idempoten) sebagai pemilik skema, lalu
   nyalakan API dan cek `/readyz`.
5. Setelah stabil, simpan database lama untuk forensik; jangan ditimpa. Gunakan `--overwrite` hanya bila disengaja dan data
   target memang boleh hilang.

Data yang dibuat setelah backup terakhir hilang (RPO = interval backup, default 24 jam). Untuk RPO lebih kecil,
perlukan WAL archiving / point-in-time recovery (di luar cakupan skrip ini; keputusan infrastruktur).

## 6. Migration dan rilis

1. Backup segar sebelum migration yang mengubah skema (`backup.sh`).
2. `go run ./cmd/migrate up` memakai `MIGRATE_DATABASE_URL` (pemilik skema); aplikasi berjalan sebagai `procura_app`.
3. Migration dirancang maju-saja: `Down` tidak mencabut hak akses dan tidak boleh dipakai di produksi tanpa backup.
4. Naikkan API; verifikasi `/readyz` dan satu alur nyata (login, daftar PR).

## 7. Rahasia dan konfigurasi

- `JWT_SECRET` minimal 32 karakter acak; ganti berarti semua sesi keluar.
- Kata sandi database, SMTP, dan `procura_backup` hanya lewat environment/secret store, bukan repository.
- Di belakang reverse proxy isi `TRUSTED_PROXY_COUNT`, kalau tidak batas laju memakai IP proxy untuk semua klien.
- Produksi tanpa SMTP: undangan ditolak (503 `email_not_configured`) sesuai keputusan produk.

## 8. Bukti pengujian

Dijalankan pada PostgreSQL 16 (image `postgres:16-alpine`):

| Skenario | Hasil |
|---|---|
| Backup database uji 7,4 MB (28.500 baris audit, 34 tabel) | berhasil; dump, checksum, counts; izin 0600 |
| `verify-restore` dengan `STRICT_COUNTS=1` | semua pemeriksaan OK, jumlah baris sama persis |
| Dump yang dirusak 1 byte | checksum gagal, pemulihan dibatalkan, tidak ada database terbuat |
| Target sudah ada tanpa `--overwrite` | ditolak (exit 2) |
| Nama database berbahaya (`x;drop database ...`) | ditolak |
| File tidak ada | ditolak |
| `--overwrite` pada target lama | berhasil, data pulih |
| Retensi | hanya berkas bernama `<db>_*` yang lebih tua dari N hari dihapus; berkas lain tetap |
| Role `procura_backup` | backup berhasil; DELETE dan CREATE TABLE ditolak; init idempoten |
| Layanan compose `backup` pada project terpisah | gagal jelas pada DB kosong, otomatis berhasil setelah migration, healthcheck `healthy`, drill pemulihan OK |
